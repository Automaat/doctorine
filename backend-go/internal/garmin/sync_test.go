package garmin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/db"
	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

func TestWeightBackfillAndRepair(t *testing.T) {
	ctx := t.Context()
	recent := time.Now().In(synthetic(t).zone).AddDate(0, 0, -2).Truncate(time.Millisecond)
	older := recent.AddDate(0, 0, -14)
	var mass, historicalMass atomic.Value
	mass.Store("72500.2")
	historicalMass.Store("null")
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		start, ok := strings.CutPrefix(r.URL.Path, "/weight-service/weight/all/")
		if !ok {
			t.Errorf("unexpected scope: %s", r.URL.Path)
		}
		fmt.Fprintf(w, `[{"calendarDate":%q,"timestampGMT":%d.0,"weight":%s,"unit":null,
			"bodyFat":19.2,"bodyWater":55,"bmi":23.1,"muscleMass":32125,"boneMass":3100},
			{"calendarDate":%q,"timestampGMT":%d,"weight":1000,"bodyFat":20}`,
			recent.Format(time.DateOnly), recent.UnixMilli(), mass.Load(), recent.Format(time.DateOnly), recent.UnixMilli()+1)
		if from, _, _ := strings.Cut(start, "/"); from <= older.Format(time.DateOnly) {
			fmt.Fprintf(w, `,{"calendarDate":%q,"timestampGMT":%d,"weight":%s}`, older.Format(time.DateOnly), older.UnixMilli(), historicalMass.Load())
		}
		fmt.Fprint(w, "]")
	}))
	c.cfg.scopes = map[string]bool{"weight": true}
	pool := database(t, c)
	var preview bytes.Buffer
	if err := c.preview(ctx, nil, json.NewEncoder(&preview)); err != nil {
		t.Fatal(err)
	}
	var summary struct {
		Counts  map[string]int `json:"counts"`
		Skipped int            `json:"skipped"`
	}
	if err := json.Unmarshal(preview.Bytes(), &summary); err != nil || summary.Skipped != 2 ||
		!maps.Equal(summary.Counts, map[string]int{
			"weight": 1, "body_fat": 1, "body_water": 1, "bmi": 1,
			"skeletal_muscle_mass": 1, "bone_mass": 1, "fat_mass": 1, "fat_free_mass": 1,
		}) {
		t.Fatal(preview.String(), err)
	}
	checkRows := func(want int) {
		t.Helper()
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM measurement_samples WHERE owner_id=$1", c.cfg.owner).Scan(&count); err != nil || count != want {
			t.Fatalf("got %d revisions, want %d: %v", count, want, err)
		}
	}
	checkRows(0)
	run := func(connect bool, want, skipped int) {
		t.Helper()
		if !connect {
			due(t, pool, c)
		}
		result, err := c.sync(ctx, pool, connect)
		if err != nil || result.failure != nil || result.batch == nil || result.batch.skipped != skipped {
			t.Fatal(result, err)
		}
		checkRows(want)
	}
	run(true, 8, 2)
	first := checkWeightGroup(t, pool, c, recent, 72.5002)
	historicalMass.Store("72500.0")
	mass.Store("72.5002")
	run(false, 8, 1)
	mass.Store("72600")
	run(false, 11, 1)
	if updated := checkWeightGroup(t, pool, c, recent, 72.6); updated.SampleID != first.SampleID || updated.GroupID != first.GroupID {
		t.Fatal("correction changed identity")
	}
	run(false, 11, 1)
	for range 2 {
		if err := disconnect(ctx, pool, c.cfg, false); err != nil {
			t.Fatal(err)
		}
		run(true, 12, 1)
		history, err := measurements.NewStore(pool).List(ctx, c.cfg.owner, older, older)
		if err != nil || len(history) != 1 || history[0].Value != 72.5 || history[0].Unit != "kg" {
			t.Fatal(history, err)
		}
	}
}

func checkWeightGroup(t *testing.T, pool *pgxpool.Pool, c *client, day time.Time, kg float64) measurements.Sample {
	t.Helper()
	rows, err := measurements.NewStore(pool).List(t.Context(), c.cfg.owner, day, day)
	if err != nil || len(rows) != 8 {
		t.Fatal(rows, err)
	}
	want := map[string]float64{
		"weight": kg, "body_fat": 19.2, "body_water": 55, "bmi": 23.1,
		"skeletal_muscle_mass": 32.125, "bone_mass": 3.1, "fat_mass": kg * 0.192, "fat_free_mass": kg - kg*0.192,
	}
	var weight measurements.Sample
	for _, row := range rows {
		if row.GroupID == "" || row.GroupID != rows[0].GroupID || row.Value != want[row.Metric] ||
			row.Source != c.cfg.source || !row.ObservedAt.Equal(day) || row.Timezone != c.cfg.zone.String() {
			t.Fatal(row)
		}
		delete(want, row.Metric)
		if row.Metric == "weight" {
			weight = row.Sample
		}
	}
	return weight
}

