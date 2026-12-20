package catalog

import "testing"

func TestFind(t *testing.T) {
	cases := map[string]string{
		"":          "wenzhou",
		"wenzhou":   "wenzhou",
		"WENZHOU":   "wenzhou",
		"温州":        "wenzhou",
		"hangzhou":  "hangzhou",
		"杭州":        "hangzhou",
		" beijing ": "beijing",
	}
	for query, want := range cases {
		loc, ok := Find(query)
		if !ok || loc.ID != want {
			t.Errorf("Find(%q) = %q, %v; want %q", query, loc.ID, ok, want)
		}
	}
	if _, ok := Find("atlantis"); ok {
		t.Error("Find(atlantis) should fail")
	}
}

func TestAllReturnsCopy(t *testing.T) {
	first := All()
	if len(first) < 20 {
		t.Fatalf("city count = %d, want at least 20", len(first))
	}
	first[0].Name = "mutated"
	second := All()
	if second[0].Name != "温州" {
		t.Errorf("All() did not return a defensive copy: %q", second[0].Name)
	}
}

func TestValidateCustom(t *testing.T) {
	loc, err := ValidateCustom("", "", "", "", 31.2304, 121.4737)
	if err != nil {
		t.Fatalf("valid custom location rejected: %v", err)
	}
	if loc.Name != "自定义位置" || loc.Province != "自定义" || loc.Timezone != "Asia/Shanghai" || loc.ID != "custom:31.2304,121.4737" {
		t.Errorf("custom defaults wrong: %+v", loc)
	}
	loc, err = ValidateCustom("测试点", "上海", "中国", "Asia/Shanghai", 31.2, 121.5)
	if err != nil || loc.Name != "测试点" || loc.Province != "上海" {
		t.Errorf("custom values wrong: %+v err=%v", loc, err)
	}
	if _, err := ValidateCustom("", "", "", "", 91, 0); err == nil {
		t.Error("latitude 91 should be rejected")
	}
	if _, err := ValidateCustom("", "", "", "", 0, -181); err == nil {
		t.Error("longitude -181 should be rejected")
	}
}
