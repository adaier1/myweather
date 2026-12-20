package weather

import (
	"context"
	"strings"
	"testing"
	"time"

	"weather-bigscreen/internal/model"
)

func shanghai(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatalf("load Asia/Shanghai: %v", err)
	}
	return loc
}

func wenzhouLocation() model.Location {
	return model.Location{ID: "wenzhou", Name: "温州", Province: "浙江", Country: "中国", Latitude: 27.9939, Longitude: 120.6994, Timezone: "Asia/Shanghai"}
}

func sampleRaw(loc *time.Location) *model.RawForecast {
	start := time.Date(2026, 12, 20, 12, 0, 0, 0, loc)
	days := []model.Day{
		{Date: start.Format("2006-01-02"), WeatherCode: 61, TempMaxC: 9, TempMinC: 1, PrecipProb: 70, PrecipMm: 6, WindSpeedKmh: 17, WindDirDeg: 320, UVIndex: 2.5},
		{Date: start.AddDate(0, 0, 1).Format("2006-01-02"), WeatherCode: 2, TempMaxC: 10, TempMinC: 2, PrecipProb: 10, PrecipMm: 0, WindSpeedKmh: 12, WindDirDeg: 45, UVIndex: 4.2},
		{Date: start.AddDate(0, 0, 2).Format("2006-01-02"), WeatherCode: 1, TempMaxC: 14, TempMinC: 5, PrecipProb: 0, PrecipMm: 0, WindSpeedKmh: 8, WindDirDeg: 315, UVIndex: 3.5},
		{Date: start.AddDate(0, 0, 3).Format("2006-01-02"), WeatherCode: 3, TempMaxC: 16, TempMinC: 9, PrecipProb: 30, PrecipMm: 0, WindSpeedKmh: 9, WindDirDeg: 30, UVIndex: 2.1},
		{Date: start.AddDate(0, 0, 4).Format("2006-01-02"), WeatherCode: 63, TempMaxC: 18, TempMinC: 12, PrecipProb: 85, PrecipMm: 28, WindSpeedKmh: 15, WindDirDeg: 20, UVIndex: 1.8},
		{Date: start.AddDate(0, 0, 5).Format("2006-01-02"), WeatherCode: 61, TempMaxC: 12, TempMinC: 4, PrecipProb: 60, PrecipMm: 4, WindSpeedKmh: 55, WindDirDeg: 325, UVIndex: 2.2},
		{Date: start.AddDate(0, 0, 6).Format("2006-01-02"), WeatherCode: 0, TempMaxC: 9, TempMinC: 0, PrecipProb: 0, PrecipMm: 0, WindSpeedKmh: 14, WindDirDeg: 330, UVIndex: 4.4},
	}
	return &model.RawForecast{
		Current: &model.Current{TempC: 8, FeelsLikeC: 5, Humidity: 60, WeatherCode: 61, IsDay: true, WindSpeedKmh: 15, WindDirDeg: 320},
		Days:    days,
	}
}

func TestWeatherLabelsAndIcons(t *testing.T) {
	cases := []struct {
		code  int
		label string
		icon  string
	}{
		{0, "晴", "sunny"},
		{2, "多云", "partly-cloudy"},
		{3, "阴", "cloudy"},
		{45, "雾", "fog"},
		{53, "毛毛雨", "drizzle"},
		{63, "中雨", "rain"},
		{65, "大雨", "heavy-rain"},
		{73, "中雪", "snow"},
		{95, "雷阵雨", "thunder"},
		{999, "多云", "cloudy"},
	}
	for _, tc := range cases {
		if got := WeatherLabel(tc.code); got != tc.label {
			t.Errorf("WeatherLabel(%d) = %q, want %q", tc.code, got, tc.label)
		}
		if got := WeatherIcon(tc.code, true); got != tc.icon {
			t.Errorf("WeatherIcon(%d, true) = %q, want %q", tc.code, got, tc.icon)
		}
	}
	if got := WeatherIcon(0, false); got != "clear-night" {
		t.Errorf("night clear icon = %q", got)
	}
	if got := WeatherIcon(1, false); got != "partly-cloudy-night" {
		t.Errorf("night partly cloudy icon = %q", got)
	}
}

