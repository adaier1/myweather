package config

import (
	"reflect"
	"testing"
)

func TestApplyOverrides(t *testing.T) {
	base := Config{
		FallbackSources:    []string{"open-meteo", "mock"},
		EnableFallback:     true,
		OpenMeteoBaseURL:   DefaultOpenMeteoBaseURL,
		OpenWeatherBaseURL: DefaultOpenWeatherBaseURL,
		OpenMeteoAPIKey:    "",
		QWeatherAPIKey:     "",
		QWeatherAPIHost:    "",
		OpenWeatherAPIKey:  "",
	}
	disabled := false
	cfg, err := base.ApplyOverrides(Overrides{
		FallbackEnabled: &disabled,
		Fields: map[string]string{
			FieldOpenMeteoBaseURL:   "https://om.example.test/v1/",
			FieldOpenMeteoAPIKey:    "  om-key ",
			FieldQWeatherAPIKey:     "qw-key",
			FieldQWeatherAPIHost:    "qw.example.test/",
			FieldOpenWeatherAPIKey:  "owm-key",
			FieldOpenWeatherBaseURL: "http://127.0.0.1:9000/data/3.0/",
		},
	})
	if err != nil {
		t.Fatalf("ApplyOverrides: %v", err)
	}
	if cfg.EnableFallback || !base.EnableFallback {
		t.Errorf("fallback flag not isolated: cfg=%v base=%v", cfg.EnableFallback, base.EnableFallback)
	}
	if cfg.OpenMeteoBaseURL != "https://om.example.test/v1" || cfg.OpenWeatherBaseURL != "http://127.0.0.1:9000/data/3.0" {
		t.Errorf("base URLs wrong: %q %q", cfg.OpenMeteoBaseURL, cfg.OpenWeatherBaseURL)
	}
	if cfg.OpenMeteoAPIKey != "om-key" || cfg.QWeatherAPIKey != "qw-key" || cfg.OpenWeatherAPIKey != "owm-key" {
		t.Errorf("keys wrong: %+v", cfg)
	}
	if cfg.QWeatherAPIHost != "https://qw.example.test" {
		t.Errorf("qweather host = %q", cfg.QWeatherAPIHost)
	}
	if !reflect.DeepEqual(cfg.FallbackSources, base.FallbackSources) {
		t.Errorf("fallback list mutated: %v", cfg.FallbackSources)
	}

	// Empty base URLs reset to defaults; empty host clears the host.
	cfg, err = base.ApplyOverrides(Overrides{Fields: map[string]string{
		FieldOpenMeteoBaseURL: "",
		FieldQWeatherAPIHost:  "",
		FieldQWeatherAPIKey:   "",
	}})
	if err != nil {
		t.Fatalf("ApplyOverrides reset: %v", err)
	}
	if cfg.OpenMeteoBaseURL != DefaultOpenMeteoBaseURL || cfg.QWeatherAPIHost != "" || cfg.QWeatherAPIKey != "" {
		t.Errorf("reset values wrong: %+v", cfg)
	}

	badCases := []Overrides{
		{Fields: map[string]string{"unknown.field": "x"}},
		{Fields: map[string]string{FieldOpenMeteoBaseURL: "ftp://example.test"}},
		{Fields: map[string]string{FieldOpenWeatherBaseURL: "not a url"}},
		{Fields: map[string]string{FieldOpenMeteoBaseURL: "https://example.test/v1?x=1"}},
		{Fields: map[string]string{FieldQWeatherAPIHost: "http://"}},
	}
	for i, ov := range badCases {
		if _, err := base.ApplyOverrides(ov); err == nil {
			t.Errorf("case %d: expected error for %+v", i, ov)
		}
	}
}
