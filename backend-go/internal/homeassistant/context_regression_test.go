package homeassistant

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

func TestOverlappingCatchUp(t *testing.T) {
	var rooms, presence atomic.Int32
	at := time.Date(2026, 1, 2, 15, 0, 0, 0, time.UTC)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stamp := at.Add(-time.Minute)
		if r.URL.Query().Get("filter_entity_id") == "person.test" {
			presence.Add(1)
			json.NewEncoder(w).Encode([][]state{{{Entity: "person.test", Updated: stamp, State: "home"}}})
			return
		}
		rooms.Add(1)
		json.NewEncoder(w).Encode([][]state{{point("east", stamp, "610")}, {point("west", stamp, "620")}})
	}))
	defer server.Close()
	f := setupContext(t, server.URL)
	f.config.autoSync = true
	f.grantContext(t, "presence", true)
	f.check(t, "POST", "/context/schedule", f.contextBody("presence", 1, `,"daily":true`), 204)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	h := handler{f.pool, f.config}
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := h.lock(ctx, tx, f.owner); err != nil {
		t.Fatal(err)
	}
	clock := func() time.Time { return at }
	done := make(chan error, 4)
	// Two replicas of each scheduler compete behind the same temporary lock.
	for range 2 {
		go func() { _, err := h.scheduled(ctx, clock); done <- err }()
		go func() { _, err := h.scheduleContext(ctx, "presence", clock); done <- err }()
	}
	waitForCatchUps(t, ctx, tx)
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if rooms.Load() != 8 || presence.Load() != 8 {
		t.Fatal("expected one eight-chunk refresh each", rooms.Load(), presence.Load())
	}
	health, err := measurements.NewStore(f.pool).Health(ctx, f.owner)
	if err != nil {
		t.Fatal(err)
	}
	room := syncHealth(health)
	var checked time.Time
	err = f.pool.QueryRow(ctx, `SELECT checked_at FROM home_context_sync WHERE owner_id=$1 AND purpose='presence' AND state='ok'`, f.owner).Scan(&checked)
	if err != nil || room == nil || room.State != "ok" || !room.CheckedAt.Equal(at) || !checked.Equal(at) {
		t.Fatal("missed local check", err)
	}
}

func waitForCatchUps(t *testing.T, ctx context.Context, tx pgx.Tx) {
	t.Helper()
	for {
		var n int
		err := tx.QueryRow(ctx, `SELECT count(DISTINCT pid) FROM pg_locks WHERE NOT granted AND pid IN
  (SELECT pid FROM pg_stat_activity WHERE datname=current_database() AND query LIKE 'SELECT connected FROM home_assistant%')`).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		if n >= 4 {
			return
		}
		if _, err := tx.Exec(ctx, "SELECT pg_stat_clear_snapshot()"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestSeparateRemappedHistory(t *testing.T) {
	zone := syntheticConfig(t, "http://localhost", 1).zone
	y, m, d := time.Now().In(zone).Date()
	start := time.Date(y, m, d-1, 1, 0, 0, 0, zone)
	var a, b atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entity := r.URL.Query().Get("filter_entity_id")
		value := "home"
		switch entity {
		case "person.test":
			a.Add(1)
		case "person.second":
			b.Add(1)
			value = "not_home"
		default:
			t.Error("unscoped request")
		}
		var points []state
		for i := range 7 {
			points = append(points, state{Entity: entity, State: value, Updated: start.Add(time.Duration(i) * 10 * time.Minute)})
		}
		json.NewEncoder(w).Encode([][]state{points})
	}))
	defer server.Close()
	f := setupContext(t, server.URL)
	f.grantContext(t, "presence", true)
	daily := f.contextBody("presence", 1, `,"daily":true`)
	manual := f.contextBody("presence", 1, "")
	f.check(t, "POST", "/context/schedule", daily, 204)
	f.check(t, "POST", "/context/sync", manual, 204)
	history := func() []contextType {
		t.Helper()
		var result contextDay
		if err := json.Unmarshal([]byte(f.check(t, "GET", "/context?day="+start.Format(time.DateOnly), "", 200)), &result); err != nil {
			t.Fatal(err)
		}
		return result.Types
	}
	first := history()[0]
	if first.Day.Home != 3600 || first.Day.Away != 0 || first.Day.Transitions != 0 {
		t.Fatal(first)
	}
	f.config.entities["presence"] = "person.second"
	f.check(t, "POST", "/context/sync", manual, 204)
	second := history()[0]
	if second.Daily || second.Series == first.Series || second.Day.Away != 3600 || second.Day.Home != 0 || second.Day.Transitions != 0 {
		t.Fatal(second)
	}
	next := time.Date(y, m, d+1, 12, 0, 0, 0, zone)
	restart := func() {
		t.Helper()
		cfg := syntheticConfig(t, server.URL, f.owner)
		cfg.entities = map[string]string{"presence": "person.second"}
		if _, err := (handler{f.pool, cfg}).scheduleContext(t.Context(), "presence", func() time.Time { return next }); err != nil {
			t.Fatal(err)
		}
	}
	restart()
	if b.Load() != 8 {
		t.Fatal("old daily choice carried over to B")
	}
	f.check(t, "POST", "/context/schedule", daily, 204)
	restart()
	restart()
	if a.Load() != 8 || b.Load() != 16 {
		t.Fatal("unexpected requests for A or B", a.Load(), b.Load())
	}
	result := history()
	if len(result) != 3 || result[0].Series != second.Series || !result[0].Daily || result[1].Series != first.Series || result[1].Available {
		t.Fatal(result)
	}
	for _, s := range []contextSummary{result[0].Day, result[0].Sleep, result[1].Day, result[1].Sleep} {
		if s.Covered != 3600 || s.Transitions != 0 {
			t.Fatal("mixed summaries", s)
		}
	}
	if result[0].Day.Away != 3600 || result[1].Day.Home != 3600 {
		t.Fatal("overwritten series")
	}
	var separate bool
	err := f.pool.QueryRow(t.Context(), `SELECT count(*)=14 AND count(DISTINCT observed_at)=7
 AND count(*) FILTER(WHERE series_id=$2 AND presence='home')=7
 AND count(*) FILTER(WHERE series_id=$3 AND presence='away')=7
 FROM home_context_points WHERE owner_id=$1`, f.owner, first.Series, second.Series).Scan(&separate)
	if err != nil || !separate {
		t.Fatal("A and B storage collision", err)
	}
}

