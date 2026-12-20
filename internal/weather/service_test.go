package weather

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"weather-bigscreen/internal/config"
	"weather-bigscreen/internal/model"
)

type fakeAdapter struct {
	id         string
	name       string
	configured bool
	calls      int32
	fetch      func(ctx context.Context, req model.ForecastRequest) (*model.RawForecast, error)
}

func (f *fakeAdapter) ID() string { return f.id }

func (f *fakeAdapter) Item() model.SourceItem {
	return model.SourceItem{
		ID: f.id, Name: f.name, Provider: f.name, Description: "fake adapter for tests",
		Configured: f.configured, Available: f.configured, MaxDays: 7,
		Capabilities: []string{"current", "daily"}, Health: model.SourceHealth{Status: "unknown"},
	}
}

func (f *fakeAdapter) Fetch(ctx context.Context, req model.ForecastRequest) (*model.RawForecast, error) {
	atomic.AddInt32(&f.calls, 1)
	if f.fetch != nil {
		return f.fetch(ctx, req)
	}
	return sampleRaw(locationOrShanghai(req.Location.Timezone)), nil
}

func (f *fakeAdapter) callCount() int32 { return atomic.LoadInt32(&f.calls) }

func serviceConfig() config.Config {
	return config.Config{
		DefaultSource:   "a",
		EnableFallback:  true,
		FallbackSources: []string{"a", "b"},
		CacheTTL:        10 * time.Minute,
		HTTPTimeout:     time.Second,
	}
}

func newTestService(t *testing.T, cfg config.Config, adapters ...Adapter) *Service {
	t.Helper()
	svc, err := NewService(cfg, adapters)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return svc
}

func TestServiceCacheTTLAndForceRefresh(t *testing.T) {
	now := time.Date(2026, 12, 20, 15, 30, 0, 0, time.UTC)
	a := &fakeAdapter{id: "a", name: "Source A", configured: true}
	b := &fakeAdapter{id: "b", name: "Source B", configured: true}
	svc := newTestService(t, serviceConfig(), a, b)
	svc.now = func() time.Time { return now }
	req := testRequest(t, 7)

	resp, err := svc.Forecast(context.Background(), req, "", false)
	if err != nil {
		t.Fatalf("first forecast: %v", err)
	}
	if resp.Source.ID != "a" || resp.Meta.Cached || resp.Meta.Stale || resp.Meta.Fallback {
		t.Errorf("first response meta wrong: source=%s meta=%+v", resp.Source.ID, resp.Meta)
	}
	if a.callCount() != 1 || b.callCount() != 0 {
		t.Errorf("calls a=%d b=%d, want 1/0", a.callCount(), b.callCount())
	}
	if resp.Meta.RequestedSource != "a" || resp.Meta.ActiveSource != "a" || resp.Meta.RefreshAfterSeconds != 600 {
		t.Errorf("meta fields wrong: %+v", resp.Meta)
	}
	if !resp.Meta.ExpiresAt.Equal(now.Add(10 * time.Minute)) {
		t.Errorf("expires_at = %v", resp.Meta.ExpiresAt)
	}
	if len(resp.Days) != 7 || resp.Summary.Headline == "" || resp.Current == nil {
		t.Errorf("forecast not enriched: days=%d headline=%q", len(resp.Days), resp.Summary.Headline)
	}

	// Second call within TTL: cache hit, no extra upstream call.
	resp2, err := svc.Forecast(context.Background(), req, "", false)
	if err != nil {
		t.Fatalf("cached forecast: %v", err)
	}
	if !resp2.Meta.Cached || resp2.Meta.Stale || a.callCount() != 1 {
		t.Errorf("expected cache hit: meta=%+v calls=%d", resp2.Meta, a.callCount())
	}
	if resp2.Meta.LatencyMs != 0 || len(resp2.Meta.Attempts) != 0 {
		t.Errorf("cache hit should not report latency/attempts: %+v", resp2.Meta)
	}

	now = now.Add(3 * time.Minute)
	resp3, _ := svc.Forecast(context.Background(), req, "", false)
	if resp3.Meta.CacheAgeSeconds != 180 {
		t.Errorf("cache age = %d, want 180", resp3.Meta.CacheAgeSeconds)
	}

	// Force refresh bypasses fresh cache.
	resp4, err := svc.Forecast(context.Background(), req, "", true)
	if err != nil {
		t.Fatalf("force forecast: %v", err)
	}
	if resp4.Meta.Cached || a.callCount() != 2 {
		t.Errorf("force refresh should call upstream: meta=%+v calls=%d", resp4.Meta, a.callCount())
	}

	// After TTL expiry the next call hits upstream again.
	now = now.Add(11 * time.Minute)
	resp5, _ := svc.Forecast(context.Background(), req, "", false)
	if resp5.Meta.Cached || a.callCount() != 3 {
		t.Errorf("expired cache should refetch: meta=%+v calls=%d", resp5.Meta, a.callCount())
	}
}

