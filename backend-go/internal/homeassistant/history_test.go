package homeassistant

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

func syntheticConfig(t *testing.T, base string, owner int) *Config {
	t.Helper()
	return syntheticConfigWithAutoSync(t, base, owner, "")
}

func syntheticConfigWithAutoSync(t *testing.T, base string, owner int, autoSync string) *Config {
	t.Helper()
	cfg, err := LoadConfig(func(key string) string {
		return map[string]string{
			"DOCTORINE_HA_URL":       base,
			"DOCTORINE_HA_TOKEN":     "synthetic-only",
			"DOCTORINE_HA_OWNER_ID":  strconv.Itoa(owner),
			"DOCTORINE_HA_TIMEZONE":  "Europe/Warsaw",
			"DOCTORINE_HA_SENSORS":   `{"east":"sensor.east","west":"sensor.west"}`,
			"DOCTORINE_HA_AUTO_SYNC": autoSync,
		}[key]
	})
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestConfig(t *testing.T) {
	cfg, err := LoadConfig(func(string) string { return "" })
	if err != nil || cfg.owner != 0 {
		t.Fatal("disabled configuration")
	}
	for _, base := range []string{"http://user:private@localhost", "http://localhost?secret=private", "http://localhost/path", "file:///tmp"} {
		_, err := LoadConfig(func(k string) string {
			if k == "DOCTORINE_HA_URL" {
				return base
			}
			return "private"
		})
		if err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("invalid configuration must fail without values")
		}
	}
	if _, err := dialLocal(t.Context(), "tcp", "192.0.2.1:8123"); !errors.Is(err, errConfig) {
		t.Fatalf("public target: %v", err)
	}
}

func point(room string, at time.Time, value string) state {
	s := state{Entity: "sensor." + room, State: value, Updated: at}
	s.Attributes.Unit = "ppm"
	return s
}

func TestScopedHistory(t *testing.T) {
	now := time.Date(2026, 3, 29, 1, 10, 0, 0, time.UTC)
	at := func(minutes int) time.Time { return now.Add(time.Duration(minutes) * time.Minute) }
	wrong := point("east", at(-8), "912")
	wrong.Attributes.Unit = "ppb"
	other := point("east", at(-7), "8")
	other.Attributes.Class = "carbon_monoxide"
	last := point("east", at(-1), "700")
	last.Changed, last.Updated = last.Updated, time.Time{}
	history := [][]state{
		{
			point("east", at(-60), "600"), point("east", at(-35), "700"), point("east", at(-34), "unavailable"),
			point("east", at(-31), "unknown"), point("east", at(-29), "NaN"), point("east", at(-20), "850"), wrong, other,
			last, point("east", at(-6), "900"), point("east", at(1), "1900"),
		},
		{point("west", at(-18), "500"), point("west", at(-9), "550"), point("west", at(-4), "unknown")},
		{point("ignored", at(-1), "3000"), point("west", at(-9*24*60), "2000")},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		start, e1 := time.Parse(time.RFC3339, strings.TrimPrefix(r.URL.Path, "/api/history/period/"))
		end, e2 := time.Parse(time.RFC3339, q.Get("end_time"))
		if r.Method != http.MethodGet || e1 != nil || e2 != nil || end.After(now) ||
			end.Sub(start) > 24*time.Hour+time.Second || q.Get("filter_entity_id") != "sensor.east,sensor.west" ||
			q.Get("skip_initial_state") != "1" || q.Get("significant_changes_only") != "0" ||
			r.Header.Get("Authorization") != "Bearer synthetic-only" {
			t.Error("unexpected request")
		}
		json.NewEncoder(w).Encode(history)
	}))
	defer server.Close()
	c := syntheticConfig(t, server.URL, 1)
	for range 2 {
		got, status := c.history(t.Context(), now)
		if status != "missing" || len(got) != 7 {
			t.Fatalf("state=%s samples=%+v", status, got)
		}
		n := summarize(now, now, c.zone, "east", nil, wrap(got))[0]
		if !n.Fallback || n.Duration != 8*3600 || n.Covered != 300 || *n.Average != 900 || *n.Peak != 900 {
			t.Fatalf("spring night %+v", n)
		}
		for _, s := range got {
			if s.Unit != "ppm" || strings.Contains(s.SampleID, "sensor") || s.Timezone != "Europe/Warsaw" {
				t.Fatal(s)
			}
		}
	}
}

