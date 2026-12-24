package homeassistant

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

func TestContextConfig(t *testing.T) {
	env := map[string]string{
		"DOCTORINE_HA_URL": "http://localhost", "DOCTORINE_HA_TOKEN": "synthetic",
		"DOCTORINE_HA_SENSORS": `{"main":"sensor.co2"}`, "DOCTORINE_HA_TIMEZONE": "UTC", "DOCTORINE_HA_OWNER_ID": "1",
		"DOCTORINE_HA_CONTEXT_ENTITIES": `{"presence":"person.test","temperature":"sensor.temp","humidity":"sensor.rh","light":"sensor.light"}`,
	}
	get := func(key string) string { return env[key] }
	base, err := LoadConfig(get)
	if err != nil || len(base.entities) > 0 {
		t.Fatal("implicit context", err)
	}
	env["DOCTORINE_HA_CONTEXT_ENABLED"] = "true"
	c, err := LoadConfig(get)
	if err != nil || len(c.entities) != 4 || c.id != base.id || c.autoSync {
		t.Fatal("unexpected mapping or CO2 changes", err)
	}
	for _, key := range []string{"URL", "TOKEN", "SENSORS", "OWNER_ID", "TIMEZONE"} {
		name := "DOCTORINE_HA_" + key
		original := env[name]
		env[name] = ""
		if _, err := LoadConfig(get); err == nil {
			t.Error("allowed missing", name)
		}
		env[name] = original
	}
	for _, raw := range []string{
		"", "{}", "null", "[]", `{"presence":"sensor.test"}`, `{"presence":"person.Test"}`,
		`{"presence":"device_tracker."}`, `{"temperature":"person.test"}`, `{"light":"sensor.co2"}`, `{"other":"sensor.test"}`,
		`{"light":"sensor.a","humidity":"sensor.a"}`, `{"presence":"person.a","presence":"person.b"}`,
		`{"light":"sensor.` + strings.Repeat("x", 201) + `"}`, `{"humidity":"sensor.some-id"}`, `{"light":"sensor.l"}{}`,
	} {
		env["DOCTORINE_HA_CONTEXT_ENTITIES"] = raw
		if _, err := LoadConfig(get); err == nil || err.Error() != "invalid Home Assistant configuration" {
			t.Error("bad config accepted or exposed", raw)
		}
	}
	env["DOCTORINE_HA_CONTEXT_ENTITIES"] = `{"presence":"device_tracker.` + strings.Repeat("x", 200) + `"}`
	if _, err := LoadConfig(get); err != nil {
		t.Error(err)
	}
}

