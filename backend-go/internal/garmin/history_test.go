package garmin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestHistoryInput(t *testing.T) {
	c := newClient(synthetic(t))
	now := time.Date(2024, 3, 31, 22, 1, 0, 0, time.UTC)
	c.cfg.scopes = map[string]bool{"daily": true, "sleep": true}
	valid := "--scope watch --from 2024-03-31 --to 2024-04-01"
	for _, input := range []string{
		"", "--scope watch", valid + " --apply --apply", valid + " --to 2024-04-02", valid + " --owner 2",
		strings.Replace(valid, "watch", "weight", 1), strings.Replace(valid, "watch", "daily", 1),
		strings.Replace(valid, "watch", "all", 1), strings.Replace(valid, "03-31", "02-30", 1),
		strings.Replace(valid, "04-01", "04-02", 1), strings.Replace(valid, "03-31", "04-02", 1),
	} {
		if _, err := c.parseHistory(strings.Fields(input), now); !errors.Is(err, errConfig) {
			t.Errorf("accepted %q", input)
		}
	}
	plan, err := c.parseHistory(strings.Fields(valid), now)
	if err != nil || plan.apply || len(plan.endpoints) != 2 || plan.to.Sub(plan.from) != 23*time.Hour {
		t.Fatal(plan, err)
	}
	c.cfg.scopes = map[string]bool{"weight": true}
	if _, err := c.parseHistory(strings.Fields(valid), now); !errors.Is(err, errConfig) {
		t.Fatal(err)
	}
}

func TestHistorySkippedMidnight(t *testing.T) {
	zone, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	start, err := parseDay("2024-09-08", zone)
	if err != nil || start.Hour() != 1 || dayStart(start, 1).Hour() != 0 ||
		!dayStart(dayStart(start, -1), 1).Equal(start) {
		t.Fatal(start, err)
	}
}

func enabledHistory(t *testing.T, handler http.HandlerFunc) (*client, *pgxpool.Pool) {
	t.Helper()
	c := fakeClient(t, authenticated(t, handler))
	return c, historyDatabase(t, c)
}

func historyDatabase(t *testing.T, c *client) *pgxpool.Pool {
	t.Helper()
	pool := database(t, c)
	if err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
		_, err := c.lock(t.Context(), tx, true)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestHistoryRepeatedMidnight(t *testing.T) {
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case tokenPath:
			fmt.Fprint(w, "fake-token")
		case profilePath:
			fmt.Fprint(w, `{"displayName":"synthetic","timeZone":"Asia/Amman","userProfileId":77}`)
		case "/weight-service/weight/all/2020-10-30/2021-10-28":
			fmt.Fprint(w, "[]")
		case "/weight-service/weight/all/2021-10-29/2021-10-31", "/weight-service/weight/all/2021-10-29/2021-10-29":
			// The two 00:30 weigh-ins are one hour apart.
			fmt.Fprint(w, `[{"calendarDate":"2021-10-29","timestampGMT":1635456600000,"weight":72000},
				{"calendarDate":"2021-10-29","timestampGMT":1635460200000,"weight":73000}]`)
		case "/sleep-service/sleep/dailySleepSummariesByDate":
			switch r.URL.RawQuery {
			case "startDate=2021-09-28&endDate=2021-10-28", "startDate=2021-10-29&endDate=2021-10-31":
			default:
				t.Error(r.URL.String())
			}
			fmt.Fprint(w, "[]")
		default:
			t.Error(r.URL.String())
			fmt.Fprint(w, "[]")
		}
	})
	zone, err := time.LoadLocation("Asia/Amman")
	if err != nil {
		t.Fatal(err)
	}
	c.cfg.zone = zone
	c.cfg.scopes = map[string]bool{"weight": true, "sleep": true}
	pool := historyDatabase(t, c)
	runHistory(t, c, pool, "--scope weight --from 2020-10-30 --to 2021-10-31", nil)
	runHistory(t, c, pool, "--scope watch --from 2021-09-28 --to 2021-10-31", nil)
	const args = "--scope weight --from 2021-10-29 --to 2021-10-29 --apply"
	for _, want := range []string{`"changes":2`, `"changes":0`} {
		if out := runHistory(t, c, pool, args, nil); !strings.Contains(out, want) || !strings.Contains(out, `"skipped":0`) {
			t.Error(out)
		}
	}
	checkHistoryRows(t, pool, 2, 1)
}

