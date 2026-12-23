package garmin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

func TestContextClock(t *testing.T) {
	at := time.Date(2026, 1, 1, 23, 30, 0, 0, time.UTC)
	for _, test := range []struct {
		raw, source string
		minutes     int
	}{
		{`"2026-01-02 05:15:00"`, "device", 345},
		{`"2026-01-01T20:00:00-03:30"`, "device", -210},
		{strconv.FormatInt(at.Add(-12*time.Hour).UnixMilli(), 10), "device", -720},
		{strconv.Quote(strconv.FormatInt(at.Add(14*time.Hour).UnixMilli(), 10)), "device", 840},
		{`"2026-01-02T05:30:00+05:00"`, "unknown", 0},
		{`"2026-01-02 14:30:00"`, "unknown", 0},
		{`"2026-01-01 23:30:01"`, "unknown", 0},
		{`"2026-01-01T23:30:00Z"`, "device", 0},
		{`{}`, "unknown", 0},
		{`null`, "profile", 60},
		{"", "profile", 60},
	} {
		got, source := clockOffset(at, json.RawMessage(test.raw), time.FixedZone("test", 3600))
		if source != test.source || (got == nil) != (source == "unknown") || (got != nil && *got != test.minutes) {
			t.Errorf("clock %s: %v %s", test.raw, got, source)
		}
	}
}

func TestContextWindows(t *testing.T) {
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/sleep-service/"):
			fmt.Fprint(w, `[
             {"id":1,"userProfilePK":77,"sleepStartTimestampGMT":"2026-10-25T00:30:00Z","sleepEndTimestampGMT":"2026-10-25T01:30:00Z",
              "sleepStartTimestampLocal":"2026-10-25T02:30:00","sleepEndTimestampLocal":"2026-10-25T02:30:00","awakeCount":0},
             {"id":2,"userProfilePK":77,"sleepStartTimestampGMT":"2026-10-24T22:30:00Z","sleepEndTimestampGMT":"2026-10-25T05:00:00Z","sleepWindowConfirmed":true},
             {"id":3,"userProfilePK":78,"sleepStartTimestampGMT":"2026-10-24T23:00:00Z","sleepEndTimestampGMT":"2026-10-25T06:00:00Z","awakeCount":4},
             {"id":4,"userProfilePK":77,"sleepStartTimestampLocal":"2026-10-24T22:00:00","sleepEndTimestampGMT":"2026-10-25T06:00:00Z","awakeCount":4}
            ]`)
		case strings.HasPrefix(r.URL.Path, "/activitylist-service/"):
			at := time.Date(2026, 10, 25, 5, 0, 0, 0, time.UTC)
			fmt.Fprintf(w, `[
              {"activityId":5,"ownerId":77,"duration":600,"beginTimestamp":%d,"startTimeGMT":"2026-10-25 06:00:00",
               "startTimeLocal":"2026-10-25 07:00:00","endTimeLocal":"2026-10-25 07:10:00","activityType":{"typeKey":"discard"}},
              {"activityId":6,"ownerId":77,"duration":600,"startTimeGMT":"2026-10-25 05:00:00","startTimeLocal":{"bad":true},"activityType":5},
              {"activityId":7,"ownerId":78,"duration":600,"startTimeGMT":"2026-10-25 05:00:00"},
              {"activityId":8,"ownerId":77,"duration":600,"startTimeLocal":"2026-10-25 05:00:00"}
            ]`, at.UnixMilli())
		default:
			t.Error("unexpected scope")
		}
	}))
	c.cfg.scopes = map[string]bool{"sleep": true, "activities": true}
	c.cfg.contextEnabled = true
	day := time.Date(2026, 10, 25, 12, 0, 0, 0, time.UTC)
	b := newBatch(c.cfg, day, 1, nil)
	if err := c.collect(t.Context(), b); err != nil || len(b.contexts) != 4 || len(b.samples) != 3 {
		t.Fatal(b.contexts, b.samples, err)
	}
	first, second, conflict, malformed := b.contexts[0], b.contexts[1], b.contexts[2], b.contexts[3]
	if first.Kind != "sleep" || first.GroupID != b.samples[0].GroupID || first.StartProvenance != "device" || first.EndProvenance != "device" ||
		first.StartOffset == nil || *first.StartOffset != 120 || first.EndOffset == nil || *first.EndOffset != 60 {
		t.Fatal(first)
	}
	if second.StartProvenance != "profile" || second.EndProvenance != "profile" || second.StartOffset == nil || *second.StartOffset != 120 ||
		second.EndOffset == nil || *second.EndOffset != 60 {
		t.Fatal(second)
	}
	if conflict.StartOffset != nil || conflict.EndOffset != nil || conflict.Category != nil || malformed.StartOffset != nil ||
		malformed.Category != nil || malformed.EndProvenance != "profile" {
		t.Fatal(conflict, malformed)
	}
}

