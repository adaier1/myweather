package weather

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"weather-bigscreen/internal/config"
	"weather-bigscreen/internal/model"
)

// OpenWeatherAdapter uses the One Call 3.0 REST API. It requires an API key
// with the "One Call by Call" subscription.
type OpenWeatherAdapter struct {
	base
	baseURL string
	apiKey  string
	client  *http.Client
	ua      string
}

// NewOpenWeather builds the OpenWeatherMap adapter.
func NewOpenWeather(cfg config.Config, client *http.Client) *OpenWeatherAdapter {
	configured := cfg.OpenWeatherAPIKey != "" && cfg.OpenWeatherBaseURL != ""
	return &OpenWeatherAdapter{
		base: newBase(
			"openweathermap", "OpenWeatherMap", "OpenWeather",
			"One Call 3.0 逐日预报，支持当前天气、8 天趋势与官方预警；需要 API Key（One Call 3.0 订阅）。",
			"https://openweathermap.org/",
			"天气数据由 OpenWeatherMap 提供",
			"填写 API Key（需开通 One Call 3.0）后启用",
			true, configured, false, 7,
			[]string{"current", "daily", "precipitation_probability", "uv_index", "wind", "alerts", "sunrise_sunset"},
		),
		baseURL: cfg.OpenWeatherBaseURL,
		apiKey:  cfg.OpenWeatherAPIKey,
		client:  client,
		ua:      cfg.UserAgent,
	}
}

