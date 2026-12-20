package weather

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"weather-bigscreen/internal/model"
)

var weekdaysCN = [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}

// WeatherLabel maps a WMO weather code to a concise Chinese description.
func WeatherLabel(code int) string {
	switch code {
	case 0:
		return "晴"
	case 1:
		return "晴间多云"
	case 2:
		return "多云"
	case 3:
		return "阴"
	case 45:
		return "雾"
	case 48:
		return "雾凇"
	case 51:
		return "小毛毛雨"
	case 53:
		return "毛毛雨"
	case 55:
		return "强毛毛雨"
	case 56, 57:
		return "冻毛毛雨"
	case 61:
		return "小雨"
	case 63:
		return "中雨"
	case 65:
		return "大雨"
	case 66, 67:
		return "冻雨"
	case 71:
		return "小雪"
	case 73:
		return "中雪"
	case 75:
		return "大雪"
	case 77:
		return "米雪"
	case 80:
		return "阵雨"
	case 81:
		return "强阵雨"
	case 82:
		return "暴雨"
	case 85:
		return "阵雪"
	case 86:
		return "强阵雪"
	case 95:
		return "雷阵雨"
	case 96, 99:
		return "雷阵雨伴冰雹"
	default:
		return "多云"
	}
}

// WeatherIcon maps a WMO code to an icon group rendered by the frontend.
func WeatherIcon(code int, isDay bool) string {
	switch code {
	case 0:
		if isDay {
			return "sunny"
		}
		return "clear-night"
	case 1, 2:
		if isDay {
			return "partly-cloudy"
		}
		return "partly-cloudy-night"
	case 3:
		return "cloudy"
	case 45, 48:
		return "fog"
	case 51, 53, 55, 56, 57:
		return "drizzle"
	case 61, 63, 66, 67, 80, 81:
		return "rain"
	case 65, 82:
		return "heavy-rain"
	case 71, 73, 75, 77, 85, 86:
		return "snow"
	case 95, 96, 99:
		return "thunder"
	default:
		return "cloudy"
	}
}

// WindDirName converts degrees to an 8-point Chinese wind direction.
func WindDirName(deg int) string {
	names := [...]string{"北", "东北", "东", "东南", "南", "西南", "西", "西北"}
	d := float64(((deg % 360) + 360) % 360)
	idx := int(math.Floor((d+22.5)/45)) % 8
	return names[idx] + "风"
}

// BeaufortFromKmh converts wind speed in km/h to the Beaufort scale (0-12).
func BeaufortFromKmh(kmh float64) int {
	limits := [...]float64{1, 6, 12, 20, 29, 39, 50, 62, 75, 89, 103, 118}
	for i, limit := range limits {
		if kmh < limit {
			return i
		}
	}
	return 12
}

// WindScaleLabel returns e.g. "3级".
func WindScaleLabel(kmh float64) string {
	return fmt.Sprintf("%d级", BeaufortFromKmh(kmh))
}

// UVLevel returns a single-character Chinese WHO UV category label.
func UVLevel(uv float64) string {
	switch {
	case uv < 0:
		return "暂无数据"
	case uv <= 2:
		return "弱"
	case uv <= 5:
		return "中"
	case uv <= 7:
		return "高"
	case uv <= 10:
		return "强"
	default:
		return "极"
	}
}

// UVLevelKey returns a stable key used for badge colors.
func UVLevelKey(uv float64) string {
	switch {
	case uv < 0:
		return "none"
	case uv <= 2:
		return "low"
	case uv <= 5:
		return "mid"
	case uv <= 7:
		return "high"
	case uv <= 10:
		return "veryhigh"
	default:
		return "extreme"
	}
}

// IsPrecipCode reports whether a WMO code represents precipitation.
func IsPrecipCode(code int) bool {
	return (code >= 51 && code <= 67) || (code >= 71 && code <= 77) ||
		(code >= 80 && code <= 86) || (code >= 95 && code <= 99)
}