func activityFixture(w http.ResponseWriter, at time.Time, offset int) {
	fmt.Fprintf(w, `[{"activityId":9,"ownerId":77,"duration":1800,
      "startTimeGMT":%q,"startTimeLocal":%q,"endTimeGMT":%q,"endTimeLocal":%q,
      "activityType":{"typeKey":"trail_running"},"activityName":"discard"}]`,
		at.Format(time.DateTime), at.Add(time.Duration(offset)*time.Minute).Format(time.DateTime),
		at.Add(30*time.Minute).Format(time.DateTime), at.Add(time.Duration(offset+30)*time.Minute).Format(time.DateTime))
}

func setContextConsent(t *testing.T, pool *pgxpool.Pool, owner int, granted bool) {
	t.Helper()
	_, err := pool.Exec(t.Context(), `INSERT INTO source_consents(owner_id,source,purpose,granted,revision)
 VALUES($1,'garmin-personal','context',$2,1) ON CONFLICT(owner_id,source,purpose)
 DO UPDATE SET granted=excluded.granted,revision=source_consents.revision+1`, owner, granted)
	if err != nil {
		t.Fatal(err)
	}
}

func TestContextReplay(t *testing.T) {
	ctx := t.Context()
	at := time.Now().UTC().AddDate(0, 0, -2).Truncate(time.Hour)
	var offset atomic.Int32
	offset.Store(345)
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		activityFixture(w, at, int(offset.Load()))
	}))
	c.cfg.scopes = map[string]bool{"activities": true}
	pool := database(t, c)
	setContextConsent(t, pool, c.cfg.owner, true)
	store := measurements.NewStore(pool)
	day := at.In(c.cfg.zone)
	read := func(want int) []measurements.GarminContext {
		t.Helper()
		rows, err := store.ListGarminContext(ctx, c.cfg.owner, day, day)
		if err != nil || len(rows) != want {
			t.Fatalf("contexts: %+v %v", rows, err)
		}
		return rows
	}
	run := func(connect bool) {
		t.Helper()
		if !connect {
			due(t, pool, c)
		}
		result, err := c.sync(ctx, pool, connect)
		if err != nil || result.failure != nil || result.batch == nil {
			t.Fatal(result, err)
		}
		if !c.cfg.contextEnabled && result.batch.summary()["contexts"] != nil {
			t.Fatal("disabled context exposed")
		}
	}
	run(true)
	read(0)
	checkHistoryRows(t, pool, 1, 1)
	c.cfg.contextEnabled = true
	var preview bytes.Buffer
	if err := c.preview(ctx, nil, json.NewEncoder(&preview)); err != nil || !strings.Contains(preview.String(), `"contexts":1`) || strings.Contains(preview.String(), "discard") {
		t.Fatal(preview.String(), err)
	}
	flags := "--scope watch --from " + day.Format(time.DateOnly) + " --to " + day.Format(time.DateOnly)
	if out := runHistory(t, c, pool, flags, nil); !strings.Contains(out, `"context_changes":1`) {
		t.Fatal(out)
	}
	read(0)
	runHistory(t, c, pool, flags+" --apply", nil)
	row := read(1)[0]
	if row.Category == nil || *row.Category != "running" || row.Kind != "activity" || row.StartOffset == nil || *row.StartOffset != 345 ||
		row.EndOffset == nil || *row.EndOffset != 345 || !row.StartedAt.Equal(at) || row.Revision != 2 {
		t.Fatal(row)
	}
	samples, err := store.List(ctx, c.cfg.owner, day, day)
	if err != nil || len(samples) != 1 || samples[0].GroupID != row.GroupID || samples[0].Revision != 1 {
		t.Fatal(samples, err)
	}
	overlap := "--scope watch --from " + day.AddDate(0, 0, -1).Format(time.DateOnly) + " --to " + day.Format(time.DateOnly) + " --apply"
	if out := runHistory(t, c, pool, overlap, nil); !strings.Contains(out, `"changes":0`) {
		t.Fatal(out)
	}
	checkHistoryRows(t, pool, 1, 2)
	offset.Store(-210)
	run(false)
	run(false)
	updated := read(1)[0]
	if updated.GroupID != row.GroupID || updated.Revision != 3 || updated.StartOffset == nil || *updated.StartOffset != -210 {
		t.Fatal(updated)
	}
	offset.Store(0)
	runHistory(t, c, pool, flags+" --apply", nil)
	checkHistoryRows(t, pool, 1, 5)
	if got := read(1)[0]; got.StartOffset == nil || *got.StartOffset != 0 || got.Revision != 5 {
		t.Fatal(got)
	}
	if err := disconnect(ctx, pool, c.cfg, true); err != nil {
		t.Fatal(err)
	}
	read(0)
}

