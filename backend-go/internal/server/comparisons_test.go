package server

import (
	"encoding/json"
	"reflect"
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

func TestComparisonTelegramCoverage(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	const manual = `{"account_id":1,"entry":{"source":"doctorine","client_id":"AAAAAAAAAAAAAAAAAAAAAAAAAA.energy","revision":1,"observed_at":"2026-02-01T10:00:00Z","kind":"check_in","scores":{"energy":4}}}`
	f.call(t, "alice", "POST", "journal", manual, 200)
	f.call(t, "alice", "POST", "journal", strings.Replace(manual, "doctorine", "telegram", 1), 400)
	_, err := f.pool.Exec(t.Context(), `INSERT INTO journal_entries(owner_id,source,client_id,revision,observed_at,local_day,withdrawn,payload)
 SELECT owner_id,'telegram',id,rev,d+time '09:00',d,withdrawn,
 jsonb_build_object('source','telegram','client_id',id,'revision',rev,'day',d,'kind','check_in','observed_at',d||'T09:00:00Z','scores',jsonb_build_object(score,3))
 FROM (VALUES (1,repeat('A',26)||'.energy',1,date '2026-02-01',false,'energy'),
 (1,repeat('B',26),1,'2026-02-02',false,'energy'),
 (1,repeat('C',26)||'.mood',1,'2026-02-03',false,'mood'),
 (1,repeat('C',26)||'.mood',2,'2026-02-03',true,'mood'),
 (2,repeat('D',26)||'.mood',1,'2026-02-04',false,'mood'),
 (1,repeat('E',26)||'.sleepiness',1,'2026-02-05',false,'sleepiness'))
 AS entries(owner_id,id,rev,d,withdrawn,score)`)
	if err != nil {
		t.Fatal(err)
	}
	check := func(enabled bool) {
		t.Helper()
		want := map[string]int{"unknown": 1}
		if enabled {
			want["routine"] = 1
			want["telegram_interview"] = 1
			want["energy"] = 1
		}
		for _, paired := range []bool{false, true} {
			body := `{"account_id":1,"from":"2026-02-01","to":"2026-02-28","question":"all"}`
			if paired {
				body = `{"account_id":1,"from":"2026-03-01","to":"2026-03-28","question":"all","include_previous":true}`
			}
			raw := f.call(t, "alice", "POST", "journal/comparisons", body, 200)
			var report journal.ComparisonReport
			if err := json.Unmarshal([]byte(raw), &report); err != nil {
				t.Fatal(err)
			}
			if paired {
				if report.Previous == nil || len(report.Coverage) != 0 {
					t.Fatal("unexpected paired coverage")
				}
				report = *report.Previous
			}
			for _, q := range report.Questions {
				if q.ID == "topic_energy" {
					if q.Trend == nil || len(q.Trend.Metrics) != 1 || (q.Trend.Metrics[0].Telegram == "all") != enabled {
						t.Fatal(q)
					}
				}
			}
			if !reflect.DeepEqual(report.Coverage, want) || len(report.OffsetDays) != 0 {
				t.Fatalf("expected %v, got %v, offsets %v", want, report.Coverage, report.OffsetDays)
			}
		}
		raw := f.call(t, "alice", "GET", "journal/timeline?from=2026-02-01&to=2026-02-06", "", 200)
		if strings.Contains(raw, "AAAA") || strings.Contains(raw, `"source":"telegram"`) != enabled || strings.Contains(raw, `"mood":3`) {
			t.Fatal("timeline exposed an identifier or unauthorized rating")
		}
		for _, kind := range []string{"morning", "menu", "unknown"} {
			if strings.Contains(raw, `"telegram_context":"`+kind+`"`) != enabled {
				t.Fatalf("wrong timeline context %s", kind)
			}
		}
	}
	check(false)
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"telegram","purpose":"journal","revision":1,"granted":true}`, 200)
	check(false)
	const all = `{"account_id":1,"source":"telegram","purpose":"reporting","revision":1,"granted":true,"history":"all"}`
	f.call(t, "bravo", "POST", "consents", all, 400)
	f.call(t, "alice", "POST", "consents", strings.Replace(all, `,"history":"all"`, "", 1), 400)
	f.call(t, "alice", "POST", "consents", strings.Replace(all, "reporting", "journal", 1), 400)
	f.call(t, "alice", "POST", "consents", all, 200)
	f.call(t, "alice", "POST", "consents", strings.Replace(all, "all", "new", 1), 409)
	check(true)
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"telegram","purpose":"reporting","revision":2,"granted":false}`, 200)
	check(false)
	f.call(t, "alice", "POST", "consents", strings.Replace(all, `"revision":1`, `"revision":3`, 1), 200)
	check(true)
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"telegram","purpose":"journal","revision":2,"granted":false}`, 200)
	check(false)
}

func TestPairedComparisonPeriods(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	const path = "journal/comparisons"
	const body = `{"account_id":1,"from":"2026-03-29","to":"2026-04-04","question":"all","include_previous":true}`
	f.call(t, "bravo", "POST", path, body, 400)
	for _, invalid := range []string{
		strings.Replace(body, `"all"`, `"treatment","private":true,"treatment_day":"2026-04-01"`, 1),
		strings.Replace(body, `"all"`, `"all","private":true`, 1),
		strings.Replace(body, `"all"`, `"all","lag":"next"`, 1),
		strings.Replace(body, "2026-04-04", "2027-04-04", 1),
		strings.NewReplacer("2026-03-29", "0002-01-01", "2026-04-04", "0002-01-07").Replace(body),
	} {
		f.call(t, "alice", "POST", path, invalid, 400)
	}
	f.call(t, "alice", "POST", "journal", `{"account_id":1,"entry":{"source":"doctorine","client_id":"before","revision":1,"observed_at":"2026-03-28T10:00:00+01:00","kind":"check_in","provenance":"routine","scores":{"energy":4}}}`, 200)
	f.call(t, "alice", "POST", "journal", `{"account_id":1,"entry":{"source":"doctorine","client_id":"after","revision":1,"observed_at":"2026-03-29T10:00:00+02:00","kind":"check_in","provenance":"routine","scores":{"energy":3}}}`, 200)
	_, err := f.pool.Exec(t.Context(), `INSERT INTO measurement_samples(owner_id,source_id,profile,sample_id,revision,metric,definition,unit,value,
	observed_at,timezone,local_day,quality,room_id,group_id)
	VALUES (1,'garmin-personal','alice','weekly',1,'steps','daily_total','count',6000,
	'2026-03-27T00:00Z','UTC','2026-03-27','reported','','weekly')`)
	if err != nil {
		t.Fatal(err)
	}
	read := func(body string) journal.ComparisonReport {
		t.Helper()
		raw := f.call(t, "alice", "POST", path, body, 200)
		var report journal.ComparisonReport
		if err := json.Unmarshal([]byte(raw), &report); err != nil {
			t.Fatal(err)
		}
		return report
	}
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"garmin-personal","purpose":"context","revision":1,"granted":true}`, 200)
	pair := read(body)
	prior := pair.Previous
	if prior == nil || prior.From != "2026-03-22" || prior.To != "2026-03-28" || prior.Previous != nil ||
		prior.Coverage["steps"] != 1 || prior.Coverage["energy"] != 1 || pair.Coverage["energy"] != 1 ||
		len(prior.OffsetDays) != 0 || !reflect.DeepEqual(pair.OffsetDays, []string{"2026-03-29"}) {
		t.Fatal("incorrect period boundaries, counts or offset context", prior, pair.Coverage, pair.OffsetDays)
	}
	single := read(strings.Replace(body, `,"include_previous":true`, "", 1))
	if single.Previous != nil || len(single.OffsetDays) != 0 || !reflect.DeepEqual(pair.Coverage, single.Coverage) {
		t.Fatal("boundary changed single-period behavior or coverage")
	}
	for _, report := range []*journal.ComparisonReport{&pair, prior} {
		for _, q := range report.Questions {
			if q.Private || q.Readiness == "locked" {
				t.Fatal("paired question requires additional permission")
			}
		}
	}
	for i, q := range pair.Questions {
		if q.ID == "clock" && !reflect.DeepEqual(q, single.Questions[i]) {
			t.Fatal("boundary context changed the estimate")
		}
	}
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"garmin-personal","purpose":"context","revision":2,"granted":false}`, 200)
	revoked := read(body)
	if revoked.Previous == nil || revoked.Previous.Coverage["steps"] != 0 || revoked.Previous.Coverage["energy"] != 1 {
		t.Fatal("source withdrawal must remove prior steps and preserve independent journal counts")
	}
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"doctorine","purpose":"journal","revision":2,"granted":false}`, 200)
	locked := read(body)
	if locked.Previous == nil || len(locked.Questions)+len(locked.Previous.Questions)+len(locked.Coverage)+len(locked.Previous.Coverage)+len(locked.OffsetDays) != 0 {
		t.Fatal("journal withdrawal must hide both periods")
	}
}