// Enrich fills every derived field on raw (icons, wind text, advice) and builds
// the weekly summary. It returns the summary and leaves raw.Days sorted by date.
func Enrich(loc model.Location, raw *model.RawForecast, now time.Time) model.Summary {
	tz := loadLocation(loc.Timezone)
	nowLocal := now.In(tz)
	today := nowLocal.Format("2006-01-02")

	sort.SliceStable(raw.Days, func(i, j int) bool { return raw.Days[i].Date < raw.Days[j].Date })

	for i := range raw.Days {
		d := &raw.Days[i]
		if d.Condition == "" {
			d.Condition = WeatherLabel(d.WeatherCode)
		}
		if d.Icon == "" {
			d.Icon = WeatherIcon(d.WeatherCode, true)
		}
		if d.Weekday == "" {
			if t, err := time.ParseInLocation("2006-01-02", d.Date, tz); err == nil {
				d.Weekday = weekdaysCN[int(t.Weekday())]
			}
		}
		d.IsToday = d.Date == today
		if d.WindDir == "" {
			d.WindDir = WindDirName(d.WindDirDeg)
		}
		if d.WindScale == "" {
			d.WindScale = WindScaleLabel(d.WindSpeedKmh)
		} else if !strings.HasSuffix(d.WindScale, "级") {
			d.WindScale += "级"
		}
		if d.PrecipProb > 100 {
			d.PrecipProb = 100
		}
		if d.UVIndex >= 0 {
			d.UVLevel = UVLevel(d.UVIndex)
			d.UVAdvice = sunscreenAdvice(d.UVIndex)
		} else {
			d.UVLevel = "暂无数据"
			d.UVAdvice = "当前数据源未提供紫外线指数"
		}
		d.SunscreenAdvice = sunscreenAdvice(d.UVIndex)
		d.ClothingAdvice = dayClothingAdvice(*d)
	}

	if raw.Current != nil {
		c := raw.Current
		if c.Condition == "" {
			c.Condition = WeatherLabel(c.WeatherCode)
		}
		c.Icon = WeatherIcon(c.WeatherCode, c.IsDay)
		if c.WindDir == "" {
			c.WindDir = WindDirName(c.WindDirDeg)
		}
		if c.WindScale == "" {
			c.WindScale = WindScaleLabel(c.WindSpeedKmh)
		} else if !strings.HasSuffix(c.WindScale, "级") {
			c.WindScale += "级"
		}
		if c.ObservedAt == "" {
			c.ObservedAt = nowLocal.Format(time.RFC3339)
		}
		if len(raw.Days) > 0 {
			if c.Sunrise == "" {
				c.Sunrise = raw.Days[0].Sunrise
			}
			if c.Sunset == "" {
				c.Sunset = raw.Days[0].Sunset
			}
		}
	}

	return BuildSummary(loc, raw.Days, raw.Current, raw.Alerts, nowLocal)
}

