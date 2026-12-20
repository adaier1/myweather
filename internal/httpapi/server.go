// Package httpapi exposes the REST API and serves the embedded big-screen UI.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"weather-bigscreen/internal/catalog"
	"weather-bigscreen/internal/config"
	"weather-bigscreen/internal/model"
	"weather-bigscreen/internal/settings"
	"weather-bigscreen/internal/weather"
)

// Options configures the HTTP layer.
type Options struct {
	WebFS         fs.FS
	Version       string
	DefaultCity   string
	CORSOrigins   []string
	StartedAt     time.Time
	Logger        *slog.Logger
	SettingsStore *settings.Store
}

type server struct {
	svc         *weather.Service
	webFS       fs.FS
	fileServer  http.Handler
	version     string
	defaultCity string
	corsOrigins []string
	startedAt   time.Time
	logger      *slog.Logger
	settings    *settings.Store
	mux         *http.ServeMux
}

// New builds the complete HTTP handler (API + static UI + middleware).
func New(svc *weather.Service, opt Options) http.Handler {
	if opt.Logger == nil {
		opt.Logger = slog.Default()
	}
	if opt.StartedAt.IsZero() {
		opt.StartedAt = time.Now()
	}
	if opt.Version == "" {
		opt.Version = "dev"
	}
	if opt.DefaultCity == "" {
		opt.DefaultCity = catalog.DefaultCityID
	}
	s := &server{
		svc:         svc,
		webFS:       opt.WebFS,
		version:     opt.Version,
		defaultCity: opt.DefaultCity,
		corsOrigins: opt.CORSOrigins,
		startedAt:   opt.StartedAt,
		logger:      opt.Logger,
		mux:         http.NewServeMux(),
	}
	if s.webFS != nil {
		s.fileServer = http.FileServer(http.FS(s.webFS))
	}
	if opt.SettingsStore == nil {
		s.settings = settings.NewStore("")
	} else {
		s.settings = opt.SettingsStore
	}
	s.routes()

	var h http.Handler = s.mux
	h = s.corsMiddleware(h)
	h = s.securityHeaders(h)
	h = s.recoverMiddleware(h)
	h = s.loggingMiddleware(h)
	return h
}

func (s *server) routes() {
	s.mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/v1/cities", s.handleCities)
	s.mux.HandleFunc("GET /api/v1/sources", s.handleSources)
	s.mux.HandleFunc("PUT /api/v1/source", s.handleSetSource)
	s.mux.HandleFunc("GET /api/v1/settings", s.handleGetSettings)
	s.mux.HandleFunc("PUT /api/v1/settings", s.handleUpdateSettings)
	s.mux.HandleFunc("GET /api/v1/weather", s.handleWeather)
	s.mux.HandleFunc("/", s.handleStatic)
}

func (s *server) handleHealth(w http.ResponseWriter, r *http.Request) {
	src := s.svc.Sources()
	writeJSON(w, http.StatusOK, map[string]any{
		"status":            "ok",
		"service":           "weather-bigscreen",
		"version":           s.version,
		"time":              time.Now().Format(time.RFC3339),
		"uptime_seconds":    int(time.Since(s.startedAt).Seconds()),
		"active_source":     src.Active,
		"fallback_chain":    src.FallbackChain,
		"cache_ttl_seconds": src.CacheTTLSeconds,
	})
}

func (s *server) handleCities(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"default": s.defaultCity,
		"items":   catalog.All(),
	})
}

func (s *server) handleSources(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Sources())
}

type setSourceRequest struct {
	Source string `json:"source"`
}

func (s *server) handleSetSource(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var req setSourceRequest
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "请求体必须是 JSON，例如 {\"source\":\"mock\"}")
		return
	}
	if err := ensureEOF(dec); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "请求体只能包含一个 JSON 对象")
		return
	}
	req.Source = strings.TrimSpace(req.Source)
	if req.Source == "" {
		writeError(w, http.StatusBadRequest, "missing_source", "缺少 source 字段")
		return
	}
	item, err := s.svc.SetActive(req.Source)
	if err != nil {
		s.writeServiceError(w, r, err, req.Source)
		return
	}
	src := s.svc.Sources()
	writeJSON(w, http.StatusOK, map[string]any{
		"message":        fmt.Sprintf("已切换至 %s", item.Name),
		"active":         item.ID,
		"source":         item,
		"fallback_chain": src.FallbackChain,
	})
}

func (s *server) buildSettingsResponse() model.SettingsResponse {
	cfg := s.svc.Config()
	src := s.svc.Sources()
	return model.SettingsResponse{
		ActiveSource:    src.Active,
		DefaultSource:   src.DefaultSource,
		FallbackEnabled: src.FallbackEnabled,
		FallbackChain:   src.FallbackChain,
		CacheTTLSeconds: src.CacheTTLSeconds,
		Persistent:      s.settings.Persistent(),
		SettingsFile:    s.settings.Path(),
		Sources:         src.Items,
		Fields:          weather.BuildSettingsFields(cfg),
	}
}