func TestComparisonTravelRangeEnd(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	f.call(t, "alice", "POST", "journal", `{"account_id":1,"entry":{"source":"doctorine","client_id":"home","revision":1,"kind":"context","context":"home","observed_at":"2026-03-20T08:00:00+13:00","ended_at":"2026-04-01T08:00:00+13:00"}}`, 200)
	f.call(t, "alice", "POST", "journal", `{"account_id":1,"entry":{"source":"doctorine","client_id":"trip","revision":1,"kind":"context","context":"travel","confirmed":true,"observed_at":"2026-04-02T00:30:00+13:00","ended_at":"2026-04-01T08:00:00-10:00"}}`, 200)
	raw := f.call(t, "alice", "POST", "journal/comparisons", `{"account_id":1,"from":"2026-03-20","to":"2026-04-01","question":"travel"}`, 200)
	var report journal.ComparisonReport
	if err := json.Unmarshal([]byte(raw), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.ContextDays) != 1 || report.ContextDays[0] != "2026-04-01" ||
		len(report.Questions) != 1 || report.Questions[0].ExposureDays != 1 || report.Questions[0].ReferenceDays != 12 {
		t.Fatal(report.ContextDays, report.Questions)
	}
}

func TestTrendCurrentRevision(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	const body = `{"account_id":1,"from":"2026-03-02","to":"2026-03-02","question":"all","include_previous":true}`
	const event = `{"account_id":1,"entry":{"source":"doctorine","client_id":"trial","revision":1,"observed_at":"2026-03-01T10:00:00Z","kind":"check_in","provenance":"routine","activity_attempt":"attempted","scores":{"initiation_difficulty":5},"after_start_difficulty":2}}`
	read := func(now, prior int) {
		t.Helper()
		raw := f.call(t, "alice", "POST", "journal/comparisons", body, 200)
		var r journal.ComparisonReport
		if err := json.Unmarshal([]byte(raw), &r); err != nil || r.Previous == nil || strings.Contains(raw, "trial") {
			t.Fatal("invalid report", err)
		}
		for period, want := range map[*journal.ComparisonReport]int{&r: now, r.Previous: prior} {
			count := 0
			for _, q := range period.Questions {
				if q.Trend == nil {
					continue
				}
				count++
				if q.Private || q.ID == "after_start" && len(q.Trend.Metrics[0].Pairs) != want {
					t.Fatal(q)
				}
			}
			if count != 6 {
				t.Fatal(count)
			}
		}
	}
	for range 2 {
		f.call(t, "alice", "POST", "journal", event, 200)
	}
	read(0, 1)
	f.call(t, "alice", "POST", "journal", strings.NewReplacer(`"revision":1`, `"revision":2`, "03-01", "03-02").Replace(event), 200)
	read(1, 0)
	f.call(t, "alice", "POST", "journal", `{"account_id":1,"entry":{"source":"doctorine","client_id":"trial","revision":3,"withdrawn":true}}`, 200)
	read(0, 0)
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"doctorine","purpose":"journal","revision":2,"granted":false}`, 200)
	raw := f.call(t, "alice", "POST", "journal/comparisons", strings.Replace(body, `"all","include_previous":true`, `"after_start"`, 1), 200)
	if strings.Contains(raw, `"trend":`) || !strings.Contains(raw, `"locked"`) {
		t.Fatal("revocation")
	}
}
