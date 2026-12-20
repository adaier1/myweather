package weather

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"weather-bigscreen/internal/config"
	"weather-bigscreen/internal/model"
)

var (
	// ErrUnknownSource is returned for an adapter id that is not registered.
	ErrUnknownSource = errors.New("unknown weather source")
	// ErrSourceNotConfigured is returned when an adapter is missing credentials.
	ErrSourceNotConfigured = errors.New("weather source is not configured")
	// ErrUpstreamUnavailable is matched by UpstreamError when every adapter failed.
	ErrUpstreamUnavailable = errors.New("all weather sources are unavailable")
)

// UpstreamError carries every attempt made before giving up.
type UpstreamError struct {
	Attempts []model.Attempt
}

func (e *UpstreamError) Error() string {
	return fmt.Sprintf("all weather sources are unavailable (%d attempt(s))", len(e.Attempts))
}

func (e *UpstreamError) Unwrap() error { return ErrUpstreamUnavailable }

type cacheEntry struct {
	resp      model.WeatherResponse
	storedAt  time.Time
	expiresAt time.Time
}

// Service owns the adapter registry, active-source switch, cache, fallback
// chain and health snapshots. It is safe for concurrent use.
type Service struct {
	cfg      config.Config
	adapters map[string]Adapter
	order    []string

	mu         sync.RWMutex
	active     string
	cache      map[string]cacheEntry
	health     map[string]model.SourceHealth
	generation uint64

	client *http.Client
	now    func() time.Time
}

// NewService registers adapters and validates the default source.
func NewService(cfg config.Config, adapters []Adapter) (*Service, error) {
	if len(adapters) == 0 {
		return nil, errors.New("at least one weather adapter is required")
	}
	if cfg.CacheTTL < 0 {
		cfg.CacheTTL = 0
	}
	s := &Service{
		cfg:      cfg,
		adapters: make(map[string]Adapter, len(adapters)),
		cache:    make(map[string]cacheEntry),
		health:   make(map[string]model.SourceHealth, len(adapters)),
		now:      time.Now,
	}
	for _, a := range adapters {
		if a == nil {
			continue
		}
		id := a.ID()
		if _, exists := s.adapters[id]; exists {
			continue
		}
		s.adapters[id] = a
		s.order = append(s.order, id)
		s.health[id] = model.SourceHealth{Status: "unknown"}
	}
	if len(s.adapters) == 0 {
		return nil, errors.New("at least one non-nil weather adapter is required")
	}

	s.active = strings.ToLower(strings.TrimSpace(cfg.DefaultSource))
	if s.active == "" {
		s.active = s.order[0]
	}
	a, ok := s.adapters[s.active]
	if !ok {
		return nil, fmt.Errorf("%w: default source %q is not registered", ErrUnknownSource, s.active)
	}
	if !a.Item().Configured {
		return nil, fmt.Errorf("%w: default source %q needs configuration (%s)", ErrSourceNotConfigured, s.active, a.Item().ConfigHint)
	}
	return s, nil
}

// NewServiceFromConfig builds the standard adapter registry from cfg and
// returns a service that supports runtime reconfiguration from the web UI.
func NewServiceFromConfig(cfg config.Config, client *http.Client) (*Service, error) {
	if client == nil {
		client = &http.Client{Timeout: cfg.HTTPTimeout}
	}
	svc, err := NewService(cfg, BuildAdapters(cfg, client))
	if err != nil {
		return nil, err
	}
	svc.client = client
	return svc, nil
}

// Config returns a snapshot of the active runtime configuration.
func (s *Service) Config() config.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cfg := s.cfg
	cfg.FallbackSources = append([]string(nil), s.cfg.FallbackSources...)
	cfg.CORSOrigins = append([]string(nil), s.cfg.CORSOrigins...)
	return cfg
}