func TestElapsedSleepCoverage(t *testing.T) {
	f := setupContext(t, "http://localhost")
	ctx := t.Context()
	zone := f.config.zone
	start := time.Date(2026, 1, 1, 22, 0, 0, 0, zone)
	now, end := start.Add(4*time.Hour), start.Add(8*time.Hour)
	sample := measurements.Sample{SampleID: "sleep", Revision: 1, Metric: "sleep", Definition: "total", Unit: "min", Value: 480, ObservedAt: &start, EndedAt: &end, Timezone: zone.String(), Quality: "measured"}
	err := measurements.NewStore(f.pool).Import(ctx, f.owner, measurements.Source{SourceID: "watch", Profile: "one", Priority: 1}, []measurements.Sample{sample}, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.grantContext(t, "presence", true)
	f.check(t, "POST", "/context/schedule", f.contextBody("presence", 1, `,"daily":true`), 204)
	_, err = f.pool.Exec(ctx, `INSERT INTO home_context_points(owner_id,purpose,series_id,observed_at,local_day,presence)
 SELECT owner_id,purpose,series_id,stamp,(stamp AT TIME ZONE $5)::date,CASE WHEN stamp>$3 THEN 'away' ELSE 'home' END
 FROM home_context_sync CROSS JOIN generate_series($2::timestamptz,$4::timestamptz,interval '15 minutes') stamp
 WHERE owner_id=$1`, f.owner, start, now, end, zone.String())
	if err != nil {
		t.Fatal(err)
	}
	check := func(gap float64) {
		t.Helper()
		req := httptest.NewRequestWithContext(ctx, "GET", "/context?day=2026-01-02", http.NoBody)
		err := pgx.BeginFunc(ctx, f.pool, func(tx pgx.Tx) error {
			v, err := (handler{f.pool, f.config}).contextDayAt(req, tx, f.owner, now)
			if err != nil {
				return err
			}
			day := v.(contextDay)
			s := day.Types[0].Sleep
			if day.Fallback || !day.SleepEnd.Equal(now) || s.Duration != 14400 || s.Covered != 14400-gap || s.Gap != gap || s.Home != s.Covered || s.Away != 0 || s.Transitions != 0 {
				t.Error(day)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	check(0)
	// The interior gap costs two intervals and the missing endpoint costs one.
	_, err = f.pool.Exec(ctx, `DELETE FROM home_context_points WHERE owner_id=$1 AND observed_at IN ($2,$3)`, f.owner, start.Add(time.Hour), now)
	if err != nil {
		t.Fatal(err)
	}
	check(2700)
}