func TestWindAndUVScales(t *testing.T) {
	dirs := map[int]string{0: "北风", 45: "东北风", 90: "东风", 135: "东南风", 180: "南风", 225: "西南风", 270: "西风", 315: "西北风", 350: "北风", -45: "西北风"}
	for deg, want := range dirs {
		if got := WindDirName(deg); got != want {
			t.Errorf("WindDirName(%d) = %q, want %q", deg, got, want)
		}
	}
	scales := []struct {
		kmh  float64
		want int
	}{{0, 0}, {5, 1}, {11, 2}, {19, 3}, {28, 4}, {38, 5}, {49, 6}, {61, 7}, {74, 8}, {88, 9}, {102, 10}, {117, 11}, {118, 12}}
	for _, tc := range scales {
		if got := BeaufortFromKmh(tc.kmh); got != tc.want {
			t.Errorf("BeaufortFromKmh(%v) = %d, want %d", tc.kmh, got, tc.want)
		}
	}
	if got := WindScaleLabel(17); got != "3级" {
		t.Errorf("WindScaleLabel(17) = %q", got)
	}
	uvCases := []struct {
		uv    float64
		level string
		key   string
	}{{-1, "暂无数据", "none"}, {0, "弱", "low"}, {2, "弱", "low"}, {3, "中", "mid"}, {5, "中", "mid"}, {6, "高", "high"}, {8, "强", "veryhigh"}, {11, "极", "extreme"}}
	for _, tc := range uvCases {
		if got := UVLevel(tc.uv); got != tc.level {
			t.Errorf("UVLevel(%v) = %q, want %q", tc.uv, got, tc.level)
		}
		if got := UVLevelKey(tc.uv); got != tc.key {
			t.Errorf("UVLevelKey(%v) = %q, want %q", tc.uv, got, tc.key)
		}
	}
}

func TestEnrichFillsEverythingAndBuildsSummary(t *testing.T) {
	loc := shanghai(t)
	now := time.Date(2026, 12, 20, 15, 30, 0, 0, loc)
	raw := sampleRaw(loc)
	summary := Enrich(wenzhouLocation(), raw, now)

	if raw.Current.Condition != "小雨" || raw.Current.Icon != "rain" {
		t.Fatalf("current enrich unexpected: %+v", raw.Current)
	}
	if raw.Current.Icon != "rain" || raw.Current.WindDir != "西北风" || raw.Current.WindScale != "3级" {
		t.Errorf("current derived fields wrong: %+v", raw.Current)
	}
	if raw.Current.ObservedAt == "" || raw.Current.Sunrise != raw.Days[0].Sunrise {
		t.Errorf("current timestamps not filled: %+v", raw.Current)
	}
	if !raw.Days[0].IsToday || raw.Days[0].Weekday != "周日" || raw.Days[6].Weekday != "周六" {
		t.Errorf("weekday/today wrong: %q %q %v", raw.Days[0].Weekday, raw.Days[6].Weekday, raw.Days[0].IsToday)
	}
	if raw.Days[0].WindDir != "西北风" || raw.Days[0].WindScale != "3级" || raw.Days[0].UVLevel != "中" {
		t.Errorf("day derived fields wrong: %+v", raw.Days[0])
	}
	if raw.Days[0].ClothingAdvice == "" || raw.Days[0].SunscreenAdvice == "" {
		t.Error("advice fields must not be empty")
	}
	if raw.Days[4].UVLevel != "弱" || raw.Days[5].WindScale != "7级" {
		t.Errorf("unexpected day4/day5 derived: uv=%q wind=%q", raw.Days[4].UVLevel, raw.Days[5].WindScale)
	}

	st := summary.Stats
	if st.MaxTempC != 18 || st.MaxTempDate != "2026-12-24" || st.MinTempC != 0 || st.MinTempDate != "2026-12-26" {
		t.Errorf("temperature stats wrong: %+v", st)
	}
	if st.RainyDays != 3 || st.MaxPrecipProb != 85 || st.MaxPrecipDate != "2026-12-24" {
		t.Errorf("precip stats wrong: %+v", st)
	}
	if st.MaxUV != 4.4 || st.MinUV != 1.8 || st.MaxWindKmh != 55 || st.MaxWindScale != "7级" {
		t.Errorf("uv/wind stats wrong: %+v", st)
	}
	if summary.Trend != "先升后降" {
		t.Errorf("trend = %q, want 先升后降", summary.Trend)
	}
	if !strings.Contains(summary.Headline, "先升后降") || !strings.Contains(summary.Headline, "3 天有降水") {
		t.Errorf("headline = %q", summary.Headline)
	}
	if !strings.Contains(summary.Rhythm, "12/24最高 18℃") || !strings.Contains(summary.Rhythm, "85%") {
		t.Errorf("rhythm = %q", summary.Rhythm)
	}
	if len(summary.ClothingTips) != 3 || len(summary.UVTips) != 3 {
		t.Errorf("tips count = %d/%d, want 3/3", len(summary.ClothingTips), len(summary.UVTips))
	}
	if summary.ClothingTips[1].Title != "重点防寒" {
		t.Errorf("cold tip title = %q", summary.ClothingTips[1].Title)
	}
	if !strings.Contains(summary.UVTips[1].Text, "紫外线≥3") {
		t.Errorf("uv tip = %q", summary.UVTips[1].Text)
	}

	titles := make([]string, 0, len(summary.Alerts))
	for _, a := range summary.Alerts {
		titles = append(titles, a.Title)
	}
	joined := strings.Join(titles, ",")
	for _, want := range []string{"低温冰冻风险", "强降水风险", "大风风险"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing alert %q in %q", want, joined)
		}
	}
	// Warnings must be sorted before watches/info.
	rank := map[string]float64{"severe": 4, "warning": 3, "watch": 2, "info": 1}
	for i := 1; i < len(summary.Alerts); i++ {
		if rank[summary.Alerts[i-1].Level] < rank[summary.Alerts[i].Level] {
			t.Errorf("alerts not sorted by severity: %v", titles)
		}
	}
}

