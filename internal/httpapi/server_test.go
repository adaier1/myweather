package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"weather-bigscreen/internal/config"
	"weather-bigscreen/internal/httpapi"
	"weather-bigscreen/internal/model"
	"weather-bigscreen/internal/settings"
	"weather-bigscreen/internal/weather"
)

type failingAdapter struct{}

func (failingAdapter) ID() string { return "failing" }
func (failingAdapter) Item() model.SourceItem {
	return model.SourceItem{
		ID: "failing", Name: "故障数据源", Provider: "Test", Description: "always fails",
		Configured: true, Available: true, MaxDays: 7, Capabilities: []string{"daily"},
		Health: model.SourceHealth{Status: "unknown"},
	}
}
func (failingAdapter) Fetch(context.Context, model.ForecastRequest) (*model.RawForecast, error) {
	return nil, errors.New("simulated upstream failure")
}

type lockedAdapter struct{}

func (lockedAdapter) ID() string { return "locked" }
func (lockedAdapter) Item() model.SourceItem {
	return model.SourceItem{
		ID: "locked", Name: "未配置数据源", Provider: "Test", Description: "needs a key",
		RequiresKey: true, Configured: false, Available: false, MaxDays: 7,
		ConfigHint: "设置环境变量 TEST_LOCKED_KEY 后启用", Health: model.SourceHealth{Status: "unknown"},
	}
}
func (lockedAdapter) Fetch(context.Context, model.ForecastRequest) (*model.RawForecast, error) {
	return nil, errors.New("locked adapter must never be called")
}

type testEnv struct {
	server *httptest.Server
	client *http.Client
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	cfg := config.Config{
		DefaultSource:   "mock",
		EnableFallback:  false,
		FallbackSources: []string{"mock"},
		CacheTTL:        time.Minute,
		HTTPTimeout:     2 * time.Second,
	}
	svc, err := weather.NewService(cfg, []weather.Adapter{
		weather.NewMock(), failingAdapter{}, lockedAdapter{},
	})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	webFS := fstest.MapFS{
		"index.html":    &fstest.MapFile{Data: []byte("<!doctype html><html><body>weather screen test</body></html>")},
		"assets/app.js": &fstest.MapFile{Data: []byte("console.log('test');")},
	}
	handler := httpapi.New(svc, httpapi.Options{
		WebFS:       webFS,
		Version:     "test-version",
		DefaultCity: "wenzhou",
		CORSOrigins: []string{"https://example.com"},
		StartedAt:   time.Now().Add(-5 * time.Second),
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return &testEnv{server: srv, client: srv.Client()}
}

func (e *testEnv) request(t *testing.T, method, path, body string, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, e.server.URL+path, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := e.client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, data
}

type weatherPayload struct {
	Location struct {
		ID       string  `json:"id"`
		Name     string  `json:"name"`
		Timezone string  `json:"timezone"`
		Lat      float64 `json:"latitude"`
		Lon      float64 `json:"longitude"`
	} `json:"location"`
	Source struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Demo bool   `json:"demo"`
	} `json:"source"`
	Days []struct {
		Date       string  `json:"date"`
		TempMaxC   float64 `json:"temp_max_c"`
		PrecipProb int     `json:"precip_prob"`
		Icon       string  `json:"icon"`
	} `json:"days"`
	Summary struct {
		Headline string `json:"headline"`
		Alerts   []any  `json:"alerts"`
	} `json:"summary"`
	Meta struct {
		RequestedSource string `json:"requested_source"`
		ActiveSource    string `json:"active_source"`
		Fallback        bool   `json:"fallback"`
		Cached          bool   `json:"cached"`
		Stale           bool   `json:"stale"`
		Attempts        []struct {
			Source string `json:"source"`
			OK     bool   `json:"ok"`
			Error  string `json:"error"`
		} `json:"attempts"`
	} `json:"meta"`
}

type errorPayload struct {
	Error struct {
		Code    string         `json:"code"`
		Message string         `json:"message"`
		Details map[string]any `json:"details"`
	} `json:"error"`
}

func decodeError(t *testing.T, data []byte) errorPayload {
	t.Helper()
	var e errorPayload
	if err := json.Unmarshal(data, &e); err != nil {
		t.Fatalf("decode error body %q: %v", string(data), err)
	}
	return e
}

func TestHealthStaticAndSecurityHeaders(t *testing.T) {
	env := newTestEnv(t)

	resp, body := env.request(t, http.MethodGet, "/api/v1/health", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d body=%s", resp.StatusCode, body)
	}
	var health map[string]any
	if err := json.Unmarshal(body, &health); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if health["status"] != "ok" || health["version"] != "test-version" || health["active_source"] != "mock" {
		t.Errorf("health payload = %+v", health)
	}
	if got := resp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("nosniff header = %q", got)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "script-src 'self'") {
		t.Errorf("CSP header = %q", csp)
	}
	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("API cache-control = %q", got)
	}

	resp, body = env.request(t, http.MethodGet, "/", "", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "weather screen test") {
		t.Errorf("index: status=%d body=%q", resp.StatusCode, string(body))
	}
	resp, body = env.request(t, http.MethodGet, "/assets/app.js", "", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "console.log") {
		t.Errorf("asset: status=%d body=%q", resp.StatusCode, string(body))
	}
	resp, _ = env.request(t, http.MethodPost, "/", "", nil)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST / status = %d, want 405", resp.StatusCode)
	}
}

