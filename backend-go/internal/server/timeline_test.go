package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/journal"
	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

type syntheticSignals struct{}

func (syntheticSignals) Signals(ctx context.Context, tx pgx.Tx, owner int, from, to time.Time) ([]journal.Signal, error) {
	var enabled bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM source_consents
 WHERE owner_id=$1 AND source='doctorine' AND purpose='journal' AND granted)`, owner).Scan(&enabled)
	if err != nil || !enabled {
		return nil, err
	}
	return []journal.Signal{{Source: "summary", Day: to.Format(time.DateOnly), AsOf: from.Format(time.DateOnly), Label: "away"}}, nil
}

func TestTimelineOptionalSignals(t *testing.T) {
	pool := accountDB(t)
	seedAccounts(t, pool, t.TempDir())
	ctx := t.Context()
	if _, err := pool.Exec(ctx, `INSERT INTO source_consents(owner_id,source,purpose,granted,revision)
 VALUES (1,'doctorine','journal',true,1)`); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	read := func(owner, want int) {
		t.Helper()
		tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		report, err := journal.ReadTimeline(ctx, tx, owner, start, start.AddDate(0, 0, 1), syntheticSignals{})
		if err != nil || len(report.Days) != 2 || len(report.Days[1].Signals) != want || len(report.Days[1].Labels) != 0 {
			t.Fatal("wrong optional signal state", err)
		}
	}
	read(1, 1)
	read(2, 0)
	if _, err := pool.Exec(ctx, "UPDATE source_consents SET granted=false, revision=2 WHERE owner_id=1"); err != nil {
		t.Fatal(err)
	}
	read(1, 0)
}

func TestTimelinePeriods(t *testing.T) {
	pool := accountDB(t)
	dir := t.TempDir()
	seedAccounts(t, pool, dir)
	h, _ := New(Config{UploadDir: dir}, slog.Default(), Deps{Pool: pool})
	call := journalCaller(t, h)
	const path = "journal/timeline?from=2026-02-01&to=2026-02-05"
	const grant = `{"account_id":1,"source":"doctorine","purpose":"journal","granted":true,"revision":1}`
	const trip = `{"account_id":1,"entry":{"source":"doctorine","client_id":"trip","revision":1,"kind":"context","context":"travel","confirmed":true,"observed_at":"2026-01-30T23:00:00-03:30","ended_at":"2026-02-02T00:15:00+05:45"}}`
	const rating = `{"account_id":1,"entry":{"source":"doctorine","client_id":"rest","revision":1,"kind":"check_in","scores":{"energy":4,"mood":3,"focus":2},"observed_at":"2026-02-03T00:15:00+05:45"}}`
	read := func(who string) journal.Timeline {
		t.Helper()
		var timeline journal.Timeline
		body := call(who, "GET", path, "", 200)
		if err := json.Unmarshal(body, &timeline); err != nil || len(timeline.Days) != 5 || bytes.Contains(body, []byte("focus")) {
			t.Fatal("unexpected projection", err)
		}
		return timeline
	}
	call("", "GET", path, "", 401)
	call(auth.PersonalTokenPrefix+"alice", "GET", path, "", 403)
	call("alice", "GET", "journal/timeline?from=2026-01-01&to=2026-02-01", "", 400)
	call("alice", "POST", "journal", trip, 403)
	call("alice", "POST", "consents", grant, 200)
	call("bravo", "POST", "journal", trip, 400)
	call("alice", "POST", "journal", strings.Replace(trip, `"confirmed":true,`, "", 1), 400)
	call("alice", "POST", "journal", strings.Replace(trip, `"confirmed":true`, `"confirmed":true,"location":"x"`, 1), 400)
	call("alice", "POST", "journal", trip, 200)
	call("alice", "POST", "journal", rating, 200)
	first := read("alice")
	if len(first.Periods) != 1 || first.Periods[0].EndedAt != "2026-02-02T00:15:00+05:45" || !slices.Equal(first.Days[0].Labels, []string{"travel"}) ||
		first.Days[0].ClockStatus != "absent" || !slices.Equal(first.Days[2].AfterReturn, []int{1}) || len(first.Days[2].Ratings) != 1 ||
		first.Days[2].Ratings[0].Energy != 4 || first.Days[2].Ratings[0].Mood != 3 {
		t.Fatalf("timeline: %+v", first)
	}
	other := read("bravo")
	if len(other.Periods) != 0 || len(other.Days[2].Ratings) != 0 {
		t.Fatal("cross-owner entries")
	}
	corrected := strings.NewReplacer(`"revision":1`, `"revision":2`, "02-02", "02-03").Replace(trip)
	call("alice", "POST", "journal", corrected, 200)
	call("alice", "POST", "journal", trip, 200)
	if after := read("alice"); len(after.Periods) != 1 || len(after.Days[2].AfterReturn) != 0 || !slices.Equal(after.Days[3].AfterReturn, []int{1}) {
		t.Fatal("replay changed return")
	}
	call("alice", "POST", "consents", strings.NewReplacer("true", "false", `"revision":1`, `"revision":2`).Replace(grant), 200)
	call("alice", "POST", "journal", corrected, 403)
	if len(read("alice").Periods) != 1 {
		t.Fatal("revocation removed history")
	}
	call("alice", "POST", "journal", `{"account_id":1,"entry":{"source":"doctorine","client_id":"trip","revision":3,"withdrawn":true}}`, 200)
	if after := read("alice"); len(after.Periods) != 0 || len(after.Days[3].AfterReturn) != 0 {
		t.Fatal("withdrawal left a period")
	}
	archive := call("alice", "GET", "account/export", "", 200)
	z, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open("journal_entries.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil || bytes.Count(data, []byte("travel")) != 2 {
		t.Fatal("missing exported revisions", err)
	}
	call("alice", "DELETE", "account", `{"id":1,"confirm":"DELETE alice"}`, 204)
	var count int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM journal_entries WHERE owner_id=1").Scan(&count); err != nil || count != 0 {
		t.Fatal("periods retained", err)
	}
}

func TestTimelineDeviceDay(t *testing.T) {
	pool := accountDB(t)
	dir := t.TempDir()
	seedAccounts(t, pool, dir)
	h, _ := New(Config{UploadDir: dir}, slog.Default(), Deps{Pool: pool})
	call := journalCaller(t, h)
	ctx := t.Context()
	start := time.Date(2026, 1, 1, 22, 0, 0, 0, time.UTC)
	end := start.Add(8 * time.Hour)
	_, err := pool.Exec(ctx, `UPDATE garmin_context SET end_offset_minutes=-420,end_provenance='device' WHERE owner_id=1`)
	if err != nil {
		t.Fatal(err)
	}
	source := measurements.Source{SourceID: "garmin-personal", Profile: "alice", Priority: 10}
	samples := []measurements.Sample{
		{SampleID: "sleep", Revision: 1, GroupID: "group", Metric: "sleep", Definition: "total", Unit: "min", Value: 404, Quality: "measured", ObservedAt: &start, EndedAt: &end, Timezone: "UTC"},
		{SampleID: "hrv", Revision: 1, Metric: "hrv", Definition: "garmin_overnight_average", Unit: "ms", Value: 45, Quality: "measured", ObservedAt: &end, Timezone: "UTC"},
	}
	store := measurements.NewStore(pool)
	if err := store.Import(ctx, 1, source, samples, nil); err != nil {
		t.Fatal(err)
	}
	phone := measurements.Source{SourceID: "health-auto-export", Profile: "phone", Priority: 20}
	nextStart, nextEnd := start.AddDate(0, 0, 1), end.AddDate(0, 0, 1)
	next := samples[0]
	next.SampleID, next.GroupID, next.Value = "next", "next", 380
	next.ObservedAt, next.EndedAt = &nextStart, &nextEnd
	if err := store.Import(ctx, 1, phone, []measurements.Sample{samples[0], next}, nil); err != nil {
		t.Fatal(err)
	}
	stored := func() []measurements.Reading {
		t.Helper()
		rows, err := store.List(ctx, 1, start, nextEnd)
		if err != nil || len(rows) != 4 {
			t.Fatal("expected original samples", err)
		}
		return rows
	}
	before := stored()
	const path = "journal/timeline?from=2026-01-01&to=2026-01-03"
	var timeline journal.Timeline
	if err := json.Unmarshal(call("alice", "GET", path, "", 200), &timeline); err != nil {
		t.Fatal(err)
	}
	if len(timeline.Days) != 3 {
		t.Fatal("missing days")
	}
	for i, day := range timeline.Days {
		var single journal.Timeline
		url := "journal/timeline?from=" + day.Day + "&to=" + day.Day
		if err := json.Unmarshal(call("alice", "GET", url, "", 200), &single); err != nil ||
			len(single.Days) != 1 || !reflect.DeepEqual(single.Days[0], day) {
			t.Fatalf("single-day response differs on %s: %v", day.Day, err)
		}
		covered := slices.ContainsFunc(day.Readings, func(r journal.TimelineReading) bool { return r.Metric == "sleep" })
		if covered != (i != 1) {
			t.Fatalf("unexpected sleep coverage on %s", day.Day)
		}
	}
	if third := timeline.Days[2]; len(third.Readings) != 1 || third.Readings[0].Source != phone || third.Readings[0].Value != 380 {
		t.Fatal("lost independent neighboring night")
	}
	if !reflect.DeepEqual(before, stored()) {
		t.Fatal("timeline changed stored readings")
	}
	first, second := timeline.Days[0], timeline.Days[1]
	if len(first.Clocks) != 1 || first.Clocks[0].Profile != "alice" || *first.Clocks[0].StartOffset != 345 || *first.Clocks[0].EndOffset != -420 ||
		len(first.Readings) != 1 || first.Readings[0].Value != 404 || first.Readings[0].Alignment != "device" || first.Readings[0].OriginalDay != "2026-01-02" ||
		len(second.Readings) != 1 || second.Readings[0].Metric != "hrv" || second.ClockStatus != "stale" || len(first.Labels)+len(second.Labels) != 0 {
		t.Fatalf("device clocks changed summary date or implied travel: %+v", timeline)
	}
	if bytes.Contains(call("bravo", "GET", path, "", 200), []byte("alice")) {
		t.Fatal("cross-owner device data")
	}
}