// BuildSummary computes stats, narrative, tips and risk reminders from days.
func BuildSummary(loc model.Location, days []model.Day, current *model.Current, official []model.Alert, now time.Time) model.Summary {
	s := model.Summary{
		ClothingTips: []model.Tip{},
		UVTips:       []model.Tip{},
		Alerts:       []model.Alert{},
	}
	if len(days) == 0 {
		s.Headline = "暂无预报数据"
		s.Rhythm = "当前数据源没有返回逐日预报。"
		return s
	}

	n := len(days)
	stats := model.Stats{
		MaxTempC:      -1e9,
		MinTempC:      1e9,
		MaxPrecipProb: -1,
		MaxUV:         -1,
		MinUV:         -1,
		RainDates:     []string{},
	}
	maxPopIdx, maxWindIdx, maxRangeIdx, peakIdx, troughIdx := -1, -1, -1, 0, 0
	maxPrecipMm, maxPrecipIdx := 0.0, -1
	tempSum := 0.0
	for i, d := range days {
		if d.TempMaxC > stats.MaxTempC {
			stats.MaxTempC = d.TempMaxC
			stats.MaxTempDate = d.Date
			peakIdx = i
		}
		if d.TempMinC < stats.MinTempC {
			stats.MinTempC = d.TempMinC
			stats.MinTempDate = d.Date
			troughIdx = i
		}
		tempSum += (d.TempMaxC + d.TempMinC) / 2
		diurnal := d.TempMaxC - d.TempMinC
		if maxRangeIdx == -1 || diurnal > stats.MaxDiurnalRangeC {
			stats.MaxDiurnalRangeC = diurnal
			stats.MaxDiurnalDate = d.Date
			maxRangeIdx = i
		}
		if d.PrecipMm > maxPrecipMm {
			maxPrecipMm = d.PrecipMm
			maxPrecipIdx = i
		}
		if d.PrecipProb >= 0 && d.PrecipProb > stats.MaxPrecipProb {
			stats.MaxPrecipProb = d.PrecipProb
			stats.MaxPrecipDate = d.Date
			maxPopIdx = i
		}
		if isRainyDay(d) {
			stats.RainyDays++
			stats.RainDates = append(stats.RainDates, d.Date)
		}
		if d.UVIndex >= 0 {
			if stats.MaxUV < 0 || d.UVIndex > stats.MaxUV {
				stats.MaxUV = d.UVIndex
				stats.MaxUVDate = d.Date
			}
			if stats.MinUV < 0 || d.UVIndex < stats.MinUV {
				stats.MinUV = d.UVIndex
			}
		}
		if maxWindIdx == -1 || d.WindSpeedKmh > stats.MaxWindKmh {
			stats.MaxWindKmh = d.WindSpeedKmh
			stats.MaxWindDate = d.Date
			stats.MaxWindScale = d.WindScale
			maxWindIdx = i
		}
	}
	stats.AvgTempC = round1(tempSum / float64(n))
	stats.MaxTempC = round1(stats.MaxTempC)
	stats.MinTempC = round1(stats.MinTempC)
	stats.MaxDiurnalRangeC = round1(stats.MaxDiurnalRangeC)
	stats.MaxWindKmh = round1(stats.MaxWindKmh)
	if stats.MaxUV >= 0 {
		stats.MaxUV = round1(stats.MaxUV)
		stats.MinUV = round1(stats.MinUV)
	}
	stats.MaxWindScale = WindScaleLabel(stats.MaxWindKmh)
	if maxPopIdx == -1 {
		stats.MaxPrecipProb = -1
		stats.MaxPrecipDate = ""
	}
	s.Stats = stats

	first, last := days[0], days[n-1]
	trend := "小幅波动"
	if n == 1 {
		trend = "总体平稳"
	} else {
		peakLift := stats.MaxTempC - math.Max(first.TempMaxC, last.TempMaxC)
		troughDrop := math.Min(first.TempMinC, last.TempMinC) - stats.MinTempC
		switch {
		case peakIdx > 0 && peakIdx < n-1 && peakLift >= 1.5:
			trend = "先升后降"
		case troughIdx > 0 && troughIdx < n-1 && troughDrop >= 1.5:
			trend = "先降后升"
		case stats.MaxTempC-first.TempMaxC >= 2:
			trend = "稳步回暖"
		case first.TempMaxC-last.TempMaxC >= 2:
			trend = "逐步降温"
		case math.Abs(last.TempMaxC-first.TempMaxC) >= 1.5:
			if last.TempMaxC > first.TempMaxC {
				trend = "缓慢升温"
			} else {
				trend = "缓慢降温"
			}
		}
	}
	s.Trend = trend

	peak := days[peakIdx]
	trough := days[troughIdx]
	headline := fmt.Sprintf("气温%s，%s最暖 %s℃", trend, shortDate(peak.Date), num(stats.MaxTempC))
	if stats.RainyDays > 0 {
		headline += fmt.Sprintf("，%d 天有降水", stats.RainyDays)
	} else {
		headline += "，降水稀少"
	}
	if stats.MaxTempC-stats.MinTempC >= 10 {
		headline += "，冷暖起伏明显"
	}
	s.Headline = headline

	// Weekly narrative.
	var rhythm strings.Builder
	fmt.Fprintf(&rhythm, "未来%d天%s，%s最高 %s℃、%s最低 %s℃。", n, trend, shortDate(peak.Date), num(stats.MaxTempC), shortDate(trough.Date), num(stats.MinTempC))
	if stats.RainyDays > 0 {
		if stats.MaxPrecipProb >= 0 {
			fmt.Fprintf(&rhythm, "预计 %s有降水，其中 %s 概率最高（%d%%），出行请备好雨具。", joinDatesCN(stats.RainDates, 3), shortDate(stats.MaxPrecipDate), stats.MaxPrecipProb)
		} else {
			fmt.Fprintf(&rhythm, "预计 %s有降水，请留意天气变化，出行备好雨具。", joinDatesCN(stats.RainDates, 3))
		}
	} else {
		rhythm.WriteString("未来几天无明显降水，适合安排户外活动与晾晒。")
	}
	if stats.MaxWindKmh >= 39 {
		fmt.Fprintf(&rhythm, " %s风力较强（%s），注意防风。", shortDate(stats.MaxWindDate), stats.MaxWindScale)
	}
	s.Rhythm = rhythm.String()

	// Clothing tips.
	s.ClothingTips = append(s.ClothingTips, model.Tip{
		Title: "洋葱式穿衣",
		Text:  fmt.Sprintf("本周昼夜温差最大 %s℃（%s），建议内层排汗、中层保暖、外层防风，随温度变化灵活穿脱。", num(stats.MaxDiurnalRangeC), shortDate(stats.MaxDiurnalDate)),
	})
	switch {
	case trough.TempMinC <= 0:
		s.ClothingTips = append(s.ClothingTips, model.Tip{
			Title: "重点防寒",
			Text:  fmt.Sprintf("%s 最低 %s℃，需穿厚羽绒服/棉衣＋毛衣，配好围巾手套，老人小孩尤需注意防寒防冻。", shortDate(trough.Date), num(trough.TempMinC)),
		})
	case trough.TempMinC <= 5:
		s.ClothingTips = append(s.ClothingTips, model.Tip{
			Title: "早晚保暖",
			Text:  fmt.Sprintf("%s 最低 %s℃，早晚需穿厚外套/棉衣＋毛衣，围巾手套可以备上，中午可酌情减衣。", shortDate(trough.Date), num(trough.TempMinC)),
		})
	case trough.TempMinC <= 12:
		s.ClothingTips = append(s.ClothingTips, model.Tip{
			Title: "早晚加衣",
			Text:  fmt.Sprintf("%s 最低 %s℃，建议厚外套＋毛衣/卫衣，早晚加衣、中午酌情减衣。", shortDate(trough.Date), num(trough.TempMinC)),
		})
	default:
		s.ClothingTips = append(s.ClothingTips, model.Tip{
			Title: "轻便出行",
			Text:  fmt.Sprintf("%s 最低 %s℃，早晚体感偏凉，带一件薄外套即可。", shortDate(trough.Date), num(trough.TempMinC)),
		})
	}
	if stats.RainyDays > 0 {
		text := fmt.Sprintf("%s有降水，建议随身带伞、穿防滑鞋，留意路面湿滑。", joinDatesCN(stats.RainDates, 3))
		if stats.MaxPrecipProb >= 0 {
			text = fmt.Sprintf("%s有降水，其中 %s 概率最高（%d%%），建议随身带伞、穿防滑鞋。", joinDatesCN(stats.RainDates, 3), shortDate(stats.MaxPrecipDate), stats.MaxPrecipProb)
		}
		s.ClothingTips = append(s.ClothingTips, model.Tip{Title: "雨具随身", Text: text})
	} else {
		s.ClothingTips = append(s.ClothingTips, model.Tip{
			Title: "晾晒出行",
			Text:  fmt.Sprintf("未来七天无明显降水，适合晾晒与户外活动；%s 最高 %s℃，注意及时增减衣物。", shortDate(peak.Date), num(stats.MaxTempC)),
		})
	}

	// UV tips.
	if stats.MaxUV < 0 {
		s.UVTips = append(s.UVTips, model.Tip{Title: "暂无数据", Text: "当前数据源未提供紫外线指数，请结合当地气象部门发布的信息做好防护。"})
	} else {
		overall := "整体偏弱"
		switch {
		case stats.MaxUV > 10:
			overall = "强度很高"
		case stats.MaxUV > 7:
			overall = "整体较强"
		case stats.MaxUV > 5:
			overall = "偏强"
		case stats.MaxUV > 2:
			overall = "以弱到中为主"
		}
		s.UVTips = append(s.UVTips, model.Tip{
			Title: "整体强度",
			Text:  fmt.Sprintf("本周紫外线指数 %s–%s，%s，%s 最强（%s · %s）。", num(stats.MinUV), num(stats.MaxUV), overall, shortDate(stats.MaxUVDate), num(stats.MaxUV), UVLevel(stats.MaxUV)),
		})
		uvDates := make([]string, 0, n)
		for _, d := range days {
			if d.UVIndex >= 3 {
				uvDates = append(uvDates, d.Date)
			}
		}
		if len(uvDates) > 0 {
			s.UVTips = append(s.UVTips, model.Tip{
				Title: "防晒重点",
				Text:  fmt.Sprintf("%s紫外线≥3，外出建议涂 SPF15–30 防晒霜，并戴遮阳帽与墨镜。", joinDatesCN(uvDates, 3)),
			})
		} else {
			s.UVTips = append(s.UVTips, model.Tip{
				Title: "无需特别防晒",
				Text:  "本周紫外线指数均不超过 2，日常基础防护即可，长时间户外可做简单遮挡。",
			})
		}
		if stats.MaxUV >= 6 {
			s.UVTips = append(s.UVTips, model.Tip{
				Title: "避开正午",
				Text:  "11:00–15:00 紫外线最强，尽量减少长时间暴晒，户外活动每 2 小时补涂防晒。",
			})
		} else {
			s.UVTips = append(s.UVTips, model.Tip{
				Title: "反射防护",
				Text:  "晴天时水面与地面反射会增强紫外线，长时间户外仍建议做好基础防晒与遮阳。",
			})
		}
	}

	// Risk reminders: official upstream alerts first, then data-driven ones.
	alerts := make([]model.Alert, 0, len(official)+4)
	for _, a := range official {
		if a.Level == "" {
			a.Level = "warning"
		}
		if a.Title == "" {
			a.Title = "气象预警"
		}
		alerts = append(alerts, a)
	}
	if stats.MinTempC <= 0 {
		alerts = append(alerts, model.Alert{
			Level: "warning", Title: "低温冰冻风险",
			Text: fmt.Sprintf("%s 最低 %s℃，有霜冻或结冰风险，早晚注意防寒保暖，出行留意路面湿滑。", shortDate(trough.Date), num(trough.TempMinC)),
		})
	} else if stats.MinTempC <= 3 {
		alerts = append(alerts, model.Alert{
			Level: "watch", Title: "早晚低温",
			Text: fmt.Sprintf("%s 最低 %s℃，早晚气温较低，注意添衣保暖，敏感人群减少清晨户外停留。", shortDate(trough.Date), num(trough.TempMinC)),
		})
	}
	switch {
	case maxPrecipMm >= 25 && maxPrecipIdx >= 0:
		day := days[maxPrecipIdx]
		text := fmt.Sprintf("%s 预计降水量约 %s mm", shortDate(day.Date), num(day.PrecipMm))
		if day.PrecipProb >= 0 {
			text = fmt.Sprintf("%s 降水概率达 %d%%，预计降水量约 %s mm", shortDate(day.Date), day.PrecipProb, num(day.PrecipMm))
		}
		alerts = append(alerts, model.Alert{
			Level: "warning", Title: "强降水风险",
			Text: text + "，注意道路湿滑与低洼积水，减少山区出行。",
		})
	case maxPrecipMm >= 10 && maxPrecipIdx >= 0:
		day := days[maxPrecipIdx]
		text := fmt.Sprintf("%s 预计降水量约 %s mm", shortDate(day.Date), num(day.PrecipMm))
		if day.PrecipProb >= 0 {
			text = fmt.Sprintf("%s 预计降水量约 %s mm（概率 %d%%）", shortDate(day.Date), num(day.PrecipMm), day.PrecipProb)
		}
		alerts = append(alerts, model.Alert{
			Level: "watch", Title: "较强降水",
			Text: text + "，出行备好雨具，注意路面湿滑。",
		})
	case stats.MaxPrecipProb >= 80 && maxPopIdx >= 0:
		day := days[maxPopIdx]
		alerts = append(alerts, model.Alert{
			Level: "watch", Title: "降水概率高",
			Text: fmt.Sprintf("%s 降水概率达 %d%%，出行请备好雨具，注意道路湿滑。", shortDate(day.Date), stats.MaxPrecipProb),
		})
	case stats.RainyDays >= 2:
		alerts = append(alerts, model.Alert{
			Level: "watch", Title: "阴雨寡照",
			Text: fmt.Sprintf("%s多降水天气，能见度与道路湿滑需留意，出行备好雨具。", joinDatesCN(stats.RainDates, 3)),
		})
	}
	switch {
	case stats.MaxWindKmh >= 50:
		alerts = append(alerts, model.Alert{
			Level: "warning", Title: "大风风险",
			Text: fmt.Sprintf("%s 风力可达 %s，沿海及户外作业注意防风，及时固定易被吹落的物品。", shortDate(stats.MaxWindDate), stats.MaxWindScale),
		})
	case stats.MaxWindKmh >= 39:
		alerts = append(alerts, model.Alert{
			Level: "watch", Title: "风力较强",
			Text: fmt.Sprintf("%s 风力 %s，户外活动与高空作业注意防风。", shortDate(stats.MaxWindDate), stats.MaxWindScale),
		})
	}
	switch {
	case stats.MaxTempC >= 35:
		alerts = append(alerts, model.Alert{
			Level: "warning", Title: "高温防暑",
			Text: fmt.Sprintf("%s 最高 %s℃，减少午后户外活动，及时补水并注意防暑降温。", shortDate(peak.Date), num(stats.MaxTempC)),
		})
	case stats.MaxTempC >= 32:
		alerts = append(alerts, model.Alert{
			Level: "watch", Title: "气温偏高",
			Text: fmt.Sprintf("%s 最高 %s℃，午后体感炎热，注意补水与防晒。", shortDate(peak.Date), num(stats.MaxTempC)),
		})
	}
	if stats.MaxUV >= 8 {
		alerts = append(alerts, model.Alert{
			Level: "watch", Title: "紫外线较强",
			Text: fmt.Sprintf("%s 紫外线指数 %s，外出做好防晒，尽量避开正午时段。", shortDate(stats.MaxUVDate), num(stats.MaxUV)),
		})
	}
	if stats.MaxDiurnalRangeC >= 12 {
		alerts = append(alerts, model.Alert{
			Level: "info", Title: "昼夜温差大",
			Text: fmt.Sprintf("%s 昼夜温差达 %s℃，注意早晚添衣、午间减衣。", shortDate(stats.MaxDiurnalDate), num(stats.MaxDiurnalRangeC)),
		})
	}
	if len(alerts) == 0 {
		alerts = append(alerts, model.Alert{
			Level: "info", Title: "天气平稳",
			Text: "未来七天无明显高影响天气，适宜日常出行与户外活动。",
		})
	}
	sort.SliceStable(alerts, func(i, j int) bool {
		ri, rj := severityRank(alerts[i]), severityRank(alerts[j])
		if alerts[i].Official {
			ri += 0.5
		}
		if alerts[j].Official {
			rj += 0.5
		}
		return ri > rj
	})
	if len(alerts) > 4 {
		alerts = alerts[:4]
	}
	s.Alerts = alerts
	return s
}