func TestDailyHistoryBoundaries(t *testing.T) {
	now := time.Date(2026, 10, 25, 8, 0, 0, 0, time.UTC)
	boundary := now.Add(-25 * time.Hour)
	before := boundary.Add(-time.Minute)
	var requests atomic.Int32
	// Eight full responses together exceed the single-response limit.
	padding := strings.Repeat(" ", maxHistoryBytes/8)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start, err := time.Parse(time.RFC3339, strings.TrimPrefix(r.URL.Path, "/api/history/period/"))
		end, endErr := time.Parse(time.RFC3339, r.URL.Query().Get("end_time"))
		if err != nil || endErr != nil || end.Sub(start) > 25*time.Hour+time.Second {
			t.Error("expected a bounded history query")
		}
		if requests.Add(1) == 16 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		var series []state
		for _, at := range []time.Time{before, boundary, boundary.Add(time.Minute)} {
			if at.After(start) && at.Before(end) {
				series = append(series, point("east", at, "710"))
			}
		}
		if requests.Load() <= 8 {
			fmt.Fprint(w, padding)
		}
		json.NewEncoder(w).Encode([][]state{series})
	}))
	defer server.Close()
	c := syntheticConfig(t, server.URL, 1)
	got, status := c.history(t.Context(), now)
	if len(got) != 3 || status != "missing" || got[0].EndedAt == nil || !got[0].EndedAt.Equal(boundary) ||
		got[1].EndedAt == nil || !got[1].EndedAt.Equal(boundary.Add(time.Minute)) {
		t.Fatalf("lost or duplicated a boundary reading: %s %+v", status, got)
	}
	got, status = c.history(t.Context(), now)
	if got != nil || status != "failed" {
		t.Fatal("late failure must discard partial history")
	}
}

func wrap(samples []measurements.Sample) []measurements.Reading {
	out := make([]measurements.Reading, 0, len(samples))
	for _, s := range samples {
		out = append(out, measurements.Reading{Source: measurements.Source{SourceID: sourceID, Profile: profile, Priority: 1}, Sample: s})
	}
	return out
}

func TestFailures(t *testing.T) {
	for _, tc := range []struct {
		code       int
		body, want string
	}{
		{401, "sensitive", "denied"},
		{403, "sensitive", "denied"},
		{500, "sensitive", "failed"},
		{302, "sensitive", "failed"},
		{200, "invalid", "failed"},
		{200, "[]", "missing"},
	} {
		t.Run(fmt.Sprint(tc.code, tc.want), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/redirect" {
					t.Error("followed redirect")
				}
				w.Header().Set("Location", "/redirect")
				w.WriteHeader(tc.code)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			got, result := syntheticConfig(t, server.URL, 1).history(t.Context(), time.Now())
			if len(got) != 0 || result != tc.want {
				t.Fatal(result)
			}
		})
	}
}

func TestSleepIntervals(t *testing.T) {
	zone := syntheticConfig(t, "http://localhost", 1).zone
	date := time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC)
	start := date.Add(-3 * time.Hour)
	wake := date.Add(2 * time.Hour)
	prior := start.Add(-time.Minute)
	first := start.Add(time.Minute)
	second := first.Add(3 * time.Minute)
	last := wake.Add(-time.Minute)
	after := wake.Add(time.Minute)
	east := convert("east", zone.String(), []state{
		point("east", prior, "800"), point("east", first, "600"), point("east", second, "5000"),
		point("east", last, "1000"), point("east", after, "1200"),
	})
	readings := wrap(east)
	west := convert("west", zone.String(), []state{point("west", prior, "9000"), point("west", first, "9000")})
	readings = append(readings, wrap(west)...)
	fallback := summarize(date, date, zone, "east", nil, readings)[0]
	if !fallback.Fallback || fallback.Duration != 10*3600 {
		t.Fatalf("autumn %+v", fallback)
	}
	sleep := measurements.Reading{
		Day: "2026-10-25", Source: measurements.Source{SourceID: "watch", Profile: "one", Priority: 1},
		Sample: measurements.Sample{Metric: "sleep", SampleID: "main", ObservedAt: &start, EndedAt: &wake},
	}
	nap := sleep
	nap.SampleID, nap.ObservedAt = "nap", &last
	lower := sleep
	lower.Priority, lower.ObservedAt = 2, &prior
	readings = append(readings, nap, sleep, lower)
	result := summarize(date, date.AddDate(0, 0, 1), zone, "east", []roomChange{{"2026-10-26", "west"}}, readings)
	n := result[0]
	if n.Fallback || n.SleepSampleID != "main" || n.Duration != 5*3600 || n.Covered != 300 || *n.Average != 720 || *n.Peak != 5000 {
		t.Fatalf("aligned %+v", n)
	}
	if n.RoomID != "east" || result[1].RoomID != "west" || result[1].Average != nil || result[1].Peak != nil || result[1].Covered != 0 {
		t.Fatalf("room change %+v", result)
	}
}
