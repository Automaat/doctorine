package homeassistant

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

func TestAutoSyncOptIn(t *testing.T) {
	unconfigured, err := LoadConfig(func(key string) string {
		if key == "DOCTORINE_HA_AUTO_SYNC" {
			return "true"
		}
		return ""
	})
	if err != nil || unconfigured.autoSync {
		t.Fatal("auto-sync alone must not enable the connector")
	}
	unconfigured.Run(t.Context(), nil, nil)
	enabled := syntheticConfigWithAutoSync(t, "http://localhost", 1, "true")
	if !enabled.autoSync {
		t.Fatal("opt-in ignored")
	}
	for _, value := range []string{"", "false", "invalid"} {
		cfg := syntheticConfigWithAutoSync(t, "http://localhost", 1, value)
		if cfg.autoSync || cfg.id != enabled.id {
			t.Fatalf("unexpected opt-in or mapping change for %q", value)
		}
		cfg.Run(t.Context(), nil, nil)
	}
}

func TestLocalSchedule(t *testing.T) {
	c := syntheticConfigWithAutoSync(t, "http://localhost", 1, "true")
	h := handler{config: c}
	for _, tc := range []struct {
		month time.Month
		day   int
		hours int
	}{{time.March, 30, 23}, {time.October, 26, 25}} {
		due := time.Date(2024, tc.month, tc.day, 10, 0, 0, 0, c.zone)
		next := nextSync(due, &measurements.Report{State: "ok", CheckedAt: due})
		if next.Hour() != 10 || next.Sub(due) != time.Duration(tc.hours)*time.Hour {
			t.Fatalf("local schedule %s -> %s", due, next)
		}
		got, err := h.scheduled(t.Context(), func() time.Time { return next.UTC().Add(-time.Second) })
		if err != nil || !got.Equal(next) {
			t.Fatalf("before deadline: %s, %v", got, err)
		}
	}
}

func TestRetryWallDeadline(t *testing.T) {
	checked := time.Now()
	due := checked.Round(0).Add(-time.Minute)
	live := nextSync(due, &measurements.Report{State: "failed", CheckedAt: checked})
	stored := nextSync(due, &measurements.Report{State: "failed", CheckedAt: checked.Round(0)})
	// Equal would ignore a monotonic reading on the live deadline.
	if live != stored || !stored.Equal(checked.Add(time.Hour)) {
		t.Fatalf("retry must use wall time before and after restart: live=%v stored=%v", live, stored)
	}
}

func TestWaitAcrossSuspend(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		deadline := start.UTC().Add(24 * time.Hour)
		waitUntil(t.Context(), deadline, func() time.Time {
			now := time.Now()
			if now.After(start) {
				return now.Add(24 * time.Hour)
			}
			return now
		})
		if elapsed := time.Since(start); elapsed != time.Minute {
			t.Fatalf("rechecked wall clock after %s", elapsed)
		}
	})
}

