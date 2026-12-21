package measurements

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/db"
	"github.com/Automaat/doctorine/backend-go/internal/weights"
)

func instant(value string) *time.Time {
	at, err := time.Parse(time.RFC3339, value)
	if err != nil {
		panic(err)
	}
	return &at
}

func TestIntervalStoragePrecision(t *testing.T) {
	for _, metric := range []string{"sleep", "session"} {
		s := weighIn("interval")
		s.Metric, s.Definition, s.Unit = metric, "duration", "seconds"
		start := time.Date(2026, 3, 24, 6, 0, 0, 100, time.UTC)
		end := start.Add(300 * time.Nanosecond)
		s.ObservedAt, s.EndedAt = &start, &end
		if _, err := s.localDay(); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s within one microsecond: %v", metric, err)
		}
		end = start.Add(900 * time.Nanosecond)
		if _, err := s.localDay(); err != nil {
			t.Fatalf("%s across microsecond boundary: %v", metric, err)
		}
	}
}

func TestLocalDay(t *testing.T) {
	s := Sample{
		SampleID: "night", Revision: 1, Metric: "sleep", Definition: "total", Unit: "min", Value: 120,
		ObservedAt: instant("2026-03-28T22:30:00Z"), EndedAt: instant("2026-03-29T01:30:00Z"),
		Timezone: "Europe/Warsaw", Quality: "measured",
	}
	for _, tc := range []struct{ metric, want string }{{"sleep", "2026-03-29"}, {"session", "2026-03-28"}} {
		s.Metric = tc.metric
		if got, err := s.localDay(); err != nil || got != tc.want {
			t.Fatalf("%s day=%s err=%v", tc.metric, got, err)
		}
	}
	s.EndedAt = nil
	if _, err := s.localDay(); !errors.Is(err, ErrInvalid) {
		t.Fatal("session without interval")
	}
	s.Metric = "co2"
	s.Unit = "ppm"
	if _, err := s.localDay(); !errors.Is(err, ErrInvalid) {
		t.Fatal("roomless CO2")
	}
	s.RoomID = "kitchen"
	s.Metric = "hrv"
	if _, err := s.localDay(); !errors.Is(err, ErrInvalid) {
		t.Fatal("person measurement with room identity")
	}
	s.Metric = "co2"
	s.Timezone = "invalid"
	if _, err := s.localDay(); !errors.Is(err, ErrInvalid) {
		t.Fatal("invalid timezone")
	}
}

type fixture struct {
	*Store
	pool *pgxpool.Pool
}

func setup(t *testing.T) (*fixture, int, int) {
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
	user := func() int {
		var id int
		err := pool.QueryRow(ctx, `INSERT INTO users (username, password_hash) VALUES ($1,'synthetic') RETURNING id`,
			fmt.Sprintf("measurements-%d", time.Now().UnixNano())).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := pool.Exec(context.Background(), "DELETE FROM users WHERE id=$1", id); err != nil {
				t.Error(err)
			}
		})
		return id
	}
	return &fixture{NewStore(pool), pool}, user(), user()
}

func weighIn(id string) Sample {
	return Sample{
		SampleID: id, Revision: 1, Metric: "weight", Definition: "body_mass", Unit: "kg", Value: 72,
		ObservedAt: instant("2026-10-25T00:30:00Z"), Timezone: "Europe/Warsaw", Quality: "measured",
	}
}

