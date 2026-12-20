package weather

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"weather-bigscreen/internal/config"
	"weather-bigscreen/internal/model"
)

func testRequest(t *testing.T, days int) model.ForecastRequest {
	t.Helper()
	return model.ForecastRequest{
		Location: wenzhouLocation(),
		Days:     days,
		Now:      time.Date(2026, 12, 20, 15, 30, 0, 0, shanghai(t)),
	}
}

func TestOpenMeteoAdapterParsesForecast(t *testing.T) {
	var mu sync.Mutex
	var gotQuery map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/forecast" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		gotQuery = map[string]string{
			"latitude": r.URL.Query().Get("latitude"), "longitude": r.URL.Query().Get("longitude"),
			"timezone": r.URL.Query().Get("timezone"), "forecast_days": r.URL.Query().Get("forecast_days"),
			"wind_speed_unit": r.URL.Query().Get("wind_speed_unit"), "daily": r.URL.Query().Get("daily"),
			"apikey": r.URL.Query().Get("apikey"),
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{
		  "latitude":28.0,"longitude":120.7,"timezone":"Asia/Shanghai",
		  "current":{"time":"2026-12-20T15:45","temperature_2m":7.7,"relative_humidity_2m":53,"apparent_temperature":3.2,"weather_code":0,"is_day":1,"wind_speed_10m":15.0,"wind_direction_10m":328,"precipitation":0.0,"surface_pressure":1021.5},
		  "daily":{
		    "time":["2026-12-20","2026-12-21","2026-12-22"],
		    "weather_code":[61,2,0],
		    "temperature_2m_max":[9.1,10.0,14.2],
		    "temperature_2m_min":[1.6,-0.7,3.0],
		    "precipitation_probability_max":[100,null,0],
		    "precipitation_sum":[0.0,0.0,0.0],
		    "wind_speed_10m_max":[18.2,10.3,7.1],
		    "wind_direction_10m_dominant":[321,27,323],
		    "uv_index_max":[4.3,null,3.2],
		    "sunrise":["2026-12-20T06:43","2026-12-21T06:44","2026-12-22T06:44"],
		    "sunset":["2026-12-20T17:05","2026-12-21T17:06","2026-12-22T17:06"]
		  }
		}`)
	}))
	defer srv.Close()

	cfg := config.Config{OpenMeteoBaseURL: srv.URL, OpenMeteoAPIKey: "om-key", UserAgent: "test-agent"}
	a := NewOpenMeteo(cfg, srv.Client())
	raw, err := a.Fetch(context.Background(), testRequest(t, 3))
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(raw.Days) != 3 {
		t.Fatalf("days = %d, want 3", len(raw.Days))
	}
	d0 := raw.Days[0]
	if d0.Date != "2026-12-20" || d0.WeatherCode != 61 || d0.TempMaxC != 9.1 || d0.TempMinC != 1.6 || d0.PrecipProb != 100 || d0.UVIndex != 4.3 {
		t.Errorf("day0 wrong: %+v", d0)
	}
	if d0.WindSpeedKmh != 18.2 || d0.WindDirDeg != 321 {
		t.Errorf("day0 wind wrong: %+v", d0)
	}
	if d0.Sunrise != "2026-12-20T06:43:00+08:00" || d0.Sunset != "2026-12-20T17:05:00+08:00" {
		t.Errorf("day0 sunrise/sunset wrong: %q %q", d0.Sunrise, d0.Sunset)
	}
	if raw.Days[1].PrecipProb != -1 || raw.Days[1].UVIndex != -1 {
		t.Errorf("null values must become -1: %+v", raw.Days[1])
	}
	c := raw.Current
	if c == nil || c.TempC != 7.7 || c.FeelsLikeC != 3.2 || c.Humidity != 53 || c.WeatherCode != 0 || !c.IsDay || c.WindSpeedKmh != 15 || c.WindDirDeg != 328 {
		t.Errorf("current wrong: %+v", c)
	}
	if c.ObservedAt != "2026-12-20T15:45:00+08:00" || c.Sunrise != d0.Sunrise {
		t.Errorf("current timestamps wrong: %+v", c)
	}
	mu.Lock()
	query := gotQuery
	mu.Unlock()
	if query["latitude"] != "27.9939" || query["longitude"] != "120.6994" || query["timezone"] != "Asia/Shanghai" || query["forecast_days"] != "3" || query["wind_speed_unit"] != "kmh" || query["apikey"] != "om-key" {
		t.Errorf("query wrong: %+v", query)
	}
	if !strings.Contains(query["daily"], "precipitation_probability_max") || !strings.Contains(query["daily"], "uv_index_max") {
		t.Errorf("daily fields missing: %q", query["daily"])
	}

	// Requesting fewer days than the payload returns must slice.
	raw, err = a.Fetch(context.Background(), testRequest(t, 2))
	if err != nil || len(raw.Days) != 2 {
		t.Errorf("slice fetch: len=%d err=%v", len(raw.Days), err)
	}
}

func TestOpenMeteoAdapterErrorsDoNotLeakKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":true,"reason":"upstream exploded"}`, http.StatusInternalServerError)
	}))
	defer srv.Close()
	a := NewOpenMeteo(config.Config{OpenMeteoBaseURL: srv.URL, OpenMeteoAPIKey: "top-secret-om-key", UserAgent: "test"}, srv.Client())
	_, err := a.Fetch(context.Background(), testRequest(t, 7))
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "HTTP 500") {
		t.Errorf("error should mention status: %v", err)
	}
	if strings.Contains(err.Error(), "top-secret-om-key") {
		t.Errorf("error leaked API key: %v", err)
	}

	// 200 with error=true and no daily data.
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"error":true,"reason":"Latitude must be in range"}`)
	}))
	defer srv2.Close()
	a2 := NewOpenMeteo(config.Config{OpenMeteoBaseURL: srv2.URL, UserAgent: "test"}, srv2.Client())
	if _, err := a2.Fetch(context.Background(), testRequest(t, 7)); err == nil || !strings.Contains(err.Error(), "Latitude") {
		t.Errorf("expected reason in error, got %v", err)
	}
}

func TestOpenWeatherAdapterParsesOneCall(t *testing.T) {
	loc := shanghai(t)
	base := time.Date(2026, 12, 20, 12, 0, 0, 0, loc)
	var gotQuery map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/onecall" {
			http.NotFound(w, r)
			return
		}
		gotQuery = map[string]string{
			"appid": r.URL.Query().Get("appid"), "units": r.URL.Query().Get("units"),
			"lang": r.URL.Query().Get("lang"), "exclude": r.URL.Query().Get("exclude"),
			"lat": r.URL.Query().Get("lat"), "lon": r.URL.Query().Get("lon"),
		}
		type weather struct {
			ID          int    `json:"id"`
			Main        string `json:"main"`
			Description string `json:"description"`
			Icon        string `json:"icon"`
		}
		type daily struct {
			DT        int64              `json:"dt"`
			Sunrise   int64              `json:"sunrise"`
			Sunset    int64              `json:"sunset"`
			Temp      map[string]float64 `json:"temp"`
			Humidity  float64            `json:"humidity"`
			WindSpeed float64            `json:"wind_speed"`
			WindDeg   float64            `json:"wind_deg"`
			Pop       float64            `json:"pop"`
			UVI       float64            `json:"uvi"`
			Rain      any                `json:"rain,omitempty"`
			Weather   []weather          `json:"weather"`
		}
		ids := []int{501, 800, 801, 802, 803, 804, 600, 202}
		descs := []string{"中雨", "晴", "少云", "多云", "阴", "阴", "小雪", "雷阵雨"}
		dailyList := make([]daily, 0, len(ids))
		for i := range ids {
			dt := base.AddDate(0, 0, i)
			item := daily{
				DT: dt.Unix(), Sunrise: dt.Add(-5 * time.Hour).Unix(), Sunset: dt.Add(5 * time.Hour).Unix(),
				Temp: map[string]float64{"min": 2 + float64(i), "max": 10 + float64(i)}, Humidity: 60,
				WindSpeed: 5, WindDeg: 315, Pop: 0.8, UVI: 3.5,
				Weather: []weather{{ID: ids[i], Description: descs[i]}},
			}
			if i == 0 {
				item.Rain = 12.5
			}
			if i == 1 {
				item.Rain = map[string]float64{"1h": 1.2}
			}
			dailyList = append(dailyList, item)
		}
		payload := map[string]any{
			"timezone": "Asia/Shanghai",
			"current": map[string]any{
				"dt": base.Add(3 * time.Hour).Unix(), "sunrise": base.Add(-5 * time.Hour).Unix(), "sunset": base.Add(5 * time.Hour).Unix(),
				"temp": 8.5, "feels_like": 6.1, "pressure": 1020, "humidity": 64, "visibility": 16000,
				"wind_speed": 5.0, "wind_deg": 320, "rain": map[string]float64{"1h": 0.4},
				"weather": []weather{{ID: 500, Description: "小雨"}},
			},
			"daily": dailyList,
			"alerts": []map[string]any{{
				"sender_name": "Wenzhou Meteorological Observatory", "event": "大风预警", "start": base.Unix(), "end": base.Unix() + 3600,
				"description": "沿海海面阵风 7-9 级。\n请注意防范。", "tags": []string{"Extreme"},
			}},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(payload)
	}))
	defer srv.Close()

	a := NewOpenWeather(config.Config{OpenWeatherAPIKey: "owm-key", OpenWeatherBaseURL: srv.URL, UserAgent: "test"}, srv.Client())
	raw, err := a.Fetch(context.Background(), testRequest(t, 7))
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(raw.Days) != 7 {
		t.Fatalf("days = %d, want 7 (payload has 8)", len(raw.Days))
	}
	d0 := raw.Days[0]
	if d0.Date != "2026-12-20" || d0.WeatherCode != 63 || d0.Condition != "中雨" || d0.TempMaxC != 10 || d0.TempMinC != 2 {
		t.Errorf("day0 wrong: %+v", d0)
	}
	if d0.PrecipProb != 80 || d0.PrecipMm != 12.5 || d0.WindSpeedKmh != 18 || d0.UVIndex != 3.5 {
		t.Errorf("day0 conversions wrong: %+v", d0)
	}
	if raw.Days[1].PrecipMm != 1.2 || raw.Days[1].WeatherCode != 0 {
		t.Errorf("day1 rain object parse / clear code wrong: %+v", raw.Days[1])
	}
	if raw.Days[6].WeatherCode != 71 {
		t.Errorf("snow code mapping = %d, want 71", raw.Days[6].WeatherCode)
	}
	c := raw.Current
	if c == nil || c.TempC != 8.5 || c.FeelsLikeC != 6.1 || c.VisibilityKm != 16 || c.WindSpeedKmh != 18 || c.WindDirDeg != 320 || c.PrecipMm != 0.4 || !c.IsDay {
		t.Errorf("current wrong: %+v", c)
	}
	if c.WeatherCode != 61 || c.Condition != "小雨" {
		t.Errorf("current weather wrong: %+v", c)
	}
	if len(raw.Alerts) != 1 || raw.Alerts[0].Level != "severe" || !raw.Alerts[0].Official || raw.Alerts[0].Title != "大风预警" {
		t.Errorf("alerts wrong: %+v", raw.Alerts)
	}
	if strings.Contains(raw.Alerts[0].Text, "\n") {
		t.Errorf("alert text should be single line: %q", raw.Alerts[0].Text)
	}
	if gotQuery["appid"] != "owm-key" || gotQuery["units"] != "metric" || gotQuery["lang"] != "zh_cn" || gotQuery["exclude"] != "minutely,hourly" || gotQuery["lat"] != "27.9939" {
		t.Errorf("query wrong: %+v", gotQuery)
	}

	// Unconfigured adapter must fail locally without hitting the network.
	unconfigured := NewOpenWeather(config.Config{OpenWeatherBaseURL: srv.URL}, srv.Client())
	if unconfigured.Item().Configured {
		t.Error("adapter without API key must not be configured")
	}
	if _, err := unconfigured.Fetch(context.Background(), testRequest(t, 7)); err == nil {
		t.Error("expected unconfigured fetch error")
	}
}

func TestOpenWeatherAdapterErrorsDoNotLeakKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"cod":401,"message":"Invalid API key"}`, http.StatusUnauthorized)
	}))
	defer srv.Close()
	a := NewOpenWeather(config.Config{OpenWeatherAPIKey: "owm-super-secret", OpenWeatherBaseURL: srv.URL, UserAgent: "test"}, srv.Client())
	_, err := a.Fetch(context.Background(), testRequest(t, 7))
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), "owm-super-secret") {
		t.Errorf("error leaked API key: %v", err)
	}
	if !strings.Contains(err.Error(), "HTTP 401") {
		t.Errorf("error should mention HTTP 401: %v", err)
	}
}

