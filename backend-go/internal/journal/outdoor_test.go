package journal

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

const sampleCell = `{"id":"cell-a","latitude":0,"longitude":0,"timezone":"UTC"}`

func TestOutdoorAreas(t *testing.T) {
	for _, raw := range []string{"", "[]", "[" + sampleCell + "]"} {
		if _, err := LoadOutdoors(raw, nil); err != nil {
			t.Fatal(err)
		}
	}
	invalid := []string{"null", "[null]", "{}", "[] []", "[" + sampleCell + "," + sampleCell + "]"}
	for _, bad := range []string{`"0"`, "null", "1.5", "1.0", "0e0", "false", "91", "-91"} {
		invalid = append(invalid, "["+strings.Replace(sampleCell, `"latitude":0`, `"latitude":`+bad, 1)+"]")
	}
	for _, pair := range [][2]string{
		{"cell-a", "Bad ID"},
		{"UTC", "Local"},
		{"UTC", "unknown-zone"},
		{"UTC", ""},
		{"latitude", "Latitude"},
		{"longitude", "extra"},
		{`"longitude":0`, `"longitude":181`},
		{`"latitude":0,`, ""},
		{`"latitude":0`, `"latitude":0,"latitude":0`},
		{`"id":`, `"unknown":0,"id":`},
	} {
		invalid = append(invalid, "["+strings.Replace(sampleCell, pair[0], pair[1], 1)+"]")
	}
	for _, raw := range invalid {
		if _, err := LoadOutdoors(raw, nil); !errors.Is(err, errAreas) {
			t.Errorf("accepted %q", raw)
		}
	}
}

type fakeMeteo func(*http.Request) (*http.Response, error)

func (fn fakeMeteo) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func fixture(data string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(data))}
}

// Minimal TZif with synthetic spring and autumn transitions.
func syntheticSeason(t *testing.T, hour int) *time.Location {
	t.Helper()
	var b bytes.Buffer
	b.WriteString("TZif")
	b.Write(make([]byte, 28))
	for _, v := range []uint32{2, 2, 4, uint32(time.Date(2026, 3, 1, hour, 0, 0, 0, time.UTC).Unix()), uint32(time.Date(2026, 9, 1, hour, 0, 0, 0, time.UTC).Unix())} {
		binary.Write(&b, binary.BigEndian, v)
	}
	b.Write([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 14, 16, 1, 2, 'A', 0, 'B', 0})
	zone, err := time.LoadLocationFromTZData("Synthetic", b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return zone
}

func TestOutdoorMidnightTransition(t *testing.T) {
	zone := syntheticSeason(t, 0)
	spring := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	fall := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		day         string
		first, next time.Time
	}{
		{"2026-03-01", spring, spring.Add(23 * time.Hour)},
		{"2026-09-01", fall.Add(-time.Hour), fall.Add(24 * time.Hour)},
	} {
		start, end, ok := bounds(tc.day, zone)
		if !ok || !start.Equal(tc.first) || !end.Equal(tc.next) {
			t.Fatal(tc.day, start, end)
		}
		if _, last := (area{zone: zone}).dates(end); last != tc.day {
			t.Fatal("missed local date", last)
		}
	}
}

func TestOutdoorSeasons(t *testing.T) {
	zone := syntheticSeason(t, 1)
	for day, hours := range map[string]int{"2026-03-01": 23, "2026-09-01": 25} {
		transport := fakeMeteo(func(r *http.Request) (*http.Response, error) {
			q := r.URL.Query()
			if r.URL.Host != "api.open-meteo.com" || r.URL.Path != "/v1/forecast" || len(q) != 7 || q.Get("timeformat") != "unixtime" ||
				q.Get("timezone") != "GMT" || q.Get("latitude") != "0" || q.Get("longitude") != "0" ||
				q.Get("hourly") != "temperature_2m,surface_pressure,cloud_cover,sunshine_duration" ||
				r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
				t.Fatal("unexpected weather disclosure")
			}
			first, _ := time.ParseInLocation(time.DateOnly, day, zone)
			if q.Get("start_date") != first.UTC().Format(time.DateOnly) || q.Get("end_date") != first.AddDate(0, 0, 1).UTC().Format(time.DateOnly) {
				t.Fatal("UTC envelope")
			}
			var stamps []int64
			var temp, sun []int
			for i := 0; i <= hours; i++ {
				stamps = append(stamps, first.UTC().Add(time.Duration(i)*time.Hour).Unix())
				temp = append(temp, i)
				sun = append(sun, i)
			}
			data, _ := json.Marshal(map[string]any{
				"utc_offset_seconds": 0, "hourly_units": map[string]string{"temperature_2m": "°C", "sunshine_duration": "s"},
				"hourly": map[string]any{"time": stamps, "temperature_2m": temp, "sunshine_duration": sun},
			})
			return fixture(string(data)), nil
		})
		o, err := LoadOutdoors("["+sampleCell+"]", transport)
		if err != nil {
			t.Fatal(err)
		}
		o.areas[0].zone = zone
		got, err := o.fetch(t.Context(), &o.areas[0], day, "weather")
		if err != nil || got.Day != day || got.Hours != hours || got.Readings[0].Quality != "complete" ||
			*got.Readings[0].Value != float64(hours-1)/2 || *got.Readings[3].Value != float64(hours*(hours+1))/2 ||
			got.Readings[1].Quality != "unavailable" {
			t.Fatal(got, err)
		}
	}
}