func TestUnknownAPIRouteReturnsJSON404(t *testing.T) {
	env := newTestEnv(t)
	resp, body := env.request(t, http.MethodGet, "/api/v1/does-not-exist", "", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("content-type = %q", ct)
	}
	if e := decodeError(t, body); e.Error.Code != "not_found" {
		t.Errorf("error = %+v", e.Error)
	}
}

func TestCORSPreflightAndAllowedOrigin(t *testing.T) {
	env := newTestEnv(t)
	// Preflight from an allowed origin.
	resp, _ := env.request(t, http.MethodOptions, "/api/v1/weather", "", map[string]string{
		"Origin": "https://example.com", "Access-Control-Request-Method": "GET",
	})
	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("preflight status = %d, want 204", resp.StatusCode)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "https://example.com" {
		t.Errorf("allow-origin = %q", got)
	}
	if got := resp.Header.Get("Access-Control-Allow-Methods"); !strings.Contains(got, "PUT") || !strings.Contains(got, "GET") {
		t.Errorf("allow-methods = %q", got)
	}
	// Actual request from an allowed origin.
	resp, _ = env.request(t, http.MethodGet, "/api/v1/cities", "", map[string]string{"Origin": "https://example.com"})
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "https://example.com" {
		t.Errorf("actual allow-origin = %q", got)
	}
	if got := resp.Header.Get("Vary"); !strings.Contains(got, "Origin") {
		t.Errorf("vary = %q", got)
	}
	// Disallowed origin gets no CORS header.
	resp, _ = env.request(t, http.MethodGet, "/api/v1/cities", "", map[string]string{"Origin": "https://evil.example"})
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("disallowed origin got allow-origin %q", got)
	}
	// Static routes do not get CORS headers.
	resp, _ = env.request(t, http.MethodGet, "/", "", map[string]string{"Origin": "https://example.com"})
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("static route should not have CORS header, got %q", got)
	}
}