func TestServiceFallbackAndCachedFallback(t *testing.T) {
	now := time.Date(2026, 12, 20, 15, 30, 0, 0, time.UTC)
	a := &fakeAdapter{id: "a", name: "Source A", configured: true, fetch: func(context.Context, model.ForecastRequest) (*model.RawForecast, error) {
		return nil, errors.New("boom upstream A")
	}}
	b := &fakeAdapter{id: "b", name: "Source B", configured: true}
	svc := newTestService(t, serviceConfig(), a, b)
	svc.now = func() time.Time { return now }
	req := testRequest(t, 7)

	resp, err := svc.Forecast(context.Background(), req, "", false)
	if err != nil {
		t.Fatalf("fallback forecast: %v", err)
	}
	if resp.Source.ID != "b" || !resp.Meta.Fallback || resp.Meta.Cached {
		t.Errorf("fallback meta wrong: source=%s meta=%+v", resp.Source.ID, resp.Meta)
	}
	if !strings.Contains(resp.Meta.Warning, "Source A") || !strings.Contains(resp.Meta.Warning, "Source B") {
		t.Errorf("warning = %q", resp.Meta.Warning)
	}
	if len(resp.Meta.Attempts) != 2 || resp.Meta.Attempts[0].OK || !resp.Meta.Attempts[1].OK || resp.Meta.Attempts[0].Source != "a" {
		t.Errorf("attempts = %+v", resp.Meta.Attempts)
	}
	if a.callCount() != 1 || b.callCount() != 1 {
		t.Errorf("calls a=%d b=%d, want 1/1", a.callCount(), b.callCount())
	}

	src := svc.Sources()
	if len(src.FallbackChain) != 2 || src.FallbackChain[0] != "a" || src.FallbackChain[1] != "b" {
		t.Errorf("fallback chain = %v", src.FallbackChain)
	}
	if src.Active != "a" || src.DefaultSource != "a" || !src.FallbackEnabled || src.CacheTTLSeconds != 600 {
		t.Errorf("sources response wrong: %+v", src)
	}
	items := map[string]model.SourceItem{}
	for _, it := range src.Items {
		items[it.ID] = it
	}
	if items["a"].Health.Status != "error" || items["a"].Health.ConsecutiveFailures != 1 || !strings.Contains(items["a"].Health.Message, "boom") {
		t.Errorf("health of a wrong: %+v", items["a"].Health)
	}
	if items["b"].Health.Status != "ok" || items["b"].Health.ConsecutiveFailures != 0 || items["b"].Health.LastSuccess == "" {
		t.Errorf("health of b wrong: %+v", items["b"].Health)
	}
	if !items["a"].Active || items["b"].Active {
		t.Errorf("active flags wrong: a=%v b=%v", items["a"].Active, items["b"].Active)
	}

	// Next call: primary cache is empty and primary is retried once; fallback cache is fresh.
	resp2, err := svc.Forecast(context.Background(), req, "", false)
	if err != nil {
		t.Fatalf("cached fallback: %v", err)
	}
	if !resp2.Meta.Cached || !resp2.Meta.Fallback || resp2.Source.ID != "b" || a.callCount() != 2 || b.callCount() != 1 {
		t.Errorf("expected cached fallback: meta=%+v calls a=%d b=%d", resp2.Meta, a.callCount(), b.callCount())
	}
	if resp2.Meta.FallbackReason == "" || len(resp2.Meta.Attempts) != 1 || resp2.Meta.Attempts[0].OK {
		t.Errorf("cached fallback meta = %+v", resp2.Meta)
	}
}