func isRainyDay(d model.Day) bool {
	if d.PrecipProb >= 40 || d.PrecipMm >= 0.5 {
		return true
	}
	return IsPrecipCode(d.WeatherCode)
}

func severityRank(a model.Alert) float64 {
	switch a.Level {
	case "severe":
		return 4
	case "warning":
		return 3
	case "watch":
		return 2
	default:
		return 1
	}
}

func dayClothingAdvice(d model.Day) string {
	var base string
	switch {
	case d.TempMinC <= 0:
		base = "厚羽绒服/棉衣＋毛衣＋围巾手套"
	case d.TempMinC <= 5:
		base = "厚外套/棉衣＋毛衣，早晚加围巾"
	case d.TempMinC <= 12:
		base = "厚外套＋毛衣/卫衣，洋葱式穿脱"
	case d.TempMinC <= 18:
		base = "外套＋长袖/薄毛衣"
	case d.TempMinC <= 24:
		base = "长袖/短袖＋薄外套"
	default:
		base = "轻薄短袖，注意透气散热"
	}
	if d.TempMaxC >= 30 {
		base = "轻薄短袖，注意防暑降温"
	}
	if d.PrecipProb >= 70 {
		base += "；雨具必备，穿防滑鞋"
	} else if d.PrecipProb >= 40 || d.PrecipMm >= 1 {
		base += "；随身带伞"
	} else if IsPrecipCode(d.WeatherCode) {
		base += "；留意降水，备好雨具"
	}
	if BeaufortFromKmh(d.WindSpeedKmh) >= 5 {
		base += "；风力较大注意防风"
	}
	if d.TempMaxC-d.TempMinC >= 8 {
		base += "；早晚温差大"
	}
	return base
}

