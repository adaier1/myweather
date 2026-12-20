package model

import "time"

// Location describes the place a forecast belongs to.
type Location struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Province  string  `json:"province,omitempty"`
	Country   string  `json:"country,omitempty"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Timezone  string  `json:"timezone"`
}

// Current is the latest observed / analysed conditions.
type Current struct {
	TempC        float64 `json:"temp_c"`
	FeelsLikeC   float64 `json:"feels_like_c"`
	Humidity     int     `json:"humidity_pct"`
	PressureHpa  float64 `json:"pressure_hpa,omitempty"`
	VisibilityKm float64 `json:"visibility_km,omitempty"`
	WeatherCode  int     `json:"weather_code"`
	Condition    string  `json:"condition"`
	Icon         string  `json:"icon"`
	IsDay        bool    `json:"is_day"`
	WindSpeedKmh float64 `json:"wind_speed_kmh"`
	WindDirDeg   int     `json:"wind_dir_deg"`
	WindDir      string  `json:"wind_dir"`
	WindScale    string  `json:"wind_scale"`
	PrecipMm     float64 `json:"precip_mm"`
	ObservedAt   string  `json:"observed_at"`
	Sunrise      string  `json:"sunrise,omitempty"`
	Sunset       string  `json:"sunset,omitempty"`
}

// Day is one normalized forecast day. PrecipProb and UVIndex use -1 when the
// upstream source does not provide the field.
type Day struct {
	Date            string  `json:"date"`
	Weekday         string  `json:"weekday"`
	IsToday         bool    `json:"is_today"`
	WeatherCode     int     `json:"weather_code"`
	Condition       string  `json:"condition"`
	Icon            string  `json:"icon"`
	TempMaxC        float64 `json:"temp_max_c"`
	TempMinC        float64 `json:"temp_min_c"`
	PrecipProb      int     `json:"precip_prob"`
	PrecipMm        float64 `json:"precip_mm"`
	WindSpeedKmh    float64 `json:"wind_speed_kmh"`
	WindDirDeg      int     `json:"wind_dir_deg"`
	WindDir         string  `json:"wind_dir"`
	WindScale       string  `json:"wind_scale"`
	UVIndex         float64 `json:"uv_index"`
	UVLevel         string  `json:"uv_level,omitempty"`
	UVAdvice        string  `json:"uv_advice,omitempty"`
	ClothingAdvice  string  `json:"clothing_advice,omitempty"`
	SunscreenAdvice string  `json:"sunscreen_advice,omitempty"`
	Sunrise         string  `json:"sunrise,omitempty"`
	Sunset          string  `json:"sunset,omitempty"`
	Humidity        int     `json:"humidity_pct,omitempty"`
}

// Stats are the weekly aggregates shown in the hero strip.
type Stats struct {
	MaxTempC         float64  `json:"max_temp_c"`
	MaxTempDate      string   `json:"max_temp_date"`
	MinTempC         float64  `json:"min_temp_c"`
	MinTempDate      string   `json:"min_temp_date"`
	AvgTempC         float64  `json:"avg_temp_c"`
	MaxDiurnalRangeC float64  `json:"max_diurnal_range_c"`
	MaxDiurnalDate   string   `json:"max_diurnal_date"`
	RainyDays        int      `json:"rainy_days"`
	RainDates        []string `json:"rain_dates"`
	MaxPrecipProb    int      `json:"max_precip_prob"`
	MaxPrecipDate    string   `json:"max_precip_date,omitempty"`
	MaxUV            float64  `json:"max_uv"`
	MaxUVDate        string   `json:"max_uv_date,omitempty"`
	MaxWindKmh       float64  `json:"max_wind_kmh"`
	MaxWindDate      string   `json:"max_wind_date"`
	MaxWindScale     string   `json:"max_wind_scale"`
	MinUV            float64  `json:"min_uv"`
}

// Tip is a titled piece of derived guidance.
type Tip struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Alert is either an official upstream alert or a data-driven risk reminder.
type Alert struct {
	Level    string `json:"level"` // info | watch | warning | severe
	Title    string `json:"title"`
	Text     string `json:"text"`
	Official bool   `json:"official"`
	Source   string `json:"source,omitempty"`
}

// Summary is the narrative + guidance layer derived from the forecast days.
type Summary struct {
	Headline     string  `json:"headline"`
	Rhythm       string  `json:"rhythm"`
	Trend        string  `json:"trend"`
	Stats        Stats   `json:"stats"`
	ClothingTips []Tip   `json:"clothing_tips"`
	UVTips       []Tip   `json:"uv_tips"`
	Alerts       []Alert `json:"alerts"`
}

// SourceInfo identifies the adapter that actually produced a response.
type SourceInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Provider    string `json:"provider"`
	Homepage    string `json:"homepage"`
	Attribution string `json:"attribution"`
	Demo        bool   `json:"demo"`
}

// SourceHealth is the in-memory health snapshot of an adapter.
type SourceHealth struct {
	Status              string `json:"status"` // ok | error | unknown
	LastChecked         string `json:"last_checked,omitempty"`
	LastSuccess         string `json:"last_success,omitempty"`
	LatencyMs           int64  `json:"latency_ms,omitempty"`
	Message             string `json:"message,omitempty"`
	ConsecutiveFailures int    `json:"consecutive_failures"`
}

// SourceItem is returned by GET /api/v1/sources.
type SourceItem struct {
	ID           string       `json:"id"`
	Name         string       `json:"name"`
	Provider     string       `json:"provider"`
	Description  string       `json:"description"`
	Homepage     string       `json:"homepage"`
	Attribution  string       `json:"attribution"`
	RequiresKey  bool         `json:"requires_key"`
	Configured   bool         `json:"configured"`
	Available    bool         `json:"available"`
	MaxDays      int          `json:"max_days"`
	Capabilities []string     `json:"capabilities"`
	Demo         bool         `json:"demo"`
	Active       bool         `json:"active"`
	ConfigHint   string       `json:"config_hint,omitempty"`
	Health       SourceHealth `json:"health"`
}

// Attempt records one adapter try inside a fallback chain.
type Attempt struct {
	Source    string `json:"source"`
	OK        bool   `json:"ok"`
	LatencyMs int64  `json:"latency_ms"`
	Error     string `json:"error,omitempty"`
}

// Meta describes how a response was produced.
type Meta struct {
	RequestedSource     string    `json:"requested_source"`
	ActiveSource        string    `json:"active_source"`
	Fallback            bool      `json:"fallback"`
	FallbackReason      string    `json:"fallback_reason,omitempty"`
	Cached              bool      `json:"cached"`
	Stale               bool      `json:"stale"`
	CacheAgeSeconds     int       `json:"cache_age_seconds"`
	LatencyMs           int64     `json:"latency_ms"`
	FetchedAt           time.Time `json:"fetched_at"`
	ExpiresAt           time.Time `json:"expires_at"`
	RefreshAfterSeconds int       `json:"refresh_after_seconds"`
	Attempts            []Attempt `json:"attempts,omitempty"`
	Warning             string    `json:"warning,omitempty"`
}

// WeatherResponse is the single payload consumed by the big screen.
type WeatherResponse struct {
	Location Location   `json:"location"`
	Source   SourceInfo `json:"source"`
	Current  *Current   `json:"current,omitempty"`
	Days     []Day      `json:"days"`
	Summary  Summary    `json:"summary"`
	Meta     Meta       `json:"meta"`
}

// ForecastRequest is the normalized query passed to every adapter.
type ForecastRequest struct {
	Location Location
	Days     int
	Now      time.Time
}

// RawForecast is what an adapter returns before the shared derivation layer
// fills in icons, wind scales, advice, tips and alerts.
type RawForecast struct {
	Current     *Current
	Days        []Day
	Attribution string
	Alerts      []Alert
}

// ConfigField describes one editable data-source setting. Secret values are
// never returned; HasValue only tells the UI whether one is stored.
type ConfigField struct {
	Source      string `json:"source"`
	Key         string `json:"key"`
	FlatKey     string `json:"flat_key"`
	Label       string `json:"label"`
	Type        string `json:"type"` // url | password | text
	Value       string `json:"value"`
	Placeholder string `json:"placeholder"`
	Required    bool   `json:"required"`
	Secret      bool   `json:"secret"`
	HasValue    bool   `json:"has_value"`
	Help        string `json:"help,omitempty"`
}

// SettingsResponse is returned by GET /api/v1/settings and after updates.
type SettingsResponse struct {
	ActiveSource    string        `json:"active_source"`
	DefaultSource   string        `json:"default_source"`
	FallbackEnabled bool          `json:"fallback_enabled"`
	FallbackChain   []string      `json:"fallback_chain"`
	CacheTTLSeconds int           `json:"cache_ttl_seconds"`
	Persistent      bool          `json:"persistent"`
	SettingsFile    string        `json:"settings_file,omitempty"`
	Sources         []SourceItem  `json:"sources"`
	Fields          []ConfigField `json:"fields"`
}

// SourcesResponse is returned by GET /api/v1/sources.
type SourcesResponse struct {
	Active          string       `json:"active"`
	DefaultSource   string       `json:"default_source"`
	FallbackEnabled bool         `json:"fallback_enabled"`
	FallbackChain   []string     `json:"fallback_chain"`
	CacheTTLSeconds int          `json:"cache_ttl_seconds"`
	Items           []SourceItem `json:"items"`
}