func TestServiceStaleCacheWhenAllSourcesFail(t *testing.T) {
	now := time.Date(2026, 12, 20, 15, 30, 0, 0, time.UTC)
	failA, failB := false, true
	a := &fakeAdapter{id: "a", name: "Source A", configured: true, fetch: func(context.Context, model.ForecastRequest) (*model.RawForecast, error) {
		if failA {
			return nil, errors.New("A down")
		}
		return sampleRaw(time.UTC), nil
	}}
	b := &fakeAdapter{id: "b", name: "Source B", configured: true, fetch: func(context.Context, model.ForecastRequest) (*model.RawForecast, error) {
		if failB {
			return nil, errors.New("B down")
		}
		return sampleRaw(time.UTC), nil
	}}
	svc := newTestService(t, serviceConfig(), a, b)
	svc.now = func() time.Time { return now }
	req := testRequest(t, 7)

	first, err := svc.Forecast(context.Background(), req, "", false)
	if err != nil || first.Source.ID != "a" {
		t.Fatalf("prime cache: err=%v source=%s", err, first.Source.ID)
	}
	failA = true
	now = now.Add(11 * time.Minute)

	stale, err := svc.Forecast(context.Background(), req, "", false)
	if err != nil {
		t.Fatalf("stale forecast: %v", err)
	}
	if stale.Source.ID != "a" || !stale.Meta.Stale || !stale.Meta.Cached || stale.Meta.Fallback {
		t.Errorf("stale meta wrong: source=%s meta=%+v", stale.Source.ID, stale.Meta)
	}
	if !strings.Contains(stale.Meta.Warning, "缓存") {
		t.Errorf("stale warning = %q", stale.Meta.Warning)
	}
	if len(stale.Meta.Attempts) != 2 || stale.Meta.Attempts[0].OK || stale.Meta.Attempts[1].OK {
		t.Errorf("stale attempts = %+v", stale.Meta.Attempts)
	}
	if a.callCount() != 2 || b.callCount() != 1 {
		t.Errorf("calls a=%d b=%d, want 2/1", a.callCount(), b.callCount())
	}
	if stale.Meta.CacheAgeSeconds != 660 {
		t.Errorf("stale cache age = %d, want 660", stale.Meta.CacheAgeSeconds)
	}
}

func TestServiceActiveSourceSwitching(t *testing.T) {
	cfg := serviceConfig()
	a := &fakeAdapter{id: "a", name: "Source A", configured: true}
	b := &fakeAdapter{id: "b", name: "Source B", configured: true}
	c := &fakeAdapter{id: "c", name: "Source C", configured: false}
	svc := newTestService(t, cfg, a, b, c)
	req := testRequest(t, 7)

	item, err := svc.SetActive("b")
	if err != nil {
		t.Fatalf("SetActive(b): %v", err)
	}
	if item.ID != "b" || !item.Active {
		t.Errorf("SetActive item = %+v", item)
	}
	resp, err := svc.Forecast(context.Background(), req, "", false)
	if err != nil {
		t.Fatalf("forecast after switch: %v", err)
	}
	if resp.Source.ID != "b" || resp.Meta.ActiveSource != "b" || resp.Meta.RequestedSource != "b" || resp.Meta.Fallback {
		t.Errorf("switch response wrong: source=%s meta=%+v", resp.Source.ID, resp.Meta)
	}
	if b.callCount() != 1 || a.callCount() != 0 {
		t.Errorf("calls a=%d b=%d, want 0/1", a.callCount(), b.callCount())
	}
	// Switching to B must not lose A from the fallback chain.
	src := svc.Sources()
	if len(src.FallbackChain) != 2 || src.FallbackChain[0] != "b" || src.FallbackChain[1] != "a" {
		t.Errorf("chain after switch = %v", src.FallbackChain)
	}

	if _, err := svc.SetActive("c"); !errors.Is(err, ErrSourceNotConfigured) {
		t.Errorf("SetActive(c) err = %v, want ErrSourceNotConfigured", err)
	}
	if _, err := svc.SetActive("nope"); !errors.Is(err, ErrUnknownSource) {
		t.Errorf("SetActive(nope) err = %v, want ErrUnknownSource", err)
	}
	if svc.ActiveSource() != "b" {
		t.Errorf("active changed after rejected switches: %s", svc.ActiveSource())
	}
}

func TestNewServiceValidatesDefaultSource(t *testing.T) {
	a := &fakeAdapter{id: "a", name: "A", configured: true}
	c := &fakeAdapter{id: "c", name: "C", configured: false}
	cfg := serviceConfig()
	cfg.DefaultSource = "c"
	if _, err := NewService(cfg, []Adapter{a, c}); !errors.Is(err, ErrSourceNotConfigured) {
		t.Errorf("unconfigured default err = %v", err)
	}
	cfg.DefaultSource = "missing"
	if _, err := NewService(cfg, []Adapter{a}); !errors.Is(err, ErrUnknownSource) {
		t.Errorf("unknown default err = %v", err)
	}
	if _, err := NewService(cfg, nil); err == nil {
		t.Error("expected error for empty adapter list")
	}
}