func sunscreenAdvice(uv float64) string {
	switch {
	case uv < 0:
		return "当前数据源未提供紫外线指数"
	case uv <= 2:
		return "辐射弱，简单防晒即可"
	case uv <= 5:
		return "涂 SPF15–20 防晒霜，戴遮阳帽/墨镜"
	case uv <= 7:
		return "涂 SPF30+ 防晒霜，每 2 小时补涂，避开正午"
	case uv <= 10:
		return "SPF30–50 高倍防晒，减少正午户外活动"
	default:
		return "避免正午外出，采取全面防晒措施"
	}
}

func loadLocation(name string) *time.Location {
	if name != "" {
		if loc, err := time.LoadLocation(name); err == nil {
			return loc
		}
	}
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err == nil {
		return loc
	}
	return time.FixedZone("CST", 8*3600)
}

func shortDate(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return fmt.Sprintf("%d/%d", int(t.Month()), t.Day())
}

func joinDatesCN(dates []string, limit int) string {
	if len(dates) == 0 {
		return ""
	}
	shown := dates
	suffix := ""
	if limit > 0 && len(dates) > limit {
		shown = dates[:limit]
		suffix = fmt.Sprintf(" 等 %d 天", len(dates))
	}
	parts := make([]string, len(shown))
	for i, d := range shown {
		parts[i] = shortDate(d)
	}
	return strings.Join(parts, "、") + suffix
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func num(v float64) string {
	return strconv.FormatFloat(round1(v), 'f', -1, 64)
}