func TestBuildSummaryWithoutUVAndWithNoRain(t *testing.T) {
	loc := shanghai(t)
	now := time.Date(2026, 7, 10, 10, 0, 0, 0, loc)
	days := make([]model.Day, 0, 5)
	for i := 0; i < 5; i++ {
		days = append(days, model.Day{
			Date:         time.Date(2026, 7, 10+i, 12, 0, 0, 0, loc).Format("2006-01-02"),
			WeatherCode:  1,
			TempMaxC:     24 + float64(i),
			TempMinC:     17 + float64(i),
			PrecipProb:   -1,
			UVIndex:      -1,
			WindSpeedKmh: 8,
			WindDirDeg:   90,
		})
	}
	summary := BuildSummary(wenzhouLocation(), days, nil, nil, now)
	if summary.Stats.MaxUV != -1 || summary.Stats.MinUV != -1 || summary.Stats.MaxPrecipProb != -1 {
		t.Errorf("missing-value stats should be -1: %+v", summary.Stats)
	}
	if len(summary.UVTips) != 1 || summary.UVTips[0].Title != "暂无数据" {
		t.Errorf("uv tips for missing data = %+v", summary.UVTips)
	}
	if !strings.Contains(summary.Headline, "降水稀少") {
		t.Errorf("headline = %q", summary.Headline)
	}
	if len(summary.Alerts) != 1 || summary.Alerts[0].Title != "天气平稳" {
		t.Errorf("expected calm alert, got %+v", summary.Alerts)
	}
	if len(summary.ClothingTips) != 3 || summary.ClothingTips[2].Title != "晾晒出行" {
		t.Errorf("dry-weather clothing tip = %+v", summary.ClothingTips)
	}
}

func TestBuildSummaryEmptyDays(t *testing.T) {
	s := BuildSummary(wenzhouLocation(), nil, nil, nil, time.Now())
	if s.Headline == "" || s.Rhythm == "" {
		t.Errorf("empty summary should carry fallback copy: %+v", s)
	}
}

func TestEnrichPreservesProviderConditionAndWindText(t *testing.T) {
	loc := shanghai(t)
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, loc)
	raw := &model.RawForecast{Days: []model.Day{{
		Date: "2026-12-20", WeatherCode: 1, Condition: "多云转晴", TempMaxC: 20, TempMinC: 10, WindSpeedKmh: 10, WindDirDeg: 10,
		WindDir: "偏北风", WindScale: "1-2", UVIndex: -1, PrecipProb: -1,
	}}}
	summary := Enrich(wenzhouLocation(), raw, now)
	d := raw.Days[0]
	if d.Condition != "多云转晴" || d.WindDir != "偏北风" || d.WindScale != "1-2级" {
		t.Errorf("provider text not preserved: %+v", d)
	}
	if d.Icon != "partly-cloudy" {
		t.Errorf("icon = %q", d.Icon)
	}
	if d.UVLevel != "暂无数据" || !strings.Contains(d.ClothingAdvice, "厚外套") {
		t.Errorf("derived advice wrong: %+v", d)
	}
	if summary.Stats.MaxUV != -1 {
		t.Errorf("max uv = %v, want -1", summary.Stats.MaxUV)
	}
}

