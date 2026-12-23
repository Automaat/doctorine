package server

import (
	"archive/zip"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/Automaat/doctorine/backend-go/internal/journal"
)

func TestJournalObservations(t *testing.T) {
	f := newSyncFixture(t)
	const day = "journal?from=2026-02-01&to=2026-02-01"
	const check = `{"account_id":1,"entry":{"source":"doctorine","client_id":"daily","revision":1,"observed_at":"2026-02-01T00:01:00.123456+05:30","kind":"check_in","provenance":"routine","activity_attempt":"no_opportunity"}}`
	const sleep = `{"account_id":1,"entry":{"source":"doctorine","client_id":"first","revision":1,"observed_at":"2026-02-01T11:00:00Z","kind":"sleepiness","provenance":"spontaneous","intensity":4}}`
	const legacy = `{"account_id":1,"entry":{"source":"doctorine","client_id":"old","revision":1,"observed_at":"2026-02-01T08:00:00Z","kind":"check_in","scores":{"pleasure":2}}}`
	read := func(owner, path string, count int) []journal.Entry {
		t.Helper()
		var rows []journal.Entry
		if err := json.Unmarshal([]byte(f.call(t, owner, "GET", path, "", 200)), &rows); err != nil || len(rows) != count {
			t.Fatalf("want %d entries, got %d: %v", count, len(rows), err)
		}
		return rows
	}
	f.call(t, "alice", "POST", "journal", check, 403)
	f.consent(t)
	f.call(t, "bravo", "POST", "journal", check, 400)
	for _, invalid := range []string{
		strings.Replace(check, "doctorine", "telegram", 1),
		strings.Replace(check, `"no_opportunity"`, `"no_attempt","scores":{"pleasure":2}`, 1),
		strings.Replace(check, `"no_opportunity"`, `"no_opportunity","scores":{"pleasure":1}`, 1),
		strings.Replace(sleep, `"intensity":4`, `"intensity":0`, 1),
	} {
		f.call(t, "alice", "POST", "journal", invalid, 400)
	}
	f.call(t, "alice", "POST", "journal", strings.Replace(check, `"no_opportunity"`, `"no_attempt","scores":{"libido":1}`, 1), 403)
	second := strings.NewReplacer("first", "second", "11:00", "11:20").Replace(sleep)
	for _, body := range []string{check, check, sleep, second, legacy} {
		f.call(t, "alice", "POST", "journal", body, 200)
	}
	rows := read("alice", day, 4)
	if rows[0].ClientID != "second" || rows[1].ClientID != "first" || rows[2].ActivityAttempt != "" || rows[2].Provenance != "" ||
		rows[3].ActivityAttempt != journal.NoOpportunity || rows[3].Scores != nil || rows[3].ObservedAt != "2026-02-01T00:01:00.123456+05:30" {
		t.Fatal("event order, legacy meaning, omission or timestamp lost")
	}
	corrected := strings.NewReplacer(`"revision":1`, `"revision":2`, `"no_opportunity"`, `"attempted","scores":{"desire_to_act":5,"initiation_difficulty":4,"pleasure":2}`).Replace(check)
	f.call(t, "alice", "POST", "journal", corrected, 200)
	f.call(t, "alice", "POST", "journal", check, 200)
	f.call(t, "alice", "POST", "journal", strings.Replace(corrected, "pleasure", "energy", 1), 409)
	current := read("alice", day, 4)[3]
	if current.Revision != 2 || current.ActivityAttempt != journal.Attempted || current.Provenance != journal.Routine || current.Scores["pleasure"] != 2 {
		t.Fatal("correction lost after replay")
	}
	read("bravo", day+"&history=true", 0)
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"doctorine","purpose":"journal","revision":2,"granted":false}`, 200)
	f.call(t, "alice", "POST", "journal", strings.Replace(sleep, "first", "third", 1), 403)
	f.call(t, "alice", "POST", "journal", strings.Replace(corrected, `"revision":2`, `"revision":3`, 1), 403)
	f.call(t, "alice", "POST", "journal", `{"account_id":1,"entry":{"source":"doctorine","client_id":"daily","revision":3,"withdrawn":true}}`, 200)
	read("alice", day, 3)
	read("alice", day+"&history=true", 6)
	data := f.call(t, "alice", "GET", "account/export", "", 200)
	z, err := zip.NewReader(strings.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	file, err := z.Open("journal_entries.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(file)
	file.Close()
	if err != nil || strings.Count(string(raw), "\n") != 6 || !strings.Contains(string(raw), "no_opportunity") || !strings.Contains(string(raw), "desire_to_act") {
		t.Fatal("incomplete export", err)
	}
	f.call(t, "alice", "DELETE", "account", `{"id":1,"confirm":"DELETE alice"}`, 204)
	var count int
	if err := f.pool.QueryRow(t.Context(), "SELECT count(*) FROM journal_entries WHERE owner_id=1").Scan(&count); err != nil || count != 0 {
		t.Fatal("observations survived erasure", err)
	}
}

func TestJournalObservationDeviceBoundary(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	token := f.enroll(t, grantClient)
	for _, field := range []string{
		`"kind":"check_in","provenance":"routine","scores":{"energy":4}`,
		`"kind":"check_in","activity_attempt":"attempted"`,
		`"kind":"check_in","scores":{"desire_to_act":5}`,
		`"kind":"sleepiness","provenance":"spontaneous","intensity":3`,
		`"kind":"social_load","provenance":"spontaneous"`,
		`"kind":"absorption","provenance":"spontaneous","ended_at":"2026-01-02T00:25:00+02:00"`,
		`"kind":"rest","provenance":"spontaneous","ended_at":"2026-01-02T00:25:00+02:00"`,
	} {
		payload := strings.NewReplacer(`"kind":"check_in",`, "", `"scores":{"energy":4}`, field).Replace(event)
		f.call(t, token, "POST", "sync/v1", strings.Replace(firstBatch, event, payload, 1), 400)
		correction := strings.Replace(payload, `"revision":1`, `"revision":2`, 1)
		f.call(t, "alice", "POST", "journal", `{"account_id":1,"entry":`+correction+`}`, 400)
	}
	f.call(t, token, "POST", "sync/v1", firstBatch, 200)
}
