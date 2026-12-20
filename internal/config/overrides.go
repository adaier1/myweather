package config

import (
	"fmt"
	"net/url"
	"strings"
)

// Flat field keys used by the web settings API and persisted settings file.
const (
	FieldOpenMeteoBaseURL   = "open-meteo.base_url"
	FieldOpenMeteoAPIKey    = "open-meteo.api_key"
	FieldQWeatherAPIKey     = "qweather.api_key"
	FieldQWeatherAPIHost    = "qweather.api_host"
	FieldOpenWeatherAPIKey  = "openweathermap.api_key"
	FieldOpenWeatherBaseURL = "openweathermap.base_url"
)

// KnownSettingFields lists every runtime-configurable field in UI order.
var KnownSettingFields = []string{
	FieldOpenMeteoBaseURL,
	FieldOpenMeteoAPIKey,
	FieldQWeatherAPIKey,
	FieldQWeatherAPIHost,
	FieldOpenWeatherAPIKey,
	FieldOpenWeatherBaseURL,
}

// SecretSettingFields lists fields whose values must never be returned by the API.
var SecretSettingFields = map[string]bool{
	FieldOpenMeteoAPIKey:   true,
	FieldQWeatherAPIKey:    true,
	FieldOpenWeatherAPIKey: true,
}

// Overrides is the runtime configuration saved by the web UI. It is stored as
// JSON in WEATHER_SETTINGS_FILE and applied on top of environment defaults.
type Overrides struct {
	ActiveSource    string            `json:"active_source,omitempty"`
	FallbackEnabled *bool             `json:"fallback_enabled,omitempty"`
	Fields          map[string]string `json:"fields,omitempty"`
}

// ApplyOverrides returns a copy of c with runtime overrides applied. Unknown
// field keys and malformed URLs are rejected.
func (c Config) ApplyOverrides(ov Overrides) (Config, error) {
	out := c
	out.FallbackSources = append([]string(nil), c.FallbackSources...)
	out.CORSOrigins = append([]string(nil), c.CORSOrigins...)
	if ov.FallbackEnabled != nil {
		out.EnableFallback = *ov.FallbackEnabled
	}
	for key, raw := range ov.Fields {
		value := strings.TrimSpace(raw)
		switch key {
		case FieldOpenMeteoBaseURL:
			u, err := normalizeHTTPURL(value, DefaultOpenMeteoBaseURL)
			if err != nil {
				return c, fmt.Errorf("%s: %w", key, err)
			}
			out.OpenMeteoBaseURL = u
		case FieldOpenMeteoAPIKey:
			out.OpenMeteoAPIKey = value
		case FieldQWeatherAPIKey:
			out.QWeatherAPIKey = value
		case FieldQWeatherAPIHost:
			host, err := normalizeHost(value)
			if err != nil {
				return c, fmt.Errorf("%s: %w", key, err)
			}
			out.QWeatherAPIHost = host
		case FieldOpenWeatherAPIKey:
			out.OpenWeatherAPIKey = value
		case FieldOpenWeatherBaseURL:
			u, err := normalizeHTTPURL(value, DefaultOpenWeatherBaseURL)
			if err != nil {
				return c, fmt.Errorf("%s: %w", key, err)
			}
			out.OpenWeatherBaseURL = u
		default:
			return c, fmt.Errorf("unknown settings field %q", key)
		}
	}
	return out, nil
}

func normalizeHTTPURL(raw, fallback string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = fallback
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("必须是有效的 http(s) 地址，例如 %s", fallback)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("地址不能包含查询参数或 # 片段")
	}
	return strings.TrimRight(raw, "/"), nil
}

func normalizeHost(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("必须是有效的 http(s) 地址，例如 https://xxxx.re.qweatherapi.com")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("地址不能包含查询参数或 # 片段")
	}
	return strings.TrimRight(raw, "/"), nil
}
