// Package catalog contains the built-in city list used by the big screen and
// by the /api/v1/cities endpoint.
package catalog

import (
	"fmt"
	"strings"

	"weather-bigscreen/internal/model"
)

// DefaultCityID is used when no city is specified in config or query.
const DefaultCityID = "wenzhou"

var cities = []model.Location{
	{ID: "wenzhou", Name: "温州", Province: "浙江", Country: "中国", Latitude: 27.9939, Longitude: 120.6994, Timezone: "Asia/Shanghai"},
	{ID: "hangzhou", Name: "杭州", Province: "浙江", Country: "中国", Latitude: 30.2741, Longitude: 120.1551, Timezone: "Asia/Shanghai"},
	{ID: "ningbo", Name: "宁波", Province: "浙江", Country: "中国", Latitude: 29.8683, Longitude: 121.5440, Timezone: "Asia/Shanghai"},
	{ID: "beijing", Name: "北京", Province: "北京", Country: "中国", Latitude: 39.9042, Longitude: 116.4074, Timezone: "Asia/Shanghai"},
	{ID: "shanghai", Name: "上海", Province: "上海", Country: "中国", Latitude: 31.2304, Longitude: 121.4737, Timezone: "Asia/Shanghai"},
	{ID: "guangzhou", Name: "广州", Province: "广东", Country: "中国", Latitude: 23.1291, Longitude: 113.2644, Timezone: "Asia/Shanghai"},
	{ID: "shenzhen", Name: "深圳", Province: "广东", Country: "中国", Latitude: 22.5431, Longitude: 114.0579, Timezone: "Asia/Shanghai"},
	{ID: "nanjing", Name: "南京", Province: "江苏", Country: "中国", Latitude: 32.0603, Longitude: 118.7969, Timezone: "Asia/Shanghai"},
	{ID: "suzhou", Name: "苏州", Province: "江苏", Country: "中国", Latitude: 31.2989, Longitude: 120.5853, Timezone: "Asia/Shanghai"},
	{ID: "chengdu", Name: "成都", Province: "四川", Country: "中国", Latitude: 30.5728, Longitude: 104.0668, Timezone: "Asia/Shanghai"},
	{ID: "chongqing", Name: "重庆", Province: "重庆", Country: "中国", Latitude: 29.5630, Longitude: 106.5516, Timezone: "Asia/Shanghai"},
	{ID: "wuhan", Name: "武汉", Province: "湖北", Country: "中国", Latitude: 30.5928, Longitude: 114.3055, Timezone: "Asia/Shanghai"},
	{ID: "changsha", Name: "长沙", Province: "湖南", Country: "中国", Latitude: 28.2282, Longitude: 112.9388, Timezone: "Asia/Shanghai"},
	{ID: "xian", Name: "西安", Province: "陕西", Country: "中国", Latitude: 34.3416, Longitude: 108.9398, Timezone: "Asia/Shanghai"},
	{ID: "fuzhou", Name: "福州", Province: "福建", Country: "中国", Latitude: 26.0745, Longitude: 119.2965, Timezone: "Asia/Shanghai"},
	{ID: "xiamen", Name: "厦门", Province: "福建", Country: "中国", Latitude: 24.4798, Longitude: 118.0894, Timezone: "Asia/Shanghai"},
	{ID: "qingdao", Name: "青岛", Province: "山东", Country: "中国", Latitude: 36.0671, Longitude: 120.3826, Timezone: "Asia/Shanghai"},
	{ID: "shenyang", Name: "沈阳", Province: "辽宁", Country: "中国", Latitude: 41.8057, Longitude: 123.4315, Timezone: "Asia/Shanghai"},
	{ID: "harbin", Name: "哈尔滨", Province: "黑龙江", Country: "中国", Latitude: 45.8038, Longitude: 126.5349, Timezone: "Asia/Shanghai"},
	{ID: "kunming", Name: "昆明", Province: "云南", Country: "中国", Latitude: 25.0389, Longitude: 102.7183, Timezone: "Asia/Shanghai"},
	{ID: "sanya", Name: "三亚", Province: "海南", Country: "中国", Latitude: 18.2528, Longitude: 109.5119, Timezone: "Asia/Shanghai"},
	{ID: "lhasa", Name: "拉萨", Province: "西藏", Country: "中国", Latitude: 29.6520, Longitude: 91.1721, Timezone: "Asia/Shanghai"},
	{ID: "urumqi", Name: "乌鲁木齐", Province: "新疆", Country: "中国", Latitude: 43.8256, Longitude: 87.6168, Timezone: "Asia/Shanghai"},
	{ID: "hongkong", Name: "香港", Province: "香港", Country: "中国", Latitude: 22.3193, Longitude: 114.1694, Timezone: "Asia/Shanghai"},
}

// All returns a copy of the built-in city list.
func All() []model.Location {
	out := make([]model.Location, len(cities))
	copy(out, cities)
	return out
}

// Find resolves a city by id (case-insensitive) or by exact Chinese name.
func Find(query string) (model.Location, bool) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		q = DefaultCityID
	}
	for _, c := range cities {
		if c.ID == q || c.Name == query || strings.EqualFold(c.Name, query) {
			return c, true
		}
	}
	return model.Location{}, false
}

// ValidateCustom checks coordinates and fills defaults for a custom location.
func ValidateCustom(name, province, country, tz string, lat, lon float64) (model.Location, error) {
	if lat < -90 || lat > 90 {
		return model.Location{}, fmt.Errorf("latitude must be between -90 and 90")
	}
	if lon < -180 || lon > 180 {
		return model.Location{}, fmt.Errorf("longitude must be between -180 and 180")
	}
	if name == "" {
		name = "自定义位置"
	}
	if province == "" {
		province = "自定义"
	}
	if country == "" {
		country = ""
	}
	if tz == "" {
		tz = "Asia/Shanghai"
	}
	return model.Location{
		ID:        fmt.Sprintf("custom:%.4f,%.4f", lat, lon),
		Name:      name,
		Province:  province,
		Country:   country,
		Latitude:  lat,
		Longitude: lon,
		Timezone:  tz,
	}, nil
}