func (s *server) handleGetSettings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.buildSettingsResponse())
}

type settingsUpdateRequest struct {
	ActiveSource    string            `json:"active_source"`
	FallbackEnabled *bool             `json:"fallback_enabled,omitempty"`
	Fields          map[string]string `json:"fields"`
	ClearSecrets    []string          `json:"clear_secrets,omitempty"`
}

// handleUpdateSettings validates and applies data-source settings submitted by
// the web UI, then persists them. It is restricted to same-origin requests so a
// random website cannot rewrite credentials on a locally running instance.
func (s *server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeError(w, http.StatusForbidden, "cross_origin_forbidden", "出于安全考虑，仅允许从当前页面修改数据源设置")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var req settingsUpdateRequest
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "请求体必须是合法的设置 JSON")
		return
	}
	if err := ensureEOF(dec); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "请求体只能包含一个 JSON 对象")
		return
	}

	known := make(map[string]bool, len(config.KnownSettingFields))
	for _, k := range config.KnownSettingFields {
		known[k] = true
	}
	for key := range req.Fields {
		if !known[key] {
			writeError(w, http.StatusBadRequest, "unknown_field", fmt.Sprintf("未知的设置项：%s", key))
			return
		}
	}
	clearSet := make(map[string]bool, len(req.ClearSecrets))
	for _, raw := range req.ClearSecrets {
		key := strings.TrimSpace(raw)
		if !known[key] || !weather.IsSecretField(key) {
			writeError(w, http.StatusBadRequest, "invalid_clear_secret", fmt.Sprintf("只能清除密钥类设置项：%s", raw))
			return
		}
		clearSet[key] = true
	}

	oldCfg := s.svc.Config()
	oldActive := s.svc.ActiveSource()
	active := strings.ToLower(strings.TrimSpace(req.ActiveSource))
	if active == "" {
		active = oldActive
	}

	// Start from effective values so fields not mentioned in the request are
	// preserved. Secret fields are only replaced when a new value is supplied,
	// or cleared when listed in clear_secrets.
	values := weather.SettingsFieldValues(oldCfg)
	for key, raw := range req.Fields {
		value := strings.TrimSpace(raw)
		if weather.IsSecretField(key) {
			if clearSet[key] {
				values[key] = ""
			} else if value != "" {
				values[key] = value
			}
			continue
		}
		values[key] = value
	}
	for key := range clearSet {
		values[key] = ""
	}

	overrides := config.Overrides{ActiveSource: active, FallbackEnabled: req.FallbackEnabled, Fields: values}
	newCfg, err := oldCfg.ApplyOverrides(overrides)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_field", err.Error())
		return
	}
	if err := weather.ValidateRuntimeConfig(newCfg, active); err != nil {
		s.writeServiceError(w, r, err, active)
		return
	}
	// Persist the normalized effective values (default URLs resolved, host
	// scheme added) so reloads and restarts produce the same configuration.
	overrides.Fields = weather.SettingsFieldValues(newCfg)
	if _, err := s.svc.Reconfigure(newCfg, active); err != nil {
		s.writeServiceError(w, r, err, active)
		return
	}
	if err := s.settings.Save(overrides); err != nil {
		// Roll back the in-memory change so memory and disk stay consistent.
		_, _ = s.svc.Reconfigure(oldCfg, oldActive)
		s.logger.Error("failed to persist data-source settings", "error", err)
		writeError(w, http.StatusInternalServerError, "settings_save_failed", "设置写入配置文件失败，已恢复原配置，请检查挂载目录权限")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message":  "设置已保存并生效",
		"settings": s.buildSettingsResponse(),
	})
}

func sameOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true // non-browser API clients (curl, server-side scripts)
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

func (s *server) handleWeather(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	loc, err := s.resolveLocation(q)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_location", err.Error())
		return
	}
	days := 7
	if raw := strings.TrimSpace(q.Get("days")); raw != "" {
		v, convErr := strconv.Atoi(raw)
		if convErr != nil || v < 1 || v > 7 {
			writeError(w, http.StatusBadRequest, "invalid_days", "days 必须是 1–7 之间的整数")
			return
		}
		days = v
	}
	source := strings.ToLower(strings.TrimSpace(q.Get("source")))
	force := isTruthy(q.Get("refresh"))

	resp, err := s.svc.Forecast(r.Context(), model.ForecastRequest{
		Location: loc,
		Days:     days,
		Now:      time.Now(),
	}, source, force)
	if err != nil {
		s.writeServiceError(w, r, err, source)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *server) resolveLocation(q map[string][]string) (model.Location, error) {
	get := func(key string) string {
		if v, ok := q[key]; ok && len(v) > 0 {
			return strings.TrimSpace(v[0])
		}
		return ""
	}
	latRaw, lonRaw := get("lat"), get("lon")
	if latRaw != "" || lonRaw != "" {
		if latRaw == "" || lonRaw == "" {
			return model.Location{}, errors.New("自定义位置需要同时提供 lat 与 lon")
		}
		lat, err := strconv.ParseFloat(latRaw, 64)
		if err != nil || math.IsNaN(lat) || math.IsInf(lat, 0) {
			return model.Location{}, errors.New("lat 必须是 -90 到 90 之间的数字")
		}
		lon, err := strconv.ParseFloat(lonRaw, 64)
		if err != nil || math.IsNaN(lon) || math.IsInf(lon, 0) {
			return model.Location{}, errors.New("lon 必须是 -180 到 180 之间的数字")
		}
		tz := get("tz")
		if tz == "" {
			tz = "Asia/Shanghai"
		}
		if _, err := time.LoadLocation(tz); err != nil {
			return model.Location{}, fmt.Errorf("无法识别时区 %q，请使用 IANA 时区名，例如 Asia/Shanghai", tz)
		}
		return catalog.ValidateCustom(get("name"), get("province"), get("country"), tz, lat, lon)
	}
	city := get("city")
	if city == "" {
		city = s.defaultCity
	}
	loc, ok := catalog.Find(city)
	if !ok {
		return model.Location{}, fmt.Errorf("未知城市 %q，可通过 GET /api/v1/cities 查看内置城市，或改用 lat/lon 参数", city)
	}
	return loc, nil
}