func database(t *testing.T, c *client) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DOCTORINE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable DOCTORINE_TEST_DATABASE_URL")
	}
	ctx := t.Context()
	pool, err := db.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	err = pool.QueryRow(ctx, `INSERT INTO users (username,password_hash) VALUES ($1,'fake') RETURNING id`,
		fmt.Sprintf("garmin-test-%d", time.Now().UnixNano())).Scan(&c.cfg.owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "DELETE FROM users WHERE id=$1", c.cfg.owner); err != nil {
			t.Error(err)
		}
	})
	return pool
}

func due(t *testing.T, pool *pgxpool.Pool, c *client) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), "UPDATE garmin_personal SET next_sync=$2 WHERE owner_id=$1", c.cfg.owner, time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
}

func TestScheduleAndLifecycle(t *testing.T) {
	var calls, mode atomic.Int32
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/usersummary-service/") {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		calls.Add(1)
		switch mode.Load() {
		case 1:
			w.Header().Set("Retry-After", "1800")
			w.WriteHeader(http.StatusTooManyRequests)
		case 2:
			w.WriteHeader(http.StatusUnauthorized)
		default:
			fmt.Fprintf(w, `{"userProfileId":77,"calendarDate":%q,"totalSteps":120}`, r.URL.Query().Get("calendarDate"))
		}
	}))
	pool := database(t, c)
	ctx := t.Context()
	store := measurements.NewStore(pool)
	start := time.Now()
	result, err := c.sync(ctx, pool, true)
	if err != nil || result.failure != nil || calls.Load() != 30 || result.next.Before(start.Add(12*time.Hour)) {
		t.Fatalf("backfill: %v %v %v", err, result, calls.Load())
	}
	if _, err := c.sync(ctx, pool, false); err != nil || calls.Load() != 30 {
		t.Fatal("not due", err)
	}
	due(t, pool, c)
	if result, err := c.sync(ctx, pool, false); err != nil || result.failure != nil || calls.Load() != 37 {
		t.Fatal("repair", result, err)
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM measurement_samples WHERE owner_id=$1", c.cfg.owner).Scan(&count); err != nil || count != 30 {
		t.Fatal("unexpected revisions", err, count)
	}
	due(t, pool, c)
	mode.Store(1)
	result, err = c.sync(ctx, pool, false)
	if err != nil || !errors.Is(result.failure, errLimited) || result.next.Before(start.Add(30*time.Minute)) {
		t.Fatal("backoff", err, result)
	}
	if _, err := c.sync(ctx, pool, false); err != nil || calls.Load() != 38 {
		t.Fatal("backoff not honored", err)
	}
	other := c.cfg
	other.owner++
	if err := disconnect(ctx, pool, other, true); !errors.Is(err, errDisconnected) {
		t.Fatal("wrong owner", err)
	}
	if err := disconnect(ctx, pool, c.cfg, false); err != nil {
		t.Fatal(err)
	}
	due(t, pool, c)
	if _, err := c.sync(ctx, pool, false); !errors.Is(err, errDisconnected) || calls.Load() != 38 {
		t.Fatal("retry after disconnect", err)
	}
	health, err := store.Health(ctx, c.cfg.owner)
	if err != nil || len(health) == 0 {
		t.Fatal("history lost", err)
	}
	stale := *c
	mode.Store(0)
	if result, err := c.sync(ctx, pool, true); err != nil || result.failure != nil {
		t.Fatal(result, err)
	}
	due(t, pool, c)
	if _, err := stale.sync(ctx, pool, false); !errors.Is(err, errDisconnected) {
		t.Fatal("old worker resumed after reconnect", err)
	}
	mode.Store(2)
	if result, err := c.sync(ctx, pool, false); err != nil || !errors.Is(result.failure, errAccess) {
		t.Fatal(result, err)
	}
	if _, err := c.sync(ctx, pool, false); !errors.Is(err, errDisconnected) {
		t.Fatal("revocation", err)
	}
	if err := disconnect(ctx, pool, c.cfg, true); err != nil {
		t.Fatal(err)
	}
	health, err = store.Health(ctx, c.cfg.owner)
	if err != nil || len(health) != 0 {
		t.Fatal("health retained", err)
	}
}

func TestDeleteDrainsSync(t *testing.T) {
	t.Run("connect", func(t *testing.T) { checkDrain(t, true) })
	t.Run("repair", func(t *testing.T) { checkDrain(t, false) })
}

