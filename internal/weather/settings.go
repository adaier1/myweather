package weather

import (
	"fmt"
	"net/http"
	"strings"

	"weather-bigscreen/internal/config"
	"weather-bigscreen/internal/model"
)

// BuildAdapters creates the full adapter registry from cfg. The order is the
// order shown in the UI and API.
func BuildAdapters(cfg config.Config, client *http.Client) []Adapter {
	return []Adapter{
		NewOpenMeteo(cfg, client),
		NewQWeather(cfg, client),
		NewOpenWeather(cfg, client),
		NewMock(),
	}
}

// SettingsFieldValues returns the effective value of every known settings
// field, including secrets. It is only for server-side persistence and must
// never be sent to clients as-is.
func SettingsFieldValues(cfg config.Config) map[string]string {
	return map[string]string{
		config.FieldOpenMeteoBaseURL:   cfg.OpenMeteoBaseURL,
		config.FieldOpenMeteoAPIKey:    cfg.OpenMeteoAPIKey,
		config.FieldQWeatherAPIKey:     cfg.QWeatherAPIKey,
		config.FieldQWeatherAPIHost:    cfg.QWeatherAPIHost,
		config.FieldOpenWeatherAPIKey:  cfg.OpenWeatherAPIKey,
		config.FieldOpenWeatherBaseURL: cfg.OpenWeatherBaseURL,
	}
}

// BuildSettingsFields returns editable fields for the web settings form.
// Secret values are always blank; only HasValue is exposed.
func BuildSettingsFields(cfg config.Config) []model.ConfigField {
	return []model.ConfigField{
		{
			Source: "open-meteo", Key: "base_url", FlatKey: config.FieldOpenMeteoBaseURL,
			Label: "API 地址", Type: "url", Value: cfg.OpenMeteoBaseURL,
			Placeholder: config.DefaultOpenMeteoBaseURL, Required: true,
			Help: "Open-Meteo REST API 基地址，留空恢复默认。",
		},
		{
			Source: "open-meteo", Key: "api_key", FlatKey: config.FieldOpenMeteoAPIKey,
			Label: "API Key（可选）", Type: "password", Secret: true, HasValue: cfg.OpenMeteoAPIKey != "",
			Placeholder: "未设置（免费非商业用途可不填）",
			Help:        "商业用途可填写 Open-Meteo API Key；留空保持不变。",
		},
		{
			Source: "qweather", Key: "api_key", FlatKey: config.FieldQWeatherAPIKey,
			Label: "API Key", Type: "password", Secret: true, Required: true, HasValue: cfg.QWeatherAPIKey != "",
			Placeholder: "请输入和风天气 API Key",
			Help:        "在和风天气控制台创建项目后获取；留空保持不变。",
		},
		{
			Source: "qweather", Key: "api_host", FlatKey: config.FieldQWeatherAPIHost,
			Label: "API Host", Type: "url", Value: cfg.QWeatherAPIHost, Required: true,
			Placeholder: "https://xxxx.re.qweatherapi.com",
			Help:        "和风天气控制台中的专属 API Host；未填写 https:// 时会自动补全。",
		},
		{
			Source: "openweathermap", Key: "api_key", FlatKey: config.FieldOpenWeatherAPIKey,
			Label: "API Key", Type: "password", Secret: true, Required: true, HasValue: cfg.OpenWeatherAPIKey != "",
			Placeholder: "请输入 One Call 3.0 API Key",
			Help:        "需要开通 One Call 3.0 订阅；留空保持不变。",
		},
		{
			Source: "openweathermap", Key: "base_url", FlatKey: config.FieldOpenWeatherBaseURL,
			Label: "API 地址", Type: "url", Value: cfg.OpenWeatherBaseURL,
			Placeholder: config.DefaultOpenWeatherBaseURL, Required: true,
			Help: "One Call 3.0 REST 基地址，留空恢复默认。",
		},
	}
}

// IsSecretField reports whether a flat field key holds a credential.
func IsSecretField(flatKey string) bool {
	return config.SecretSettingFields[flatKey]
}

// ValidateRuntimeConfig checks that active refers to a registered adapter that
// is fully configured under cfg. It performs no network requests.
func ValidateRuntimeConfig(cfg config.Config, active string) error {
	active = strings.ToLower(strings.TrimSpace(active))
	for _, a := range BuildAdapters(cfg, nil) {
		if a.ID() != active {
			continue
		}
		it := a.Item()
		if !it.Configured {
			if it.ConfigHint != "" {
				return fmt.Errorf("%w: %s（%s）", ErrSourceNotConfigured, it.Name, it.ConfigHint)
			}
			return fmt.Errorf("%w: %s", ErrSourceNotConfigured, it.Name)
		}
		return nil
	}
	return fmt.Errorf("%w: %q", ErrUnknownSource, active)
}
