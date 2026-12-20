package weather

import (
	"context"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand"
	"time"

	"weather-bigscreen/internal/model"
)

// MockAdapter produces deterministic, season-aware demo data without touching
// the network. It is never picked automatically unless listed in the fallback
// chain, and the UI always labels it as demo data.
type MockAdapter struct {
	base
}

// NewMock builds the offline demo adapter.
func NewMock() *MockAdapter {
	return &MockAdapter{
		base: newBase(
			"mock", "演示数据（离线）", "内置算法",
			"离线演示适配器：按城市纬度、季节与日期生成确定性的 7 天数据，不访问外网，适合断网演示与界面调试。",
			"",
			"演示数据 · 由内置算法按城市与季节生成，不代表真实天气预报",
			"", false, true, true, 7,
			[]string{"current", "daily", "precipitation_probability", "uv_index", "wind", "sunrise_sunset"},
		),
	}
}

type mockScenario struct {
	name    string
	codes   [7]int
	pop     [7]int
	anomaly [7]float64
	diurnal [7]float64
	wind    [7]float64
	windDir [7]int
}

var mockScenarios = []mockScenario{
	{
		codes:   [7]int{61, 2, 1, 3, 63, 61, 0},
		pop:     [7]int{70, 10, 5, 25, 85, 60, 5},
		anomaly: [7]float64{-3.8, -3.2, -1.6, 0.8, 3.4, -0.2, -6.0},
		diurnal: [7]float64{8, 9, 9, 8, 6, 8, 9},
		wind:    [7]float64{15, 11, 9, 8, 13, 18, 14},
		windDir: [7]int{320, 30, 315, 45, 20, 325, 330},
	},
	{
		codes:   [7]int{1, 1, 2, 2, 3, 51, 61},
		pop:     [7]int{5, 5, 10, 15, 30, 55, 65},
		anomaly: [7]float64{-1, 0, 1, 2, 3, 1.5, 0.2},
		diurnal: [7]float64{8, 9, 9, 8, 7, 6, 6},
		wind:    [7]float64{8, 7, 6, 8, 10, 12, 13},
		windDir: [7]int{45, 90, 135, 180, 225, 270, 315},
	},
	{
		codes:   [7]int{3, 61, 63, 71, 2, 1, 0},
		pop:     [7]int{30, 75, 85, 70, 20, 5, 5},
		anomaly: [7]float64{2, 1, -2, -5, -6, -4, -3},
		diurnal: [7]float64{6, 5, 5, 6, 7, 9, 10},
		wind:    [7]float64{10, 15, 20, 22, 18, 12, 8},
		windDir: [7]int{180, 225, 315, 330, 320, 315, 45},
	},
	{
		codes:   [7]int{0, 1, 1, 2, 1, 0, 0},
		pop:     [7]int{0, 5, 5, 10, 5, 0, 0},
		anomaly: [7]float64{-2, -1, 0, 0.5, 0, -1, -2},
		diurnal: [7]float64{9, 10, 9, 8, 9, 10, 9},
		wind:    [7]float64{10, 8, 7, 6, 8, 10, 9},
		windDir: [7]int{315, 320, 45, 90, 315, 330, 315},
	},
}

// Fetch generates the demo forecast.
func (a *MockAdapter) Fetch(_ context.Context, req model.ForecastRequest) (*model.RawForecast, error) {
	loc := locationOrShanghai(req.Location.Timezone)
	now := req.Now
	if now.IsZero() {
		now = time.Now()
	}
	nowLocal := now.In(loc)
	days := clampInt(req.Days, 1, 7)

	h := fnv.New32a()
	fmt.Fprintf(h, "%s|%d|%d", req.Location.ID, nowLocal.Year(), nowLocal.YearDay()/7)
	seed := h.Sum32()
	rng := rand.New(rand.NewSource(int64(seed)))
	sc := mockScenarios[int(seed)%len(mockScenarios)]

	out := &model.RawForecast{Attribution: a.item.Attribution, Days: make([]model.Day, 0, days)}
	for i := 0; i < days; i++ {
		date := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day()+i, 12, 0, 0, 0, loc)
		mean := seasonalMean(req.Location.Latitude, date.YearDay())
		code := sc.codes[i]
		if mean > 10 && isSnowCode(code) {
			code = snowToRain(code)
		}
		anomaly := sc.anomaly[i] + (rng.Float64()-0.5)*0.8
		dayMean := mean + anomaly
		diurnal := sc.diurnal[i] + (rng.Float64()-0.5)*1.0
		hi := roundTemp(dayMean + diurnal/2)
		lo := roundTemp(dayMean - diurnal/2)
		pop := sc.pop[i]
		if pop > 0 {
			pop = clampInt(pop+int(math.Round((rng.Float64()-0.5)*10)), 0, 100)
		}
		wind := roundTemp(sc.wind[i] * (0.85 + rng.Float64()*0.3))
		dir := (sc.windDir[i] + int(math.Round((rng.Float64()-0.5)*30)) + 360) % 360
		precip := 0.0
		if pop >= 40 {
			precip = roundTemp(float64(pop) / 100 * (1.5 + rng.Float64()*6))
		}
		uv := mockUV(req.Location.Latitude, date.YearDay(), code)
		sunrise, sunset := solarTimes(req.Location.Latitude, date, loc)
		out.Days = append(out.Days, model.Day{
			Date:         date.Format("2006-01-02"),
			WeatherCode:  code,
			TempMaxC:     hi,
			TempMinC:     lo,
			PrecipProb:   pop,
			PrecipMm:     precip,
			WindSpeedKmh: wind,
			WindDirDeg:   dir,
			UVIndex:      uv,
			Sunrise:      sunrise,
			Sunset:       sunset,
			Humidity:     clampInt(55+pop/4+int(rng.Float64()*12), 30, 96),
		})
	}
	if len(out.Days) == 0 {
		return nil, fmt.Errorf("mock: no days generated")
	}

	day0 := out.Days[0]
	hf := float64(nowLocal.Hour()) + float64(nowLocal.Minute())/60 + float64(nowLocal.Second())/3600
	frac := 0.5 + 0.5*math.Sin(2*math.Pi*(hf-9)/24)
	temp := roundTemp(day0.TempMinC + (day0.TempMaxC-day0.TempMinC)*frac)
	windKmh := roundTemp(sc.wind[0] * 0.9)
	feels := temp
	if temp <= 10 {
		feels = roundTemp(temp - math.Min(3, windKmh*0.08))
	} else if temp >= 28 && day0.Humidity > 60 {
		feels = roundTemp(temp + 1.5)
	}
	isDay := true
	if rise, err := time.Parse(time.RFC3339, day0.Sunrise); err == nil {
		if set, err := time.Parse(time.RFC3339, day0.Sunset); err == nil {
			isDay = !nowLocal.Before(rise) && nowLocal.Before(set)
		}
	}
	curPrecip := 0.0
	if IsPrecipCode(day0.WeatherCode) {
		curPrecip = roundTemp(0.5 + rng.Float64()*2)
	}
	out.Current = &model.Current{
		TempC:        temp,
		FeelsLikeC:   feels,
		Humidity:     clampInt(day0.Humidity+int(rng.Float64()*6)-3, 30, 98),
		PressureHpa:  roundTemp(1008 + rng.Float64()*14),
		VisibilityKm: roundTemp(8 + rng.Float64()*12),
		WeatherCode:  day0.WeatherCode,
		IsDay:        isDay,
		WindSpeedKmh: windKmh,
		WindDirDeg:   sc.windDir[0],
		PrecipMm:     curPrecip,
		ObservedAt:   nowLocal.Format(time.RFC3339),
		Sunrise:      day0.Sunrise,
		Sunset:       day0.Sunset,
	}
	return out, nil
}