func TestConcurrentRetriesAndCorrections(t *testing.T) {
	store, owner, other := setup(t)
	ctx := t.Context()
	src := Source{"scale", "profile", 1}
	a, b := weighIn("a"), weighIn("b")
	c := weighIn("c")
	c.ObservedAt = instant("2026-10-25T01:30:00Z")
	day := time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC)
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Go(func() {
			batch := []Sample{a, b, c}
			if i%2 == 0 {
				batch = []Sample{c, b, a}
			}
			if err := store.Import(ctx, owner, src, batch, nil); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	readings, err := store.List(ctx, owner, day, day)
	if err != nil || len(readings) != 3 || !readings[0].ObservedAt.Equal(*c.ObservedAt) {
		t.Fatalf("repeated hour: %+v %v", readings, err)
	}
	b.Value = 80
	if err := store.Import(ctx, owner, src, []Sample{weighIn("rolled-back"), b}, nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflicting retry: %v", err)
	}
	b.Revision++
	b.ObservedAt = instant("2026-10-25T23:30:00Z")
	if err := store.Import(ctx, owner, src, []Sample{b, weighIn("b")}, nil); err != nil {
		t.Fatal(err)
	}
	readings, err = store.List(ctx, owner, day, day)
	if err != nil || len(readings) != 2 {
		t.Fatalf("old date: %+v %v", readings, err)
	}
	next := day.AddDate(0, 0, 1)
	readings, err = store.List(ctx, owner, next, next)
	if err != nil || len(readings) != 1 || readings[0].Value != 80 || readings[0].Revision != 2 {
		t.Fatalf("correction: %+v %v", readings, err)
	}
	if err := store.DeleteSource(ctx, other, src.SourceID, src.Profile); err != nil {
		t.Fatal(err)
	}
	readings, err = store.List(ctx, owner, day, next)
	if err != nil || len(readings) != 3 {
		t.Fatalf("foreign delete: %+v %v", readings, err)
	}
}

func TestDailyPrecedenceAndIsolation(t *testing.T) {
	store, owner, other := setup(t)
	ctx := t.Context()
	day := time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC)
	manual := weights.NewStore(store.pool)
	note := "synthetic note"
	entry, err := manual.Create(ctx, owner, weights.CreateParams{MeasuredOn: day, WeightKg: 70, Notes: &note})
	if err != nil {
		t.Fatal(err)
	}
	if err := manual.Delete(ctx, other, entry.ID); !errors.Is(err, weights.ErrEntryNotFound) {
		t.Fatal("foreign delete")
	}
	if _, err := manual.Create(ctx, other, weights.CreateParams{MeasuredOn: day, WeightKg: 66}); err != nil {
		t.Fatal(err)
	}
	step := weighIn("steps")
	step.Metric, step.Definition, step.Unit, step.Value = "steps", "daily_total", "count", 100
	if err := store.Import(ctx, owner, Source{"band", "a", 2}, []Sample{step, weighIn("weight")}, nil); err != nil {
		t.Fatal(err)
	}
	step.Value = 200
	late := step
	late.SampleID, late.ObservedAt, late.Value = "later", instant("2026-10-25T12:00:00Z"), 300
	hrv := weighIn("hrv")
	hrv.Metric, hrv.Definition, hrv.Unit = "hrv", "rmssd", "ms"
	sdnn := hrv
	sdnn.SampleID, sdnn.Definition = "other-hrv", "sdnn"
	room := weighIn("room")
	room.Metric, room.Definition, room.Unit, room.RoomID = "co2", "ambient", "ppm", "room-1"
	room2 := room
	room2.SampleID, room2.RoomID = "room-2", "room-2"
	if err := store.Import(ctx, owner, Source{"watch", "a", 1}, []Sample{step, late, hrv, sdnn, room, room2}, nil); err != nil {
		t.Fatal(err)
	}
	rows, err := store.Daily(ctx, owner, day, day)
	if err != nil || len(rows) != 6 || rows[0].RoomID == rows[1].RoomID || rows[2].Definition == rows[3].Definition ||
		rows[4].Value != 300 || rows[5].Value != 70 || rows[5].ObservedAt != nil {
		t.Fatalf("daily: %+v %v", rows, err)
	}
	rows, err = store.List(ctx, other, day, day)
	if err != nil || len(rows) != 1 || rows[0].Value != 66 {
		t.Fatalf("other owner: %+v %v", rows, err)
	}
	entries, err := manual.List(ctx, owner)
	if err != nil || len(entries) != 1 || entries[0].Notes == nil || *entries[0].Notes != note {
		t.Fatalf("manual: %+v %v", entries, err)
	}
}

