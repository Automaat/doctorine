package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Automaat/doctorine/backend-go/internal/journal"
)

func TestWithinDaySnapshot(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	const path = "journal/timeline?from=2026-03-29&to=2026-03-29"
	const entry = `{"account_id":1,"entry":{"source":"doctorine","client_id":"hidden-id","revision":1,"kind":"check_in","provenance":"routine","observed_at":"2026-03-29T03:00:00+02:00","scores":{"energy":4,"sleepiness":3,"focus":1}}}`
	for range 2 {
		f.call(t, "alice", "POST", "journal", entry, 200)
	}
	f.call(t, "alice", "POST", "journal", `{"account_id":1,"entry":{"source":"doctorine","client_id":"yawn","revision":1,"kind":"yawning","provenance":"spontaneous","observed_at":"2026-03-29T04:00:00+02:00","scores":{"sleepiness":2}}}`, 200)
	f.call(t, "alice", "POST", "journal", `{"account_id":1,"entry":{"source":"doctorine","client_id":"event","revision":1,"kind":"sleepiness","provenance":"spontaneous","observed_at":"2026-03-29T05:00:00+02:00","intensity":5}}`, 200)
	_, err := f.pool.Exec(t.Context(), `INSERT INTO journal_entries
 (owner_id,source,client_id,revision,observed_at,local_day,withdrawn,payload,telegram_context,report_revision)
 SELECT 1,'telegram',id,1,at::timestamptz,'2026-03-29',false,
 jsonb_build_object('kind','check_in','observed_at',at,'scores',jsonb_build_object('energy',v)),slot,1
 FROM (VALUES ('hidden-id.energy','2026-03-29T01:30:00+01:00','morning',2),
 ('hidden-id','2026-03-29T03:00:00+02:00','menu',1)) AS e(id,at,slot,v)`)
	if err != nil {
		t.Fatal(err)
	}
	read := func(user string, account int, enabled bool, history string, n int) journal.TimelineDay {
		t.Helper()
		raw := f.call(t, user, "GET", path, "", 200)
		var report journal.Timeline
		if strings.Contains(raw, "hidden-id") || strings.Contains(raw, "focus") || json.Unmarshal([]byte(raw), &report) != nil ||
			report.AccountID != account || report.JournalEnabled != enabled || report.TelegramReporting != (history != "") ||
			report.TelegramHistory != history || strings.Contains(raw, `"telegram_history"`) != (history != "") ||
			len(report.Days) != 1 || len(report.Days[0].Ratings) != n {
			t.Fatal("wrong owner, permissions, count or projection")
		}
		return report.Days[0]
	}
	read("bravo", 2, false, "", 0)
	read("alice", 1, true, "", 3)
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"telegram","purpose":"journal","revision":1,"granted":true}`, 200)
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"telegram","purpose":"reporting","revision":1,"granted":true,"history":"all"}`, 200)
	d := read("alice", 1, true, "all", 5)
	if len(d.Changes) != 1 || d.Changes["energy"] != 2 || d.Ratings[0].TelegramContext != "morning" ||
		d.Ratings[1].Sleepiness != 3 || d.Ratings[2].TelegramContext != "menu" || d.Ratings[3].Sleepiness != 2 || d.Ratings[4].Sleepiness != 5 {
		t.Fatal(d)
	}
	read("bravo", 2, false, "", 0)
	moved := strings.NewReplacer(`"revision":1`, `"revision":2`, "03-29", "03-30").Replace(entry)
	f.call(t, "alice", "POST", "journal", moved, 200)
	if len(read("alice", 1, true, "all", 4).Changes) != 0 {
		t.Fatal("used a superseded answer")
	}
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"telegram","purpose":"reporting","revision":2,"granted":false}`, 200)
	read("alice", 1, true, "", 2)
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"telegram","purpose":"reporting","revision":3,"granted":true,"history":"new"}`, 200)
	read("alice", 1, true, "new", 2)
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"doctorine","purpose":"journal","revision":2,"granted":false}`, 200)
	read("alice", 1, false, "", 0)
}
