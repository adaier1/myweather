// Package config loads runtime configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// Config holds every tunable of the service. No weather API endpoint is baked
// into the binary without an environment override.
type Config struct {
	Addr            string
	DefaultCity     string
	DefaultSource   string
	FallbackSources []string
	EnableFallback  bool
	CacheTTL        time.Duration
	HTTPTimeout     time.Duration
	UserAgent       string
	CORSOrigins     []string
	SettingsFile    string // empty disables persistence of web-UI data-source settings

	OpenMeteoBaseURL string
	OpenMeteoAPIKey  string

	OpenWeatherBaseURL string
	OpenWeatherAPIKey  string

	QWeatherAPIKey  string
	QWeatherAPIHost string
}

const (
	DefaultOpenMeteoBaseURL   = "https://api.open-meteo.com/v1"
	DefaultOpenWeatherBaseURL = "https://api.openweathermap.org/data/3.0"
	DefaultFallbackSources    = "open-meteo,qweather,openweathermap,mock"
	DefaultUserAgent          = "weather-bigscreen/1.0"
)

// Load reads configuration from the process environment.
func Load() (Config, error) {
	cfg := Config{
		Addr:               env("WEATHER_ADDR", ""),
		DefaultCity:        strings.ToLower(env("WEATHER_DEFAULT_CITY", "wenzhou")),
		DefaultSource:      strings.ToLower(env("WEATHER_DEFAULT_SOURCE", "open-meteo")),
		EnableFallback:     envBool("WEATHER_ENABLE_FALLBACK", true),
		CacheTTL:           10 * time.Minute,
		HTTPTimeout:        12 * time.Second,
		UserAgent:          env("WEATHER_USER_AGENT", DefaultUserAgent),
		SettingsFile:       "./data/settings.json",
		OpenMeteoBaseURL:   strings.TrimRight(env("OPEN_METEO_BASE_URL", DefaultOpenMeteoBaseURL), "/"),
		OpenMeteoAPIKey:    strings.TrimSpace(os.Getenv("OPEN_METEO_API_KEY")),
		OpenWeatherBaseURL: strings.TrimRight(env("OPENWEATHERMAP_BASE_URL", DefaultOpenWeatherBaseURL), "/"),
		OpenWeatherAPIKey:  strings.TrimSpace(os.Getenv("OPENWEATHERMAP_API_KEY")),
		QWeatherAPIKey:     strings.TrimSpace(os.Getenv("QWEATHER_API_KEY")),
		QWeatherAPIHost:    strings.TrimRight(strings.TrimSpace(os.Getenv("QWEATHER_API_HOST")), "/"),
	}

	if cfg.Addr == "" {
		if port := strings.TrimSpace(os.Getenv("PORT")); port != "" {
			cfg.Addr = ":" + strings.TrimPrefix(port, ":")
		} else {
			cfg.Addr = ":8080"
		}
	}
	if !strings.HasPrefix(cfg.Addr, ":") && !strings.Contains(cfg.Addr, ":") {
		cfg.Addr = ":" + cfg.Addr
	}

	var err error
	if raw := strings.TrimSpace(os.Getenv("WEATHER_CACHE_TTL")); raw != "" {
		cfg.CacheTTL, err = time.ParseDuration(raw)
		if err != nil || cfg.CacheTTL < 0 {
			return cfg, fmt.Errorf("invalid WEATHER_CACHE_TTL %q: expected a positive duration such as 10m", raw)
		}
	}
	if raw := strings.TrimSpace(os.Getenv("WEATHER_HTTP_TIMEOUT")); raw != "" {
		cfg.HTTPTimeout, err = time.ParseDuration(raw)
		if err != nil || cfg.HTTPTimeout <= 0 {
			return cfg, fmt.Errorf("invalid WEATHER_HTTP_TIMEOUT %q: expected a positive duration such as 12s", raw)
		}
	}

	if raw, ok := os.LookupEnv("WEATHER_FALLBACK_SOURCES"); ok {
		cfg.FallbackSources = splitList(raw)
	} else {
		cfg.FallbackSources = splitList(DefaultFallbackSources)
	}

	if raw, ok := os.LookupEnv("CORS_ALLOWED_ORIGINS"); ok {
		cfg.CORSOrigins = splitList(raw)
	} else {
		cfg.CORSOrigins = []string{"*"}
	}

	if cfg.UserAgent == "" {
		cfg.UserAgent = DefaultUserAgent
	}

	if raw, ok := os.LookupEnv("WEATHER_SETTINGS_FILE"); ok {
		raw = strings.TrimSpace(raw)
		switch strings.ToLower(raw) {
		case "", "none", "off", "memory", "disabled":
			cfg.SettingsFile = ""
		default:
			cfg.SettingsFile = raw
		}
	}
	return cfg, nil
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func splitList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.EqualFold(raw, "none") {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, 4)
	for _, part := range strings.Split(raw, ",") {
		item := strings.ToLower(strings.TrimSpace(part))
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}