func TestOutdoorCoverage(t *testing.T) {
	transport := fakeMeteo(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "air-quality-api.open-meteo.com" || r.URL.Path != "/v1/air-quality" ||
			!strings.Contains(r.URL.Query().Get("hourly"), "ragweed_pollen") || strings.Contains(r.URL.RawQuery, "temperature") {
			t.Fatal("air scope")
		}
		return fixture(`{"utc_offset_seconds":0,"hourly_units":{"pm2_5":"μg/m³","pm10":"wrong","grass_pollen":"Grains/m³"},
 "hourly":{"time":[1767225600,1767229200,1767312000],"pm2_5":[null,0,99],"pm10":[9,10,20],"grass_pollen":[2,4,100]}}`), nil
	})
	o, err := LoadOutdoors("["+sampleCell+"]", transport)
	if err != nil {
		t.Fatal(err)
	}
	got, err := o.fetch(t.Context(), &o.areas[0], "2026-01-01", "air")
	if err != nil || len(got.Readings) != 8 || got.Readings[0].Quality != "partial" || *got.Readings[0].Value != 0 ||
		got.Readings[1].Value != nil || got.Readings[2].Quality != "unavailable" || *got.Readings[4].Value != 3 {
		t.Fatal(got, err)
	}
	a := area{zone: time.FixedZone("West", -3600)}
	now := time.Date(2026, 1, 2, 0, 30, 0, 0, time.UTC)
	if first, last := a.dates(now); first != "2025-12-25" || last != "2025-12-31" {
		t.Fatal(first, last)
	}
}

func TestOutdoorFractionalDay(t *testing.T) {
	const day = "2026-01-02"
	for _, seconds := range []int{1800, -1800, 2700, -900} {
		first := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC).Add(-time.Duration(seconds) * time.Second)
		next := first.Add(24 * time.Hour)
		calls := 0
		transport := fakeMeteo(func(r *http.Request) (*http.Response, error) {
			calls++
			q := r.URL.Query()
			if q.Get("timezone") != "GMT" || q.Get("timeformat") != "unixtime" ||
				q.Get("start_date") != first.Format(time.DateOnly) || q.Get("end_date") != next.Format(time.DateOnly) {
				t.Fatal("incorrect UTC envelope")
			}
			// A point exactly at the next local midnight belongs to the next day.
			stamps := []int64{first.Unix() - 1, first.Unix(), first.Unix() + 1, next.Unix() - 1, next.Unix()}
			data, _ := json.Marshal(map[string]any{
				"utc_offset_seconds": 0, "hourly_units": map[string]string{"temperature_2m": "°C", "sunshine_duration": "s", "pm10": "μg/m³"},
				"hourly": map[string]any{"time": stamps, "temperature_2m": []any{45, 0, nil, 10, 35}, "sunshine_duration": []int{1, 1, 1, 1, 1}, "pm10": []int{50, 2, 3, 7, 90}},
			})
			return fixture(string(data)), nil
		})
		o, err := LoadOutdoors("["+sampleCell+"]", transport)
		if err != nil {
			t.Fatal(err)
		}
		a := &o.areas[0]
		a.zone = time.FixedZone("Synthetic", seconds)
		if _, last := a.dates(next); last != day {
			t.Fatal("wrong scheduled date", last)
		}
		w, err := o.fetch(t.Context(), a, day, "weather")
		if err != nil || w.Hours != 24 || w.Readings[0].Samples != 2 || *w.Readings[0].Value != 5 || w.Readings[0].Quality != "partial" ||
			w.Readings[3].Quality != "unavailable" || w.Readings[3].Reason != "unaligned_interval" || w.Readings[3].Value != nil {
			t.Fatal(seconds, w, err)
		}
		air, err := o.fetch(t.Context(), a, day, "air")
		if err != nil || air.Readings[1].Samples != 3 || *air.Readings[1].Value != 4 || calls != 2 {
			t.Fatal(seconds, air, err, calls)
		}
	}
}

func TestOutdoorFractionalUTCHours(t *testing.T) {
	const day = "2026-01-02"
	var stamps []int64
	var values []int
	// At +00:45 the local day contains 00:00 through 23:00 UTC.
	first := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	for h := -1; h <= 24; h++ {
		stamps = append(stamps, first.Add(time.Duration(h)*time.Hour).Unix())
		values = append(values, h)
	}
	data, _ := json.Marshal(map[string]any{
		"utc_offset_seconds": 0, "hourly_units": map[string]string{"temperature_2m": "°C"},
		"hourly": map[string]any{"time": stamps, "temperature_2m": values},
	})
	o, err := LoadOutdoors("["+sampleCell+"]", fakeMeteo(func(*http.Request) (*http.Response, error) { return fixture(string(data)), nil }))
	if err != nil {
		t.Fatal(err)
	}
	o.areas[0].zone = time.FixedZone("Synthetic", 2700)
	w, err := o.fetch(t.Context(), &o.areas[0], day, "weather")
	if err != nil || w.Readings[0].Quality != "complete" || w.Readings[0].Samples != 24 || *w.Readings[0].Value != 11.5 {
		t.Fatal(w, err)
	}
}