func TestServiceRequestedSourceOverrideAndFallbackDisabled(t *testing.T) {
	a := &fakeAdapter{id: "a", name: "Source A", configured: true}
	b := &fakeAdapter{id: "b", name: "Source B", configured: true}
	c := &fakeAdapter{id: "c", name: "Source C", configured: false}
	svc := newTestService(t, serviceConfig(), a, b, c)
	req := testRequest(t, 7)

	resp, err := svc.Forecast(context.Background(), req, "b", false)
	if err != nil {
		t.Fatalf("override forecast: %v", err)
	}
	if resp.Source.ID != "b" || resp.Meta.RequestedSource != "b" || resp.Meta.ActiveSource != "a" || resp.Meta.Fallback {
		t.Errorf("override meta wrong: source=%s meta=%+v", resp.Source.ID, resp.Meta)
	}
	if _, err := svc.Forecast(context.Background(), req, "c", false); !errors.Is(err, ErrSourceNotConfigured) {
		t.Errorf("override to unconfigured err = %v", err)
	}
	if _, err := svc.Forecast(context.Background(), req, "nope", false); !errors.Is(err, ErrUnknownSource) {
		t.Errorf("override to unknown err = %v", err)
	}

	// Fallback disabled: A failing surfaces UpstreamError with one attempt.
	cfg := serviceConfig()
	cfg.EnableFallback = false
	failA := &fakeAdapter{id: "a", name: "Source A", configured: true, fetch: func(context.Context, model.ForecastRequest) (*model.RawForecast, error) {
		return nil, errors.New("A is down")
	}}
	b2 := &fakeAdapter{id: "b", name: "Source B", configured: true}
	svc2 := newTestService(t, cfg, failA, b2)
	_, err = svc2.Forecast(context.Background(), req, "", false)
	if !errors.Is(err, ErrUpstreamUnavailable) {
		t.Fatalf("err = %v, want ErrUpstreamUnavailable", err)
	}
	var ue *UpstreamError
	if !errors.As(err, &ue) || len(ue.Attempts) != 1 || ue.Attempts[0].Source != "a" || ue.Attempts[0].OK {
		t.Errorf("upstream error attempts = %+v", ue)
	}
	if b2.callCount() != 0 {
		t.Errorf("fallback source should not be called when disabled, calls=%d", b2.callCount())
	}
	if got := svc2.Sources().FallbackChain; len(got) != 1 || got[0] != "a" {
		t.Errorf("chain with fallback disabled = %v", got)
	}
}

func TestServiceStopsFallbackWhenContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a := &fakeAdapter{id: "a", name: "Source A", configured: true, fetch: func(ctx context.Context, _ model.ForecastRequest) (*model.RawForecast, error) {
		return nil, ctx.Err()
	}}
	b := &fakeAdapter{id: "b", name: "Source B", configured: true}
	svc := newTestService(t, serviceConfig(), a, b)
	_, err := svc.Forecast(ctx, testRequest(t, 7), "", false)
	if !errors.Is(err, ErrUpstreamUnavailable) {
		t.Fatalf("err = %v, want ErrUpstreamUnavailable", err)
	}
	if a.callCount() != 1 || b.callCount() != 0 {
		t.Errorf("calls a=%d b=%d, want 1/0", a.callCount(), b.callCount())
	}
	var ue *UpstreamError
	if errors.As(err, &ue) && len(ue.Attempts) != 1 {
		t.Errorf("attempts = %+v", ue.Attempts)
	}
}

func TestServiceClampsDaysAndCacheDisabled(t *testing.T) {
	cfg := serviceConfig()
	cfg.CacheTTL = 0
	a := &fakeAdapter{id: "a", name: "Source A", configured: true}
	svc := newTestService(t, cfg, a)

	req := testRequest(t, 0)
	resp, err := svc.Forecast(context.Background(), req, "", false)
	if err != nil {
		t.Fatalf("forecast: %v", err)
	}
	if resp.Meta.RefreshAfterSeconds != 0 || resp.Meta.Cached {
		t.Errorf("ttl=0 meta = %+v", resp.Meta)
	}
	// With TTL=0 nothing is cached: a second call hits upstream again.
	if _, err := svc.Forecast(context.Background(), req, "", false); err != nil {
		t.Fatalf("second forecast: %v", err)
	}
	if a.callCount() != 2 {
		t.Errorf("calls = %d, want 2 when cache disabled", a.callCount())
	}
}