func TestMockAdapterDeterministicAndSeasonal(t *testing.T) {
	a := NewMock()
	now := time.Date(2026, 12, 20, 15, 0, 0, 0, shanghai(t))
	req := model.ForecastRequest{Location: wenzhouLocation(), Days: 7, Now: now}
	raw1, err := a.Fetch(context.Background(), req)
	if err != nil {
		t.Fatalf("mock fetch: %v", err)
	}
	raw2, err := a.Fetch(context.Background(), req)
	if err != nil {
		t.Fatalf("mock fetch 2: %v", err)
	}
	if len(raw1.Days) != 7 || len(raw2.Days) != 7 {
		t.Fatalf("days = %d/%d", len(raw1.Days), len(raw2.Days))
	}
	for i := range raw1.Days {
		if raw1.Days[i] != raw2.Days[i] {
			t.Errorf("mock not deterministic at day %d: %+v vs %+v", i, raw1.Days[i], raw2.Days[i])
		}
		if raw1.Days[i].Date != time.Date(2026, 12, 20+i, 12, 0, 0, 0, time.UTC).Format("2006-01-02") {
			t.Errorf("day %d date = %q", i, raw1.Days[i].Date)
		}
		if raw1.Days[i].TempMaxC <= raw1.Days[i].TempMinC {
			t.Errorf("day %d max <= min", i)
		}
		if raw1.Days[i].UVIndex < 0 || raw1.Days[i].PrecipProb < 0 || raw1.Days[i].Sunrise == "" {
			t.Errorf("day %d missing derived inputs: %+v", i, raw1.Days[i])
		}
	}
	if raw1.Current == nil || raw1.Current.ObservedAt == "" || raw1.Current.Icon != "" {
		t.Errorf("mock current unexpected: %+v", raw1.Current)
	}
	// The weekly scenario for Wenzhou must contain both rain and a sub-zero low.
	summary := Enrich(req.Location, raw1, now)
	if summary.Stats.RainyDays == 0 || summary.Stats.MinTempC > 2 {
		t.Errorf("expected wenzhou demo week to include rain and cold: %+v", summary.Stats)
	}
	if len(summary.Alerts) == 0 || len(summary.ClothingTips) != 3 {
		t.Errorf("summary incomplete: %+v", summary)
	}

	// Seasonal sanity: Sanya in December must be warmer than Harbin.
	hot := wenzhouLocation()
	hot.ID, hot.Name, hot.Latitude, hot.Longitude = "sanya", "三亚", 18.2528, 109.5119
	cold := wenzhouLocation()
	cold.ID, cold.Name, cold.Latitude, cold.Longitude = "harbin", "哈尔滨", 45.8038, 126.5349
	hotRaw, _ := a.Fetch(context.Background(), model.ForecastRequest{Location: hot, Days: 3, Now: now})
	coldRaw, _ := a.Fetch(context.Background(), model.ForecastRequest{Location: cold, Days: 3, Now: now})
	if hotRaw.Days[0].TempMaxC <= coldRaw.Days[0].TempMaxC+10 {
		t.Errorf("seasonal model wrong: sanya %.1f vs harbin %.1f", hotRaw.Days[0].TempMaxC, coldRaw.Days[0].TempMaxC)
	}

	// Fewer days must be respected.
	short, err := a.Fetch(context.Background(), model.ForecastRequest{Location: wenzhouLocation(), Days: 2, Now: now})
	if err != nil || len(short.Days) != 2 {
		t.Errorf("short mock fetch: len=%d err=%v", len(short.Days), err)
	}
}

func TestJoinDatesCN(t *testing.T) {
	dates := []string{"2026-12-20", "2026-12-24", "2026-12-25", "2026-12-26"}
	if got := joinDatesCN(dates, 3); got != "12/20、12/24、12/25 等 4 天" {
		t.Errorf("joinDatesCN = %q", got)
	}
	if got := joinDatesCN(dates[:2], 3); got != "12/20、12/24" {
		t.Errorf("joinDatesCN short = %q", got)
	}
	if got := joinDatesCN(nil, 3); got != "" {
		t.Errorf("joinDatesCN empty = %q", got)
	}
}