// Reconfigure swaps in adapters built from newCfg, switches the active source
// and clears cached forecasts so settings changes take effect immediately.
// In-flight requests from the previous generation cannot write to the new cache.
func (s *Service) Reconfigure(newCfg config.Config, active string) (model.SourcesResponse, error) {
	if s.client == nil {
		return model.SourcesResponse{}, errors.New("runtime reconfiguration is not available for this service")
	}
	active = strings.ToLower(strings.TrimSpace(active))
	adapters := BuildAdapters(newCfg, s.client)
	byID := make(map[string]Adapter, len(adapters))
	order := make([]string, 0, len(adapters))
	for _, a := range adapters {
		id := a.ID()
		byID[id] = a
		order = append(order, id)
	}
	a, ok := byID[active]
	if !ok {
		return model.SourcesResponse{}, fmt.Errorf("%w: %q", ErrUnknownSource, active)
	}
	if !a.Item().Configured {
		return model.SourcesResponse{}, fmt.Errorf("%w: %s（%s）", ErrSourceNotConfigured, a.Item().Name, a.Item().ConfigHint)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.adapters = byID
	s.order = order
	s.cfg = newCfg
	s.active = active
	s.cache = make(map[string]cacheEntry)
	s.generation++
	health := make(map[string]model.SourceHealth, len(order))
	for _, id := range order {
		if h, exists := s.health[id]; exists {
			health[id] = h
		} else {
			health[id] = model.SourceHealth{Status: "unknown"}
		}
	}
	s.health = health
	return s.sourcesLocked(), nil
}

// ActiveSource returns the currently selected adapter id.
func (s *Service) ActiveSource() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.active
}

// SourceItem returns one adapter's public description.
func (s *Service) SourceItem(id string) (model.SourceItem, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.adapters[strings.ToLower(strings.TrimSpace(id))]
	if !ok {
		return model.SourceItem{}, false
	}
	return s.itemLocked(a), true
}

// SetActive switches the active adapter at runtime. Unconfigured adapters are
// rejected with ErrSourceNotConfigured.
func (s *Service) SetActive(id string) (model.SourceItem, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.adapters[id]
	if !ok {
		return model.SourceItem{}, fmt.Errorf("%w: %q", ErrUnknownSource, id)
	}
	if !a.Item().Configured {
		return model.SourceItem{}, fmt.Errorf("%w: %q requires configuration (%s)", ErrSourceNotConfigured, id, a.Item().ConfigHint)
	}
	s.active = id
	return s.itemLocked(a), nil
}

// Sources describes all adapters, the active source and the fallback chain.
func (s *Service) Sources() model.SourcesResponse {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sourcesLocked()
}

func (s *Service) sourcesLocked() model.SourcesResponse {
	items := make([]model.SourceItem, 0, len(s.order))
	for _, id := range s.order {
		items = append(items, s.itemLocked(s.adapters[id]))
	}
	return model.SourcesResponse{
		Active:          s.active,
		DefaultSource:   s.cfg.DefaultSource,
		FallbackEnabled: s.cfg.EnableFallback,
		FallbackChain:   s.chainForConfig(s.cfg, s.adapters, s.active),
		CacheTTLSeconds: int(s.cfg.CacheTTL.Seconds()),
		Items:           items,
	}
}

