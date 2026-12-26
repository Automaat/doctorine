package server

import (
	"encoding/json"
	"fmt"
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

// All five days have the same two bot readings, at 16:30 and 01:00 the
// next day in UTC+09. Only the source of the owner's offset varies.
func TestWithinDayJournalAndSleepOffsets(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"telegram","purpose":"journal","revision":1,"granted":true}`, 200)
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"telegram","purpose":"reporting","revision":1,"granted":true,"history":"all"}`, 200)
	_, err := f.pool.Exec(t.Context(), `INSERT INTO journal_entries
 (owner_id,source,client_id,revision,observed_at,local_day,withdrawn,payload,telegram_context,report_revision)
 SELECT 1,'telegram',slot||n||'.sleepiness',1,at::timestamptz,day,false,
 jsonb_build_object('kind','check_in','observed_at',at,'scores',jsonb_build_object('sleepiness',v)),slot,1
 FROM generate_series(0,4) n
 CROSS JOIN (VALUES ('morning','08:30',2),('daytime','17:00',4)) e(slot,clock,v)
 CROSS JOIN LATERAL (SELECT date '2026-01-12'+n AS day) d
 CROSS JOIN LATERAL (SELECT day||'T'||clock||':00+01:00' AS at) a;
 INSERT INTO measurement_sources VALUES (1,'garmin-personal','synthetic',1);
 INSERT INTO garmin_context(owner_id,source_id,profile,group_id,revision,day,kind,started_at,ended_at,
 start_offset_minutes,end_offset_minutes,start_provenance,end_provenance)
 VALUES (1,'garmin-personal','synthetic','sleep',1,'2026-01-16','sleep',
 '2026-01-16T00:10:00+09:00','2026-01-16T07:00:00+09:00',540,540,'device','device')`)
	if err != nil {
		t.Fatal(err)
	}
	write := func(day, revision int, zone, fields string) {
		t.Helper()
		f.call(t, "alice", "POST", "journal", fmt.Sprintf(`{"account_id":1,"entry":{"source":"doctorine","client_id":"hidden-%d","revision":%d,"observed_at":"2026-01-%dT10:00:00%s",%s}}`, day, revision, day, zone, fields), 200)
	}
	const focus = `"kind":"check_in","provenance":"routine","scores":{"focus":3}`
	write(12, 1, "+09:00", `"kind":"check_in","provenance":"routine","scores":{"energy":3}`)
	write(13, 1, "+09:00", focus)
	write(14, 1, "+09:00", `"kind":"meal","provenance":"spontaneous"`)
	write(15, 1, "+09:00", `"kind":"nap","provenance":"spontaneous"`)
	read := func() []journal.TimelineDay {
		t.Helper()
		raw := f.call(t, "alice", "GET", "journal/timeline?from=2026-01-12&to=2026-01-16", "", 200)
		var report journal.Timeline
		if json.Unmarshal([]byte(raw), &report) != nil || len(report.Days) != 5 || strings.Contains(raw, "hidden-") || strings.Contains(raw, "focus") {
			t.Fatal("unexpected report or leaked clock evidence")
		}
		return report.Days
	}
	if read()[4].Changes["sleepiness"] != 2 {
		t.Fatal("used sleep clock without context permission")
	}
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"garmin-personal","purpose":"context","revision":1,"granted":true}`, 200)
	for i, day := range read() {
		want := 2
		if i == 0 {
			want++
		}
		if len(day.Changes) != 0 || len(day.Ratings) != want || day.Day != fmt.Sprintf("2026-01-%d", 12+i) {
			t.Fatalf("unexpected change, date or count on %s: %v, %d", day.Day, day.Changes, len(day.Ratings))
		}
	}
	write(13, 2, "+01:00", focus)
	f.call(t, "alice", "POST", "journal", `{"account_id":1,"entry":{"source":"doctorine","client_id":"hidden-14","revision":2,"withdrawn":true}}`, 200)
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"garmin-personal","purpose":"context","revision":2,"granted":false}`, 200)
	days := read()
	if days[1].Changes["sleepiness"] != 2 || days[2].Changes["sleepiness"] != 2 || days[4].Changes["sleepiness"] != 2 || len(days[3].Changes) != 0 {
		t.Fatal("correction, withdrawal or revocation left stale clock evidence")
	}
}
