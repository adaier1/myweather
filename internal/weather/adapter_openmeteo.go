package weather

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"weather-bigscreen/internal/config"
	"weather-bigscreen/internal/model"
)

// OpenMeteoAdapter talks to the Open-Meteo forecast REST API. It needs no API
// key, covers the whole globe and provides all fields the big screen uses.
type OpenMeteoAdapter struct {
	base
	baseURL string
	apiKey  string
	client  *http.Client
	ua      string
}

// NewOpenMeteo builds the Open-Meteo adapter.
func NewOpenMeteo(cfg config.Config, client *http.Client) *OpenMeteoAdapter {
	configured := cfg.OpenMeteoBaseURL != ""
	return &OpenMeteoAdapter{
		base: newBase(
			"open-meteo", "Open-Meteo", "Open-Meteo",
			"全球数值预报，逐日气温、降水概率、风力与紫外线一次获取，无需密钥，开箱即用。",
			"https://open-meteo.com/",
			"天气数据由 Open-Meteo 提供（CC BY 4.0）",
			"", false, configured, false, 7,
			[]string{"current", "daily", "precipitation_probability", "uv_index", "wind", "sunrise_sunset"},
		),
		baseURL: cfg.OpenMeteoBaseURL,
		apiKey:  cfg.OpenMeteoAPIKey,
		client:  client,
		ua:      cfg.UserAgent,
	}
}

type omResponse struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Timezone  string  `json:"timezone"`
	Error     bool    `json:"error"`
	Reason    string  `json:"reason"`
	Current   struct {
		Time          string  `json:"time"`
		Temperature   float64 `json:"temperature_2m"`
		Humidity      float64 `json:"relative_humidity_2m"`
		Apparent      float64 `json:"apparent_temperature"`
		WeatherCode   int     `json:"weather_code"`
		IsDay         int     `json:"is_day"`
		WindSpeed     float64 `json:"wind_speed_10m"`
		WindDirection float64 `json:"wind_direction_10m"`
		Precipitation float64 `json:"precipitation"`
		Pressure      float64 `json:"surface_pressure"`
	} `json:"current"`
	Daily struct {
		Time          []string   `json:"time"`
		WeatherCode   []int      `json:"weather_code"`
		TempMax       []float64  `json:"temperature_2m_max"`
		TempMin       []float64  `json:"temperature_2m_min"`
		PrecipProb    []*float64 `json:"precipitation_probability_max"`
		PrecipSum     []*float64 `json:"precipitation_sum"`
		WindSpeed     []*float64 `json:"wind_speed_10m_max"`
		WindDirection []*float64 `json:"wind_direction_10m_dominant"`
		UVIndex       []*float64 `json:"uv_index_max"`
		Sunrise       []string   `json:"sunrise"`
		Sunset        []string   `json:"sunset"`
	} `json:"daily"`
}