// Forecast returns a normalized 7-day forecast. requestedSource overrides the
// active source for this call only (empty means active). When force is true
// fresh cache entries are skipped, while stale entries remain a last resort.
func (s *Service) Forecast(ctx context.Context, req model.ForecastRequest, requestedSource string, force bool) (*model.WeatherResponse, error) {
	start := s.now()
	if req.Now.IsZero() {
		req.Now = start
	}
	req.Days = clampInt(req.Days, 1, 7)

	s.mu.RLock()
	active := s.active
	cfg := s.cfg
	adapters := s.adapters // immutable snapshot: Reconfigure installs a new map
	gen := s.generation
	primary := strings.ToLower(strings.TrimSpace(requestedSource))
	if primary == "" {
		primary = active
	}
	primaryAdapter, ok := adapters[primary]
	chain := s.chainForConfig(cfg, adapters, primary)
	s.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownSource, primary)
	}
	if !primaryAdapter.Item().Configured {
		return nil, fmt.Errorf("%w: %q requires configuration (%s)", ErrSourceNotConfigured, primary, primaryAdapter.Item().ConfigHint)
	}

	ttl := cfg.CacheTTL
	refreshAfter := int(ttl.Seconds())
	keyFor := func(id string) string {
		return fmt.Sprintf("%s|%.4f|%.4f|%d", id, req.Location.Latitude, req.Location.Longitude, req.Days)
	}

	// 1. Fresh cache of the primary source.
	if !force && ttl > 0 {
		if entry, ok := s.getCache(keyFor(primary), start); ok {
			return s.fromCache(entry, primary, active, false, "", nil, start, refreshAfter), nil
		}
	}

	var attempts []model.Attempt
	fallbackReason := ""
	for i, id := range chain {
		// 2. Fresh cache of a fallback source is only considered after the
		// primary cache missed and before making another network call.
		if i > 0 && !force && ttl > 0 {
			if entry, ok := s.getCache(keyFor(id), start); ok {
				return s.fromCache(entry, primary, active, false, fallbackReason, attempts, start, refreshAfter), nil
			}
		}

		adapter := adapters[id]
		t0 := s.now()
		raw, err := adapter.Fetch(ctx, req)
		latency := s.now().Sub(t0).Milliseconds()
		if err != nil {
			msg := truncate(err.Error(), 240)
			s.recordFailure(id, latency, msg, s.now(), gen)
			attempts = append(attempts, model.Attempt{Source: id, OK: false, LatencyMs: latency, Error: msg})
			if i == 0 {
				fallbackReason = fmt.Sprintf("%s 请求失败", adapter.Item().Name)
			}
			if ctx.Err() != nil {
				break
			}
			continue
		}

		summary := Enrich(req.Location, raw, req.Now)
		resp := &model.WeatherResponse{
			Location: req.Location,
			Source:   sourceInfo(adapter),
			Current:  raw.Current,
			Days:     raw.Days,
			Summary:  summary,
		}
		finish := s.now()
		okAttempt := model.Attempt{Source: id, OK: true, LatencyMs: latency}
		resp.Meta = model.Meta{
			RequestedSource:     primary,
			ActiveSource:        active,
			Fallback:            id != primary,
			FallbackReason:      fallbackReason,
			CacheAgeSeconds:     0,
			LatencyMs:           finish.Sub(start).Milliseconds(),
			FetchedAt:           finish,
			ExpiresAt:           finish.Add(ttl),
			RefreshAfterSeconds: refreshAfter,
			Attempts:            append(append([]model.Attempt(nil), attempts...), okAttempt),
		}
		if id != primary {
			resp.Meta.Warning = fmt.Sprintf("首选数据源 %s 暂不可用，已自动回退至 %s", primaryAdapter.Item().Name, adapter.Item().Name)
		}
		s.recordSuccess(id, latency, finish, gen)
		if ttl > 0 {
			s.putCache(keyFor(id), resp, finish, ttl, gen)
		}
		return resp, nil
	}

	// 3. Every live attempt failed: serve the newest stale cache in chain order.
	for _, id := range chain {
		if entry, ok := s.getAnyCache(keyFor(id)); ok {
			return s.fromCache(entry, primary, active, true, fallbackReason, attempts, start, refreshAfter), nil
		}
	}
	return nil, &UpstreamError{Attempts: attempts}
}

func (s *Service) chainForConfig(cfg config.Config, adapters map[string]Adapter, primary string) []string {
	chain := []string{primary}
	if !cfg.EnableFallback {
		return chain
	}
	for _, id := range cfg.FallbackSources {
		if id == primary {
			continue
		}
		if a, ok := adapters[id]; ok && a.Item().Configured {
			chain = append(chain, id)
		}
	}
	return chain
}