// seasonalMean returns the climatological daily mean temperature for a
// latitude and day-of-year, including hemisphere-aware seasonality.
func seasonalMean(lat float64, doy int) float64 {
	a := math.Abs(lat)
	annual := 34 - 0.55*a
	amplitude := math.Max(2, 0.35*a-0.3)
	peak := 202.0
	if lat < 0 {
		peak += 182.6
	}
	return annual + amplitude*math.Cos(2*math.Pi*(float64(doy)-peak)/365.25)
}

func mockUV(lat float64, doy, code int) float64 {
	decl := 23.44 * math.Sin(2*math.Pi*(float64(284+doy)/365.0))
	elev := 90 - math.Abs(lat-decl)
	if elev <= 0 {
		return 0
	}
	clear := math.Min(12, 0.125*elev)
	factor := 1.0
	switch {
	case code == 0 || code == 1:
		factor = 1.0
	case code == 2:
		factor = 0.85
	case code == 3:
		factor = 0.65
	case code == 45 || code == 48:
		factor = 0.5
	case code >= 51 && code <= 57:
		factor = 0.5
	case code == 61 || code == 63 || code == 80:
		factor = 0.42
	case code == 65 || code == 81 || code == 82:
		factor = 0.32
	case code >= 71 && code <= 77:
		factor = 0.5
	case code >= 85 && code <= 86:
		factor = 0.45
	case code >= 95:
		factor = 0.35
	}
	return roundTemp(math.Max(0, clear*factor))
}

// solarTimes approximates local sunrise/sunset using the solar declination and
// hour angle. It intentionally ignores the equation of time and longitude
// correction, which is accurate enough for demo data.
func solarTimes(lat float64, date time.Time, loc *time.Location) (sunrise, sunset string) {
	doy := float64(date.YearDay())
	decl := 23.44 * math.Pi / 180 * math.Sin(2*math.Pi*(284+doy)/365)
	latRad := lat * math.Pi / 180
	cosH := -math.Tan(latRad) * math.Tan(decl)
	base := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, loc)
	if cosH <= -1 { // polar day
		return base.Format(time.RFC3339), base.Add(23*time.Hour + 59*time.Minute).Format(time.RFC3339)
	}
	if cosH >= 1 { // polar night
		return base.Add(10 * time.Hour).Format(time.RFC3339), base.Add(14 * time.Hour).Format(time.RFC3339)
	}
	halfDayHours := math.Acos(cosH) * 180 / math.Pi / 15
	riseMin := clampInt(int(math.Round((12-halfDayHours)*60)), 0, 1439)
	setMin := clampInt(int(math.Round((12+halfDayHours)*60)), 0, 1439)
	return base.Add(time.Duration(riseMin) * time.Minute).Format(time.RFC3339),
		base.Add(time.Duration(setMin) * time.Minute).Format(time.RFC3339)
}

func isSnowCode(code int) bool {
	return code == 71 || code == 73 || code == 75 || code == 77 || code == 85 || code == 86
}

func snowToRain(code int) int {
	switch code {
	case 71, 77:
		return 61
	case 73:
		return 63
	case 75:
		return 65
	case 85:
		return 80
	case 86:
		return 82
	default:
		return 61
	}
}

var _ Adapter = (*MockAdapter)(nil)