func (s *server) writeServiceError(w http.ResponseWriter, r *http.Request, err error, requestedSource string) {
	switch {
	case errors.Is(err, weather.ErrUnknownSource):
		writeError(w, http.StatusBadRequest, "unknown_source", err.Error())
	case errors.Is(err, weather.ErrSourceNotConfigured):
		details := map[string]any{}
		if requestedSource != "" {
			if item, ok := s.svc.SourceItem(requestedSource); ok {
				details["source"] = item.ID
				details["config_hint"] = item.ConfigHint
			}
		}
		writeErrorWithDetails(w, http.StatusConflict, "source_not_configured", err.Error(), details)
	case errors.Is(err, weather.ErrUpstreamUnavailable):
		details := map[string]any{}
		var ue *weather.UpstreamError
		if errors.As(err, &ue) {
			details["attempts"] = ue.Attempts
		}
		if errors.Is(r.Context().Err(), context.DeadlineExceeded) {
			writeErrorWithDetails(w, http.StatusGatewayTimeout, "upstream_timeout", "天气数据源响应超时，请稍后重试", details)
			return
		}
		writeErrorWithDetails(w, http.StatusBadGateway, "upstream_unavailable", "所有天气数据源均不可用，请稍后重试或检查网络与数据源配置", details)
	default:
		s.logger.Error("unhandled service error", "error", err, "path", r.URL.Path)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务内部错误")
	}
}

func (s *server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api" {
		writeError(w, http.StatusNotFound, "not_found", "接口不存在")
		return
	}
	if s.fileServer == nil {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "该资源仅支持 GET/HEAD")
		return
	}
	if r.URL.Path == "/" || r.URL.Path == "/index.html" {
		w.Header().Set("Cache-Control", "no-cache")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	s.fileServer.ServeHTTP(w, r)
}

// ---------- middleware ----------

func (s *server) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		status := sw.status
		if status == 0 {
			status = http.StatusOK
		}
		// Successful health probes would otherwise flood container logs.
		if r.URL.Path == "/api/v1/health" && status == http.StatusOK {
			return
		}
		// Log the path only (never the query string) so credentials cannot leak.
		s.logger.Info("http",
			"method", r.Method,
			"path", r.URL.Path,
			"status", status,
			"bytes", sw.bytes,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

func (s *server) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.logger.Error("panic recovered", "panic", rec, "path", r.URL.Path, "stack", string(debug.Stack()))
				writeError(w, http.StatusInternalServerError, "internal_error", "服务内部错误")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; font-src 'self' data:; base-uri 'self'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

func (s *server) corsMiddleware(next http.Handler) http.Handler {
	allowAll := false
	allowed := make(map[string]bool, len(s.corsOrigins))
	for _, o := range s.corsOrigins {
		if o == "*" {
			allowAll = true
		} else if o != "" {
			allowed[strings.TrimRight(o, "/")] = true
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		origin := r.Header.Get("Origin")
		if origin != "" {
			originAllowed := allowAll || allowed[strings.TrimRight(origin, "/")]
			if originAllowed {
				if allowAll {
					w.Header().Set("Access-Control-Allow-Origin", "*")
				} else {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Add("Vary", "Origin")
				}
				w.Header().Set("Access-Control-Allow-Methods", "GET, PUT, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
				w.Header().Set("Access-Control-Max-Age", "600")
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ---------- helpers ----------

type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
		w.ResponseWriter.WriteHeader(code)
	}
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += n
	return n, err
}

type apiErrorBody struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeErrorWithDetails(w, status, code, message, nil)
}

func writeErrorWithDetails(w http.ResponseWriter, status int, code, message string, details any) {
	writeJSON(w, status, apiErrorBody{Error: apiError{Code: code, Message: message, Details: details}})
}

func ensureEOF(dec *json.Decoder) error {
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("unexpected trailing JSON")
		}
		return err
	}
	return nil
}

func isTruthy(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
