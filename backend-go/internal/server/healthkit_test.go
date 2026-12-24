package server

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/journal"
	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

const (
	healthPath    = "sync/healthkit/v1"
	healthProbe   = `{"account_id":1,"client_id":1,"consent_revision":1,"metric":"blood_pressure"}`
	healthGrant   = `{"account_id":1,"scopes":{"healthkit_blood_pressure":1}}`
	healthConsent = `{"account_id":1,"source":"device","purpose":"healthkit_blood_pressure","revision":1,"granted":true}`
)

func healthBatch(cursor int, fields string) string {
	return fmt.Sprintf(`%s,"cursor":%d,"batch_id":"01234567-89ab-4cde-8012-%012d","changes":[{"id":"%s",%s}]}`,
		strings.TrimSuffix(healthProbe, "}"), cursor, cursor, strings.Repeat("a", 64), fields)
}

func TestHealthKitMonitorAcrossMidnight(t *testing.T) {
	f := newSyncFixture(t)
	f.call(t, "alice", "POST", "consents", healthConsent, 200)
	f.call(t, "alice", "POST", "consents", strings.Replace(healthConsent, "blood_pressure", "steps", 1), 200)
	f.call(t, "alice", "POST", "consents", pressureConsent, 200)
	phone := f.enroll(t, `{"account_id":1,"scopes":{"healthkit_blood_pressure":1,"healthkit_steps":1}}`)
	monitor := f.enroll(t, pressureGrant)
	f.call(t, monitor, "POST", "sync/v1", pressureBatch(0, reading), 200)

	// The monitor's 00:01 at +02:00 is still the previous UTC day.
	const pair = `"at":"2026-01-01T22:01:00Z","value":121,"diastolic":81,"unit":"mmHg","pulse":67`
	f.call(t, phone, "POST", healthPath, healthBatch(0, pair), 200)
	h := f.pressureHistory(t, "alice", 2, 1)
	bySource := make(map[string]measurements.PressureReading)
	for _, row := range h.Readings {
		bySource[row.SourceID] = row
	}
	utc, local := bySource["healthkit"], bySource["fhir-monitor"]
	if utc.Included || !local.Included || utc.Pulse == nil || *utc.Pulse != 67 {
		t.Fatal("duplicate contributed to summary or lost its own pulse")
	}
	const oneDay = "?from=2026-01-01&to=2026-01-01"
	var clipped measurements.PressureHistory
	raw := f.call(t, "alice", "GET", "blood-pressure"+oneDay, "", 200)
	if json.Unmarshal([]byte(raw), &clipped) != nil || len(clipped.Readings) != 1 || clipped.Summary.Count != 0 {
		t.Fatal("range boundary changed pressure eligibility")
	}
	if strings.Contains(f.call(t, "alice", "GET", "measurements/daily"+oneDay+"&metrics=blood_pressure", "", 200), "healthkit") {
		t.Fatal("orphaned pressure component in daily selection")
	}
	if !utc.ObservedAt.Equal(local.ObservedAt) || utc.Day != "2026-01-01" || local.Day != "2026-01-02" ||
		utc.Timezone != "UTC" || local.Timezone != "+02:00" || utc.Priority != 40 || local.Priority != 30 {
		t.Fatal("source clocks or priorities changed")
	}

	corrected := strings.Replace(pair, "2026-01-01T22:01:00Z", "2026-01-02T00:02:00Z", 1)
	f.call(t, phone, "POST", healthPath, healthBatch(1, corrected), 200)
	h = f.pressureHistory(t, "alice", 2, 1)
	for _, row := range h.Readings {
		if row.Day != local.Day || row.Included != (row.SourceID == local.SourceID) {
			t.Fatal("correction left an old day or displaced the monitor")
		}
	}
	f.call(t, phone, "POST", healthPath, healthBatch(2, `"deleted":true`), 200)
	left := f.pressureHistory(t, "alice", 1, 1).Readings[0]
	if left.Source != local.Source || left.GroupID != local.GroupID || !left.ObservedAt.Equal(local.ObservedAt) {
		t.Fatal("withdrawing HealthKit changed the monitor record")
	}
	checkHealthKitCoverageCorrection(t, f, phone)
}