func TestContextSleepRecovery(t *testing.T) {
	var fail atomic.Bool
	fail.Store(true)
	var wakeDay atomic.Int32
	wakeDay.Store(1)
	c, pool := enabledHistory(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/activitylist-service/") {
			if fail.Load() {
				w.WriteHeader(http.StatusServiceUnavailable)
			} else {
				w.WriteHeader(http.StatusNoContent)
			}
			return
		}
		end := time.Date(2024, 5, int(wakeDay.Load()), 5, 0, 0, 0, time.UTC)
		start := end.Add(-7 * time.Hour)
		fmt.Fprintf(w, `[{"id":99,"userProfilePK":77,"sleepWindowConfirmed":true,
			"sleepStartTimestampGMT":%d,"sleepEndTimestampGMT":%d,
			"sleepStartTimestampLocal":%d,"sleepEndTimestampLocal":%d}]`,
			start.UnixMilli(), end.UnixMilli(), start.Add(-210*time.Minute).UnixMilli(), end.Add(-210*time.Minute).UnixMilli())
	})
	c.cfg.scopes = map[string]bool{"sleep": true, "activities": true}
	c.cfg.contextEnabled = true
	setContextConsent(t, pool, c.cfg.owner, true)
	const first = "--scope watch --from 2024-05-01 --to 2024-05-01 --apply"
	runHistory(t, c, pool, first, errUnavailable)
	checkHistoryRows(t, pool, 0, 0)
	store := measurements.NewStore(pool)
	day := time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC)
	read := func(want int) []measurements.GarminContext {
		t.Helper()
		rows, err := store.ListGarminContext(t.Context(), c.cfg.owner, day, day.AddDate(0, 0, 1))
		if err != nil || len(rows) != want {
			t.Fatal(rows, err)
		}
		return rows
	}
	read(0)
	fail.Store(false)
	runHistory(t, c, pool, first, nil)
	row := read(1)[0]
	if row.StartOffset == nil || *row.StartOffset != -210 || row.EndOffset == nil || *row.EndOffset != -210 || row.Day != "2024-05-01" {
		t.Fatal(row)
	}
	wakeDay.Store(2)
	const second = "--scope watch --from 2024-05-02 --to 2024-05-02 --apply"
	runHistory(t, c, pool, second, nil)
	runHistory(t, c, pool, second, nil)
	checkHistoryRows(t, pool, 0, 2)
	updated := read(1)[0]
	if updated.GroupID != row.GroupID || updated.Day != "2024-05-02" || !updated.EndedAt.Equal(row.EndedAt.Add(24*time.Hour)) {
		t.Fatal(updated)
	}
}

func TestContextConsentWhileSyncing(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	at := time.Now().UTC().AddDate(0, 0, -2).Truncate(time.Hour)
	var correction atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		n := correction.Load()
		if n == 1 {
			close(started)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		activityFixture(w, at.Add(time.Duration(n)*time.Minute), 345)
	}))
	c.cfg.scopes = map[string]bool{"activities": true}
	c.cfg.contextEnabled = true
	pool := database(t, c)
	var other int
	if err := pool.QueryRow(ctx, `INSERT INTO users(username,password_hash) VALUES ('other-context','fake') RETURNING id`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "DELETE FROM users WHERE id=$1", other); err != nil {
			t.Error(err)
		}
	})
	setContextConsent(t, pool, other, true)
	day := at.In(c.cfg.zone)
	date := day.Format(time.DateOnly)
	flags := "--scope watch --from " + date + " --to " + date + " --apply"
	check := func(wantSamples, wantRevision, wantContexts int) {
		t.Helper()
		checkHistoryRows(t, pool, wantSamples, wantRevision)
		rows, err := measurements.NewStore(pool).ListGarminContext(ctx, c.cfg.owner, day, day)
		if err != nil || len(rows) != wantContexts || (wantContexts == 1 && !rows[0].StartedAt.Equal(at)) {
			t.Fatal(rows, err)
		}
	}
	result, err := c.sync(ctx, pool, true)
	if err != nil || result.failure != nil {
		t.Fatal(result, err)
	}
	check(1, 1, 0)
	setContextConsent(t, pool, c.cfg.owner, true)
	runHistory(t, c, pool, flags, nil)
	check(1, 2, 1)
	correction.Store(1)
	due(t, pool, c)
	done := make(chan error, 1)
	go func() {
		res, err := c.sync(ctx, pool, false)
		done <- errors.Join(err, res.failure)
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	setContextConsent(t, pool, c.cfg.owner, false)
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	check(2, 3, 1)
	correction.Store(2)
	if out := runHistory(t, c, pool, flags, nil); !strings.Contains(out, `"context_changes":0`) {
		t.Fatal(out)
	}
	check(3, 4, 1)
}

