package journal

import (
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func lifeQuestion(t *testing.T, id string) lifeContrast {
	t.Helper()
	for _, c := range lifeCatalog() {
		if c.question.ID == id {
			return c
		}
	}
	t.Fatalf("unknown comparison %s", id)
	return lifeContrast{}
}

func TestLifeCatalogAndEffect(t *testing.T) {
	a := LifeContext{}
	all, sources, err := selectQuestions("all", false, []ComparisonAdapter{a})
	if err != nil || len(sources) != 1 || len(all) != len(comparisonCatalog())+len(a.Questions()) {
		t.Fatal(all, err)
	}
	for _, q := range a.Questions() {
		if _, _, err := selectQuestions(q.ID, true, []ComparisonAdapter{a}); err == nil {
			t.Fatal("private selection", q.ID)
		}
	}
	if _, sources, err := selectQuestions("treatment", true, []ComparisonAdapter{a}); err != nil || len(sources) != 0 {
		t.Fatal("loaded public adapters on a private read")
	}
	days := comparisonFixture(84)
	series := lifeSeries{}
	for i := 2; i < len(days); i += 7 {
		high := i%14 == 2
		hours, rating := 1., 4.
		if high {
			hours, rating = 8, 2
		}
		for _, d := range days[i-2 : i+1] {
			series[d.date] = lifeValue{number: hours * 3600}
		}
		days[i+1].values["energy"] = dayValue{rating, "morning"}
	}
	c := lifeQuestion(t, "work_energy")
	estimate := func() ComparisonResult {
		rows, _ := c.classify(days, series)
		for _, d := range days {
			delete(d.arms, c.question.ID)
		}
		for _, r := range rows {
			for _, d := range days {
				if r.Day == d.date {
					d.arms[r.Question] = r.Exposed
				}
			}
		}
		result := questionResult(c.question, ComparisonRequest{})
		result.estimate(days, "")
		return result
	}
	q := estimate()
	if q.IndependentPairs != 6 || q.Difference == nil || *q.Difference != -2 || q.Uncertainty == nil || *q.Uncertainty != 0 {
		t.Fatal(q)
	}
	for i := 0; i < 42; i += 14 {
		series[days[i].date] = lifeValue{partial: true}
	}
	if q = estimate(); q.Readiness != "insufficient" || q.Difference != nil || q.IndependentPairs != 3 {
		t.Fatal(q)
	}
}

func TestLifeWorkSleepAndMissingDays(t *testing.T) {
	days := comparisonFixture(8)
	series := lifeSeries{}
	for i, d := range days {
		hours := 8.
		if i > 3 {
			hours = 0
		}
		series[d.date] = lifeValue{number: hours * 3600}
	}
	days[2].arms["short_sleep"] = true
	days[3].arms["short_sleep"] = false
	days[6].arms["short_sleep"] = false
	c := lifeQuestion(t, "work_sleep")
	rows, coverage := c.classify(days, series)
	want := []ComparisonObservation{{days[2].date, "work_sleep", true}, {days[6].date, "work_sleep", false}}
	if !slices.Equal(rows, want) || coverage.Complete != 8 || coverage.Zero != 4 || coverage.Excluded != 6 {
		t.Fatal(rows, coverage)
	}
	days[1].conflict = true
	delete(series, days[4].date)
	if rows, coverage = c.classify(days, series); len(rows) != 0 || coverage.Missing != 1 {
		t.Fatal(rows, coverage)
	}
}

func TestLifeDistinctHobbyInputs(t *testing.T) {
	values := lifeValues{"watching_seconds": {}, "observed_seconds": {}, "inferred_seconds": {}}
	days := comparisonFixture(3)
	zero, high := 0, 3600
	item := aggregate{Family: "photography", Day: days[0].date, Offset: &zero, Revision: 1, Coverage: "complete", Values: map[string]*int{"observed_seconds": &zero, "inferred_seconds": &high}}
	values.device(item)
	item.Family = "movies"
	item.Values = map[string]*int{"movies": &high}
	values.device(item)
	item.Day = days[1].date
	item.Coverage = "partial"
	item.Values = map[string]*int{"watching_seconds": &high}
	values.device(item)
	for _, id := range []string{"photo_time", "photo_inferred", "movie_time"} {
		c := lifeQuestion(t, id)
		rows, coverage := c.classify(days, values[c.field])
		if id == "movie_time" {
			if len(rows) != 0 || coverage.Partial != 1 || coverage.Missing != 2 {
				t.Fatal(rows, coverage)
			}
		} else if len(rows) != 1 || rows[0].Exposed != (id == "photo_inferred") {
			t.Fatal(rows)
		}
	}
}

func TestLifeCalendarExclusions(t *testing.T) {
	days := comparisonFixture(6)
	values := lifeValues{"leave": {}}
	zero, one := 0, 1
	for i, flags := range [][2]*int{{&zero, &zero}, {&one, &one}, {&zero, &one}, {&one, &zero}, {&zero, &zero}} {
		item := aggregate{
			Family: "calendar", Day: days[i].date, Offset: &zero, Revision: 1, Coverage: "complete",
			Values: map[string]*int{"leave": flags[0], "workday": flags[1]},
		}
		if i == 4 {
			item.Coverage = "partial"
		}
		values.device(item)
	}
	rows, coverage := lifeQuestion(t, "calendar_leave").classify(days, values["leave"])
	want := []ComparisonObservation{{days[2].date, "calendar_leave", false}, {days[3].date, "calendar_leave", true}}
	if !slices.Equal(rows, want) || coverage != (LifeCoverage{Source: "calendar", Complete: 4, Zero: 2, Excluded: 2, Partial: 1, Missing: 1}) {
		t.Fatal(rows, coverage)
	}
}

func TestLifeStoredSources(t *testing.T) {
	ctx := t.Context()
	pool := telegramDB(t)
	_, err := pool.Exec(ctx, `INSERT INTO source_consents(owner_id,source,purpose,granted,revision)
 VALUES(1,'device','calendar',true,1),(2,'device','calendar',true,1),(1,'open_meteo','weather',true,1);
 INSERT INTO sync_clients(owner_id,token_hash,scopes) VALUES(1,'one','{}'),(2,'two','{}');
 INSERT INTO sync_aggregates(owner_id,sync_client_id,owner_edit,family,local_day,revision,payload)
 SELECT o,o,false,'calendar',d,rev,jsonb_build_object('family','calendar','revision',rev,'day',d,
 'offset_minutes',off,'coverage',quality,'values',jsonb_build_object('busy_seconds',busy,'leave',leave_flag,'workday',work))
 FROM (VALUES(1,date '2026-01-05',1,0,'complete',18000,0,1),(1,'2026-01-05',2,0,'complete',0,1,0),
 (1,'2026-01-06',1,60,'complete',18000,1,1),(1,'2026-01-07',1,60,'partial',0,0,1),
 (1,'2026-01-08',1,60,'complete',18000,0,1),(2,'2026-01-09',1,0,'complete',18000,1,0))
 AS v(o,d,rev,off,quality,busy,leave_flag,work);
 INSERT INTO sync_aggregates(owner_id,sync_client_id,owner_edit,family,local_day,revision,payload)
 VALUES(1,1,true,'calendar','2026-01-08',2,'{"family":"calendar","day":"2026-01-08","revision":2,"withdrawn":true}');
 INSERT INTO outdoor_days(owner_id,purpose,local_day,attempted_at,fetched_at,area_code,payload)
 VALUES (1,'weather','2026-01-07',now(),now(),'synthetic',
 '{"source":"open_meteo","day":"2026-01-07","hours":23,"readings":[{"name":"temperature_2m","unit":"°C","samples":23,"value":0,"quality":"complete"}]}')`)
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 0, 4)
	read := func() ([]ComparisonObservation, map[string]LifeCoverage) {
		t.Helper()
		a := LifeContext{days: comparisonFixture(5), ids: []string{"calendar_busy", "calendar_leave", "outdoor_temperature", "work_energy"}, coverage: map[string]LifeCoverage{}}
		var rows []ComparisonObservation
		err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
			var err error
			rows, err = a.Observations(ctx, tx, 1, from, to)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return rows, a.coverage
	}
	want := []ComparisonObservation{{"2026-01-05", "calendar_busy", false}, {"2026-01-06", "calendar_busy", true}, {"2026-01-05", "calendar_leave", true}, {"2026-01-07", "outdoor_temperature", false}}
	for range 2 {
		rows, coverage := read()
		if !slices.Equal(rows, want) || coverage["calendar_busy"] != (LifeCoverage{Source: "calendar", Complete: 2, Zero: 1, Partial: 1, Missing: 2, OffsetChanges: 1}) || coverage["work_energy"].Missing != 5 {
			t.Fatal(rows, coverage)
		}
	}
	if _, err = pool.Exec(ctx, `UPDATE source_consents SET granted=false,revision=2 WHERE owner_id=1 AND source='device'`); err != nil {
		t.Fatal(err)
	}
	if rows, coverage := read(); !slices.Equal(rows, want[3:]) || coverage["calendar_busy"].Missing != 5 {
		t.Fatal(rows, coverage)
	}
}