func TestCitiesEndpoint(t *testing.T) {
	env := newTestEnv(t)
	resp, body := env.request(t, http.MethodGet, "/api/v1/cities", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var payload struct {
		Default string           `json:"default"`
		Items   []model.Location `json:"items"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode cities: %v", err)
	}
	if payload.Default != "wenzhou" || len(payload.Items) < 20 {
		t.Errorf("cities payload wrong: default=%q count=%d", payload.Default, len(payload.Items))
	}
	if payload.Items[0].ID != "wenzhou" || payload.Items[0].Latitude == 0 || payload.Items[0].Timezone != "Asia/Shanghai" {
		t.Errorf("first city = %+v", payload.Items[0])
	}
}

func TestWeatherEndpointWithMockAndCaching(t *testing.T) {
	env := newTestEnv(t)
	resp, body := env.request(t, http.MethodGet, "/api/v1/weather?city=wenzhou&days=7", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body=%s", resp.StatusCode, body)
	}
	var p weatherPayload
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatalf("decode weather: %v", err)
	}
	if p.Source.ID != "mock" || !p.Source.Demo || p.Location.Name != "温州" || len(p.Days) != 7 {
		t.Errorf("payload basics wrong: source=%+v loc=%+v days=%d", p.Source, p.Location, len(p.Days))
	}
	if p.Summary.Headline == "" || len(p.Summary.Alerts) == 0 {
		t.Errorf("summary incomplete: %+v", p.Summary)
	}
	if p.Meta.ActiveSource != "mock" || p.Meta.RequestedSource != "mock" || p.Meta.Fallback || p.Meta.Cached {
		t.Errorf("meta wrong: %+v", p.Meta)
	}
	for _, d := range p.Days {
		if d.Date == "" || d.Icon == "" {
			t.Errorf("day not normalized: %+v", d)
		}
	}

	// Second call without refresh is served from cache.
	_, body = env.request(t, http.MethodGet, "/api/v1/weather?city=wenzhou&days=7", "", nil)
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatalf("decode cached: %v", err)
	}
	if !p.Meta.Cached {
		t.Errorf("second call should be cached: %+v", p.Meta)
	}
	// refresh=1 bypasses cache.
	_, body = env.request(t, http.MethodGet, "/api/v1/weather?city=wenzhou&days=7&refresh=1", "", nil)
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatalf("decode refreshed: %v", err)
	}
	if p.Meta.Cached {
		t.Errorf("refresh=1 should not be cached: %+v", p.Meta)
	}
}

func TestWeatherEndpointCustomLocationAndValidation(t *testing.T) {
	env := newTestEnv(t)
	resp, body := env.request(t, http.MethodGet, "/api/v1/weather?lat=31.2304&lon=121.4737&name=%E6%B5%8B%E8%AF%95%E7%82%B9&days=3&source=mock", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("custom location status = %d body=%s", resp.StatusCode, body)
	}
	var p weatherPayload
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if p.Location.Name != "测试点" || p.Location.Lat != 31.2304 || p.Location.Timezone != "Asia/Shanghai" {
		t.Errorf("custom location = %+v", p.Location)
	}
	if len(p.Days) != 3 {
		t.Errorf("days = %d, want 3", len(p.Days))
	}

	badCases := []struct {
		query string
		code  string
	}{
		{"city=atlantis", "invalid_location"},
		{"lat=30", "invalid_location"},
		{"lat=91&lon=0", "invalid_location"},
		{"lat=30&lon=181", "invalid_location"},
		{"lat=30&lon=120&tz=Not/AZone", "invalid_location"},
		{"days=0", "invalid_days"},
		{"days=8", "invalid_days"},
		{"days=abc", "invalid_days"},
		{"source=unknown-source", "unknown_source"},
	}
	for _, tc := range badCases {
		resp, body := env.request(t, http.MethodGet, "/api/v1/weather?"+tc.query, "", nil)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400 body=%s", tc.query, resp.StatusCode, body)
			continue
		}
		if e := decodeError(t, body); e.Error.Code != tc.code {
			t.Errorf("%s: code = %q, want %q", tc.query, e.Error.Code, tc.code)
		}
	}

	// A registered but unconfigured source yields 409 with a config hint.
	resp, body = env.request(t, http.MethodGet, "/api/v1/weather?source=locked", "", nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("locked source status = %d body=%s", resp.StatusCode, body)
	}
	e := decodeError(t, body)
	if e.Error.Code != "source_not_configured" || e.Error.Details["config_hint"] != "设置环境变量 TEST_LOCKED_KEY 后启用" {
		t.Errorf("locked error = %+v", e.Error)
	}
}

func TestSourcesAndSwitchEndpoint(t *testing.T) {
	env := newTestEnv(t)
	resp, body := env.request(t, http.MethodGet, "/api/v1/sources", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sources status = %d", resp.StatusCode)
	}
	var sources struct {
		Active          string   `json:"active"`
		FallbackEnabled bool     `json:"fallback_enabled"`
		FallbackChain   []string `json:"fallback_chain"`
		Items           []struct {
			ID         string `json:"id"`
			Configured bool   `json:"configured"`
			Available  bool   `json:"available"`
			Active     bool   `json:"active"`
			ConfigHint string `json:"config_hint"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &sources); err != nil {
		t.Fatalf("decode sources: %v", err)
	}
	if sources.Active != "mock" || len(sources.Items) != 3 {
		t.Fatalf("sources payload = %+v", sources)
	}
	byID := map[string]int{}
	for i, it := range sources.Items {
		byID[it.ID] = i
	}
	if !sources.Items[byID["mock"]].Active || !sources.Items[byID["failing"]].Configured || sources.Items[byID["locked"]].Configured {
		t.Errorf("source item flags wrong: %+v", sources.Items)
	}
	if sources.Items[byID["locked"]].ConfigHint == "" {
		t.Error("locked item should expose config_hint")
	}

	// Invalid PUT bodies.
	for _, body := range []string{"", "not json", `{"source":""}`, `{"source":"mock","extra":1}`, `{"source":"mock"}{"source":"mock"}`} {
		resp, data := env.request(t, http.MethodPut, "/api/v1/source", body, map[string]string{"Content-Type": "application/json"})
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("PUT %q: status = %d body=%s", body, resp.StatusCode, data)
		}
	}

	// Unknown and unconfigured sources are rejected without changing active.
	resp, body = env.request(t, http.MethodPut, "/api/v1/source", `{"source":"nope"}`, nil)
	if resp.StatusCode != http.StatusBadRequest || decodeError(t, body).Error.Code != "unknown_source" {
		t.Errorf("PUT unknown: status=%d body=%s", resp.StatusCode, body)
	}
	resp, body = env.request(t, http.MethodPut, "/api/v1/source", `{"source":"locked"}`, nil)
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("PUT locked: status=%d body=%s", resp.StatusCode, body)
	}
	if e := decodeError(t, body); e.Error.Details["config_hint"] == "" {
		t.Errorf("PUT locked details missing config_hint: %+v", e.Error)
	}

	// Switch to the failing adapter: succeeds, then weather returns 502 with attempts.
	resp, body = env.request(t, http.MethodPut, "/api/v1/source", `{"source":"failing"}`, map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT failing: status=%d body=%s", resp.StatusCode, body)
	}
	var switchResp struct {
		Active string `json:"active"`
		Source struct {
			ID     string `json:"id"`
			Active bool   `json:"active"`
		} `json:"source"`
	}
	if err := json.Unmarshal(body, &switchResp); err != nil || switchResp.Active != "failing" || !switchResp.Source.Active {
		t.Errorf("switch response = %s err=%v", body, err)
	}
	resp, body = env.request(t, http.MethodGet, "/api/v1/weather?city=wenzhou&refresh=1", "", nil)
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("weather with failing source: status=%d body=%s", resp.StatusCode, body)
	}
	e := decodeError(t, body)
	if e.Error.Code != "upstream_unavailable" {
		t.Errorf("error code = %q", e.Error.Code)
	}
	attempts, _ := e.Error.Details["attempts"].([]any)
	if len(attempts) != 1 {
		t.Fatalf("attempts = %#v", e.Error.Details["attempts"])
	}
	first, _ := attempts[0].(map[string]any)
	if first["source"] != "failing" || first["ok"] != false || !strings.Contains(first["error"].(string), "simulated upstream failure") {
		t.Errorf("attempt detail = %+v", first)
	}

	// Switch back to mock and confirm weather works again.
	resp, body = env.request(t, http.MethodPut, "/api/v1/source", `{"source":"mock"}`, map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT mock: status=%d body=%s", resp.StatusCode, body)
	}
	resp, body = env.request(t, http.MethodGet, "/api/v1/weather?city=wenzhou&refresh=1", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("weather after switching back: status=%d body=%s", resp.StatusCode, body)
	}
	var p weatherPayload
	if err := json.Unmarshal(body, &p); err != nil || p.Source.ID != "mock" || p.Meta.ActiveSource != "mock" {
		t.Errorf("weather after switch back = %+v err=%v", p, err)
	}
}