func TestAutoSyncRun(t *testing.T) {
	for _, late := range []bool{false, true} {
		var calls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			w.Header().Set("Connection", "close")
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		t.Cleanup(server.Close)
		synctest.Test(t, func(t *testing.T) {
			f := setup(t, server.URL)
			f.config.autoSync = true
			f.check(t, "POST", "/connect", `{"room_id":"east"}`, 204)
			due := time.Date(2000, 1, 1, 10, 0, 0, 0, f.config.zone)
			if late {
				time.Sleep(time.Until(due.Add(65 * time.Minute)))
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := make(chan struct{})
			run := func() {
				defer close(done)
				f.config.Run(ctx, f.pool, slog.New(slog.DiscardHandler))
			}
			check := func(at time.Time, want int32) {
				t.Helper()
				time.Sleep(time.Until(at))
				synctest.Wait()
				if calls.Load() != want {
					t.Fatalf("at %s got %d requests, want %d", at, calls.Load(), want)
				}
			}
			if late {
				tx, err := f.pool.Begin(ctx)
				if err != nil {
					t.Fatal(err)
				}
				defer tx.Rollback(ctx)
				if err := (handler{f.pool, f.config}).lock(ctx, tx, f.owner); err != nil {
					t.Fatal(err)
				}
				go run()
				check(due.Add(65*time.Minute+time.Second), 0)
				if err := tx.Rollback(ctx); err != nil {
					t.Fatal(err)
				}
				check(due.Add(67*time.Minute), 1)
				check(due.Add(3*time.Hour), 1)
			} else {
				go run()
				check(due.Add(-time.Second), 0)
				check(due.Add(time.Second), 1)
				check(due.Add(time.Hour-time.Second), 1)
				check(due.Add(time.Hour+time.Second), 2)
				check(due.AddDate(0, 0, 1).Add(time.Second), 3)
			}
			cancel()
			synctest.Wait()
			select {
			case <-done:
			default:
				t.Fatal("scheduler ignored cancellation while waiting")
			}
		})
	}
}

func checkSchedule(t *testing.T, f fixture, at, want time.Time) {
	t.Helper()
	h := handler{f.pool, f.config}
	next, err := h.scheduled(t.Context(), at.UTC)
	if err != nil || !next.Equal(want) {
		t.Fatalf("at %s: next=%s, want=%s, err=%v", at, next, want, err)
	}
}

func TestScheduledNights(t *testing.T) {
	var calls atomic.Int32
	// Warsaw's spring transition. 04:00 UTC is 06:00 local.
	start := time.Date(2024, 3, 31, 4, 0, 0, 0, time.UTC)
	due := start.Add(4 * time.Hour)
	recent := due.Add(-time.Minute)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		json.NewEncoder(w).Encode([][]state{{
			point("east", start, "650"), point("east", start.Add(10*time.Minute), "750"),
			point("east", start.Add(30*time.Minute), "900"), point("east", recent, "700"),
		}, {point("west", recent, "800")}})
	}))
	defer server.Close()
	f := setup(t, server.URL)
	f.config.autoSync = true
	tomorrow := due.AddDate(0, 0, 1)
	checkSchedule(t, f, due, tomorrow)
	f.check(t, "POST", "/connect", `{"room_id":"east"}`, 204)
	wrong := f
	wrong.config = syntheticConfigWithAutoSync(t, server.URL, f.owner+1, "true")
	checkSchedule(t, wrong, due, tomorrow)
	wrong.config = syntheticConfigWithAutoSync(t, server.URL, f.owner, "true")
	wrong.config.id = "different-config"
	checkSchedule(t, wrong, due, tomorrow)
	checkSchedule(t, f, due.Add(-time.Second), due)
	if calls.Load() != 0 {
		t.Fatal("request without an eligible connection or before 10:00")
	}
	checkSchedule(t, f, due, tomorrow)
	checkSchedule(t, f, due.Add(2*time.Hour), tomorrow)
	if calls.Load() != 8 {
		t.Fatalf("daily requests including restart: %d", calls.Load())
	}
	if body := f.check(t, "GET", "", "", 200); !strings.Contains(body, `"state":"ok"`) {
		t.Fatal(body)
	}
	path := "/nights?from=2024-03-31&to=2024-03-31"
	var nights []Night
	if err := json.Unmarshal([]byte(f.check(t, "GET", path, "", 200)), &nights); err != nil {
		t.Fatal(err)
	}
	if len(nights) != 1 || nights[0].Covered != 600 || nights[0].Average == nil || *nights[0].Average != 650 {
		t.Fatalf("unexpected coverage: %+v", nights)
	}
	other := f
	other.owner++
	if body := other.check(t, "GET", path, "", 200); strings.TrimSpace(body) != "[]" {
		t.Fatal("another user saw scheduled history")
	}
	checkSchedule(t, f, tomorrow.Add(3*time.Hour), tomorrow.AddDate(0, 0, 1))
	var count int
	err := f.pool.QueryRow(t.Context(), "SELECT count(*) FROM measurement_samples WHERE owner_id=$1", f.owner).Scan(&count)
	if err != nil || count != 5 || calls.Load() != 16 {
		t.Fatalf("catch-up: readings=%d requests=%d err=%v", count, calls.Load(), err)
	}
	if body := f.check(t, "GET", "", "", 200); !strings.Contains(body, `"state":"missing"`) {
		t.Fatal(body)
	}
	f.check(t, "POST", "/disconnect", "", 204)
	if body := f.check(t, "GET", path, "", 200); !strings.Contains(body, `"average_ppm":650`) {
		t.Fatal("lost history on disconnect")
	}
}

func TestScheduledRetry(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 4 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	f := setup(t, server.URL)
	f.config.autoSync = true
	f.check(t, "POST", "/connect", `{"room_id":"east"}`, 204)
	due := time.Date(2024, 10, 26, 10, 0, 0, 0, f.config.zone)
	tomorrow := due.AddDate(0, 0, 1)
	at := due.Add(20 * time.Minute)
	retry := at.Add(time.Hour)
	checkSchedule(t, f, at, retry)
	checkSchedule(t, f, retry.Add(-time.Second), retry)
	if calls.Load() != 1 {
		t.Fatal("restart retried too early")
	}
	checkSchedule(t, f, retry, tomorrow)
	checkSchedule(t, f, retry.Add(time.Hour), tomorrow)
	if calls.Load() != 2 {
		t.Fatal("expected exactly one retry")
	}
	checkSchedule(t, f, tomorrow, tomorrow.Add(time.Hour))
	f.check(t, "POST", "/disconnect", "", 204)
	day3 := tomorrow.AddDate(0, 0, 1)
	checkSchedule(t, f, tomorrow.Add(time.Hour), day3)
	if calls.Load() != 3 {
		t.Fatal("retried after disconnect")
	}
	f.check(t, "POST", "/connect", `{"room_id":"east"}`, 204)
	checkSchedule(t, f, day3, day3.AddDate(0, 0, 1))
	checkSchedule(t, f, day3.Add(time.Hour), day3.AddDate(0, 0, 1))
	if calls.Load() != 4 || !strings.Contains(f.check(t, "GET", "", "", 200), `"state":"denied"`) {
		t.Fatal("denied requests must not retry")
	}
}

func TestScheduledExclusionAndCancellation(t *testing.T) {
	entered := make(chan struct{})
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(entered)
			<-r.Context().Done()
			return
		}
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()
	f := setup(t, server.URL)
	f.config.autoSync = true
	f.check(t, "POST", "/connect", `{"room_id":"east"}`, 204)
	h := handler{f.pool, f.config}
	clock := func() time.Time { return time.Date(2024, 3, 31, 10, 0, 0, 0, f.config.zone) }
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := h.scheduled(ctx, clock)
		done <- err
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("no scheduled request")
	}
	f.check(t, "POST", "/sync", "", 409)
	if _, err := h.scheduled(t.Context(), clock); err == nil {
		t.Fatal("second scheduler acquired busy lock")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancellation: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("scheduled sync did not stop")
	}
	if calls.Load() != 1 || !strings.Contains(f.check(t, "GET", "", "", 200), `"health":null`) {
		t.Fatal("overlap or canceled import committed")
	}
	f.check(t, "POST", "/sync", "", 204)
}