// Fetch requests daily + current weather and normalizes the payload.
func (a *OpenMeteoAdapter) Fetch(ctx context.Context, req model.ForecastRequest) (*model.RawForecast, error) {
	if a.baseURL == "" {
		return nil, fmt.Errorf("open-meteo: base URL is not configured")
	}
	days := clampInt(req.Days, 1, 16)
	tz := req.Location.Timezone
	if tz == "" {
		tz = "auto"
	}
	q := url.Values{}
	q.Set("latitude", strconv.FormatFloat(req.Location.Latitude, 'f', 4, 64))
	q.Set("longitude", strconv.FormatFloat(req.Location.Longitude, 'f', 4, 64))
	q.Set("daily", "weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max,precipitation_sum,wind_speed_10m_max,wind_direction_10m_dominant,uv_index_max,sunrise,sunset")
	q.Set("current", "temperature_2m,relative_humidity_2m,apparent_temperature,weather_code,is_day,wind_speed_10m,wind_direction_10m,precipitation,surface_pressure")
	q.Set("timezone", tz)
	q.Set("forecast_days", strconv.Itoa(days))
	q.Set("wind_speed_unit", "kmh")
	if a.apiKey != "" {
		q.Set("apikey", a.apiKey)
	}

	var resp omResponse
	if err := fetchJSON(ctx, a.client, joinURL(a.baseURL, "/forecast", q), a.ua, nil, &resp); err != nil {
		return nil, fmt.Errorf("open-meteo: %w", err)
	}
	if resp.Error {
		return nil, fmt.Errorf("open-meteo: %s", truncate(resp.Reason, 160))
	}
	if len(resp.Daily.Time) == 0 {
		return nil, fmt.Errorf("open-meteo: response contains no daily forecast")
	}

	locTZ := req.Location.Timezone
	if locTZ == "" || locTZ == "auto" {
		locTZ = resp.Timezone
	}
	loc := locationOrShanghai(locTZ)
	now := req.Now
	if now.IsZero() {
		now = time.Now()
	}

	out := &model.RawForecast{Attribution: a.item.Attribution, Days: make([]model.Day, 0, days)}
	n := len(resp.Daily.Time)
	if n > days {
		n = days
	}
	for i := 0; i < n; i++ {
		date := at(resp.Daily.Time, i)
		if date == "" {
			continue
		}
		pop := -1
		if p := at(resp.Daily.PrecipProb, i); p != nil {
			pop = clampInt(int(math.Round(*p)), 0, 100)
		}
		uv := -1.0
		if p := at(resp.Daily.UVIndex, i); p != nil {
			uv = math.Max(0, roundTemp(*p))
		}
		precip := 0.0
		if p := at(resp.Daily.PrecipSum, i); p != nil {
			precip = roundTemp(math.Max(0, *p))
		}
		wind := 0.0
		if p := at(resp.Daily.WindSpeed, i); p != nil {
			wind = roundTemp(math.Max(0, *p))
		}
		dir := 0.0
		if p := at(resp.Daily.WindDirection, i); p != nil {
			dir = *p
		}
		out.Days = append(out.Days, model.Day{
			Date:         date,
			WeatherCode:  at(resp.Daily.WeatherCode, i),
			TempMaxC:     roundTemp(at(resp.Daily.TempMax, i)),
			TempMinC:     roundTemp(at(resp.Daily.TempMin, i)),
			PrecipProb:   pop,
			PrecipMm:     precip,
			WindSpeedKmh: wind,
			WindDirDeg:   int(math.Round(dir)) % 360,
			UVIndex:      uv,
			Sunrise:      toRFC3339In(at(resp.Daily.Sunrise, i), loc),
			Sunset:       toRFC3339In(at(resp.Daily.Sunset, i), loc),
		})
	}
	if len(out.Days) == 0 {
		return nil, fmt.Errorf("open-meteo: response contains no usable forecast days")
	}

	if resp.Current.Time != "" {
		obs := resp.Current.Time
		if t, err := time.ParseInLocation("2006-01-02T15:04", obs, loc); err == nil {
			obs = t.Format(time.RFC3339)
		}
		out.Current = &model.Current{
			TempC:        roundTemp(resp.Current.Temperature),
			FeelsLikeC:   roundTemp(resp.Current.Apparent),
			Humidity:     clampInt(int(math.Round(resp.Current.Humidity)), 0, 100),
			PressureHpa:  roundTemp(resp.Current.Pressure),
			WeatherCode:  resp.Current.WeatherCode,
			IsDay:        resp.Current.IsDay == 1,
			WindSpeedKmh: roundTemp(math.Max(0, resp.Current.WindSpeed)),
			WindDirDeg:   int(math.Round(resp.Current.WindDirection)) % 360,
			PrecipMm:     roundTemp(math.Max(0, resp.Current.Precipitation)),
			ObservedAt:   obs,
			Sunrise:      out.Days[0].Sunrise,
			Sunset:       out.Days[0].Sunset,
		}
	}
	return out, nil
}

var _ Adapter = (*OpenMeteoAdapter)(nil)