func TestContextActivityPrecision(t *testing.T) {
	start := time.Date(2026, 1, 1, 10, 0, 0, 250_000_000, time.UTC)
	for _, key := range []string{"multi_sport", "multisport"} {
		a := activity{
			Begin: start.UnixMilli(), Start: "2026-01-01 10:00:00",
			StartLocal: json.RawMessage(`"2026-01-01 15:45:00"`),
			Type:       watchField[activityType]{value: &activityType{Key: key}},
		}
		b := newBatch(synthetic(t), start, 1, nil)
		a.addContext(b, "group", start, start.Add(time.Minute))
		row := b.contexts[0]
		if row.Category == nil || *row.Category != "multisport" || !row.StartedAt.Equal(start) ||
			row.StartProvenance != "unknown" || row.StartOffset != nil {
			t.Errorf("%s: %+v", key, row)
		}
	}
}

func TestContextRepeatedMidnight(t *testing.T) {
	// Model a one-hour rollback shortly after midnight. The first midnight
	// bounds the fetch, but a later instant belongs to the previous day.
	zone := synthetic(t).zone
	day := time.Date(2024, 5, 2, 0, 0, 0, 0, zone)
	_, offset := day.Zone()
	first := time.Date(2024, 5, 2, 0, 0, 0, 0, time.FixedZone("before", offset+3600))
	at := first.Add(10 * time.Minute).UTC()
	c, pool := enabledHistory(t, func(w http.ResponseWriter, r *http.Request) { activityFixture(w, at, 345) })
	c.cfg.contextEnabled = true
	c.cfg.scopes = map[string]bool{"activities": true}
	setContextConsent(t, pool, c.cfg.owner, true)
	plan := historyPlan{apply: true, endpoints: c.endpoints()}
	for _, want := range []int{2, 0, 0} {
		b := newBatch(c.cfg, day, 1, nil)
		b.from = first
		state, err := c.readConnection(t.Context(), pool, false)
		if err != nil {
			t.Fatal(err)
		}
		got, err := c.historyChunk(t.Context(), pool, plan, b, state.revision)
		if err != nil || got != want || len(b.contexts) != 1 || b.contexts[0].Day != "2024-05-01" {
			t.Fatalf("changes=%d want=%d context_changes=%d err=%v", got, want, b.contextChanges, err)
		}
	}
	checkHistoryRows(t, pool, 1, 1)
}

func TestContextConcurrentCorrection(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	at := time.Now().UTC().AddDate(0, 0, -2).Truncate(time.Hour)
	c, pool := enabledHistory(t, func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-r.Context().Done():
			return
		case <-release:
		}
		activityFixture(w, at, 345)
	})
	c.cfg.contextEnabled = true
	c.cfg.scopes = map[string]bool{"activities": true}
	setContextConsent(t, pool, c.cfg.owner, true)
	day := at.In(c.cfg.zone)
	date := day.Format(time.DateOnly)
	plan, err := c.parseHistory([]string{"--scope", "watch", "--from", date, "--to", date, "--apply"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- c.history(ctx, pool, plan, json.NewEncoder(io.Discard), 0) }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	other := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) { activityFixture(w, at, -210) }))
	other.cfg = c.cfg
	synced, err := other.sync(ctx, pool, false)
	close(release)
	if err != nil || synced.failure != nil || synced.batch == nil {
		t.Fatal(synced, err)
	}
	if err := <-result; !errors.Is(err, errChanged) {
		t.Fatal(err)
	}
	rows, err := measurements.NewStore(pool).ListGarminContext(ctx, c.cfg.owner, day, day)
	if err != nil || len(rows) != 1 || rows[0].StartOffset == nil || *rows[0].StartOffset != -210 {
		t.Fatal(rows, err)
	}
	checkHistoryRows(t, pool, 1, 1)
}
