package server

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

const (
	monitorID       = "01234567-89ab-4cde-8012-3456789abcde"
	readingID       = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	reading         = `{"monitor_id":"` + monitorID + `","reading_id":"` + readingID + `","revision":1,"observed_at":"2026-01-02T00:01:00+02:00","systolic_mmhg":121,"diastolic_mmhg":81,"pulse_bpm":67}`
	pressureConsent = `{"account_id":1,"source":"device","purpose":"pressure","revision":1,"granted":true}`
	pressureGrant   = `{"account_id":1,"scopes":{"pressure":1}}`
	pressureRange   = "?from=2026-01-01&to=2026-01-03"
)

func pressureBatch(cursor int, rows ...string) string {
	return fmt.Sprintf(`{"account_id":1,"cursor":%d,"pressures":[%s]}`, cursor, strings.Join(rows, ","))
}

func (f *syncFixture) pressureHistory(t *testing.T, who string, rows, count int) measurements.PressureHistory {
	t.Helper()
	raw := f.call(t, who, "GET", "blood-pressure"+pressureRange, "", 200)
	var h measurements.PressureHistory
	if err := json.Unmarshal([]byte(raw), &h); err != nil || len(h.Readings) != rows || h.Summary.Count != count {
		t.Fatalf("unexpected pressure history: %d rows, %d included, error %v", len(h.Readings), h.Summary.Count, err)
	}
	return h
}

func TestPressureSyncReplayAndPriority(t *testing.T) {
	f := newSyncFixture(t)
	f.call(t, "alice", "POST", "consents", pressureConsent, 200)
	token := f.enroll(t, pressureGrant)
	first := pressureBatch(0, reading)
	f.call(t, token, "POST", "sync/v1", first, 200)
	f.restart()
	f.call(t, token, "POST", "sync/v1", first, 200)
	h := f.pressureHistory(t, "alice", 1, 1)
	p := h.Readings[0]
	if p.Profile != monitorID || p.SourceID != "fhir-monitor" || p.Day != "2026-01-02" || p.Timezone != "+02:00" || p.Pulse == nil || *p.Pulse != 67 {
		t.Fatal("lost monitor provenance, offset or pulse")
	}
	sameTime := strings.Replace(reading, readingID, strings.Repeat("a", 64), 1)
	closeTime := strings.NewReplacer(readingID, strings.Repeat("b", 64), "00:01:00", "00:01:01").Replace(reading)
	f.call(t, token, "POST", "sync/v1", pressureBatch(1, reading, sameTime, closeTime), 200)
	f.pressureHistory(t, "alice", 3, 3)
	other := strings.Replace(reading, monitorID, "11234567-89ab-4cde-8012-3456789abcde", 1)
	f.call(t, token, "POST", "sync/v1", pressureBatch(2, other), 200)
	f.pressureHistory(t, "alice", 4, 3)
	f.call(t, "alice", "POST", "blood-pressure", `{"observed_at":"2026-01-02T12:00:00Z","timezone":"UTC","unit":"mmHg","systolic":122,"diastolic":82}`, 201)
	h = f.pressureHistory(t, "alice", 5, 1)
	if h.Summary.MeanSystolic == nil || *h.Summary.MeanSystolic != 122 {
		t.Fatal("monitor replaced manual priority")
	}
	correction := strings.NewReplacer(`"revision":1`, `"revision":2`, "121", "127", `,"pulse_bpm":67`, "", "01-02", "01-03").Replace(reading)
	f.call(t, token, "POST", "sync/v1", pressureBatch(3, correction), 200)
	f.call(t, token, "POST", "sync/v1", pressureBatch(4, reading), 409)
	h = f.pressureHistory(t, "alice", 5, 2)
	if r := h.Readings[0]; r.Pulse != nil || r.Systolic != 127 || r.Diastolic != 81 || r.Day != "2026-01-03" {
		t.Fatal("stale components after correction")
	}
	for _, path := range []string{"measurements", "measurements/daily"} {
		raw := f.call(t, "alice", "GET", path+pressureRange+"&metrics=blood_pressure", "", 200)
		if !strings.Contains(raw, monitorID) {
			t.Fatal("missing current pressure samples")
		}
	}
}

func TestPressureSyncConflictRecovery(t *testing.T) {
	f := newSyncFixture(t)
	f.call(t, "alice", "POST", "consents", pressureConsent, 200)
	token := f.enroll(t, pressureGrant)
	next := strings.Replace(reading, readingID, strings.Repeat("a", 64), 1)
	correction := strings.Replace(reading, `"revision":1`, `"revision":2`, 1)
	f.call(t, token, "POST", "sync/v1", pressureBatch(0, next, correction), 409)
	f.verifyCommitted(t, 0, 0, 0)
	f.pressureHistory(t, "alice", 0, 0)
	f.call(t, token, "POST", "sync/v1", pressureBatch(0, reading), 200)
	skipped := strings.Replace(reading, `"revision":1`, `"revision":3`, 1)
	f.call(t, token, "POST", "sync/v1", pressureBatch(1, skipped), 409)
	f.verifyCommitted(t, 1, 0, 0)
	f.call(t, token, "POST", "sync/v1", pressureBatch(1, correction), 200)
	f.call(t, "alice", "POST", "sync/clients/revoke", `{"account_id":1,"id":1}`, 200)
	replacement := f.enroll(t, pressureGrant)
	f.call(t, replacement, "POST", "sync/v1", pressureBatch(0, next, correction), 409)
	f.pressureHistory(t, "alice", 1, 1)
	f.call(t, replacement, "POST", "sync/v1", pressureBatch(0, next), 200)
	f.pressureHistory(t, "alice", 2, 2)
}