func checkHealthKitCoverageCorrection(t *testing.T, f *syncFixture, phone string) {
	t.Helper()
	const zero = `"at":"2026-01-02T00:00:00Z","unit":"count","value":0`
	changes := []string{
		zero + `,"coverage":"partial"`,
		zero + `,"coverage":"complete","first_day":"2026-01-01"`,
		`"deleted":true`,
	}
	for cursor, fields := range changes {
		payload := strings.NewReplacer("blood_pressure", "steps", strings.Repeat("a", 64), "2026-01-02").Replace(healthBatch(cursor, fields))
		receipt := f.call(t, phone, "POST", healthPath, payload, 200)
		if f.call(t, phone, "POST", healthPath, payload, 200) != receipt {
			t.Fatal("coverage replay changed its receipt")
		}
	}
	var history []string
	err := f.pool.QueryRow(t.Context(), `SELECT array_agg(quality ORDER BY revision) FROM measurement_samples
 WHERE owner_id=1 AND source_id='healthkit' AND profile='personal' AND sample_id='steps:2026-01-02' AND value=0`).Scan(&history)
	if err != nil || strings.Join(history, ",") != "partial,measured,retracted" {
		t.Fatal("coverage correction, replay or withdrawal changed observed zero", err)
	}
}

func TestHealthKitConsentBeforeSelection(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	consent := strings.Replace(healthConsent, "blood_pressure", "steps", 1)
	f.call(t, "alice", "POST", "consents", consent, 200)
	f.call(t, "alice", "POST", "consents", healthConsent, 200)
	phone := f.enroll(t, `{"account_id":1,"scopes":{"healthkit_blood_pressure":1,"healthkit_steps":1}}`)
	f.call(t, phone, "POST", healthPath, healthBatch(0, `"at":"2026-01-02T03:00:00Z","value":121,"diastolic":81,"unit":"mmHg"`), 200)
	const fields = `"at":"2026-01-02T00:00:00Z","value":0,"unit":"count","coverage":"complete","first_day":"2026-01-01"`
	steps := strings.NewReplacer("blood_pressure", "steps", strings.Repeat("a", 64), "2026-01-02").Replace(healthBatch(0, fields))
	f.call(t, phone, "POST", healthPath, steps, 200)
	check := func(want int) {
		t.Helper()
		const request = `{"account_id":1,"from":"2026-01-03","to":"2026-01-09","question":"all","include_previous":true}`
		var report journal.ComparisonReport
		raw := f.call(t, "alice", "POST", "journal/comparisons", request, 200)
		if json.Unmarshal([]byte(raw), &report) != nil || report.Previous == nil || report.Previous.Coverage["steps"] != want ||
			report.Coverage["steps"] != 0 || len(report.Previous.OffsetDays) != 0 {
			t.Fatal("wrong paired coverage or inferred clock", want)
		}
	}
	check(1)
	// A preferred explicit window starts on the UTC day but ends on the next source day.
	start := time.Date(2026, 1, 2, 22, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	src := measurements.Source{SourceID: "garmin-personal", Profile: "alice", Priority: 10}
	window := measurements.Sample{
		SampleID: "window", Revision: 1, Metric: "steps", Definition: "daily_total", Unit: "count", Value: 123,
		ObservedAt: &start, EndedAt: &end, Timezone: "Etc/GMT-2", Quality: "reported",
	}
	if err := measurements.NewStore(f.pool).Import(t.Context(), 1, src, []measurements.Sample{window}, nil); err != nil {
		t.Fatal(err)
	}
	check(1) // Garmin lacks comparison consent, so it cannot hide HealthKit.
	const path = "journal/timeline?from=2026-01-02&to=2026-01-02"
	if strings.Contains(f.call(t, "alice", "GET", path, "", 200), "healthkit") {
		t.Fatal("timeline clipped before overlap filtering")
	}
	f.call(t, "alice", "POST", "consents", strings.NewReplacer("true", "false", `"revision":1`, `"revision":2`).Replace(consent), 200)
	check(0)
	f.pressureHistory(t, "alice", 1, 1)
	f.call(t, "alice", "POST", "consents", strings.Replace(consent, `"revision":1`, `"revision":3`, 1), 200)
	check(0)
	other := f.enroll(t, `{"account_id":1,"scopes":{"healthkit_steps":3}}`)
	f.call(t, other, "POST", healthPath, strings.NewReplacer(`"client_id":1`, `"client_id":2`, `"consent_revision":1`, `"consent_revision":3`).Replace(steps), 200)
	check(1)
	f.call(t, "alice", "POST", "sync/clients/revoke", `{"account_id":1,"id":2}`, 200)
	check(0)
}

func TestHealthKitAPI(t *testing.T) {
	f := newSyncFixture(t)
	f.call(t, "alice", "POST", "sync/clients", healthGrant, 403)
	for _, grant := range []string{healthConsent, pressureConsent, strings.Replace(healthConsent, "blood_pressure", "steps", 1)} {
		f.call(t, "alice", "POST", "consents", grant, 200)
	}
	f.call(t, "alice", "POST", "sync/clients", `{"account_id":1,"scopes":{"pressure":1,"healthkit_blood_pressure":1}}`, 400)
	token := f.enroll(t, `{"account_id":1,"scopes":{"healthkit_blood_pressure":1,"healthkit_steps":1}}`)
	monitor := f.enroll(t, pressureGrant)
	f.call(t, token, "POST", "sync/v1", pressureBatch(0, reading), 403)
	f.call(t, monitor, "POST", healthPath, strings.Replace(healthProbe, `"client_id":1`, `"client_id":2`, 1), 403)
	f.call(t, monitor, "POST", "sync/v1", pressureBatch(0, reading), 200)
	f.call(t, token, "POST", healthPath, healthBatch(0, `"at":"2026-01-02T03:00:00Z","value":121,"diastolic":81,"unit":"mmHg"`), 200)
	h := f.pressureHistory(t, "alice", 2, 1)
	for _, p := range h.Readings {
		if p.Included != (p.SourceID == "fhir-monitor") || p.SourceID == "healthkit" && p.Priority != 40 {
			t.Fatal("wrong pressure priority")
		}
	}
	f.pressureHistory(t, "bravo", 0, 0)
	const steps = `{"account_id":1,"client_id":1,"consent_revision":1,"metric":"steps","cursor":0,
 "batch_id":"01234567-89ab-4cde-8012-3456789abcde","changes":[{"id":"2026-01-02","at":"2026-01-02T00:00:00Z","unit":"count","value":0}]}`
	f.call(t, token, "POST", healthPath, steps, 200)
	f.restart()
	list := f.call(t, "alice", "GET", "sync/clients", "", 200)
	var clients []struct {
		ID     int `json:"id"`
		Cursor int `json:"cursor"`
		Health map[string]struct {
			Cursor   int       `json:"cursor"`
			LastSync time.Time `json:"last_sync"`
		} `json:"healthkit"`
	}
	if err := json.Unmarshal([]byte(list), &clients); err != nil || len(clients) != 2 || clients[0].Health != nil || clients[0].Cursor != 1 || clients[1].ID != 1 || clients[1].Cursor != 0 {
		t.Fatal("client cursors mixed", err)
	}
	for _, purpose := range []string{"healthkit_steps", "healthkit_blood_pressure"} {
		stream := clients[1].Health[purpose]
		if stream.Cursor != 1 || stream.LastSync.IsZero() {
			t.Fatal("missing stream status", purpose)
		}
	}
	if strings.Contains(list, token) || strings.Contains(list, "batch") || strings.TrimSpace(f.call(t, "bravo", "GET", "sync/clients", "", 200)) != "[]" {
		t.Fatal("client metadata leaked")
	}
	checkHealthExport(t, f, token)
	f.call(t, "alice", "DELETE", "account", `{"id":1,"confirm":"DELETE alice"}`, 204)
	f.call(t, token, "POST", healthPath, steps, 401)
	var empty bool
	if err := f.pool.QueryRow(t.Context(), `SELECT NOT EXISTS(SELECT FROM healthkit_streams)
 AND NOT EXISTS(SELECT FROM measurement_samples WHERE source_id='healthkit')`).Scan(&empty); err != nil || !empty {
		t.Fatal("HealthKit rows survived account erasure", err)
	}
}

func checkHealthExport(t *testing.T, f *syncFixture, token string) {
	t.Helper()
	for _, owner := range []string{"alice", "bravo"} {
		data := f.call(t, owner, "GET", "account/export", "", 200)
		z, err := zip.NewReader(strings.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"healthkit_streams.jsonl", "measurement_samples.jsonl"} {
			r, err := z.Open(name)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := io.ReadAll(r)
			r.Close()
			if err != nil {
				t.Fatal(err)
			}
			content := string(raw)
			if strings.Contains(content, token) || strings.Contains(content, "batch") || strings.Contains(content, "token_hash") {
				t.Fatal("private sync metadata exported")
			}
			if owner == "bravo" && content != "" {
				t.Fatal("cross-account export")
			}
			if owner == "alice" && (!strings.Contains(content, `"metric":"steps"`) || !strings.Contains(content, `"metric":"blood_pressure"`)) {
				t.Fatal("missing records", name)
			}
		}
	}
}

func TestHealthKitReceiver(t *testing.T) {
	f := newSyncFixture(t)
	f.call(t, "alice", "POST", "consents", healthConsent, 200)
	healthToken := f.enroll(t, healthGrant)
	other := f.enroll(t, healthGrant)
	ctx := t.Context()
	const pair = `"at":"2026-01-02T02:00:00Z","value":122,"diastolic":75,"unit":"mmHg"`
	first := healthBatch(0, pair+`,"pulse":61`)
	for _, token := range []string{"alice", healthToken + "3", auth.PersonalTokenPrefix + "alice"} {
		f.call(t, token, "POST", healthPath, first, 401)
	}
	f.call(t, healthToken, "POST", healthPath, strings.Replace(first, `"account_id":1`, `"account_id":2`, 1), 401)
	f.call(t, healthToken, "POST", healthPath, strings.Replace(healthProbe, "blood_pressure", "steps", 1), 403)
	f.call(t, healthToken, "POST", healthPath, strings.Replace(healthProbe, `"consent_revision":1`, `"consent_revision":2`, 1), 403)
	f.call(t, healthToken, "POST", healthPath, strings.Replace(first, `,"diastolic":75`, "", 1), 400)
	result := f.call(t, healthToken, "POST", healthPath, first, 200)
	for _, request := range []string{first, healthProbe} {
		if f.call(t, healthToken, "POST", healthPath, request, 200) != result {
			t.Fatal("lost receipt")
		}
	}
	f.call(t, healthToken, "POST", healthPath, healthBatch(0, pair), 409)
	f.call(t, other, "POST", healthPath, strings.Replace(first, `"client_id":1`, `"client_id":2`, 1), 409)
	s := measurements.NewStore(f.pool)
	day := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	f.pressureHistory(t, "bravo", 0, 0)
	if h := f.pressureHistory(t, "alice", 1, 1); h.Readings[0].Pulse == nil || *h.Readings[0].Pulse != 61 || h.Readings[0].Priority != 40 {
		t.Fatal(h)
	}
	f.call(t, healthToken, "POST", healthPath, healthBatch(1, strings.Replace(pair, "122", "126", 1)), 200)
	if h := f.pressureHistory(t, "alice", 1, 1); h.Readings[0].Pulse != nil || h.Readings[0].Systolic != 126 {
		t.Fatal(h)
	}
	f.call(t, healthToken, "POST", healthPath, first, 409)
	checkHealthOverlap(t, f, s, day)
	f.call(t, healthToken, "POST", healthPath, healthBatch(2, `"deleted":true`), 200)
	f.pressureHistory(t, "alice", 4, 1)
	f.call(t, "alice", "POST", "consents", strings.NewReplacer("true", "false", `"revision":1`, `"revision":2`).Replace(healthConsent), 200)
	f.call(t, healthToken, "POST", healthPath, healthBatch(2, `"deleted":true`), 403)
	f.call(t, "alice", "POST", "consents", strings.Replace(healthConsent, `"revision":1`, `"revision":3`, 1), 200)
	f.call(t, healthToken, "POST", healthPath, healthProbe, 403)
	f.call(t, "alice", "POST", "sync/clients/revoke", `{"account_id":1,"id":1}`, 200)
	f.call(t, healthToken, "POST", healthPath, healthProbe, 401)
	f.call(t, "alice", "DELETE", "account", `{"id":1,"confirm":"DELETE alice"}`, 204)
	var left int
	if err := f.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM healthkit_streams)+(SELECT count(*) FROM measurement_samples WHERE owner_id=1)`).Scan(&left); err != nil || left != 0 {
		t.Fatal(err, left)
	}
}

func checkHealthOverlap(t *testing.T, f *syncFixture, s *measurements.Store, day time.Time) {
	t.Helper()
	ctx := t.Context()
	first := measurements.Sample{SampleID: "high", GroupID: "group", Revision: 1, Metric: "blood_pressure", Definition: "systolic", Unit: "mmHg", Value: 126, ObservedAt: &day, Timezone: "UTC", Quality: "measured"}
	low := first
	low.SampleID, low.Definition, low.Value = "low", "diastolic", 75
	for i, source := range []measurements.Source{{SourceID: "fhir-monitor", Profile: "personal", Priority: 30}, {SourceID: "health-auto-export", Profile: "personal", Priority: 20}, {SourceID: "withings", Profile: "personal", Priority: 10}} {
		if err := s.Import(ctx, 1, source, []measurements.Sample{first, low}, nil); err != nil {
			t.Fatal(err)
		}
		h := f.pressureHistory(t, "alice", i+2, 1)
		for _, r := range h.Readings {
			if r.Included != (r.SourceID == source.SourceID) {
				t.Fatal(r)
			}
		}
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO blood_pressure_entries(owner_id,observed_at,timezone,local_day,session_id,systolic,diastolic)
 VALUES (1,$1,'UTC','2026-01-02','manual',121,70)`, day); err != nil {
		t.Fatal(err)
	}
	h := f.pressureHistory(t, "alice", 5, 1)
	if *h.Summary.MeanSystolic != 121 {
		t.Fatal(h)
	}
}
