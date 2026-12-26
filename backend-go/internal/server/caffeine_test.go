package server

import (
	"archive/zip"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/Automaat/doctorine/backend-go/internal/journal"
)

func TestJournalCaffeineHistory(t *testing.T) {
	f := newSyncFixture(t)
	const first = `{"account_id":1,"entry":{"source":"doctorine","client_id":"cup","revision":1,"kind":"caffeine","observed_at":"2026-10-25T02:10:00.123456+02:00","amount":200,"unit":"ml"}}`
	const next = `{"account_id":1,"entry":{"source":"doctorine","client_id":"cup","revision":2,"kind":"caffeine","observed_at":"2026-10-25T02:10:00.123456+01:00","amount":0,"unit":"mg"}}`
	const other = `{"account_id":1,"entry":{"source":"doctorine","client_id":"second","revision":1,"kind":"caffeine","observed_at":"2026-10-25T02:10:00.123456+01:00"}}`
	const check = `{"account_id":1,"entry":{"source":"doctorine","client_id":"answer","revision":1,"kind":"check_in","observed_at":"2026-10-25T02:10:00.123456+01:00","yawned":false,"uneasy":true}}`
	const day = "journal?from=2026-10-25&to=2026-10-25"
	f.call(t, "alice", "POST", "journal", first, 403)
	f.consent(t)
	f.call(t, "alice", "POST", "journal", strings.Replace(check, "doctorine", "telegram", 1), 400)
	for _, body := range []string{first, next, other, check, next, first} {
		f.call(t, "alice", "POST", "journal", body, 200)
	}
	f.call(t, "alice", "POST", "journal", strings.Replace(next, `"amount":0`, `"amount":60`, 1), 409)
	read := func(who, path string, count int) map[string]journal.Entry {
		t.Helper()
		var entries []journal.Entry
		if err := json.Unmarshal([]byte(f.call(t, who, "GET", path, "", 200)), &entries); err != nil || len(entries) != count {
			t.Fatalf("expected %d independent records, got %d: %v", count, len(entries), err)
		}
		byID := map[string]journal.Entry{}
		for _, e := range entries {
			byID[e.ClientID] = e
		}
		return byID
	}
	current := read("alice", day, 3)
	cup, second, answer := current["cup"], current["second"], current["answer"]
	if dose, known := cup.CaffeineDoseMG(); !known || dose != 0 || cup.Revision != 2 || cup.ObservedAt != "2026-10-25T02:10:00.123456+01:00" {
		t.Fatal("correction lost")
	}
	if second.Kind != "caffeine" || second.Amount != nil || answer.Yawned == nil || *answer.Yawned || answer.Bored != nil || answer.Uneasy == nil || !*answer.Uneasy {
		t.Fatal("unknown and observed answers conflated")
	}
	read("bravo", day+"&history=true", 0)
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"doctorine","purpose":"journal","revision":2,"granted":false}`, 200)
	f.call(t, "alice", "POST", "journal", strings.Replace(check, "answer", "new", 1), 403)
	f.call(t, "alice", "POST", "journal", `{"account_id":1,"entry":{"source":"doctorine","client_id":"cup","revision":3,"withdrawn":true}}`, 200)
	read("alice", day, 2)
	read("alice", day+"&history=true", 5)
	data := f.call(t, "alice", "GET", "account/export", "", 200)
	z, err := zip.NewReader(strings.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	file, err := z.Open("journal_entries.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	raw, err := io.ReadAll(file)
	if err != nil || strings.Count(string(raw), "\n") != 5 {
		t.Fatal("incomplete export", err)
	}
	for _, part := range []string{"2026-10-25T02:10:00.123456+02:00", "2026-10-25T02:10:00.123456+01:00", `"ml"`, `"mg"`, `"yawned"`} {
		if !strings.Contains(string(raw), part) {
			t.Fatal("missing export field", part)
		}
	}
	f.call(t, "alice", "DELETE", "account", `{"id":1,"confirm":"DELETE alice"}`, 204)
	var count int
	if err := f.pool.QueryRow(t.Context(), "SELECT count(*) FROM journal_entries WHERE owner_id=1").Scan(&count); err != nil || count != 0 {
		t.Fatal("caffeine or observations survived erasure", err)
	}
}