func runHistory(t *testing.T, c *client, pool *pgxpool.Pool, flags string, want error) string {
	t.Helper()
	plan, err := c.parseHistory(strings.Fields(flags), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err = c.history(t.Context(), pool, plan, json.NewEncoder(&out), 0)
	if !errors.Is(err, want) {
		t.Fatalf("history: got %v, want %v: %s", err, want, &out)
	}
	for _, secret := range []string{"fake-key", "fake-token", "synthetic", "timestampGMT", "provider message"} {
		if strings.Contains(out.String(), secret) {
			t.Fatalf("unsafe history output: %s", &out)
		}
	}
	return out.String()
}

func checkHistoryRows(t *testing.T, pool *pgxpool.Pool, wantSamples, wantRevision int) {
	t.Helper()
	var samples, revision int
	err := pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM measurement_samples WHERE owner_id=g.owner_id),
 revision FROM garmin_personal g`).Scan(&samples, &revision)
	if err != nil || samples != wantSamples || revision != wantRevision {
		t.Fatalf("got samples %d revision %d, want %d/%d: %v", samples, revision, wantSamples, wantRevision, err)
	}
}

func TestWeightHistory(t *testing.T) {
	var mass atomic.Int32
	mass.Store(72000)
	c, pool := enabledHistory(t, func(w http.ResponseWriter, r *http.Request) {
		bounds, ok := strings.CutPrefix(r.URL.Path, "/weight-service/weight/all/")
		from, to, _ := strings.Cut(bounds, "/")
		start, e1 := time.Parse(time.DateOnly, from)
		end, e2 := time.Parse(time.DateOnly, to)
		if !ok || e1 != nil || e2 != nil || end.Before(start) || end.Sub(start) >= 364*24*time.Hour {
			t.Error(r.URL.Path)
		}
		fmt.Fprint(w, "[")
		for _, date := range []string{"2021-01-01", "2021-12-31", "2022-12-31", "2023-10-29"} {
			if date < from || date > to {
				continue
			}
			day, _ := time.Parse(time.DateOnly, date)
			fmt.Fprintf(w, `{"calendarDate":%q,"timestampGMT":%d,"weight":%d},`, date, day.UnixMilli(), mass.Load())
		}
		fmt.Fprint(w, `{"calendarDate":"2023-10-29","timestampGMT":1698580800000,"weight":75000},
   {"calendarDate":"2023-10-29","timestampGMT":1698580800000,"weight":78000}]`)
	})
	const args = "--scope weight --from 2021-01-01 --to 2023-10-29"
	initial, err := c.readConnection(t.Context(), pool, false)
	if err != nil {
		t.Fatal(err)
	}
	preview := runHistory(t, c, pool, args, nil)
	if strings.Count(preview, "\n") != 3 || !strings.Contains(preview, `"to":"2021-12-30"`) || !strings.Contains(preview, `"changes":2`) {
		t.Fatal(preview)
	}
	checkHistoryRows(t, pool, 0, 0)
	runHistory(t, c, pool, args+" --apply", nil)
	checkHistoryRows(t, pool, 4, 3)
	overlap := "--scope weight --from 2021-12-31 --to 2023-10-29 --apply"
	if out := runHistory(t, c, pool, overlap, nil); strings.Count(out, `"changes":0`) != 2 {
		t.Fatal(out)
	}
	checkHistoryRows(t, pool, 4, 3)
	mass.Store(73000)
	runHistory(t, c, pool, "--scope weight --from 2023-10-29 --to 2023-10-29 --apply", nil)
	checkHistoryRows(t, pool, 5, 4)
	final, err := c.readConnection(t.Context(), pool, false)
	if err != nil || !final.next.Equal(initial.next) || final.backfill != initial.backfill || !final.enabled {
		t.Fatal(final, err)
	}
	var reports int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM measurement_health WHERE owner_id=$1", c.cfg.owner).Scan(&reports); err != nil || reports != 0 {
		t.Fatal(reports, err)
	}
}

func TestHistoryZoneChange(t *testing.T) {
	var zone atomic.Value
	at := time.Date(2023, 12, 31, 19, 0, 0, 0, time.UTC)
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		location, ok := zone.Load().(*time.Location)
		if !ok {
			t.Error("missing zone")
			return
		}
		switch r.URL.Path {
		case tokenPath:
			fmt.Fprint(w, "fake-token")
		case profilePath:
			fmt.Fprintf(w, `{"displayName":"synthetic","timeZone":%q,"userProfileId":77}`, location.String())
		default:
			fmt.Fprintf(w, `[{"calendarDate":%q,"timestampGMT":%d,"weight":72000}]`,
				at.In(location).Format(time.DateOnly), at.UnixMilli())
		}
	})
	pool := database(t, c)
	if err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
		_, err := c.lock(t.Context(), tx, true)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var original string
	for i, name := range []string{"Europe/Warsaw", "Asia/Tokyo", "Europe/Warsaw"} {
		location, err := time.LoadLocation(name)
		if err != nil {
			t.Fatal(err)
		}
		zone.Store(location)
		c.cfg.zone = location
		date := at.In(location).Format(time.DateOnly)
		args := "--scope weight --from " + date + " --to " + date
		runHistory(t, c, pool, args+" --apply", nil)
		if out := runHistory(t, c, pool, args, nil); !strings.Contains(out, `"changes":0`) {
			t.Fatal(out)
		}
		var id string
		if err := pool.QueryRow(t.Context(), "SELECT sample_id FROM measurement_samples WHERE owner_id=$1 AND revision=$2",
			c.cfg.owner, i+1).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			original = id
		} else if id != original {
			t.Fatalf("changed weight identity after move to %s", name)
		}
	}
	checkHistoryRows(t, pool, 3, 3)
}

func TestHistoryPacing(t *testing.T) {
	c, pool := enabledHistory(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	plan, err := c.parseHistory(strings.Fields("--scope weight --from 2024-01-01 --to 2024-01-01"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	const pace = 40 * time.Millisecond
	start := time.Now()
	if err := c.history(t.Context(), pool, plan, json.NewEncoder(io.Discard), pace); err != nil {
		t.Fatal(err)
	}
	// Token, profile and weight requests require two intervals.
	if elapsed := time.Since(start); elapsed < 2*pace {
		t.Fatalf("three requests took only %s", elapsed)
	}
}

func TestWatchHistoryYear(t *testing.T) {
	var dates, ranges, pages atomic.Int32
	c, pool := enabledHistory(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		switch {
		case strings.HasPrefix(r.URL.Path, "/usersummary-service/"):
			date := query.Get("calendarDate")
			expected := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(dates.Add(1))-1)
			if date != expected.Format(time.DateOnly) {
				t.Errorf("date %q want %s", date, expected)
			}
			if date == "2023-03-26" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			fmt.Fprintf(w, `{"calendarDate":%q,"userProfileId":77,"totalSteps":0}`, date)
		case strings.HasPrefix(r.URL.Path, "/sleep-service/"):
			index := int(ranges.Add(1)) - 1
			from := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, index*31)
			if query.Get("startDate") != from.Format(time.DateOnly) || query.Get("endDate") != from.AddDate(0, 0, min(30, 364-index*31)).Format(time.DateOnly) {
				t.Error(r.URL.String())
			}
			fmt.Fprint(w, "[]")
		case strings.HasPrefix(r.URL.Path, "/hrv-service/"):
			w.WriteHeader(http.StatusNoContent)
		case strings.HasPrefix(r.URL.Path, "/activitylist-service/"):
			pages.Add(1)
			if query.Get("limit") != "50" {
				t.Error(query)
			}
			switch query.Get("start") {
			case "0":
				fmt.Fprint(w, "["+strings.Repeat("{},", 49)+"{}]")
			case "50":
				fmt.Fprint(w, "[]")
			default:
				t.Error(query)
			}
		default:
			t.Error(r.URL.Path)
		}
	})
	out := runHistory(t, c, pool, "--scope watch --from 2023-01-01 --to 2023-12-31 --apply", nil)
	if dates.Load() != 365 || ranges.Load() != 12 || pages.Load() != 24 || strings.Count(out, "\n") != 12 {
		t.Fatal(out)
	}
	checkHistoryRows(t, pool, 364, 12)
}

func TestHistoryResume(t *testing.T) {
	var status atomic.Int32
	status.Store(http.StatusTooManyRequests)
	c, pool := enabledHistory(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/usersummary-service/"):
			fmt.Fprintf(w, `{"calendarDate":%q,"userProfileId":77,"totalSteps":123}`, r.URL.Query().Get("calendarDate"))
		case strings.HasPrefix(r.URL.Path, "/sleep-service/") && r.URL.Query().Get("startDate") == "2024-04-01" && status.Load() != 0:
			w.Header().Set("Retry-After", "1800")
			w.WriteHeader(int(status.Load()))
			fmt.Fprint(w, "provider message")
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
	const args = "--scope watch --from 2024-03-01 --to 2024-04-01 --apply"
	before := time.Now()
	out := runHistory(t, c, pool, args, errLimited)
	if !strings.Contains(out, `"restart_from":"2024-04-01"`) || !strings.Contains(out, `"retry_at"`) || c.retryAt.Before(before.Add(30*time.Minute)) {
		t.Fatal(out)
	}
	checkHistoryRows(t, pool, 31, 1)
	const restart = "--scope watch --from 2024-04-01 --to 2024-04-01 --apply"
	for code, want := range map[int32]error{http.StatusForbidden: errDenied, http.StatusNotImplemented: errUnsupported, http.StatusBadGateway: errUnavailable} {
		status.Store(code)
		runHistory(t, c, pool, restart, want)
		checkHistoryRows(t, pool, 31, 1)
	}
	status.Store(0)
	runHistory(t, c, pool, restart, nil)
	checkHistoryRows(t, pool, 32, 2)
}

func TestHistoryRace(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	c, pool := enabledHistory(t, func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-r.Context().Done():
			return
		case <-release:
		}
		fmt.Fprint(w, `[{"calendarDate":"2024-01-01","timestampGMT":1704067200000,"weight":72000}]`)
	})
	const args = "--scope weight --from 2024-01-01 --to 2024-01-01 --apply"
	plan, err := c.parseHistory(strings.Fields(args), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	go func() { result <- c.history(ctx, pool, plan, json.NewEncoder(io.Discard), 0) }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	other := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	other.cfg = c.cfg
	synced, err := other.sync(ctx, pool, false)
	close(release)
	if err != nil || synced.failure != nil || synced.batch == nil {
		t.Fatal(synced, err)
	}
	if err := <-result; !errors.Is(err, errChanged) {
		t.Fatal(err)
	}
	checkHistoryRows(t, pool, 0, 1)
	if err := disconnect(ctx, pool, c.cfg, false); err != nil {
		t.Fatal(err)
	}
	if _, err := other.sync(ctx, pool, true); err != nil {
		t.Fatal(err)
	}
	runHistory(t, c, pool, args, errDisconnected)
}

func TestHistoryCommitFailure(t *testing.T) {
	c, pool := enabledHistory(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"calendarDate":"2024-01-01","timestampGMT":1704067200000,"weight":72000}]`)
	})
	// Fail the revision update after the canonical import has succeeded.
	if _, err := pool.Exec(t.Context(), "ALTER TABLE garmin_personal ADD CONSTRAINT history_rollback CHECK (revision = 0)"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "ALTER TABLE garmin_personal DROP CONSTRAINT history_rollback"); err != nil {
			t.Error(err)
		}
	})
	out := runHistory(t, c, pool, "--scope weight --from 2024-01-01 --to 2024-01-01 --apply", errStorage)
	if !strings.Contains(out, `"restart_from":"2024-01-01"`) || strings.Contains(out, "history_rollback") {
		t.Fatal(out)
	}
	checkHistoryRows(t, pool, 0, 0)
}

func TestHistoryCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	c, pool := enabledHistory(t, func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected request") })
	c.token = "fake-token"
	c.renewAt = time.Now().Add(time.Hour)
	c.http.Transport = cancelTransport{c.http.Transport, cancel}
	plan, err := c.parseHistory(strings.Fields("--scope weight --from 2024-01-01 --to 2024-01-01 --apply"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := c.history(ctx, pool, plan, json.NewEncoder(&out), time.Minute); !errors.Is(err, context.Canceled) || !strings.Contains(out.String(), "restart_from") {
		t.Fatal(err, out.String())
	}
	checkHistoryRows(t, pool, 0, 0)
}

type cancelTransport struct {
	http.RoundTripper
	cancel context.CancelFunc
}

func (tr cancelTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := tr.RoundTripper.RoundTrip(req)
	tr.cancel()
	return resp, err
}

func TestHistoryWindowLengths(t *testing.T) {
	c, pool := enabledHistory(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	c.cfg.scopes = map[string]bool{"sleep": true, "weight": true}
	for days, want := range map[int][]int{30: {30}, 31: {31}, 32: {31, 1}, 364: {364}, 365: {364, 1}} {
		scope := "watch"
		if days >= 364 {
			scope = "weight"
		}
		end := time.Date(2024, 3, 1, 0, 0, 0, 0, c.cfg.zone).AddDate(0, 0, days-1)
		out := runHistory(t, c, pool, "--scope "+scope+" --from 2024-03-01 --to "+end.Format(time.DateOnly), nil)
		var got []int
		for line := range strings.Lines(out) {
			var chunk struct {
				Days int `json:"days"`
			}
			if err := json.Unmarshal([]byte(line), &chunk); err != nil {
				t.Fatal(err)
			}
			got = append(got, chunk.Days)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%d: got %v, want %v", days, got, want)
		}
	}
}