func TestRecordedReadingWindows(t *testing.T) {
	days := comparisonFixture(8)
	c := lifeQuestion(t, "reading_regularity")
	series := lifeSeries{}
	for i, d := range days {
		v := lifeValue{}
		if i < 4 {
			v.number = 60
			v.partial = true
		}
		series[d.date] = v
	}
	rows, coverage := c.classify(days, series)
	if len(rows) != 2 || !rows[0].Exposed || rows[1].Exposed || coverage.Partial != 4 || coverage.Zero != 4 {
		t.Fatal(rows, coverage)
	}
	delete(series, days[3].date)
	if rows, coverage = c.classify(days, series); len(rows) != 2 || rows[0].Exposed || coverage.Missing != 1 || coverage.Zero != 4 {
		t.Fatal("missing date became a zero", rows, coverage)
	}
}

func TestSparseReadingTimers(t *testing.T) {
	days := comparisonFixture(8)
	c := lifeQuestion(t, "reading_regularity")
	series := lifeSeries{}
	for _, i := range []int{0, 1, 3, 6, 7} {
		series[days[i].date] = lifeValue{number: 60, partial: true, offset: new(60)}
	}
	rows, coverage := c.classify(days, series)
	if len(rows) != 2 || !rows[0].Exposed || !rows[1].Exposed || coverage.Partial != 5 || coverage.Zero != 0 || coverage.Missing != 3 {
		t.Fatal(rows, coverage)
	}
	delete(series, days[3].date)
	rows, coverage = c.classify(days, series)
	if len(rows) != 2 || rows[0].Exposed || rows[1].Exposed || coverage.Missing != 4 || coverage.Zero != 0 {
		t.Fatal(rows, coverage)
	}
	delete(series, days[0].date)
	delete(series, days[7].date)
	if rows, _ = c.classify(days, series); len(rows) != 0 {
		t.Fatal("unbounded window", rows)
	}
	series[days[7].date] = lifeValue{number: 60, partial: true, offset: new(120)}
	if rows, _ = c.classify(days, series); len(rows) != 0 {
		t.Fatal("offset shift", rows)
	}
	if rows, _ = c.classify(days, nil); len(rows) != 0 {
		t.Fatal("empty series", rows)
	}
}