type owmWeather struct {
	ID          int    `json:"id"`
	Main        string `json:"main"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
}

type owmResponse struct {
	Timezone string `json:"timezone"`
	Current  *struct {
		DT         int64           `json:"dt"`
		Sunrise    int64           `json:"sunrise"`
		Sunset     int64           `json:"sunset"`
		Temp       float64         `json:"temp"`
		FeelsLike  float64         `json:"feels_like"`
		Pressure   float64         `json:"pressure"`
		Humidity   float64         `json:"humidity"`
		Visibility float64         `json:"visibility"`
		WindSpeed  float64         `json:"wind_speed"`
		WindDeg    float64         `json:"wind_deg"`
		Rain       json.RawMessage `json:"rain"`
		Weather    []owmWeather    `json:"weather"`
	} `json:"current"`
	Daily []struct {
		DT      int64 `json:"dt"`
		Sunrise int64 `json:"sunrise"`
		Sunset  int64 `json:"sunset"`
		Temp    struct {
			Min float64 `json:"min"`
			Max float64 `json:"max"`
		} `json:"temp"`
		Pressure  float64         `json:"pressure"`
		Humidity  float64         `json:"humidity"`
		WindSpeed float64         `json:"wind_speed"`
		WindDeg   float64         `json:"wind_deg"`
		Pop       float64         `json:"pop"`
		UVI       float64         `json:"uvi"`
		Rain      json.RawMessage `json:"rain"`
		Weather   []owmWeather    `json:"weather"`
	} `json:"daily"`
	Alerts []struct {
		SenderName  string   `json:"sender_name"`
		Event       string   `json:"event"`
		Start       int64    `json:"start"`
		End         int64    `json:"end"`
		Description string   `json:"description"`
		Tags        []string `json:"tags"`
	} `json:"alerts"`
}

// Fetch calls /onecall and normalizes current, daily and alert data.
func (a *OpenWeatherAdapter) Fetch(ctx context.Context, req model.ForecastRequest) (*model.RawForecast, error) {
	if a.apiKey == "" {
		return nil, fmt.Errorf("openweathermap: API key is not configured")
	}
	if a.baseURL == "" {
		return nil, fmt.Errorf("openweathermap: base URL is not configured")
	}
	days := clampInt(req.Days, 1, 8)
	q := url.Values{}
	q.Set("lat", strconv.FormatFloat(req.Location.Latitude, 'f', 4, 64))
	q.Set("lon", strconv.FormatFloat(req.Location.Longitude, 'f', 4, 64))
	q.Set("appid", a.apiKey)
	q.Set("units", "metric")
	q.Set("lang", "zh_cn")
	q.Set("exclude", "minutely,hourly")

	var resp owmResponse
	if err := fetchJSON(ctx, a.client, joinURL(a.baseURL, "/onecall", q), a.ua, nil, &resp); err != nil {
		return nil, fmt.Errorf("openweathermap: %w", err)
	}
	if len(resp.Daily) == 0 {
		return nil, fmt.Errorf("openweathermap: response contains no daily forecast")
	}

	loc := locationOrShanghai(req.Location.Timezone)
	now := req.Now
	if now.IsZero() {
		now = time.Now()
	}

	out := &model.RawForecast{Attribution: a.item.Attribution, Days: make([]model.Day, 0, days)}
	n := len(resp.Daily)
	if n > days {
		n = days
	}
	for i := 0; i < n; i++ {
		d := resp.Daily[i]
		w := at(d.Weather, 0)
		code := owmCode(w.ID)
		pop := clampInt(int(math.Round(d.Pop*100)), 0, 100)
		out.Days = append(out.Days, model.Day{
			Date:         time.Unix(d.DT, 0).In(loc).Format("2006-01-02"),
			WeatherCode:  code,
			Condition:    truncate(w.Description, 24),
			TempMaxC:     roundTemp(d.Temp.Max),
			TempMinC:     roundTemp(d.Temp.Min),
			PrecipProb:   pop,
			PrecipMm:     roundTemp(parseOWMRain(d.Rain)),
			WindSpeedKmh: roundTemp(math.Max(0, d.WindSpeed) * 3.6),
			WindDirDeg:   normalizeDeg(d.WindDeg),
			UVIndex:      math.Max(0, roundTemp(d.UVI)),
			Sunrise:      unixRFC3339(d.Sunrise, loc),
			Sunset:       unixRFC3339(d.Sunset, loc),
			Humidity:     clampInt(int(math.Round(d.Humidity)), 0, 100),
		})
	}
	if len(out.Days) == 0 {
		return nil, fmt.Errorf("openweathermap: response contains no usable forecast days")
	}

	if c := resp.Current; c != nil {
		w := at(c.Weather, 0)
		code := owmCode(w.ID)
		obs := now
		if c.DT > 0 {
			obs = time.Unix(c.DT, 0).In(loc)
		}
		windKmh := roundTemp(math.Max(0, c.WindSpeed) * 3.6)
		out.Current = &model.Current{
			TempC:        roundTemp(c.Temp),
			FeelsLikeC:   roundTemp(c.FeelsLike),
			Humidity:     clampInt(int(math.Round(c.Humidity)), 0, 100),
			PressureHpa:  roundTemp(c.Pressure),
			VisibilityKm: roundTemp(c.Visibility / 1000),
			WeatherCode:  code,
			Condition:    truncate(w.Description, 24),
			IsDay:        c.DT == 0 || (c.DT >= c.Sunrise && c.DT < c.Sunset),
			WindSpeedKmh: windKmh,
			WindDirDeg:   normalizeDeg(c.WindDeg),
			PrecipMm:     roundTemp(parseOWMRain(c.Rain)),
			ObservedAt:   obs.Format(time.RFC3339),
			Sunrise:      unixRFC3339(c.Sunrise, loc),
			Sunset:       unixRFC3339(c.Sunset, loc),
		}
	}

	for _, al := range resp.Alerts {
		title := truncate(al.Event, 40)
		if title == "" {
			title = "气象预警"
		}
		text := strings.Join(strings.Fields(al.Description), " ")
		if text == "" {
			text = "上游数据源发布了气象预警，请留意当地气象部门的最新信息。"
		}
		level := "warning"
		for _, tag := range al.Tags {
			switch strings.ToLower(tag) {
			case "extreme":
				level = "severe"
			case "severe":
				level = "warning"
			case "moderate":
				level = "watch"
			case "minor":
				level = "info"
			}
		}
		out.Alerts = append(out.Alerts, model.Alert{
			Level:    level,
			Title:    title,
			Text:     truncate(text, 260),
			Official: true,
			Source:   "OpenWeatherMap",
		})
	}
	return out, nil
}

func normalizeDeg(v float64) int {
	d := int(math.Round(v)) % 360
	if d < 0 {
		d += 360
	}
	return d
}

func unixRFC3339(sec int64, loc *time.Location) string {
	if sec <= 0 {
		return ""
	}
	return time.Unix(sec, 0).In(loc).Format(time.RFC3339)
}

func parseOWMRain(raw json.RawMessage) float64 {
	if len(raw) == 0 || string(raw) == "null" {
		return 0
	}
	var single float64
	if err := json.Unmarshal(raw, &single); err == nil {
		return math.Max(0, single)
	}
	var byPeriod map[string]float64
	if err := json.Unmarshal(raw, &byPeriod); err == nil {
		total := 0.0
		for _, v := range byPeriod {
			total += v
		}
		return math.Max(0, total)
	}
	return 0
}

// owmCode maps OpenWeatherMap condition ids to WMO weather codes so the shared
// icon and description layer stays provider-agnostic.
func owmCode(id int) int {
	switch {
	case id >= 200 && id < 300:
		return 95
	case id >= 300 && id < 400:
		switch {
		case id <= 301:
			return 51
		case id <= 310:
			return 53
		default:
			return 55
		}
	case id >= 500 && id < 600:
		switch id {
		case 500:
			return 61
		case 501:
			return 63
		case 502, 503, 504:
			return 65
		case 511:
			return 66
		case 520:
			return 80
		case 521:
			return 81
		case 522:
			return 82
		case 531:
			return 80
		default:
			return 61
		}
	case id >= 600 && id < 700:
		switch id {
		case 600:
			return 71
		case 601:
			return 73
		case 602:
			return 75
		case 611, 612, 613, 615, 616:
			return 66
		case 620, 621:
			return 85
		case 622:
			return 86
		default:
			return 73
		}
	case id >= 700 && id < 800:
		return 45
	case id == 800:
		return 0
	case id == 801:
		return 1
	case id == 802:
		return 2
	case id >= 803:
		return 3
	default:
		return 2
	}
}

var _ Adapter = (*OpenWeatherAdapter)(nil)