func TestContextNormalization(t *testing.T) {
	for _, tc := range []struct {
		purpose, raw, unit, class string
		want                      float64
		ok                        bool
	}{
		{"temperature", "68", "°F", "temperature", 20, true},
		{"temperature", "-1", "°C", "", -1, true},
		{"temperature", "1", "ppm", "", 0, false},
		{"temperature", "NaN", "°C", "", 0, false},
		{"humidity", "100", "%", "humidity", 100, true},
		{"humidity", "101", "%", "", 0, false},
		{"humidity", "0.2", "ratio", "", 0, false},
		{"humidity", "1", "%", "battery", 0, false},
		{"light", "0", "lx", "illuminance", 0, true},
		{"light", "2", "lux", "", 2, true},
		{"light", "-1", "lx", "", 0, false},
		{"light", "1", "W", "", 0, false},
		{"light", "+Inf", "lx", "", 0, false},
	} {
		s := state{State: tc.raw}
		s.Attributes.Unit, s.Attributes.Class = tc.unit, tc.class
		p := normalize(tc.purpose, s)
		if p.known() != tc.ok || tc.ok && *p.Value != tc.want {
			t.Error(tc)
		}
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	points := []contextPoint{}
	for i, raw := range []string{"home", "not_home", "unavailable", "home", "private-label", "not_home", "not_home"} {
		p := normalize("presence", state{Updated: start.Add(time.Duration(i) * time.Minute), State: raw})
		if !p.known() && p.Presence != "unknown" {
			t.Fatal("unrecognized state retained")
		}
		points = append(points, p)
	}
	points = append(points, contextPoint{At: start.Add(30 * time.Minute), Presence: "home"})
	summary := summarizeContext(points, start.Add(30*time.Second), start.Add(time.Hour))
	if summary.Home != 30 || summary.Away != 60 || summary.Transitions != 1 || summary.Gap != 3480 || summary.Average != nil {
		t.Fatal(summary)
	}
}

func setupContext(t *testing.T, serverURL string) fixture {
	t.Helper()
	f := setup(t, serverURL)
	f.config.entities = map[string]string{"presence": "person.test", "temperature": "sensor.temp"}
	f.check(t, "POST", "/connect", `{"room_id":"east"}`, 204)
	return f
}

func (f fixture) grantContext(t *testing.T, purpose string, granted bool) {
	t.Helper()
	_, err := f.pool.Exec(t.Context(), `INSERT INTO source_consents(owner_id,source,purpose,granted,revision)
 VALUES($1,$2,$3,$4,1) ON CONFLICT(owner_id,source,purpose) DO UPDATE SET granted=$4,revision=source_consents.revision+1`,
		f.owner, sourceID, purpose, granted)
	if err != nil {
		t.Fatal(err)
	}
}

func (f fixture) contextBody(purpose string, revision int, extra string) string {
	return fmt.Sprintf(`{"account_id":%d,"purpose":%q,"revision":%d%s}`, f.owner, purpose, revision, extra)
}

func TestContextLifecycle(t *testing.T) {
	var calls atomic.Int32
	now := time.Now().In(syntheticConfig(t, "http://localhost", 1).zone)
	y, m, d := now.Date()
	start := time.Date(y, m, d-1, 1, 0, 0, 0, now.Location())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Query().Get("filter_entity_id") != "person.test" {
			t.Error("unscoped request")
		}
		fmt.Fprintf(w, `[[{"entity_id":"person.test","state":"home","last_updated":%q,"attributes":{"private":"discard"}},
  {"entity_id":"person.test","state":"not_home","last_updated":%q},
  {"entity_id":"person.test","state":"private-label","last_updated":%q},
  {"entity_id":"sensor.temp","state":"99","last_updated":%q}]]`,
			start.Format(time.RFC3339), start.Add(time.Minute).Format(time.RFC3339), start.Add(2*time.Minute).Format(time.RFC3339), start.Format(time.RFC3339))
	}))
	defer server.Close()
	f := setupContext(t, server.URL)
	body := f.contextBody("presence", 1, "")
	const path = "/context/sync"
	f.check(t, "POST", path, body, 403)
	f.grantContext(t, "presence", true)
	f.check(t, "POST", path, f.contextBody("temperature", 1, ""), 403)
	f.check(t, "POST", path, f.contextBody("light", 1, ""), 409)
	f.check(t, "POST", path, f.contextBody("presence", 1, `,"entity":"test"`), 400)
	other := f
	other.owner++
	other.check(t, "POST", path, body, 400)
	other.check(t, "POST", path, other.contextBody("presence", 1, ""), 409)
	if calls.Load() != 0 {
		t.Fatal("request without consent")
	}
	for range 2 {
		f.check(t, "POST", path, body, 204)
	}
	if calls.Load() != 16 {
		t.Fatal("unexpected history requests", calls.Load())
	}
	day := "/context?day=" + start.Format(time.DateOnly)
	if !strings.Contains(other.check(t, "GET", day, "", 200), `"types":[]`) {
		t.Fatal("owner leak")
	}
	var result contextDay
	if err := json.Unmarshal([]byte(f.check(t, "GET", day, "", 200)), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Types) != 2 || !result.Fallback || result.Types[0].Day.Home != 60 || result.Types[0].Sleep.Transitions != 1 ||
		result.Types[0].Day.Away != 0 || result.Types[1].Day.Covered != 0 {
		t.Fatal(result)
	}
	var data string
	err := f.pool.QueryRow(t.Context(), `SELECT json_agg(p)::text FROM home_context_points p WHERE owner_id=$1`, f.owner).Scan(&data)
	if err != nil || strings.Count(data, "observed_at") != 3 || strings.Contains(data, "private") || strings.Contains(data, "person.") ||
		!strings.Contains(data, "unknown") || strings.Contains(data, "discard") {
		t.Fatal("unexpected stored data", err)
	}
	f.check(t, "POST", "/disconnect", "", 204)
	f.check(t, "POST", path, body, 409)
	if !strings.Contains(f.check(t, "GET", day, "", 200), `"home_seconds":60`) {
		t.Fatal("disconnect lost history")
	}
	f.check(t, "DELETE", "", "", 204)
	var count int
	if err := f.pool.QueryRow(t.Context(), `SELECT count(*) FROM home_context_points WHERE owner_id=$1`, f.owner).Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}

func TestContextNumericSleep(t *testing.T) {
	end := time.Now().UTC().Truncate(time.Second).Add(-time.Minute)
	start := end.Add(-5 * time.Minute)
	at := start.Add(-time.Minute)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("filter_entity_id") != "sensor.temp" {
			t.Error("wrong entity")
		}
		var events []state
		for i, raw := range []string{"68", "50", "unavailable", "68"} {
			s := point("temp", at.Add(time.Duration(i)*2*time.Minute), raw)
			s.Attributes.Unit = "°F"
			events = append(events, s)
		}
		json.NewEncoder(w).Encode([][]state{events})
	}))
	defer server.Close()
	f := setupContext(t, server.URL)
	f.grantContext(t, "temperature", true)
	zone := f.config.zone
	sleep := measurements.Sample{SampleID: "sleep", Revision: 1, Metric: "sleep", Definition: "total", Unit: "min", Value: 5, ObservedAt: &start, EndedAt: &end, Timezone: zone.String(), Quality: "measured"}
	err := measurements.NewStore(f.pool).Import(t.Context(), f.owner, measurements.Source{SourceID: "watch", Profile: "one", Priority: 1}, []measurements.Sample{sleep}, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.check(t, "POST", "/context/sync", f.contextBody("temperature", 1, ""), 204)
	var result contextDay
	day := "/context?day=" + end.In(zone).Format(time.DateOnly)
	if err := json.Unmarshal([]byte(f.check(t, "GET", day, "", 200)), &result); err != nil {
		t.Fatal(err)
	}
	s := result.Types[1].Sleep
	if result.Fallback || s.Covered != 60 || s.Gap != 240 || s.Average == nil || *s.Average != 20 {
		t.Fatal(result)
	}
}

func TestPresenceElapsedDay(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	points := []contextPoint{{At: start, Presence: "home"}, {At: start.Add(5 * time.Minute), Presence: "away"}}
	midnight := start.AddDate(0, 0, 1)
	for _, hours := range []int{0, 12, 24, 27} {
		now := start.Add(time.Duration(hours) * time.Hour)
		got := summarizeContext(points, start, elapsedDayEnd(midnight, now))
		if got.Gap != max(0, float64(min(hours, 24)*3600-300)) || got.Home+got.Gap != got.Duration {
			t.Fatal(hours, got)
		}
	}
}
