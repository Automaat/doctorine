package server

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/Automaat/doctorine/backend-go/internal/journal"
)

func TestLifePairedEndpoint(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	_, err := f.pool.Exec(t.Context(), `INSERT INTO source_consents(owner_id,source,purpose,granted,revision)
 VALUES(1,'device','work',true,1);
 INSERT INTO sync_clients(owner_id,token_hash,scopes) VALUES(1,'fixture','{}');
 INSERT INTO sync_aggregates(owner_id,sync_client_id,owner_edit,family,local_day,revision,payload)
 SELECT 1,1,false,'work',d,1,jsonb_build_object('family','work','day',d,'offset_minutes',0,'revision',1,
 'coverage',quality,'values',jsonb_build_object('active_seconds',hours*3600))
 FROM (VALUES(date '2026-03-05',8,'complete'),('2026-03-06',8,'complete'),('2026-03-07',8,'complete'),
 ('2026-03-08',0,'complete'),('2026-03-09',10,'complete'),('2026-03-10',8,'partial'),
 ('2026-03-12',0,'complete'),('2026-03-13',0,'complete'),('2026-03-14',0,'complete')) s(d,hours,quality);
 INSERT INTO journal_entries(owner_id,source,client_id,revision,observed_at,local_day,withdrawn,payload)
 SELECT 1,'doctorine',d::text,1,ts::timestamptz,d,false,
 jsonb_build_object('source','doctorine','day',d,'observed_at',ts,'kind','check_in','provenance','routine','scores','{"energy":3}'::jsonb)
 FROM (VALUES(date '2026-03-08','2026-03-08T10:00:00+01:00'),('2026-03-09','2026-03-09T10:00:00+02:00'),
 ('2026-03-15','2026-03-15T10:00:00+02:00')) s(d,ts)`)
	if err != nil {
		t.Fatal(err)
	}
	read := func() journal.ComparisonReport {
		t.Helper()
		raw := f.call(t, "alice", "POST", "journal/comparisons", `{"account_id":1,"question":"all","from":"2026-03-09","to":"2026-03-15","include_previous":true}`, 200)
		var pair journal.ComparisonReport
		if err := json.Unmarshal([]byte(raw), &pair); err != nil || pair.Previous == nil {
			t.Fatal(err)
		}
		return pair
	}
	work := func(report *journal.ComparisonReport) journal.ComparisonResult {
		t.Helper()
		var result journal.ComparisonResult
		for _, q := range report.Questions {
			if q.Private || q.Readiness == "locked" {
				t.Fatal("private or locked row in paired report")
			}
			if q.ID == "work_energy" {
				result = q
			}
		}
		if result.SourceCoverage == nil {
			t.Fatal("missing source coverage")
		}
		return result
	}
	pair := read()
	if !slices.Equal(pair.OffsetDays, []string{"2026-03-09"}) || len(pair.Previous.OffsetDays) != 0 {
		t.Fatal("lost boundary annotation")
	}
	current, previous := work(&pair), work(pair.Previous)
	if current.ExposureDays != 0 || current.ReferenceDays != 1 || current.ObservedDays != 1 ||
		*current.SourceCoverage != (journal.LifeCoverage{Source: "work", Complete: 4, Zero: 3, Partial: 1, Missing: 2, Excluded: 3}) {
		t.Fatal("current period reused prior inputs", current)
	}
	if previous.ExposureDays != 1 || previous.ReferenceDays != 0 || previous.ObservedDays != 1 ||
		*previous.SourceCoverage != (journal.LifeCoverage{Source: "work", Complete: 4, Zero: 1, Missing: 3, Excluded: 2}) {
		t.Fatal("prior period recomputed with current inputs", previous)
	}
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"device","purpose":"work","revision":2,"granted":false}`, 200)
	revoked := read()
	for _, period := range []*journal.ComparisonReport{&revoked, revoked.Previous} {
		if q := work(period); q.SourceCoverage.Missing != 7 || q.ObservedDays != 0 || period.Coverage["energy"] == 0 {
			t.Fatal("inconsistent withdrawal", q)
		}
	}
}
