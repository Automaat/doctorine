package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/journal"
)

func (f *syncFixture) contextReport(t *testing.T, question, from, to string) journal.ComparisonReport {
	t.Helper()
	req := journal.ComparisonRequest{AccountID: 1, Question: question, From: from, To: to}
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	raw := f.call(t, "alice", "POST", "journal/comparisons", string(body), 200)
	var report journal.ComparisonReport
	if err := json.Unmarshal([]byte(raw), &report); err != nil || len(report.Questions) == 0 || strings.Contains(raw, "hidden-series") || strings.Contains(raw, "hidden-profile") {
		t.Fatal("invalid context report", err)
	}
	return report
}

func TestContextReportWork(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	ctx := t.Context()
	_, err := f.pool.Exec(ctx, `INSERT INTO source_consents(owner_id,source,purpose,granted,revision)
 VALUES(1,'device','work',true,1),(1,'device','movies',true,1);
 INSERT INTO sync_clients(owner_id,token_hash,scopes) VALUES(1,'test','{}');
 INSERT INTO measurement_sources(owner_id,source_id,profile,priority) VALUES(1,'fixture','hidden-profile',20);
 INSERT INTO measurement_samples(owner_id,source_id,profile,sample_id,revision,metric,definition,unit,value,
 observed_at,ended_at,timezone,local_day,quality,room_id,group_id)
 SELECT 1,'fixture','hidden-profile',d::text,1,'sleep','total','min',CASE WHEN i%14=9 THEN 360 ELSE 480 END,
 d+time '00:00',d+time '08:00','UTC',d,'daily_total','',d::text
 FROM (SELECT i,date '2026-03-02'+i AS d FROM generate_series(0,59) i) s;
 INSERT INTO sync_aggregates(owner_id,sync_client_id,owner_edit,family,local_day,revision,payload)
 SELECT 1,1,false,'work',d,1,jsonb_build_object('family','work','day',d,'offset_minutes',0,'revision',1,
 'coverage','complete','values',jsonb_build_object('active_seconds',CASE WHEN i%14<10 AND i%14>=7 THEN 28800 ELSE 0 END))
 FROM (SELECT i,date '2026-03-02'+i AS d FROM generate_series(7,58) i WHERE i%7<3) s;
 INSERT INTO sync_aggregates(owner_id,sync_client_id,owner_edit,family,local_day,revision,payload)
 VALUES(1,1,false,'movies','2026-03-09',1,'{"family":"movies","day":"2026-03-09","revision":1,"offset_minutes":0,"coverage":"partial","values":{"movies":2,"watching_seconds":7200}}');
 INSERT INTO journal_entries(owner_id,source,client_id,revision,observed_at,local_day,withdrawn,payload)
 SELECT 1,'doctorine',d::text,1,d+time '09:00',d,false,
 jsonb_build_object('source','doctorine','day',d,'observed_at',d||'T09:00:00Z','kind','check_in','provenance','routine',
 'scores',jsonb_build_object('energy',CASE WHEN i%14=10 THEN 2 ELSE 4 END,'interest',3))
 FROM (SELECT i,date '2026-03-02'+i AS d FROM generate_series(10,59,7) i) s`)
	if err != nil {
		t.Fatal(err)
	}
	const from, to = "2026-03-02", "2026-04-30"
	report := f.contextReport(t, "all", from, to)
	checked := 0
	for _, q := range report.Questions {
		if q.Private && (q.SourceCoverage != nil || q.Readiness != "locked") {
			t.Fatal("private comparison loaded", q)
		}
		switch q.ID {
		case "work_energy", "work_sleep", "work_interest":
			want := -2.
			if q.ID == "work_interest" {
				want = 0
			}
			if q.Readiness != "ready" || q.IndependentPairs != 4 || q.Difference == nil || *q.Difference != want || q.SourceCoverage == nil || q.SourceCoverage.Complete != 24 {
				t.Fatal(q)
			}
			checked++
		case "movie_time":
			if q.SourceCoverage == nil || q.SourceCoverage.Partial != 1 || q.ExposureDays != 0 || q.ReferenceDays != 0 {
				t.Fatal(q)
			}
			checked++
		}
	}
	if checked != 4 {
		t.Fatal("missing registered questions", checked)
	}
	checkContextPeriods(t, f)
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"device","purpose":"work","revision":2,"granted":false}`, 200)
	q := f.contextReport(t, "work_sleep", from, to).Questions[0]
	if q.SourceCoverage == nil || q.SourceCoverage.Complete != 0 || q.Difference != nil || q.ReferenceDays != 0 {
		t.Fatal(q)
	}
}

func TestContextReportMeasuredNights(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	_, err := f.pool.Exec(t.Context(), `INSERT INTO source_consents(owner_id,source,purpose,granted,revision)
 VALUES(1,'home-assistant','temperature',true,1),(1,'garmin-personal','context',true,1);
 INSERT INTO home_assistant(owner_id,config_id,timezone,initial_room,connected) VALUES(1,'fixture','UTC','fixture',true);
 INSERT INTO home_context_sync(owner_id,purpose,mapping_id) VALUES(1,'temperature','hidden-series');
 INSERT INTO home_context_points(owner_id,purpose,series_id,observed_at,local_day,value)
 SELECT 1,'temperature',series_id,at_time,at_time::date,22 FROM home_context_sync
 CROSS JOIN generate_series(timestamptz '2026-03-02 16:00Z','2026-03-02 23:30Z',interval '15 minutes') at_time;
 INSERT INTO garmin_context(owner_id,source_id,profile,group_id,revision,day,kind,started_at,ended_at,
 start_offset_minutes,end_offset_minutes,start_provenance,end_provenance)
 VALUES(1,'garmin-personal','alice','night',1,'2026-03-02','sleep','2026-03-02 16:00Z','2026-03-02 23:30Z',120,120,'device','device');
 INSERT INTO measurement_sources(owner_id,source_id,profile,priority) VALUES(1,'fixture','hidden-profile',40);
 INSERT INTO measurement_samples(owner_id,source_id,profile,sample_id,revision,metric,definition,unit,value,
 observed_at,ended_at,timezone,local_day,quality,room_id,group_id)
 SELECT 1,src,p,id,1,'sleep','total','min',minutes,started,finished,'UTC',d,quality,'',id FROM (VALUES
 ('garmin-personal','alice','night',420,timestamptz '2026-03-02 16:00Z',timestamptz '2026-03-02 23:30Z',date '2026-03-02','reported'),
 ('fixture','hidden-profile','utc',410,'2026-03-02 16:15Z','2026-03-02 23:30Z','2026-03-02','daily_total'),
 ('fixture','hidden-profile','overlap-a',120,'2026-03-04 21:00Z','2026-03-04 23:00Z','2026-03-04','daily_total'),
 ('fixture','hidden-profile','overlap-b',240,'2026-03-04 22:00Z','2026-03-05 02:00Z','2026-03-05','daily_total'),
 ('fixture','hidden-profile','partial',300,'2026-03-06 01:00Z','2026-03-06 06:00Z','2026-03-06','partial'),
 ('fixture','hidden-profile','unknown',300,'2026-03-07 01:00Z','2026-03-07 06:00Z','2026-03-07','unknown'))
 AS s(src,p,id,minutes,started,finished,d,quality)`)
	if err != nil {
		t.Fatal(err)
	}
	read := func(from, to string) journal.ComparisonReport {
		return f.contextReport(t, "home_temperature", from, to)
	}
	report := read("2026-03-02", "2026-03-07")
	q := report.Questions[0]
	if report.Coverage["sleep"] != 1 || q.ObservedDays != 1 || q.ExposureDays != 1 || q.SourceCoverage == nil || q.SourceCoverage.Complete != 1 || q.SourceCoverage.Missing != 5 {
		t.Fatal(report)
	}
	if read("2026-03-02", "2026-03-02").Coverage["sleep"] != 0 || read("2026-03-03", "2026-03-03").Questions[0].ObservedDays != 1 {
		t.Fatal("duplicate survived clipping or observed wake offset lost")
	}
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"garmin-personal","purpose":"context","revision":2,"granted":false}`, 200)
	if read("2026-03-02", "2026-03-02").Questions[0].ObservedDays != 1 || read("2026-03-03", "2026-03-03").Coverage["sleep"] != 0 {
		t.Fatal("did not preserve the secondary source date")
	}
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"home-assistant","purpose":"temperature","revision":2,"granted":false}`, 200)
	if q := read("2026-03-02", "2026-03-02").Questions[0]; q.SourceCoverage == nil || q.SourceCoverage.Complete != 0 || q.ObservedDays != 0 {
		t.Fatal(q)
	}
}

func checkContextPeriods(t *testing.T, f *syncFixture) {
	t.Helper()
	ctx := t.Context()
	adapter := &journal.LifeContext{}
	err := pgx.BeginTxFunc(ctx, f.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		read := func(from, to string) (journal.ComparisonReport, error) {
			return journal.ReadComparisons(ctx, tx, 1, journal.ComparisonRequest{Question: "work_energy", AccountID: 1, From: from, To: to}, adapter)
		}
		first, err := read("2026-03-09", "2026-03-12")
		if err != nil {
			return err
		}
		second, err := read("2026-03-13", "2026-03-16")
		if err != nil {
			return err
		}
		a, b := first.Questions[0], second.Questions[0]
		if a.ExposureDays != 1 || a.SourceCoverage == nil || a.SourceCoverage.Complete != 3 || b.SourceCoverage == nil || b.SourceCoverage.Complete != 1 || b.ReferenceDays != 0 || b.ExposureDays != 0 {
			t.Error(a, b)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