func TestQWeatherAdapterParsesDailyAndNow(t *testing.T) {
	var mu sync.Mutex
	var gotKeyHeader, gotLocation, gotQueryKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotKeyHeader = r.Header.Get("X-QW-Api-Key")
		gotLocation = r.URL.Query().Get("location")
		gotQueryKey = r.URL.Query().Get("key")
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v7/weather/7d":
			fmt.Fprint(w, `{
			  "code":"200","updateTime":"2026-12-20T15:35+08:00",
			  "daily":[
			    {"fxDate":"2026-12-20","sunrise":"06:44","sunset":"17:05","tempMax":"9","tempMin":"2","iconDay":"101","textDay":"多云","textNight":"晴","wind360Day":"315","windDirDay":"西北风","windScaleDay":"3-4","windSpeedDay":"18","humidity":"55","precip":"0.0","pressure":"1020","uvIndex":"3"},
			    {"fxDate":"2026-12-21","sunrise":"06:44","sunset":"17:06","tempMax":"11","tempMin":"3","iconDay":"100","textDay":"晴","textNight":"晴","wind360Day":"45","windDirDay":"东北风","windScaleDay":"1-2","windSpeedDay":"9","humidity":"50","precip":"0.0","pressure":"1021","uvIndex":"4"},
			    {"fxDate":"2026-12-22","sunrise":"06:45","sunset":"17:06","tempMax":"15","tempMin":"6","iconDay":"302","textDay":"雷阵雨","textNight":"小雨","wind360Day":"180","windDirDay":"南风","windScaleDay":"2","windSpeedDay":"11","humidity":"70","precip":"3.2","pressure":"1016","uvIndex":"2"},
			    {"fxDate":"2026-12-23","sunrise":"06:45","sunset":"17:07","tempMax":"17","tempMin":"9","iconDay":"305","textDay":"小雨","textNight":"多云","wind360Day":"90","windDirDay":"东风","windScaleDay":"2","windSpeedDay":"10","humidity":"75","precip":"1.0","pressure":"1015","uvIndex":"2"}
			  ]
			}`)
		case "/v7/weather/now":
			fmt.Fprint(w, `{"code":"200","now":{"obsTime":"2026-12-20T15:40+08:00","temp":"8","feelsLike":"6","icon":"100","text":"晴","wind360":"320","windDir":"西北风","windScale":"3","windSpeed":"15","humidity":"50","precip":"0.0","pressure":"1020","vis":"20"}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	a := NewQWeather(config.Config{QWeatherAPIKey: "qw-key", QWeatherAPIHost: srv.URL, UserAgent: "test"}, srv.Client())
	if !a.Item().Configured {
		t.Fatal("qweather adapter should be configured")
	}
	raw, err := a.Fetch(context.Background(), testRequest(t, 7))
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(raw.Days) != 4 {
		t.Fatalf("days = %d, want 4", len(raw.Days))
	}
	d0 := raw.Days[0]
	if d0.Date != "2026-12-20" || d0.Condition != "多云转晴" || d0.WeatherCode != 1 || d0.TempMaxC != 9 || d0.TempMinC != 2 {
		t.Errorf("day0 wrong: %+v", d0)
	}
	if d0.PrecipProb != -1 || d0.PrecipMm != 0 || d0.WindDir != "西北风" || d0.WindScale != "3-4" || d0.WindDirDeg != 315 || d0.WindSpeedKmh != 18 {
		t.Errorf("day0 wind/prob wrong: %+v", d0)
	}
	if d0.UVIndex != 3 || d0.Humidity != 55 || d0.Sunrise != "2026-12-20T06:44:00+08:00" || d0.Sunset != "2026-12-20T17:05:00+08:00" {
		t.Errorf("day0 uv/sun wrong: %+v", d0)
	}
	if raw.Days[1].Condition != "晴" {
		t.Errorf("same day/night text should not add 转: %q", raw.Days[1].Condition)
	}
	if raw.Days[2].Condition != "雷阵雨转小雨" || raw.Days[2].WeatherCode != 95 || raw.Days[2].PrecipMm != 3.2 {
		t.Errorf("day2 wrong: %+v", raw.Days[2])
	}
	c := raw.Current
	if c == nil || c.TempC != 8 || c.FeelsLikeC != 6 || c.Condition != "晴" || c.WeatherCode != 0 || !c.IsDay || c.WindDir != "西北风" || c.WindScale != "3" || c.VisibilityKm != 20 || c.ObservedAt != "2026-12-20T15:40:00+08:00" {
		t.Errorf("current wrong: %+v", c)
	}
	if c.Sunrise != d0.Sunrise || c.Sunset != d0.Sunset {
		t.Errorf("current sun times wrong: %+v", c)
	}
	mu.Lock()
	if gotKeyHeader != "qw-key" || gotQueryKey != "qw-key" || gotLocation != "120.6994,27.9939" {
		t.Errorf("qweather request wrong: header=%q key=%q location=%q", gotKeyHeader, gotQueryKey, gotLocation)
	}
	mu.Unlock()

	// The current-conditions endpoint failing must not discard the daily forecast.
	srvNowFail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v7/weather/7d" {
			fmt.Fprint(w, `{"code":"200","daily":[{"fxDate":"2026-12-20","tempMax":"9","tempMin":"2","iconDay":"100","textDay":"晴","textNight":"晴"}]}`)
			return
		}
		http.Error(w, "now endpoint down", http.StatusInternalServerError)
	}))
	defer srvNowFail.Close()
	a2 := NewQWeather(config.Config{QWeatherAPIKey: "k", QWeatherAPIHost: srvNowFail.URL, UserAgent: "test"}, srvNowFail.Client())
	raw2, err := a2.Fetch(context.Background(), testRequest(t, 7))
	if err != nil || len(raw2.Days) != 1 || raw2.Current != nil {
		t.Errorf("now failure should be tolerated: err=%v days=%d current=%+v", err, len(raw2.Days), raw2.Current)
	}

	// Upstream error code mapped to a readable message, without leaking the key.
	srvErr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"code":"401"}`)
	}))
	defer srvErr.Close()
	a3 := NewQWeather(config.Config{QWeatherAPIKey: "qw-secret-key", QWeatherAPIHost: srvErr.URL, UserAgent: "test"}, srvErr.Client())
	_, err = a3.Fetch(context.Background(), testRequest(t, 7))
	if err == nil || !strings.Contains(err.Error(), "认证失败") {
		t.Errorf("expected auth error, got %v", err)
	}
	if strings.Contains(err.Error(), "qw-secret-key") {
		t.Errorf("error leaked API key: %v", err)
	}
}