func TestPressureSyncPermissionsAndAtomicity(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	first := pressureBatch(0, reading)
	f.call(t, "alice", "POST", "sync/clients", pressureGrant, 403)
	f.call(t, "alice", "POST", "consents", pressureConsent, 200)
	token := f.enroll(t, `{"account_id":1,"scopes":{"pressure":1,"calendar":1}}`)
	f.call(t, f.enroll(t, grantClient), "POST", "sync/v1", first, 403)
	f.call(t, token, "POST", "sync/v1", strings.Replace(first, `"account_id":1`, `"account_id":2`, 1), 401)
	f.call(t, token, "POST", "sync/v1", first, 200)
	f.call(t, f.enroll(t, pressureGrant), "POST", "sync/v1", first, 409)
	newRow := strings.Replace(reading, readingID, strings.Repeat("a", 64), 1)
	conflict := strings.Replace(reading, "121", "126", 1)
	mixed := strings.Replace(pressureBatch(1, newRow, conflict), `"cursor":1`, `"cursor":1,"aggregates":[`+total+`]`, 1)
	f.call(t, token, "POST", "sync/v1", mixed, 409)
	f.verifyCommitted(t, 1, 0, 0)
	f.call(t, token, "POST", "sync/v1", first, 200)
	f.pressureHistory(t, "alice", 1, 1)
	f.pressureHistory(t, "bravo", 0, 0)
	pat := auth.PersonalTokenPrefix + "alice"
	f.pressureHistory(t, pat, 0, 0)
	for _, path := range []string{"measurements", "measurements/daily"} {
		if strings.Contains(f.call(t, pat, "GET", path+pressureRange, "", 200), monitorID) {
			t.Fatal("personal token revealed synced pressure")
		}
	}
	for _, consent := range []string{
		strings.NewReplacer("true", "false", `"revision":1`, `"revision":2`).Replace(pressureConsent),
		strings.Replace(pressureConsent, `"revision":1`, `"revision":3`, 1),
	} {
		f.call(t, "alice", "POST", "consents", consent, 200)
		f.call(t, token, "POST", "sync/v1", first, 403)
		f.call(t, token, "POST", "sync/v1", pressureBatch(1, newRow), 403)
	}
	f.call(t, "alice", "POST", "sync/clients/revoke", `{"account_id":1,"id":1}`, 200)
	f.call(t, token, "POST", "sync/v1", first, 401)
	f.pressureHistory(t, "alice", 1, 1)
}

func TestPressureSyncOwnerLifecycle(t *testing.T) {
	f := newSyncFixture(t)
	f.call(t, "alice", "POST", "consents", pressureConsent, 200)
	token := f.enroll(t, pressureGrant)
	first := pressureBatch(0, reading)
	f.call(t, token, "POST", "sync/v1", first, 200)
	correction := strings.NewReplacer(`"revision":1`, `"revision":2`, "121", "127").Replace(reading)
	edit := `{"account_id":1,"pressure":` + correction + `}`
	f.call(t, "bravo", "POST", "consents", strings.Replace(pressureConsent, `"account_id":1`, `"account_id":2`, 1), 200)
	f.call(t, "bravo", "POST", "sync/pressures", strings.Replace(edit, `"account_id":1`, `"account_id":2`, 1), 409)
	f.call(t, auth.PersonalTokenPrefix+"alice", "POST", "sync/pressures", edit, 403)
	f.call(t, "alice", "POST", "sync/pressures", edit, 200)
	f.call(t, token, "POST", "sync/v1", first, 409)
	f.call(t, token, "POST", "sync/v1", pressureBatch(1, strings.Replace(correction, `"revision":2`, `"revision":3`, 1)), 409)
	f.call(t, "alice", "POST", "consents", strings.NewReplacer("true", "false", `"revision":1`, `"revision":2`).Replace(pressureConsent), 200)
	f.call(t, "alice", "POST", "sync/pressures", edit, 403)
	withdraw := `{"account_id":1,"pressure":{"monitor_id":"` + monitorID + `","reading_id":"` + readingID + `","revision":3,"withdrawn":true}}`
	f.call(t, "alice", "POST", "sync/pressures", withdraw, 200)
	f.pressureHistory(t, "alice", 0, 0)
	data := f.call(t, "alice", "GET", "account/export", "", 200)
	z, err := zip.NewReader(strings.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	r, err := z.Open("sync_pressures.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(r)
	r.Close()
	if err != nil || strings.Count(string(raw), "\n") != 3 || !strings.Contains(string(raw), readingID) || strings.Contains(string(raw), token) {
		t.Fatal("unexpected pressure export", err)
	}
	f.call(t, "alice", "DELETE", "account", `{"id":1,"confirm":"DELETE alice"}`, 204)
	var empty bool
	if err := f.pool.QueryRow(t.Context(), "SELECT NOT EXISTS(SELECT FROM sync_pressures)").Scan(&empty); err != nil || !empty {
		t.Fatal("pressure revisions survived account deletion", err)
	}
}