type settingsTestEnv struct {
	*testEnv
	store *settings.Store
	file  string
}

func newSettingsTestEnv(t *testing.T) *settingsTestEnv {
	t.Helper()
	cfg := config.Config{
		DefaultSource:      "mock",
		EnableFallback:     true,
		FallbackSources:    []string{"open-meteo", "qweather", "openweathermap", "mock"},
		CacheTTL:           time.Minute,
		HTTPTimeout:        2 * time.Second,
		OpenMeteoBaseURL:   config.DefaultOpenMeteoBaseURL,
		OpenWeatherBaseURL: config.DefaultOpenWeatherBaseURL,
	}
	svc, err := weather.NewServiceFromConfig(cfg, &http.Client{Timeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("NewServiceFromConfig: %v", err)
	}
	file := filepath.Join(t.TempDir(), "settings.json")
	store := settings.NewStore(file)
	webFS := fstest.MapFS{
		"index.html":    &fstest.MapFile{Data: []byte("<!doctype html><html><body>settings test</body></html>")},
		"assets/app.js": &fstest.MapFile{Data: []byte("console.log('test');")},
	}
	handler := httpapi.New(svc, httpapi.Options{
		WebFS:         webFS,
		Version:       "test-version",
		DefaultCity:   "wenzhou",
		CORSOrigins:   []string{"*"},
		StartedAt:     time.Now(),
		Logger:        slog.New(slog.NewTextHandler(io.Discard, nil)),
		SettingsStore: store,
	})
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return &settingsTestEnv{testEnv: &testEnv{server: srv, client: srv.Client()}, store: store, file: file}
}

type settingsPayload struct {
	ActiveSource    string   `json:"active_source"`
	DefaultSource   string   `json:"default_source"`
	FallbackEnabled bool     `json:"fallback_enabled"`
	FallbackChain   []string `json:"fallback_chain"`
	Persistent      bool     `json:"persistent"`
	SettingsFile    string   `json:"settings_file"`
	Sources         []struct {
		ID         string `json:"id"`
		Configured bool   `json:"configured"`
		Active     bool   `json:"active"`
	} `json:"sources"`
	Fields []model.ConfigField `json:"fields"`
}

type settingsUpdateEnvelope struct {
	Message  string          `json:"message"`
	Settings settingsPayload `json:"settings"`
}

func TestSettingsGetAndUpdateWithPersistence(t *testing.T) {
	env := newSettingsTestEnv(t)
	resp, body := env.request(t, http.MethodGet, "/api/v1/settings", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET settings status = %d body=%s", resp.StatusCode, body)
	}
	var current settingsPayload
	if err := json.Unmarshal(body, &current); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	if current.ActiveSource != "mock" || current.DefaultSource != "mock" || !current.FallbackEnabled || !current.Persistent || current.SettingsFile != env.file {
		t.Errorf("settings basics wrong: %+v", current)
	}
	if len(current.Sources) != 4 || len(current.Fields) != 6 {
		t.Fatalf("sources/fields = %d/%d", len(current.Sources), len(current.Fields))
	}
	for _, f := range current.Fields {
		if f.Secret && (f.Value != "" || f.HasValue) {
			t.Errorf("secret field should start blank: %+v", f)
		}
		if !f.Secret && f.Key == "base_url" && f.Value == "" {
			t.Errorf("base URL field should expose its default value: %+v", f)
		}
	}

	put := func(payload string, headers map[string]string) (*http.Response, []byte) {
		if headers == nil {
			headers = map[string]string{"Content-Type": "application/json"}
		}
		return env.request(t, http.MethodPut, "/api/v1/settings", payload, headers)
	}

	// Validation errors must not persist anything or change the active source.
	badPayloads := []struct {
		body   string
		code   string
		status int
	}{
		{"not json", "invalid_json", http.StatusBadRequest},
		{`{"active_source":"mock","fields":{"nope":"x"}}`, "unknown_field", http.StatusBadRequest},
		{`{"active_source":"mock","clear_secrets":["open-meteo.base_url"]}`, "invalid_clear_secret", http.StatusBadRequest},
		{`{"active_source":"mock","fields":{"open-meteo.base_url":"ftp://bad"}}`, "invalid_field", http.StatusBadRequest},
		{`{"active_source":"qweather","fields":{}}`, "source_not_configured", http.StatusConflict},
		{`{"active_source":"openweathermap","fields":{}}`, "source_not_configured", http.StatusConflict},
		{`{"active_source":"nope","fields":{}}`, "unknown_source", http.StatusBadRequest},
	}
	for _, tc := range badPayloads {
		resp, body := put(tc.body, nil)
		if resp.StatusCode != tc.status {
			t.Errorf("PUT %s: status=%d want=%d body=%s", tc.body, resp.StatusCode, tc.status, body)
			continue
		}
		if e := decodeError(t, body); e.Error.Code != tc.code {
			t.Errorf("PUT %s: code=%q want=%q", tc.body, e.Error.Code, tc.code)
		}
	}
	if _, err := os.Stat(env.file); !os.IsNotExist(err) {
		t.Errorf("invalid updates must not write settings file, stat err=%v", err)
	}

	// Cross-origin browser writes are rejected; same-origin writes pass.
	resp, body = put(`{"active_source":"mock","fields":{}}`, map[string]string{"Content-Type": "application/json", "Origin": "https://evil.example"})
	if resp.StatusCode != http.StatusForbidden || decodeError(t, body).Error.Code != "cross_origin_forbidden" {
		t.Errorf("cross-origin PUT: status=%d body=%s", resp.StatusCode, body)
	}
	resp, body = put(`{"active_source":"mock","fields":{}}`, map[string]string{"Content-Type": "application/json", "Origin": env.server.URL})
	if resp.StatusCode != http.StatusOK {
		t.Errorf("same-origin PUT: status=%d body=%s", resp.StatusCode, body)
	}

	// Configure QWeather and make it active.
	secret := "qw-super-secret-key"
	payload := `{"active_source":"qweather","fallback_enabled":false,"fields":{` +
		`"qweather.api_key":"` + secret + `","qweather.api_host":"qw.example.test","open-meteo.base_url":"https://om.example.test/v1/"}}`
	resp, body = put(payload, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("configure qweather: status=%d body=%s", resp.StatusCode, body)
	}
	if strings.Contains(string(body), secret) {
		t.Fatalf("PUT response leaked secret: %s", body)
	}
	var updated settingsUpdateEnvelope
	if err := json.Unmarshal(body, &updated); err != nil {
		t.Fatalf("decode update response: %v", err)
	}
	if updated.Settings.ActiveSource != "qweather" || updated.Settings.FallbackEnabled {
		t.Errorf("updated settings wrong: %+v", updated.Settings)
	}
	flags := map[string]struct{ configured, active bool }{}
	for _, s := range updated.Settings.Sources {
		flags[s.ID] = struct{ configured, active bool }{s.Configured, s.Active}
	}
	if !flags["qweather"].configured || !flags["qweather"].active || flags["mock"].active || flags["openweathermap"].configured {
		t.Errorf("source flags after update wrong: %+v", flags)
	}
	fields := map[string]model.ConfigField{}
	for _, f := range updated.Settings.Fields {
		fields[f.FlatKey] = f
	}
	if f := fields[config.FieldQWeatherAPIKey]; !f.HasValue || f.Value != "" {
		t.Errorf("secret field after save wrong: %+v", f)
	}
	if f := fields[config.FieldQWeatherAPIHost]; f.Value != "https://qw.example.test" {
		t.Errorf("host not normalized in response: %+v", f)
	}
	if f := fields[config.FieldOpenMeteoBaseURL]; f.Value != "https://om.example.test/v1" {
		t.Errorf("base url not normalized: %+v", f)
	}

	// File contains effective values (including secrets) and is readable by the store.
	info, err := os.Stat(env.file)
	if err != nil {
		t.Fatalf("settings file not written: %v", err)
	}
	if info.Size() == 0 {
		t.Error("settings file is empty")
	}
	persisted, found, err := env.store.Load()
	if err != nil || !found {
		t.Fatalf("store.Load: found=%v err=%v", found, err)
	}
	if persisted.ActiveSource != "qweather" || persisted.FallbackEnabled == nil || *persisted.FallbackEnabled {
		t.Errorf("persisted meta wrong: %+v", persisted)
	}
	if persisted.Fields[config.FieldQWeatherAPIKey] != secret || persisted.Fields[config.FieldQWeatherAPIHost] != "https://qw.example.test" || persisted.Fields[config.FieldOpenMeteoBaseURL] != "https://om.example.test/v1" {
		t.Errorf("persisted fields wrong: %+v", persisted.Fields)
	}

	// GET never exposes the stored secret.
	resp, body = env.request(t, http.MethodGet, "/api/v1/settings", "", nil)
	if resp.StatusCode != http.StatusOK || strings.Contains(string(body), secret) {
		t.Errorf("GET settings leaked secret or failed: status=%d", resp.StatusCode)
	}

	// Saving again without api_key keeps the stored secret.
	resp, body = put(`{"active_source":"qweather","fields":{"qweather.api_host":"https://qw2.example.test"}}`, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update host only: status=%d body=%s", resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, &updated); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for _, f := range updated.Settings.Fields {
		if f.FlatKey == config.FieldQWeatherAPIKey && !f.HasValue {
			t.Error("secret should be kept when api_key is omitted")
		}
	}
	persisted, _, _ = env.store.Load()
	if persisted.Fields[config.FieldQWeatherAPIKey] != secret {
		t.Errorf("secret was lost after partial update: %+v", persisted.Fields)
	}

	// Clearing the secret removes it from memory and from the file.
	resp, body = put(`{"active_source":"mock","clear_secrets":["qweather.api_key"],"fields":{}}`, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("clear secret: status=%d body=%s", resp.StatusCode, body)
	}
	persisted, _, _ = env.store.Load()
	if persisted.Fields[config.FieldQWeatherAPIKey] != "" {
		t.Errorf("cleared secret still persisted: %+v", persisted.Fields)
	}
	// With the key cleared, QWeather can no longer be activated.
	resp, body = put(`{"active_source":"qweather","fields":{}}`, nil)
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("activating qweather after clearing key: status=%d body=%s", resp.StatusCode, body)
	}
	// Mock remains active and weather still works.
	resp, body = env.request(t, http.MethodGet, "/api/v1/weather?city=wenzhou", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("weather after settings changes: status=%d body=%s", resp.StatusCode, body)
	}
	var weatherResp weatherPayload
	if err := json.Unmarshal(body, &weatherResp); err != nil || weatherResp.Source.ID != "mock" || weatherResp.Meta.ActiveSource != "mock" {
		t.Errorf("weather after settings changes wrong: %+v err=%v", weatherResp, err)
	}
}