func TestInvalidReportRejectsBatch(t *testing.T) {
	store, owner, _ := setup(t)
	ctx := t.Context()
	src := Source{"band", "profile", 1}
	now := time.Now()
	for _, report := range []Report{{"weight", "OK", now}, {"weight", "ok", now.Add(time.Hour)}} {
		err := store.Import(ctx, owner, src, []Sample{weighIn("a")}, []Report{report})
		if !errors.Is(err, ErrInvalid) {
			t.Fatalf("report %+v: %v", report, err)
		}
	}
	day := time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC)
	if rows, err := store.List(ctx, owner, day, day); err != nil || len(rows) != 0 {
		t.Fatalf("rejected batch: %+v %v", rows, err)
	}
	if err := store.Import(ctx, owner, src, nil, []Report{{"weight", "denied", now}}); err != nil {
		t.Fatal(err)
	}
	h, err := store.Health(ctx, owner)
	if err != nil || len(h) != 1 || h[0].State != "denied" || h[0].LastSuccess != nil || h[0].LagSeconds != nil {
		t.Fatalf("health after invalid report: %+v %v", h, err)
	}
}

func TestListPreservesGroupsAcrossSources(t *testing.T) {
	store, owner, _ := setup(t)
	ctx := t.Context()
	sys := weighIn("sys")
	sys.Metric, sys.Definition, sys.Unit, sys.Value, sys.GroupID = "blood_pressure", "systolic", "mmHg", 120, "group"
	dia := sys
	dia.SampleID, dia.Definition, dia.Value = "dia", "diastolic", 80
	if err := store.Import(ctx, owner, Source{"a", "profile", 1}, []Sample{sys}, nil); err != nil {
		t.Fatal(err)
	}
	sys.Value = 125
	if err := store.Import(ctx, owner, Source{"b", "profile", 2}, []Sample{sys, dia}, nil); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC)
	rows, err := store.List(ctx, owner, day, day)
	if err != nil || len(rows) != 3 {
		t.Fatalf("grouped readings: %+v %v", rows, err)
	}
	values := map[string]float64{}
	for _, r := range rows {
		if r.SourceID == "b" && r.Profile == "profile" && r.GroupID == "group" {
			values[r.Definition] = r.Value
		}
	}
	if values["systolic"] != 125 || values["diastolic"] != 80 {
		t.Fatalf("pair: %v", values)
	}
}

func TestHealthAndDeletion(t *testing.T) {
	store, owner, other := setup(t)
	ctx := t.Context()
	src := Source{"band", "profile", 1}
	day := time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC)
	at := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	reports := []Report{
		{"weight", "failed", at.Add(time.Minute)},
		{"weight", "ok", at},
		{"steps", "denied", at},
		{"hrv", "unsupported", at},
		{"sleep", "missing", at},
	}
	if err := store.Import(ctx, owner, src, []Sample{weighIn("a")}, reports); err != nil {
		t.Fatal(err)
	}
	h, err := store.Health(ctx, owner)
	if err != nil || len(h) != 4 || h[0].State != "unsupported" || h[0].LagSeconds != nil || h[1].State != "missing" ||
		h[2].State != "denied" || h[3].State != "failed" || h[3].LastSuccess == nil || !h[3].LastSuccess.Equal(at) ||
		h[3].LagSeconds == nil || *h[3].LagSeconds < 3600 {
		t.Fatalf("health: %+v %v", h, err)
	}
	h, err = store.Health(ctx, other)
	if err != nil || len(h) != 0 {
		t.Fatalf("foreign health: %+v %v", h, err)
	}
	if err := store.Import(ctx, owner, Source{"band", "other", 1}, []Sample{weighIn("a")}, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteSource(ctx, owner, src.SourceID, src.Profile); err != nil {
		t.Fatal(err)
	}
	h, err = store.Health(ctx, owner)
	if err != nil || len(h) != 0 {
		t.Fatalf("deleted health: %+v %v", h, err)
	}
	rows, err := store.List(ctx, owner, day, day)
	if err != nil || len(rows) != 1 || rows[0].Profile != "other" {
		t.Fatalf("profile deletion: %+v %v", rows, err)
	}
}
