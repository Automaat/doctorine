package journal

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

func TestHealthKitSleepAcrossSourceDays(t *testing.T) {
	wake := time.Date(2026, 1, 1, 23, 30, 0, 0, time.UTC)
	start := wake.Add(-7 * time.Hour)
	local := wake.In(time.FixedZone("+02:00", 2*60*60))
	minutes := 420.0
	change := healthChange{ID: "2026-01-01", At: &start, End: &local, Value: &minutes, Unit: "min"}
	if !change.valid("sleep", wake.Add(time.Hour)) {
		t.Fatal("UTC wake date rejected")
	}
	phone := measurements.Reading{
		Source: measurements.Source{SourceID: "healthkit", Profile: "personal", Priority: 40},
		Sample: change.samples("sleep")[0], Day: change.ID,
	}
	change.ID = local.Format(time.DateOnly)
	if change.valid("sleep", wake.Add(time.Hour)) {
		t.Fatal("accepted a source-local date as the HealthKit UTC identity")
	}
	export := phone
	export.Source = measurements.Source{SourceID: "health-auto-export", Profile: "personal", Priority: 20}
	export.Day, export.Timezone, export.Quality = change.ID, "+02:00", "measured"
	later := start.Add(15 * time.Minute)
	export.ObservedAt, export.Value = &later, 405
	timeline := Timeline{Days: []TimelineDay{{Day: phone.Day}, {Day: export.Day}}}
	timeline.align(nil, []measurements.Reading{phone, export})
	first, next := newComparisonDay(wake), newComparisonDay(local)
	first.applyTimeline(&timeline.Days[0])
	next.applyTimeline(&timeline.Days[1])
	if _, counted := first.values["sleep"]; counted || next.values["sleep"].value != export.Value {
		t.Fatal("overlapping sleep must contribute once on the preferred wake date")
	}
	if first.offset != nil || next.offset != nil {
		t.Fatal("source date supplied unsupported device offset evidence")
	}
}

func TestHealthKitComparisonCoverage(t *testing.T) {
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	zero := 0.0
	change := healthChange{ID: "2026-01-01", At: &day, Value: &zero, Unit: "count"}
	closed := day.AddDate(0, 0, 1)
	for _, coverage := range []string{"absent", "", "partial", "unknown", "complete"} {
		d := newComparisonDay(day)
		timeline := Timeline{Days: []TimelineDay{{Day: d.date}}}
		if coverage != "absent" {
			change.Coverage = coverage
			if coverage == "complete" {
				change.FirstDay = "2025-12-31"
			}
			if !change.valid("steps", closed) {
				t.Fatalf("rejected observed zero with coverage %q", coverage)
			}
			s := change.samples("steps")[0]
			if s.Value != 0 || (s.Quality == "partial") != (coverage != "complete") {
				t.Fatalf("wrong stored observation for %q", coverage)
			}
			timeline.align(nil, []measurements.Reading{{
				Source: measurements.Source{SourceID: "healthkit", Profile: "personal", Priority: 40},
				Sample: s, Day: change.ID,
			}})
		}
		d.applyTimeline(&timeline.Days[0])
		_, seen := d.values["steps"]
		high, meal := d.arms["meal"]
		_, private := d.arms["private_activity"]
		if seen != (coverage == "complete") || meal != seen || private != seen || high {
			t.Fatalf("misclassified %q step coverage", coverage)
		}
	}
	if change.valid("steps", closed.Add(-time.Second)) {
		t.Fatal("accepted complete coverage on an open UTC day")
	}
	change.FirstDay = change.ID
	if change.valid("steps", closed) {
		t.Fatal("accepted complete coverage on the opt-in day")
	}
	change.FirstDay, change.Coverage = "", "estimated"
	if change.valid("steps", closed) {
		t.Fatal("accepted unknown coverage label")
	}
	if (healthChange{ID: change.ID, Deleted: true, Coverage: "partial"}).valid("steps", closed) {
		t.Fatal("accepted metadata on withdrawal")
	}
}

func TestHealthKitStrictInput(t *testing.T) {
	const header = `{"account_id":1,"client_id":2,"consent_revision":1,"metric":"steps","cursor":0,"batch_id":"01234567-89ab-4cde-8012-3456789abcde","changes":[`
	const point = `{"id":"2026-01-02","at":"2026-01-02T00:00:00Z","value":0,"unit":"count"}`
	const body = header + point + "]}"
	valid := func(raw string) bool {
		r := httptest.NewRequestWithContext(t.Context(), "POST", "/api/sync/healthkit/v1", strings.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		var b healthRequest
		return decodeUpload(httptest.NewRecorder(), r, 64<<10, &b) && b.valid(time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC))
	}
	if !valid(body) {
		t.Fatal("observed zero rejected")
	}
	for _, pair := range [][2]string{
		{`"value":0,`, ""},
		{`"value":0`, `"value":null`},
		{`"value":0`, `"value":0.1`},
		{`"value":0`, `"value":-1`},
		{"count\"", "kg\""},
		{"steps", "journal"},
		{`"cursor":0`, `"cursor":0,"Cursor":1`},
		{`"cursor":0,`, ""},
		{point, point + "," + point},
		{"2026-01-02T", "2026-01-03T"},
		{`"at"`, `"deleted":true,"at"`},
		{`"at"`, `"source":"manual","at"`},
		{`"at"`, `"pulse":60,"at"`},
		{`"at"`, `"diastolic":70,"at"`},
	} {
		if valid(strings.Replace(body, pair[0], pair[1], 1)) {
			t.Errorf("accepted %q", pair[1])
		}
	}
	if valid(body + strings.Repeat(" ", 64<<10)) {
		t.Fatal("oversized batch")
	}
	for _, sample := range []struct{ metric, fields string }{
		{"sleep", `"end":"2026-01-02T02:00:00Z","unit":"min","value":90`},
		{"resting_heart_rate", `"unit":"bpm","value":58`},
		{"weight", `"unit":"kg","value":72.5`},
		{"blood_pressure", `"unit":"mmHg","value":120,"diastolic":80`},
	} {
		id := "2026-01-02"
		if sample.metric == "weight" || sample.metric == "blood_pressure" {
			id = strings.Repeat("a", 64)
		}
		input := strings.Replace(header, "steps", sample.metric, 1) + `{"id":"` + id + `","at":"2026-01-02T00:00:00Z",` + sample.fields + "}]}"
		if !valid(input) || valid(strings.Replace(input, "unit", "unsupported", 1)) {
			t.Error(sample.metric)
		}
		if valid(strings.Replace(input, `"value":`, `"value":-`, 1)) {
			t.Error("negative value")
		}
		if sample.metric == "blood_pressure" && valid(strings.Replace(input, `,"diastolic":80`, "", 1)) {
			t.Fatal("partial pressure")
		}
		if sample.metric == "sleep" && valid(strings.Replace(input, "90", "125", 1)) {
			t.Fatal("sleep over interval")
		}
	}
}
