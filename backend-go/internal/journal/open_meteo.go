package journal

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type metric struct {
	name, unit string
	min, max   float64
}

var weatherFields = []metric{
	{"temperature_2m", "°C", -100, 70},
	{"surface_pressure", "hPa", 100, 1200},
	{"cloud_cover", "%", 0, 100},
	{"sunshine_duration", "s", 0, 3600},
}

var airFields = []metric{
	{"pm2_5", "μg/m³", 0, 100000},
	{"pm10", "μg/m³", 0, 100000},
	{"alder_pollen", "grains/m³", 0, 1000000},
	{"birch_pollen", "grains/m³", 0, 1000000},
	{"grass_pollen", "grains/m³", 0, 1000000},
	{"mugwort_pollen", "grains/m³", 0, 1000000},
	{"olive_pollen", "grains/m³", 0, 1000000},
	{"ragweed_pollen", "grains/m³", 0, 1000000},
}

type reading struct {
	Name    string   `json:"name"`
	Unit    string   `json:"unit"`
	Value   *float64 `json:"value"`
	Samples int      `json:"samples"`
	Quality string   `json:"quality"`
	Reason  string   `json:"reason,omitempty"`
}

type summary struct {
	Source   string    `json:"source"`
	Day      string    `json:"day"`
	Hours    int       `json:"hours"`
	Readings []reading `json:"readings"`
}

func (s summary) hasValues() bool {
	for _, r := range s.Readings {
		if r.Value != nil {
			return true
		}
	}
	return false
}

type forecast struct {
	Offset *int                       `json:"utc_offset_seconds"`
	Units  map[string]string          `json:"hourly_units"`
	Hourly map[string]json.RawMessage `json:"hourly"`
}

var errProvider = errors.New("outdoor provider unavailable")

// Walk the actual offset intervals to choose the first occurrence of a repeated
// midnight or the first valid instant after a midnight gap.
func firstInstant(date time.Time, zone *time.Location) time.Time {
	for cursor := date.Add(-24 * time.Hour); !cursor.After(date.Add(24 * time.Hour)); {
		local := cursor.In(zone)
		_, offset := local.Zone()
		_, until := local.ZoneBounds()
		candidate := date.Add(-time.Duration(offset) * time.Second)
		if candidate.Before(cursor) {
			candidate = cursor
		}
		if until.IsZero() || candidate.Before(until) {
			return candidate
		}
		if !until.After(cursor) {
			break
		}
		cursor = until.UTC()
	}
	return time.Time{}
}

func bounds(day string, zone *time.Location) (time.Time, time.Time, bool) {
	date, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	start := firstInstant(date, zone)
	end := firstInstant(date.AddDate(0, 0, 1), zone)
	return start, end, start.Before(end) && start.In(zone).Format(time.DateOnly) == day
}

func (o Outdoors) fetch(ctx context.Context, a *area, day, purpose string) (summary, error) {
	start, end, ok := bounds(day, a.zone)
	if !ok {
		return summary{}, errBoundary
	}
	endpoint, fields := "https://api.open-meteo.com/v1/forecast", weatherFields
	if purpose == "air" {
		endpoint, fields = "https://air-quality-api.open-meteo.com/v1/air-quality", airFields
	}
	names := make([]string, len(fields))
	for i, f := range fields {
		names[i] = f.name
	}
	q := url.Values{
		"latitude": {strconv.Itoa(a.latitude)}, "longitude": {strconv.Itoa(a.longitude)},
		"start_date": {start.Format(time.DateOnly)}, "end_date": {end.Format(time.DateOnly)},
		"timezone": {"GMT"}, "timeformat": {"unixtime"}, "hourly": {strings.Join(names, ",")},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, http.NoBody)
	if err != nil {
		return summary{}, errProvider
	}
	req.URL.RawQuery = q.Encode()
	res, err := o.client.Do(req)
	if err != nil {
		return summary{}, errProvider
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return summary{}, errProvider
	}
	const limit = 128 << 10
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	var f forecast
	if err != nil || len(data) > limit || json.Unmarshal(data, &f) != nil || f.Offset == nil || *f.Offset != 0 {
		return summary{}, errProvider
	}
	return f.summarize(day, start, end, fields)
}

func (f forecast) summarize(day string, start, end time.Time, fields []metric) (summary, error) {
	var times []int64
	if json.Unmarshal(f.Hourly["time"], &times) != nil || len(times) == 0 || len(times) > 72 {
		return summary{}, errProvider
	}
	index := make(map[int64]int, len(times))
	var points, intervals []int
	for i, stamp := range times {
		if _, dup := index[stamp]; dup {
			return summary{}, errProvider
		}
		index[stamp] = i
		if stamp >= start.Unix() && stamp < end.Unix() {
			points = append(points, i)
		}
	}
	if len(points) == 0 {
		return summary{}, errProvider
	}
	result := summary{Source: "open_meteo", Day: day}
	// Count expected UTC samples independently of missing provider rows.
	y, month, d := start.Date()
	for t := time.Date(y, month, d, 0, 0, 0, 0, time.UTC); t.Before(end); t = t.Add(time.Hour) {
		if t.Before(start) {
			continue
		}
		result.Hours++
		if i, ok := index[t.Add(time.Hour).Unix()]; ok {
			intervals = append(intervals, i)
		}
	}
	aligned := start.Unix()%3600 == 0 && end.Unix()%3600 == 0
	for _, m := range fields {
		samples := points
		if m.name == "sunshine_duration" {
			if !aligned {
				result.Readings = append(result.Readings, reading{Name: m.name, Unit: m.unit, Quality: "unavailable", Reason: "unaligned_interval"})
				continue
			}
			samples = intervals
		}
		result.Readings = append(result.Readings, f.aggregate(m, samples, result.Hours, len(times)))
	}
	return result, nil
}

func (f forecast) aggregate(m metric, samples []int, hours, count int) reading {
	r := reading{Name: m.name, Unit: m.unit, Quality: "unavailable"}
	unit := strings.ReplaceAll(f.Units[m.name], "µ", "μ")
	var values []*float64
	if !strings.EqualFold(unit, m.unit) || json.Unmarshal(f.Hourly[m.name], &values) != nil || len(values) != count {
		return r
	}
	duration := m.name == "sunshine_duration"
	var sum float64
	for _, i := range samples {
		if values[i] == nil || *values[i] < m.min || *values[i] > m.max {
			continue
		}
		sum += *values[i]
		r.Samples++
	}
	if r.Samples == 0 {
		return r
	}
	r.Quality = "complete"
	if r.Samples < hours {
		r.Quality = "partial"
		if duration {
			return r
		}
	}
	if !duration {
		sum /= float64(r.Samples)
	}
	value := math.Round(sum*100) / 100
	r.Value = &value
	return r
}
