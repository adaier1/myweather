package config

import (
	"os"
	"reflect"
	"testing"
	"time"
)

func clearEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"WEATHER_ADDR", "PORT", "WEATHER_DEFAULT_CITY", "WEATHER_DEFAULT_SOURCE",
		"WEATHER_FALLBACK_SOURCES", "WEATHER_ENABLE_FALLBACK", "WEATHER_CACHE_TTL",
		"WEATHER_HTTP_TIMEOUT", "WEATHER_USER_AGENT", "CORS_ALLOWED_ORIGINS", "WEATHER_SETTINGS_FILE",
		"OPEN_METEO_BASE_URL", "OPEN_METEO_API_KEY", "OPENWEATHERMAP_BASE_URL",
		"OPENWEATHERMAP_API_KEY", "QWEATHER_API_KEY", "QWEATHER_API_HOST",
	} {
		key := key
		if old, ok := os.LookupEnv(key); ok {
			t.Cleanup(func() { _ = os.Setenv(key, old) })
		}
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("unset %s: %v", key, err)
		}
	}
}

func TestLoadDefaults(t *testing.T) {
	clearEnv(t)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Addr != ":8080" || cfg.DefaultCity != "wenzhou" || cfg.DefaultSource != "open-meteo" {
		t.Errorf("defaults wrong: %+v", cfg)
	}
	wantFallback := []string{"open-meteo", "qweather", "openweathermap", "mock"}
	if !reflect.DeepEqual(cfg.FallbackSources, wantFallback) {
		t.Errorf("fallback = %v, want %v", cfg.FallbackSources, wantFallback)
	}
	if !cfg.EnableFallback || cfg.CacheTTL != 10*time.Minute || cfg.HTTPTimeout != 12*time.Second {
		t.Errorf("timing defaults wrong: %+v", cfg)
	}
	if !reflect.DeepEqual(cfg.CORSOrigins, []string{"*"}) {
		t.Errorf("cors = %v", cfg.CORSOrigins)
	}
	if cfg.OpenMeteoBaseURL != DefaultOpenMeteoBaseURL || cfg.OpenWeatherBaseURL != DefaultOpenWeatherBaseURL {
		t.Errorf("base URLs wrong: %q %q", cfg.OpenMeteoBaseURL, cfg.OpenWeatherBaseURL)
	}
	if cfg.QWeatherAPIKey != "" || cfg.QWeatherAPIHost != "" || cfg.OpenWeatherAPIKey != "" {
		t.Errorf("keys should be empty by default: %+v", cfg)
	}
	if cfg.SettingsFile != "./data/settings.json" {
		t.Errorf("default settings file = %q", cfg.SettingsFile)
	}
}

func TestLoadOverridesAndValidation(t *testing.T) {
	clearEnv(t)
	t.Setenv("PORT", "9090")
	t.Setenv("WEATHER_DEFAULT_CITY", "Hangzhou")
	t.Setenv("WEATHER_DEFAULT_SOURCE", "MOCK")
	t.Setenv("WEATHER_FALLBACK_SOURCES", " Mock , open-meteo,mock,, ")
	t.Setenv("WEATHER_ENABLE_FALLBACK", "false")
	t.Setenv("WEATHER_CACHE_TTL", "90s")
	t.Setenv("WEATHER_HTTP_TIMEOUT", "3s")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://a.example, https://b.example ")
	t.Setenv("OPEN_METEO_BASE_URL", "https://example.test/v1/")
	t.Setenv("QWEATHER_API_HOST", "https://qweather.example.test/")
	t.Setenv("QWEATHER_API_KEY", " qw-key ")
	t.Setenv("OPENWEATHERMAP_API_KEY", "owm-key")
	t.Setenv("WEATHER_SETTINGS_FILE", "/app/data/settings.json")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Addr != ":9090" || cfg.DefaultCity != "hangzhou" || cfg.DefaultSource != "mock" {
		t.Errorf("overrides wrong: %+v", cfg)
	}
	if !reflect.DeepEqual(cfg.FallbackSources, []string{"mock", "open-meteo"}) {
		t.Errorf("fallback = %v", cfg.FallbackSources)
	}
	if cfg.EnableFallback || cfg.CacheTTL != 90*time.Second || cfg.HTTPTimeout != 3*time.Second {
		t.Errorf("timing overrides wrong: %+v", cfg)
	}
	if !reflect.DeepEqual(cfg.CORSOrigins, []string{"https://a.example", "https://b.example"}) {
		t.Errorf("cors = %v", cfg.CORSOrigins)
	}
	if cfg.OpenMeteoBaseURL != "https://example.test/v1" || cfg.QWeatherAPIHost != "https://qweather.example.test" {
		t.Errorf("base URL trimming wrong: %q %q", cfg.OpenMeteoBaseURL, cfg.QWeatherAPIHost)
	}
	if cfg.QWeatherAPIKey != "qw-key" || cfg.OpenWeatherAPIKey != "owm-key" {
		t.Errorf("key trimming wrong: %q %q", cfg.QWeatherAPIKey, cfg.OpenWeatherAPIKey)
	}
	if cfg.SettingsFile != "/app/data/settings.json" {
		t.Errorf("settings file override = %q", cfg.SettingsFile)
	}

	// Explicit "none" disables fallbacks; invalid durations are rejected.
	clearEnv(t)
	t.Setenv("WEATHER_ADDR", "127.0.0.1:7070")
	t.Setenv("WEATHER_FALLBACK_SOURCES", "none")
	t.Setenv("WEATHER_SETTINGS_FILE", "none")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load none: %v", err)
	}
	if cfg.Addr != "127.0.0.1:7070" || cfg.FallbackSources != nil || cfg.SettingsFile != "" {
		t.Errorf("none fallback wrong: addr=%q fallback=%v settings=%q", cfg.Addr, cfg.FallbackSources, cfg.SettingsFile)
	}
	clearEnv(t)
	t.Setenv("WEATHER_CACHE_TTL", "soon")
	if _, err := Load(); err == nil {
		t.Error("expected error for invalid WEATHER_CACHE_TTL")
	}
	clearEnv(t)
	t.Setenv("WEATHER_HTTP_TIMEOUT", "-1s")
	if _, err := Load(); err == nil {
		t.Error("expected error for non-positive WEATHER_HTTP_TIMEOUT")
	}
}