func TestFractionalActivityReplay(t *testing.T) {
	start := time.Now().Add(-48 * time.Hour).UnixMilli()
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `[{"activityId":91,"ownerId":77,"duration":1834.1230468,"beginTimestamp":%d}]`, start)
	}))
	c.cfg.scopes = map[string]bool{"activities": true}
	pool := database(t, c)
	for i := range 3 {
		if i > 0 {
			due(t, pool, c)
		}
		if result, err := c.sync(t.Context(), pool, i == 0); err != nil || result.failure != nil {
			t.Fatal(result, err)
		}
	}
	var count int
	err := pool.QueryRow(t.Context(), `SELECT count(*) FROM measurement_samples WHERE owner_id=$1 AND metric='session'`, c.cfg.owner).Scan(&count)
	if err != nil || count != 1 {
		t.Fatalf("expected one revision, got %d: %v", count, err)
	}
}

func TestCancelInFlightRun(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var stop atomic.Bool
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		if stop.Load() {
			cancel()
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	c.cfg.scopes = map[string]bool{"sleep": true}
	pool := database(t, c)
	if result, err := c.sync(ctx, pool, true); err != nil || result.failure != nil {
		t.Fatal(result, err)
	}
	due(t, pool, c)
	stop.Store(true)
	if err := c.run(ctx, pool, "run", json.NewEncoder(io.Discard)); err != nil || !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatal("shutdown", err)
	}
}

func TestDailyAndSourceHistory(t *testing.T) {
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	pool := database(t, c)
	ctx := t.Context()
	store := measurements.NewStore(pool)
	day := time.Date(2026, 3, 29, 0, 0, 0, 0, time.UTC)
	start := day.Add(-2 * time.Hour)
	wake := day.Add(6 * time.Hour)
	b := newBatch(c.cfg, day, 7, nil)
	b.add("night", "sleep", "total", "min", 420, start, &wake)
	b.add("morning", "weight", "body_mass", "kg", 71, wake, nil)
	b.add("evening", "weight", "body_mass", "kg", 72, wake.Add(10*time.Hour), nil)
	b.add("recovery", "hrv", "garmin_overnight_average", "ms", 45, wake, nil)
	if err := store.Import(ctx, c.cfg.owner, c.cfg.source, b.changes(1), b.reports(time.Now())); err != nil {
		t.Fatal(err)
	}
	secondary := measurements.Source{SourceID: "phone", Profile: "other", Priority: 20}
	if err := store.Import(ctx, c.cfg.owner, secondary, b.changes(1), nil); err != nil {
		t.Fatal(err)
	}
	raw, err := store.List(ctx, c.cfg.owner, day, day)
	if err != nil || len(raw) != 8 {
		t.Fatal("source history", err, len(raw))
	}
	b.remember(raw)
	if len(b.changes(2)) != 0 {
		t.Fatal("changed on replay")
	}
	selected, err := store.Daily(ctx, c.cfg.owner, day, day)
	if err != nil || len(selected) != 3 {
		t.Fatal("daily", err, len(selected))
	}
	values := map[string]float64{}
	for _, s := range selected {
		if s.Source != c.cfg.source || s.Day != "2026-03-29" {
			t.Fatal("wrong source or day")
		}
		if s.Metric == "sleep" && (s.ObservedAt == nil || s.EndedAt == nil || !start.Equal(*s.ObservedAt) || !wake.Equal(*s.EndedAt)) {
			t.Fatal("night interval lost")
		}
		values[s.Metric] = s.Value
	}
	if values["weight"] != 72 || values["sleep"] != 420 || values["hrv"] != 45 {
		t.Fatal(values)
	}
}

func checkDrain(t *testing.T, connect bool) {
	t.Helper()
	entered, release := make(chan struct{}), make(chan struct{})
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/weight-service/") {
			close(entered)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	pool := database(t, c)
	ctx := t.Context()
	if !connect {
		c.cfg.scopes = map[string]bool{"daily": true}
		if result, err := c.sync(ctx, pool, true); err != nil || result.failure != nil {
			t.Fatal(result, err)
		}
		due(t, pool, c)
	}
	c.cfg.scopes = map[string]bool{"weight": true}
	synced := make(chan error, 1)
	go func() {
		result, err := c.sync(ctx, pool, connect)
		synced <- errors.Join(err, result.failure)
	}()
	select {
	case <-entered:
	case err := <-synced:
		t.Fatalf("sync returned early: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("sync stalled")
	}
	deleted := make(chan error, 1)
	go func() { deleted <- disconnect(ctx, pool, c.cfg, true) }()
	select {
	case err := <-deleted:
		close(release)
		t.Fatalf("delete overtook sync: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if err := <-synced; err != nil {
		t.Fatal(err)
	}
	if err := <-deleted; err != nil {
		t.Fatal(err)
	}
	if _, err := c.sync(ctx, pool, false); !errors.Is(err, errDisconnected) {
		t.Fatal(err)
	}
	health, err := measurements.NewStore(pool).Health(ctx, c.cfg.owner)
	if err != nil || len(health) != 0 {
		t.Fatal("source resurrected", err)
	}
}