func TestServiceReconfigure(t *testing.T) {
	cfg := config.Config{
		DefaultSource:      "mock",
		EnableFallback:     true,
		FallbackSources:    []string{"open-meteo", "qweather", "openweathermap", "mock"},
		CacheTTL:           time.Minute,
		HTTPTimeout:        time.Second,
		OpenMeteoBaseURL:   config.DefaultOpenMeteoBaseURL,
		OpenWeatherBaseURL: config.DefaultOpenWeatherBaseURL,
	}
	svc, err := NewServiceFromConfig(cfg, &http.Client{Timeout: time.Second})
	if err != nil {
		t.Fatalf("NewServiceFromConfig: %v", err)
	}
	req := testRequest(t, 7)

	// Prime the cache with mock.
	first, err := svc.Forecast(context.Background(), req, "", false)
	if err != nil || first.Source.ID != "mock" || first.Meta.Cached {
		t.Fatalf("first forecast: err=%v source=%s meta=%+v", err, first.Source.ID, first.Meta)
	}
	if second, _ := svc.Forecast(context.Background(), req, "", false); !second.Meta.Cached {
		t.Fatal("second forecast should be cached")
	}

	// Configure QWeather at runtime and make it active.
	newCfg := cfg
	newCfg.QWeatherAPIKey = "qw-key"
	newCfg.QWeatherAPIHost = "https://qw.example.test"
	src, err := svc.Reconfigure(newCfg, "qweather")
	if err != nil {
		t.Fatalf("Reconfigure: %v", err)
	}
	if src.Active != "qweather" || !src.FallbackEnabled {
		t.Errorf("sources after reconfigure wrong: %+v", src)
	}
	wantChain := []string{"qweather", "open-meteo", "mock"}
	if strings.Join(src.FallbackChain, ",") != strings.Join(wantChain, ",") {
		t.Errorf("chain = %v, want %v", src.FallbackChain, wantChain)
	}
	byID := map[string]model.SourceItem{}
	for _, it := range src.Items {
		byID[it.ID] = it
	}
	if !byID["qweather"].Configured || !byID["qweather"].Active || byID["openweathermap"].Configured || byID["mock"].Active {
		t.Errorf("source flags after reconfigure wrong: %+v", byID)
	}
	if svc.Config().QWeatherAPIKey != "qw-key" || svc.Config().QWeatherAPIHost != "https://qw.example.test" {
		t.Errorf("config snapshot not updated: %+v", svc.Config())
	}

	// Cache must be cleared by a reconfiguration.
	if _, err := svc.Reconfigure(newCfg, "mock"); err != nil {
		t.Fatalf("Reconfigure back to mock: %v", err)
	}
	after, err := svc.Forecast(context.Background(), req, "", false)
	if err != nil || after.Meta.Cached {
		t.Errorf("cache should be empty after reconfigure: err=%v cached=%v", err, after.Meta.Cached)
	}

	// Invalid active sources are rejected without changing the current config.
	if _, err := svc.Reconfigure(cfg, "qweather"); !errors.Is(err, ErrSourceNotConfigured) {
		t.Errorf("unconfigured active err = %v", err)
	}
	if _, err := svc.Reconfigure(cfg, "nope"); !errors.Is(err, ErrUnknownSource) {
		t.Errorf("unknown active err = %v", err)
	}
	if svc.ActiveSource() != "mock" || svc.Config().QWeatherAPIKey != "qw-key" {
		t.Errorf("rejected reconfigure mutated service: active=%s cfg=%+v", svc.ActiveSource(), svc.Config())
	}
}

func TestValidateRuntimeConfig(t *testing.T) {
	cfg := config.Config{
		OpenMeteoBaseURL:   config.DefaultOpenMeteoBaseURL,
		OpenWeatherBaseURL: config.DefaultOpenWeatherBaseURL,
	}
	if err := ValidateRuntimeConfig(cfg, "open-meteo"); err != nil {
		t.Errorf("open-meteo should be valid: %v", err)
	}
	if err := ValidateRuntimeConfig(cfg, "mock"); err != nil {
		t.Errorf("mock should be valid: %v", err)
	}
	if err := ValidateRuntimeConfig(cfg, "qweather"); !errors.Is(err, ErrSourceNotConfigured) {
		t.Errorf("qweather without keys err = %v", err)
	}
	if err := ValidateRuntimeConfig(cfg, "openweathermap"); !errors.Is(err, ErrSourceNotConfigured) {
		t.Errorf("openweathermap without key err = %v", err)
	}
	if err := ValidateRuntimeConfig(cfg, "nope"); !errors.Is(err, ErrUnknownSource) {
		t.Errorf("unknown source err = %v", err)
	}
	fields := BuildSettingsFields(cfg)
	if len(fields) != len(config.KnownSettingFields) {
		t.Errorf("settings fields = %d, want %d", len(fields), len(config.KnownSettingFields))
	}
	for _, f := range fields {
		if f.Secret && f.Value != "" {
			t.Errorf("secret field %s leaked a value", f.FlatKey)
		}
	}
}
