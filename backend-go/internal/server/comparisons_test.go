package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/journal"
)

func TestComparisonSnapshot(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	const entry = `{"account_id":1,"entry":{"source":"doctorine","client_id":"daily","revision":1,"observed_at":"2026-02-01T10:00:00Z","kind":"check_in","provenance":"routine","activity_attempt":"no_attempt","scores":{"energy":4}}}`
	for range 2 {
		f.call(t, "alice", "POST", "journal", entry, 200)
	}
	ctx := t.Context()
	_, err := f.pool.Exec(ctx, `INSERT INTO treatment_events (id,user_id,name,kind,effective_on,instructions)
 VALUES (81,1,'never return','change','2026-02-01','forbidden'),(82,2,'other','change','2026-02-02','forbidden');
 INSERT INTO habit_experiments(user_id,plan,entries) VALUES (1,'{}','{"2026-02-03":{"confounder":"forbidden"}}');
 INSERT INTO examinations(id,owner_id,title,exam_date) VALUES (901,1,'hidden','2026-02-01'),(902,1,'hidden','2026-02-02'),(903,2,'hidden','2026-02-03');
 INSERT INTO examination_results(owner_id,examination_id,test_key,name,value_numeric,unit)
 VALUES (1,901,'tsh','hidden',2,'unit'),(1,902,'tsh','hidden',3,'unit'),(2,903,'tsh','hidden',1,'unit')`)
	if err != nil {
		t.Fatal(err)
	}
	const path = "journal/comparisons"
	const body = `{"account_id":1,"from":"2026-02-01","to":"2026-02-28","question":"all"}`
	read := func(question, extra string) journal.ComparisonReport {
		t.Helper()
		raw := f.call(t, "alice", "POST", path, strings.Replace(body, `"all"`, `"`+question+`"`+extra, 1), 200)
		var report journal.ComparisonReport
		if strings.Contains(raw, "forbidden") || strings.Contains(raw, "never return") || strings.Contains(raw, "hidden") || json.Unmarshal([]byte(raw), &report) != nil {
			t.Fatal("invalid report")
		}
		return report
	}
	if f.request(ctx, "", "POST", path, body).Code != 401 {
		t.Fatal("missing session allowed")
	}
	f.call(t, "bravo", "POST", path, body, 400)
	f.call(t, "alice", "POST", path, strings.Replace(body, `"all"`, `"all","private":true`, 1), 400)
	if f.request(ctx, auth.PersonalTokenPrefix+"alice", "POST", path, body).Code != 403 {
		t.Fatal("personal token allowed")
	}
	all := read("all", "")
	if len(all.Questions) < 20 || all.Coverage["energy"] != 1 || all.Coverage["no_attempt"] != 1 || len(all.ContextDays) != 1 {
		t.Fatal(all.Coverage, all.ContextDays)
	}
	for _, q := range all.Questions {
		if q.Private && (q.Readiness != "locked" || q.EligibleDays != 0) {
			t.Fatal(q)
		}
	}
	if read("private_mood", `,"private":true`).Questions[0].Readiness != "locked" {
		t.Fatal("sensitive consent")
	}
	thyroid := read("thyroid", `,"private":true`).Questions[0]
	if thyroid.ExposureDays != 1 || thyroid.ReferenceDays != 0 {
		t.Fatal(thyroid)
	}
	treatment := func(date string) int {
		return read("treatment", `,"private":true,"treatment_day":"`+date+`"`).Questions[0].EligibleDays
	}
	if treatment("2026-02-02") != 0 {
		t.Fatal("another owner's event")
	}
	_, err = f.pool.Exec(ctx, `INSERT INTO treatment_events (id,revision,user_id,name,kind,effective_on,instructions)
 VALUES (81,2,1,'never return','change','2026-02-10','forbidden')`)
	if err != nil {
		t.Fatal(err)
	}
	if treatment("2026-02-10") == 0 || treatment("2026-02-01") != 0 {
		t.Fatal("stale event")
	}
	f.call(t, "alice", "POST", "journal", strings.NewReplacer(`"revision":1`, `"revision":2`, "02-01", "03-01").Replace(entry), 200)
	if read("all", "").Coverage["energy"] != 0 {
		t.Fatal("stale journal revision")
	}
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"doctorine","purpose":"journal","revision":2,"granted":false}`, 200)
	if treatment("2026-02-10") != 0 || read("thyroid", `,"private":true`).Questions[0].Readiness != "locked" {
		t.Fatal("revoked")
	}
}
