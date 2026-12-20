package weather

import (
	"context"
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

// QWeatherAdapter talks to QWeather (和风天气) v7 REST endpoints. It needs an
// API key and the account-specific API Host.
type QWeatherAdapter struct {
	base
	apiKey  string
	apiHost string
	client  *http.Client
	ua      string
}

// NewQWeather builds the QWeather adapter.
func NewQWeather(cfg config.Config, client *http.Client) *QWeatherAdapter {
	host := strings.TrimRight(strings.TrimSpace(cfg.QWeatherAPIHost), "/")
	if host != "" && !strings.HasPrefix(host, "http://") && !strings.HasPrefix(host, "https://") {
		host = "https://" + host
	}
	configured := cfg.QWeatherAPIKey != "" && host != ""
	return &QWeatherAdapter{
		base: newBase(
			"qweather", "和风天气", "QWeather",
			"国内中文天气描述，7 天逐日预报＋实况；需要 API Key 与和风天气控制台中的专属 API Host。",
			"https://www.qweather.com/",
			"天气数据由和风天气 QWeather 提供",
			"填写 API Key 与 API Host 后启用",
			true, configured, false, 7,
			[]string{"current", "daily", "wind", "uv_index", "sunrise_sunset"},
		),
		apiKey:  cfg.QWeatherAPIKey,
		apiHost: host,
		client:  client,
		ua:      cfg.UserAgent,
	}
}

type qwDailyResponse struct {
	Code       string `json:"code"`
	UpdateTime string `json:"updateTime"`
	Daily      []struct {
		FxDate       string `json:"fxDate"`
		Sunrise      string `json:"sunrise"`
		Sunset       string `json:"sunset"`
		TempMax      string `json:"tempMax"`
		TempMin      string `json:"tempMin"`
		IconDay      string `json:"iconDay"`
		TextDay      string `json:"textDay"`
		TextNight    string `json:"textNight"`
		Wind360Day   string `json:"wind360Day"`
		WindDirDay   string `json:"windDirDay"`
		WindScaleDay string `json:"windScaleDay"`
		WindSpeedDay string `json:"windSpeedDay"`
		Humidity     string `json:"humidity"`
		Precip       string `json:"precip"`
		Pressure     string `json:"pressure"`
		UVIndex      string `json:"uvIndex"`
	} `json:"daily"`
}

type qwNowResponse struct {
	Code string `json:"code"`
	Now  struct {
		ObsTime   string `json:"obsTime"`
		Temp      string `json:"temp"`
		FeelsLike string `json:"feelsLike"`
		Icon      string `json:"icon"`
		Text      string `json:"text"`
		Wind360   string `json:"wind360"`
		WindDir   string `json:"windDir"`
		WindScale string `json:"windScale"`
		WindSpeed string `json:"windSpeed"`
		Humidity  string `json:"humidity"`
		Precip    string `json:"precip"`
		Pressure  string `json:"pressure"`
		Vis       string `json:"vis"`
	} `json:"now"`
}

// Fetch retrieves the 7-day forecast and current conditions. A failure of the
// "now" endpoint is tolerated as long as the daily forecast is available.
func (a *QWeatherAdapter) Fetch(ctx context.Context, req model.ForecastRequest) (*model.RawForecast, error) {
	if a.apiKey == "" || a.apiHost == "" {
		return nil, fmt.Errorf("qweather: API key or API host is not configured")
	}
	loc := locationOrShanghai(req.Location.Timezone)
	location := fmt.Sprintf("%.4f,%.4f", req.Location.Longitude, req.Location.Latitude)
	headers := map[string]string{"X-QW-Api-Key": a.apiKey}
	q := url.Values{}
	q.Set("location", location)
	q.Set("key", a.apiKey)

	var dailyResp qwDailyResponse
	if err := fetchJSON(ctx, a.client, joinURL(a.apiHost, "/v7/weather/7d", q), a.ua, headers, &dailyResp); err != nil {
		return nil, fmt.Errorf("qweather: %w", err)
	}
	if dailyResp.Code != "" && dailyResp.Code != "200" {
		return nil, fmt.Errorf("qweather: %s", qweatherCodeMessage(dailyResp.Code))
	}
	if len(dailyResp.Daily) == 0 {
		return nil, fmt.Errorf("qweather: response contains no daily forecast")
	}

	days := clampInt(req.Days, 1, 7)
	n := len(dailyResp.Daily)
	if n > days {
		n = days
	}
	out := &model.RawForecast{Attribution: a.item.Attribution, Days: make([]model.Day, 0, n)}
	for i := 0; i < n; i++ {
		d := dailyResp.Daily[i]
		if strings.TrimSpace(d.FxDate) == "" {
			continue
		}
		tmax, okMax := parseFloat(d.TempMax)
		tmin, okMin := parseFloat(d.TempMin)
		if !okMax || !okMin {
			continue
		}
		iconCode, _ := strconv.Atoi(strings.TrimSpace(d.IconDay))
		condition := strings.TrimSpace(d.TextDay)
		night := strings.TrimSpace(d.TextNight)
		if condition == "" {
			condition = WeatherLabel(qwIconToWMO(iconCode))
		}
		if night != "" && night != condition {
			condition += "转" + night
		}
		windSpeed, _ := parseFloat(d.WindSpeedDay)
		uv := -1.0
		if v, ok := parseFloat(d.UVIndex); ok {
			uv = math.Max(0, roundTemp(v))
		}
		humidity := 0
		if v, ok := parseFloat(d.Humidity); ok {
			humidity = clampInt(int(math.Round(v)), 0, 100)
		}
		out.Days = append(out.Days, model.Day{
			Date:         d.FxDate,
			WeatherCode:  qwIconToWMO(iconCode),
			Condition:    condition,
			TempMaxC:     roundTemp(tmax),
			TempMinC:     roundTemp(tmin),
			PrecipProb:   -1, // QWeather 7d does not expose probability of precipitation
			PrecipMm:     roundTemp(max0(mustParseFloat(d.Precip))),
			WindSpeedKmh: roundTemp(max0(windSpeed)),
			WindDirDeg:   atoiDefault(d.Wind360Day, 0),
			WindDir:      strings.TrimSpace(d.WindDirDay),
			WindScale:    strings.TrimSpace(d.WindScaleDay),
			UVIndex:      uv,
			Sunrise:      combineDateTime(d.FxDate, d.Sunrise, loc),
			Sunset:       combineDateTime(d.FxDate, d.Sunset, loc),
			Humidity:     humidity,
		})
	}
	if len(out.Days) == 0 {
		return nil, fmt.Errorf("qweather: response contains no usable forecast days")
	}

	var nowResp qwNowResponse
	nowQ := url.Values{}
	nowQ.Set("location", location)
	nowQ.Set("key", a.apiKey)
	if err := fetchJSON(ctx, a.client, joinURL(a.apiHost, "/v7/weather/now", nowQ), a.ua, headers, &nowResp); err == nil && (nowResp.Code == "" || nowResp.Code == "200") {
		nw := nowResp.Now
		if nw.Temp != "" {
			temp, _ := parseFloat(nw.Temp)
			feels, ok := parseFloat(nw.FeelsLike)
			if !ok {
				feels = temp
			}
			wind, _ := parseFloat(nw.WindSpeed)
			precip, _ := parseFloat(nw.Precip)
			pressure, _ := parseFloat(nw.Pressure)
			vis, _ := parseFloat(nw.Vis)
			humidity, _ := parseFloat(nw.Humidity)
			iconCode, _ := strconv.Atoi(strings.TrimSpace(nw.Icon))
			obsTime := normalizeRFC3339(nw.ObsTime, loc)
			day0 := out.Days[0]
			isDay := iconCode < 150 || iconCode > 153
			if obsTime != "" {
				if t, err := time.Parse(time.RFC3339, obsTime); err == nil {
					isDay = withinDaylight(t, day0.Sunrise, day0.Sunset, loc)
				}
			}
			out.Current = &model.Current{
				TempC:        roundTemp(temp),
				FeelsLikeC:   roundTemp(feels),
				Humidity:     clampInt(int(math.Round(humidity)), 0, 100),
				PressureHpa:  roundTemp(pressure),
				VisibilityKm: roundTemp(vis),
				WeatherCode:  qwIconToWMO(iconCode),
				Condition:    strings.TrimSpace(nw.Text),
				IsDay:        isDay,
				WindSpeedKmh: roundTemp(max0(wind)),
				WindDirDeg:   atoiDefault(nw.Wind360, 0),
				WindDir:      strings.TrimSpace(nw.WindDir),
				WindScale:    strings.TrimSpace(nw.WindScale),
				PrecipMm:     roundTemp(max0(precip)),
				ObservedAt:   obsTime,
				Sunrise:      day0.Sunrise,
				Sunset:       day0.Sunset,
			}
		}
	}
	return out, nil
}

func withinDaylight(t time.Time, sunrise, sunset string, loc *time.Location) bool {
	rise, err1 := time.Parse(time.RFC3339, sunrise)
	set, err2 := time.Parse(time.RFC3339, sunset)
	if err1 != nil || err2 != nil {
		h := t.In(loc).Hour()
		return h >= 6 && h < 18
	}
	return !t.Before(rise) && t.Before(set)
}

func mustParseFloat(s string) float64 {
	v, _ := parseFloat(s)
	return v
}

func max0(v float64) float64 {
	if v < 0 {
		return 0
	}
	return v
}

func qweatherCodeMessage(code string) string {
	switch code {
	case "204":
		return "该地区暂无数据（code 204）"
	case "400":
		return "请求参数错误（code 400）"
	case "401":
		return "认证失败，请检查 QWEATHER_API_KEY（code 401）"
	case "402":
		return "请求超出配额或余额不足（code 402）"
	case "403":
		return "无访问权限，请检查 QWEATHER_API_HOST 是否与 Key 匹配（code 403）"
	case "404":
		return "查询的位置或接口不存在（code 404）"
	case "429":
		return "请求过于频繁，超出限额（code 429）"
	case "500":
		return "和风天气服务端错误（code 500）"
	default:
		return "上游返回错误代码 " + code
	}
}

// qwIconToWMO maps QWeather icon codes to WMO codes.
func qwIconToWMO(icon int) int {
	switch {
	case icon == 100 || icon == 150:
		return 0
	case icon == 101 || icon == 102 || icon == 103 || icon == 151 || icon == 152 || icon == 153:
		return 1
	case icon == 104:
		return 3
	case icon == 300:
		return 80
	case icon == 301:
		return 81
	case icon == 302 || icon == 303:
		return 95
	case icon == 304:
		return 96
	case icon == 305 || icon == 314:
		return 61
	case icon == 306 || icon == 315:
		return 63
	case icon == 307 || icon == 316 || icon == 317 || icon == 318:
		return 65
	case icon == 308 || icon == 310 || icon == 311 || icon == 312:
		return 82
	case icon == 309:
		return 53
	case icon == 313:
		return 66
	case icon == 399:
		return 63
	case icon >= 400 && icon <= 499:
		switch icon {
		case 400, 408:
			return 71
		case 401, 409, 499:
			return 73
		case 402, 403, 410:
			return 75
		case 404, 405, 406:
			return 66
		case 407:
			return 85
		default:
			return 73
		}
	case icon >= 500 && icon <= 515:
		return 45
	case icon == 900:
		return 0
	case icon == 901:
		return 75
	default:
		return 2
	}
}

var _ Adapter = (*QWeatherAdapter)(nil)
