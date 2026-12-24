package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Automaat/doctorine/backend-go/internal/journal"
)

func TestLifeHealthKitPairedSleep(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	exec := func(sql string) {
		t.Helper()
		if _, err := f.pool.Exec(t.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO source_consents(owner_id,source,purpose,granted,revision)
 VALUES(1,'home-assistant','temperature',true,1),(1,'device','healthkit_sleep',true,1);
 INSERT INTO sync_clients(owner_id,token_hash,scopes)
 VALUES(1,'original','{"healthkit_sleep":1}'),(1,'replacement','{"healthkit_sleep":1}');
 INSERT INTO healthkit_streams(owner_id,metric,sync_client_id,consent_revision,cursor,batch_id,last_batch)
 SELECT 1,'sleep',id,1,1,'00000000-0000-0000-0000-000000000001','fixture' FROM sync_clients;
 INSERT INTO measurement_sources(owner_id,source_id,profile,priority) VALUES(1,'healthkit','personal',40);
 INSERT INTO measurement_samples(owner_id,source_id,profile,sample_id,revision,metric,definition,unit,value,
 observed_at,ended_at,timezone,local_day,quality,room_id,group_id,healthkit_client_id) VALUES
 (1,'healthkit','personal','sleep:2026-03-08',1,'sleep','total','min',390,
 '2026-03-08 16:00Z','2026-03-08 23:30Z','UTC','2026-03-08','measured','','',1),
 (1,'healthkit','personal','sleep:2026-03-09',1,'sleep','total','min',390,
 '2026-03-09 16:00Z','2026-03-09 23:30Z','UTC','2026-03-09','partial','','',1),
 (1,'garmin-personal','alice','another-night',1,'sleep','total','min',395,
 '2026-03-08 16:30Z','2026-03-08 23:45Z','+02:00','2026-03-09','reported','','another-night',NULL);
 INSERT INTO home_assistant(owner_id,config_id,timezone,initial_room,connected) VALUES(1,'test','UTC','test',true);
 INSERT INTO home_context_sync(owner_id,purpose,mapping_id) VALUES(1,'temperature','synthetic');
 INSERT INTO home_context_points(owner_id,purpose,series_id,observed_at,local_day,value)
 SELECT 1,'temperature',series_id,at_time,at_time::date,22 FROM home_context_sync
 CROSS JOIN generate_series(timestamptz '2026-03-08 16:00Z','2026-03-08 23:30Z',interval '15 minutes') at_time`)
	const request = `{"account_id":1,"question":"all","from":"2026-03-09","to":"2026-03-09","include_previous":true}`
	check := func(previous, current int) {
		t.Helper()
		raw := f.call(t, "alice", "POST", "journal/comparisons", request, 200)
		var pair journal.ComparisonReport
		if json.Unmarshal([]byte(raw), &pair) != nil || pair.Previous == nil || strings.Contains(raw, "sleep:2026") || strings.Contains(raw, "another-night") {
			t.Fatal("missing paired report or exposed sample identity")
		}
		for period, want := range map[*journal.ComparisonReport]int{pair.Previous: previous, &pair: current} {
			if len(period.OffsetDays) != 0 || period.Coverage["sleep"] != want {
				t.Fatal("unexpected clock or sleep day", period.From, period.Coverage)
			}
			complete, partial := 0, 0
			if period == pair.Previous {
				complete = want
			} else {
				partial = want
			}
			found := false
			for _, q := range period.Questions {
				if q.ID != "home_temperature" {
					continue
				}
				found = true
				// The sensor spans the whole UTC session, but misses the preferred session's last 15 minutes.
				if q.SourceCoverage == nil || q.SourceCoverage.Complete != complete ||
					q.SourceCoverage.Partial != partial || q.ObservedDays != q.SourceCoverage.Complete {
					t.Fatal("wrong eligible sleep window", period.From, q)
				}
			}
			if !found {
				t.Fatal("missing comparison")
			}
		}
	}
	check(1, 0)
	exec(`INSERT INTO source_consents(owner_id,source,purpose,granted,revision) VALUES(1,'garmin-personal','context',true,1)`)
	check(0, 1)
	exec(`UPDATE source_consents SET granted=false,revision=2 WHERE source='garmin-personal';`)
	check(1, 0)
	exec(`UPDATE sync_clients SET revoked_at=now() WHERE id=1`)
	check(0, 0)
	exec(`INSERT INTO measurement_samples(owner_id,source_id,profile,sample_id,revision,metric,definition,unit,value,
 observed_at,ended_at,timezone,local_day,quality,room_id,group_id,healthkit_client_id)
 SELECT owner_id,source_id,profile,sample_id,2,metric,definition,unit,value,
 observed_at,ended_at,timezone,local_day,quality,room_id,group_id,2
 FROM measurement_samples WHERE owner_id=1 AND source_id='healthkit' AND quality='measured'`)
	check(1, 0)
	exec(`
 UPDATE source_consents SET granted=false,revision=2 WHERE purpose='healthkit_sleep'`)
	check(0, 0)
	exec(`UPDATE source_consents SET granted=true,revision=3 WHERE purpose='healthkit_sleep'`)
	check(0, 0)
}