func sourceInfo(a Adapter) model.SourceInfo {
	it := a.Item()
	return model.SourceInfo{
		ID:          it.ID,
		Name:        it.Name,
		Provider:    it.Provider,
		Homepage:    it.Homepage,
		Attribution: it.Attribution,
		Demo:        it.Demo,
	}
}

func (s *Service) itemLocked(a Adapter) model.SourceItem {
	it := a.Item()
	it.Active = it.ID == s.active
	if h, ok := s.health[it.ID]; ok {
		it.Health = h
	}
	return it
}

func (s *Service) fromCache(entry cacheEntry, primary, active string, stale bool, fallbackReason string, attempts []model.Attempt, start time.Time, refreshAfter int) *model.WeatherResponse {
	now := s.now()
	resp := entry.resp
	meta := resp.Meta
	meta.RequestedSource = primary
	meta.ActiveSource = active
	meta.Cached = true
	meta.Stale = stale
	meta.CacheAgeSeconds = int(now.Sub(entry.storedAt).Seconds())
	if meta.CacheAgeSeconds < 0 {
		meta.CacheAgeSeconds = 0
	}
	meta.LatencyMs = now.Sub(start).Milliseconds()
	meta.FetchedAt = entry.storedAt
	meta.ExpiresAt = entry.expiresAt
	meta.RefreshAfterSeconds = refreshAfter
	meta.Attempts = attempts
	meta.Fallback = resp.Source.ID != primary
	meta.FallbackReason = ""
	meta.Warning = ""
	if meta.Fallback {
		if fallbackReason == "" {
			fallbackReason = "使用回退数据源的缓存"
		}
		meta.FallbackReason = fallbackReason
		meta.Warning = fmt.Sprintf("首选数据源 %s 暂不可用，当前展示回退数据源 %s", s.sourceName(primary), resp.Source.Name)
	}
	if stale {
		meta.Warning = fmt.Sprintf("所有数据源均暂不可用，当前展示 %s 的上次缓存数据", resp.Source.Name)
	}
	resp.Meta = meta
	return &resp
}

func (s *Service) sourceName(id string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if a, ok := s.adapters[id]; ok {
		return a.Item().Name
	}
	return id
}

func (s *Service) getCache(key string, now time.Time) (cacheEntry, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entry, ok := s.cache[key]
	if !ok || !now.Before(entry.expiresAt) {
		return cacheEntry{}, false
	}
	return entry, true
}

func (s *Service) getAnyCache(key string) (cacheEntry, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entry, ok := s.cache[key]
	return entry, ok
}

func (s *Service) putCache(key string, resp *model.WeatherResponse, now time.Time, ttl time.Duration, gen uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.generation != gen {
		return // settings changed while this request was in flight
	}
	if len(s.cache) > 256 {
		for k, e := range s.cache {
			if !now.Before(e.expiresAt) {
				delete(s.cache, k)
			}
		}
	}
	if len(s.cache) > 512 {
		for k := range s.cache {
			if len(s.cache) <= 512 {
				break
			}
			delete(s.cache, k)
		}
	}
	s.cache[key] = cacheEntry{
		resp:      *resp,
		storedAt:  now,
		expiresAt: now.Add(ttl),
	}
}

func (s *Service) recordSuccess(id string, latencyMs int64, now time.Time, gen uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.generation != gen {
		return
	}
	ts := now.Format(time.RFC3339)
	s.health[id] = model.SourceHealth{
		Status:              "ok",
		LastChecked:         ts,
		LastSuccess:         ts,
		LatencyMs:           latencyMs,
		Message:             "",
		ConsecutiveFailures: 0,
	}
}

func (s *Service) recordFailure(id string, latencyMs int64, message string, now time.Time, gen uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.generation != gen {
		return
	}
	h := s.health[id]
	h.Status = "error"
	h.LastChecked = now.Format(time.RFC3339)
	h.LatencyMs = latencyMs
	h.Message = truncate(message, 200)
	h.ConsecutiveFailures++
	s.health[id] = h
}
