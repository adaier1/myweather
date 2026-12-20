package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"weather-bigscreen/internal/model"
)

// Adapter is the single seam every weather provider implements. Adapters only
// translate a provider's REST payload into RawForecast; caching, switching,
// fallback, advice and API shaping are handled outside of them.
type Adapter interface {
	ID() string
	Item() model.SourceItem
	Fetch(ctx context.Context, req model.ForecastRequest) (*model.RawForecast, error)
}

type base struct {
	item model.SourceItem
}

func (b base) ID() string { return b.item.ID }

func (b base) Item() model.SourceItem {
	cp := b.item
	cp.Capabilities = append([]string(nil), b.item.Capabilities...)
	return cp
}

func newBase(id, name, provider, description, homepage, attribution, configHint string, requiresKey, configured, demo bool, maxDays int, capabilities []string) base {
	return base{item: model.SourceItem{
		ID:           id,
		Name:         name,
		Provider:     provider,
		Description:  description,
		Homepage:     homepage,
		Attribution:  attribution,
		RequiresKey:  requiresKey,
		Configured:   configured,
		Available:    configured,
		MaxDays:      maxDays,
		Capabilities: capabilities,
		Demo:         demo,
		ConfigHint:   configHint,
		Health:       model.SourceHealth{Status: "unknown"},
	}}
}

// fetchJSON performs a GET request and decodes a JSON body. Errors never carry
// the full request URL, so API keys placed in query strings stay out of logs
// and API responses.
func fetchJSON(ctx context.Context, client *http.Client, rawURL, userAgent string, headers map[string]string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			return fmt.Errorf("request failed: %v", ue.Err)
		}
		return fmt.Errorf("request failed: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("read response: %v", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("upstream HTTP %d: %s", resp.StatusCode, bodySnippet(body))
	}
	if err := json.Unmarshal(body, dst); err != nil {
		return fmt.Errorf("decode response: %v", err)
	}
	return nil
}

func joinURL(baseURL, path string, params url.Values) string {
	u := strings.TrimRight(baseURL, "/") + "/" + strings.TrimLeft(path, "/")
	if len(params) > 0 {
		u += "?" + params.Encode()
	}
	return u
}

func bodySnippet(body []byte) string {
	s := strings.Join(strings.Fields(string(body)), " ")
	runes := []rune(s)
	if len(runes) > 160 {
		s = string(runes[:160]) + "…"
	}
	if s == "" {
		return "(empty body)"
	}
	return s
}

func truncate(s string, max int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max]) + "…"
}

func at[T any](s []T, i int) T {
	var zero T
	if i >= 0 && i < len(s) {
		return s[i]
	}
	return zero
}

func roundTo(v float64, digits int) float64 {
	p := math.Pow(10, float64(digits))
	return math.Round(v*p) / p
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func parseFloat(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func atoiDefault(s string, fallback int) int {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return fallback
	}
	return v
}

// toRFC3339In converts provider-local timestamps into absolute RFC3339 strings.
func toRFC3339In(raw string, loc *time.Location) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05Z07:00"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.In(loc).Format(time.RFC3339)
		}
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, raw, loc); err == nil {
			return t.Format(time.RFC3339)
		}
	}
	return raw
}

func combineDateTime(date, hhmm string, loc *time.Location) string {
	date = strings.TrimSpace(date)
	hhmm = strings.TrimSpace(hhmm)
	if date == "" || hhmm == "" {
		return ""
	}
	for _, layout := range []string{"2006-01-02 15:04", "2006-01-02T15:04"} {
		if t, err := time.ParseInLocation(layout, date+" "+hhmm, loc); err == nil {
			return t.Format(time.RFC3339)
		}
	}
	return ""
}

// normalizeRFC3339 accepts timestamps with or without seconds and returns a
// canonical RFC3339 string in loc.
func normalizeRFC3339(raw string, loc *time.Location) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04Z07:00"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.In(loc).Format(time.RFC3339)
		}
	}
	return raw
}

func locationOrShanghai(tz string) *time.Location {
	if tz != "" {
		if loc, err := time.LoadLocation(tz); err == nil {
			return loc
		}
	}
	if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		return loc
	}
	return time.FixedZone("CST", 8*3600)
}

func roundTemp(v float64) float64 { return roundTo(v, 1) }
