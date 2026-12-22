package healthexport_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/db"
	"github.com/Automaat/doctorine/backend-go/internal/measurements"
	"github.com/Automaat/doctorine/backend-go/internal/server"
)

const (
	base       = "/api/health-export/"
	selection  = `{"metrics":["step_count","weight_body_mass","blood_pressure"],"timezone":"UTC"}`
	daily      = `{"data":{"metrics":[{"name":"step_count","units":"count","data":[{"date":"2024-01-03 00:00:00 +0000","qty":5104}]}]}}`
	individual = `{"data":{"metrics":[{"name":"weight_body_mass","units":"kg","data":[{"date":"2024-01-03 08:15:00 +0000","qty":78.25,"source":"fixture-source"}]},{"name":"blood_pressure","units":"mmHg","data":[{"date":"2024-01-03 08:15:00 +0000","systolic":122,"diastolic":80}]}]}}`
)

type fixture struct {
	pool    *pgxpool.Pool
	logs    bytes.Buffer
	handler http.Handler
}

func setup(t *testing.T) *fixture {
	t.Helper()
	url := os.Getenv("DOCTORINE_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("requires disposable DOCTORINE_TEST_DATABASE_URL")
	}
	pool, err := db.New(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	f := &fixture{pool: pool}
	f.handler, _ = server.New(server.Config{}, slog.New(slog.NewJSONHandler(&f.logs, nil)), server.Deps{Pool: pool})
	return f
}

func (f *fixture) user(t *testing.T) (int, string) {
	t.Helper()
	var id int
	err := f.pool.QueryRow(t.Context(), `INSERT INTO users(username,password_hash) VALUES ($1,'synthetic') RETURNING id`, fmt.Sprintf("hae-%d", time.Now().UnixNano())).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := f.pool.Exec(context.Background(), "DELETE FROM users WHERE id=$1", id); err != nil {
			t.Error(err)
		}
	})
	session := fmt.Sprintf("synthetic-session-%d", id)
	if err := auth.NewStore(f.pool).CreateSession(t.Context(), id, auth.HashSessionToken(session), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	return id, session
}

func (f *fixture) call(ctx context.Context, method, path, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

func (f *fixture) check(t *testing.T, method, path, token, body string, status int) string {
	t.Helper()
	res := f.call(t.Context(), method, path, token, body)
	if res.Code != status {
		t.Fatalf("%s %s got %d want %d", method, path, res.Code, status)
	}
	if strings.HasPrefix(path, base) && res.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("missing cache protection")
	}
	return res.Body.String()
}

func (f *fixture) issue(t *testing.T, session string) string {
	t.Helper()
	return f.configure(t, session, selection)
}

func (f *fixture) configure(t *testing.T, session, options string) string {
	t.Helper()
	body := f.check(t, http.MethodPost, base+"settings", session, options, http.StatusOK)
	var s struct {
		Token   string    `json:"token"`
		Expires time.Time `json:"expires_at"`
	}
	if json.Unmarshal([]byte(body), &s) != nil || !strings.HasPrefix(s.Token, "dhae_") || time.Until(s.Expires) < 89*24*time.Hour || time.Until(s.Expires) > 91*24*time.Hour {
		t.Fatal("invalid issued token")
	}
	return s.Token
}

func TestCompressedExports(t *testing.T) {
	f := setup(t)
	_, session := f.user(t)
	token := f.issue(t, session)
	for _, tc := range []struct {
		path, credential, payload string
		status                    int
	}{
		{"daily", token, daily, http.StatusUnsupportedMediaType},
		{"individual", token, individual, http.StatusUnsupportedMediaType},
		{"settings", session, selection, http.StatusUnsupportedMediaType},
		{"repair", session, daily, http.StatusUnsupportedMediaType},
		{"daily", session, daily, http.StatusUnauthorized},
		{"repair", token, daily, http.StatusUnauthorized},
	} {
		var body bytes.Buffer
		writer := gzip.NewWriter(&body)
		if _, err := writer.Write([]byte(tc.payload)); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, base+tc.path, &body)
		req.Header.Set("Authorization", "Bearer "+tc.credential)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Content-Encoding", "gzip")
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)
		if rec.Code != tc.status || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: got status %d, want %d with no-store", tc.path, rec.Code, tc.status)
		}
		if tc.status == http.StatusUnsupportedMediaType && strings.TrimSpace(rec.Body.String()) != `{"detail":"Send uncompressed JSON"}` {
			t.Fatalf("%s: unexpected encoding error detail", tc.path)
		}
	}
}

func TestPhoneAccess(t *testing.T) {
	f := setup(t)
	owner, session := f.user(t)
	_, other := f.user(t)
	ctx := t.Context()
	pat := "dpat_synthetic"
	if _, err := auth.NewStore(f.pool).CreatePersonalToken(ctx, owner, auth.HashSessionToken(pat), "synthetic", auth.ScopeFull, nil); err != nil {
		t.Fatal(err)
	}
	f.check(t, "POST", base+"settings", pat, selection, 403)
	f.check(t, "POST", base+"settings", session, strings.Replace(selection, "UTC", "Local", 1), 400)
	f.check(t, "POST", base+"settings", session, strings.Replace(selection, "step_count", "unknown", 1), 400)
	f.check(t, "POST", base+"settings", session, strings.Replace(selection, "UTC", `UTC","owner_id":"42`, 1), 400)
	token := f.issue(t, session)
	var hash string
	if err := f.pool.QueryRow(ctx, "SELECT token_hash FROM health_export_connections WHERE owner_id=$1", owner).Scan(&hash); err != nil || hash != auth.HashSessionToken(token) {
		t.Fatal("unexpected stored credential")
	}
	f.check(t, "GET", "/api/measurements/health", token, "", 401)
	f.check(t, "POST", "/api/weights", token, "{}", 401)
	f.check(t, "GET", base+"settings", token, "", 401)
	f.check(t, "POST", base+"repair", token, daily, 401)
	f.check(t, "DELETE", base+"settings", token, "", 401)
	f.check(t, "DELETE", base+"settings", other, "", 204)
	f.check(t, "POST", base+"daily", session, daily, 401)
	f.check(t, "POST", base+"daily", token, strings.Repeat(" ", 256*1024)+daily, 413)
	f.check(t, "POST", base+"daily", token, strings.ReplaceAll(strings.ReplaceAll(daily, "step_count", "active_energy"), "count", "kcal"), 403)
	f.check(t, "POST", base+"daily", token, individual, 422)
	f.check(t, "POST", base+"individual", token, strings.Replace(individual, "diastolic", "fixture-invalid", 1), 422)
	f.check(t, "POST", base+"individual", token, individual, 204)
	meta := f.check(t, "GET", base+"settings", session, "", 200)
	if strings.Contains(meta, token) || strings.Contains(meta, hash) || strings.Contains(meta, `"last_sync":null`) {
		t.Fatal("invalid settings metadata")
	}
	for _, s := range []string{"fixture-invalid", "fixture-source", "78.25", token, session, hash} {
		if strings.Contains(f.logs.String(), s) {
			t.Fatal("secret or export data logged")
		}
	}
	next := f.issue(t, session)
	f.check(t, "POST", base+"daily", token, daily, 401)
	f.check(t, "POST", base+"daily", next, daily, 204)
	f.check(t, "DELETE", base+"token", session, "", 204)
	f.check(t, "POST", base+"daily", next, daily, 401)
	expired := f.issue(t, session)
	if _, err := f.pool.Exec(ctx, "UPDATE health_export_connections SET expires_at=now() WHERE owner_id=$1", owner); err != nil {
		t.Fatal(err)
	}
	f.check(t, "POST", base+"daily", expired, daily, 401)
}

func TestIndividualReplayWithinBatch(t *testing.T) {
	f := setup(t)
	owner, session := f.user(t)
	token := f.issue(t, session)
	const weight = `{"date":"2024-01-03 08:15:00 +0000","qty":78.25,"source":"fixture-source"}`
	const pair = `{"date":"2024-01-03 08:15:00 +0000","systolic":122,"diastolic":80}`
	batch := strings.Replace(individual, weight, weight+","+weight+","+strings.Replace(weight, "78.25", "78.5", 1), 1)
	batch = strings.Replace(batch, pair, pair+","+pair, 1)
	f.check(t, "POST", base+"individual", token, batch, 204)
	f.check(t, "POST", base+"individual", token, individual, 204)
	day := time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC)
	store := measurements.NewStore(f.pool)
	rows, err := store.List(t.Context(), owner, day, day)
	if err != nil || len(rows) != 4 {
		t.Fatalf("want two distinct weights and one complete pressure pair, got %d components, err %v", len(rows), err)
	}
	history, err := store.Pressure(t.Context(), owner, day, day)
	if err != nil || len(history.Readings) != 1 || history.Summary.Count != 1 {
		t.Fatal("duplicate or incomplete pressure reading")
	}
}

func TestReplayRepairAndPrecedence(t *testing.T) {
	f := setup(t)
	owner, session := f.user(t)
	other, second := f.user(t)
	ctx := t.Context()
	token := f.issue(t, session)
	secondToken := f.issue(t, second)
	store := measurements.NewStore(f.pool)
	day := time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC)
	for range 2 {
		f.check(t, "POST", base+"individual", token, individual, 204)
		f.check(t, "POST", base+"daily", token, daily, 204)
	}
	corrected := strings.Replace(daily, "5104", "5300", 1)
	f.check(t, "POST", base+"daily", token, corrected, 409)
	f.check(t, "POST", base+"repair", session, corrected, 204)
	f.check(t, "POST", base+"daily", token, daily, 409)
	f.check(t, "POST", base+"daily", token, corrected, 204)
	all, err := store.List(ctx, owner, day, day)
	if err != nil || len(all) != 4 {
		t.Fatalf("invalid replay %d %v", len(all), err)
	}
	for _, s := range all {
		if s.SourceID != "health-auto-export" || s.Priority != 20 || s.Metric == "steps" && (s.Revision != 2 || s.Value != 5300) {
			t.Fatalf("wrong source or stale value %+v", s)
		}
	}
	history, err := store.Pressure(ctx, owner, day, day)
	if err != nil || len(history.Readings) != 1 || history.Summary.Count != 1 || history.Readings[0].Diastolic != 80 {
		t.Fatal("incomplete or duplicate pair")
	}
	if rows, err := store.List(ctx, other, day, day); err != nil || len(rows) != 0 {
		t.Fatal("cross-account import")
	}
	f.check(t, "POST", base+"daily", secondToken, daily, 204)
	garmin := measurements.Source{SourceID: "garmin-personal", Profile: "personal", Priority: 10}
	samples := []measurements.Sample{
		{SampleID: "steps-a", Revision: 1, Metric: "steps", Definition: "daily_total", Unit: "count", Value: 5500, Timezone: "UTC", ObservedAt: &day, Quality: "measured"},
		{SampleID: "weight-a", Revision: 1, Metric: "weight", Definition: "body_mass", Unit: "kg", Value: 79, Timezone: "UTC", ObservedAt: &day, Quality: "measured"},
	}
	if err := store.Import(ctx, owner, garmin, samples, nil); err != nil {
		t.Fatal(err)
	}
	selected, err := store.Daily(ctx, owner, day, day)
	if err != nil || len(selected) != 4 {
		t.Fatal("duplicate series")
	}
	for _, s := range selected {
		if s.Metric != "blood_pressure" && s.Source != garmin {
			t.Fatal("wrong daily precedence")
		}
	}
	f.check(t, "DELETE", base+"settings", session, "", 204)
	f.check(t, "POST", base+"daily", token, daily, 401)
	if rows, err := store.List(ctx, owner, day, day); err != nil || len(rows) != 2 {
		t.Fatal("wrong deletion scope")
	}
	if rows, err := store.List(ctx, other, day, day); err != nil || len(rows) != 1 {
		t.Fatal("cross-account deletion")
	}
	if health, err := store.Health(ctx, owner); err != nil || len(health) != 0 {
		t.Fatal("orphaned health")
	}
}

func TestOverlappingSources(t *testing.T) {
	f := setup(t)
	owner, session := f.user(t)
	token := f.configure(t, session, `{"metrics":["sleep_analysis","blood_pressure"],"timezone":"Europe/Warsaw"}`)
	ctx := t.Context()
	store := measurements.NewStore(f.pool)
	day := time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC)
	f.check(t, "POST", base+"daily", token, `{"data":{"metrics":[{"name":"sleep_analysis","units":"hr","data":[
		{"date":"2024-01-03 00:00:00 +0100","sleepStart":"2024-01-02 18:00:00 +0100",
		"sleepEnd":"2024-01-03 00:30:00 +0100","totalSleep":6}]}]}}`, 204)
	f.check(t, "POST", base+"individual", token, `{"data":{"metrics":[{"name":"blood_pressure","units":"mmHg","data":[
		{"date":"2024-01-03 09:00:00 +0100","systolic":122,"diastolic":80}]}]}}`, 204)
	rows, err := store.List(ctx, owner, day, day)
	if err != nil || len(rows) != 3 {
		t.Fatal("missing phone readings on local wake day")
	}
	var pressure []measurements.Sample
	for _, r := range rows {
		if r.Metric == "blood_pressure" {
			pressure = append(pressure, r.Sample)
		}
	}
	if len(pressure) != 2 {
		t.Fatal("missing phone pressure pair")
	}
	withings := measurements.Source{SourceID: "withings", Profile: "scale", Priority: 10}
	if err := store.Import(ctx, owner, withings, pressure, nil); err != nil {
		t.Fatal(err)
	}
	garmin := measurements.Source{SourceID: "garmin-personal", Profile: "watch", Priority: 10}
	start, end := day.Add(-7*time.Hour), day.Add(-30*time.Minute)
	night := measurements.Sample{
		Metric: "sleep", Definition: "total", Unit: "min", SampleID: "night", Revision: 1,
		Timezone: "Europe/Warsaw", ObservedAt: &start, EndedAt: &end, Quality: "measured", Value: 355,
	}
	if err := store.Import(ctx, owner, garmin, []measurements.Sample{night}, nil); err != nil {
		t.Fatal(err)
	}
	for _, deletePhone := range []bool{false, true} {
		if deletePhone {
			f.check(t, "DELETE", base+"settings", session, "", 204)
		}
		selected, err := store.Daily(ctx, owner, day, day)
		if err != nil || len(selected) != 3 {
			t.Fatal("unexpected duplicate or missing series")
		}
		for _, s := range selected {
			if s.Metric == "sleep" && (s.Source != garmin || s.Value != 355) {
				t.Fatal("wrong sleep source")
			}
		}
		history, err := store.Pressure(ctx, owner, day, day)
		if err != nil || history.Summary.Count != 1 || len(history.Readings) == 0 {
			t.Fatal("missing or duplicate pressure summary")
		}
		for _, r := range history.Readings {
			if r.Included != (r.Source == withings) || deletePhone && r.Source != withings {
				t.Fatal("incorrect source or deletion")
			}
		}
	}
}

func TestDeleteDrainsInFlightImport(t *testing.T) {
	f := setup(t)
	owner, session := f.user(t)
	token := f.issue(t, session)
	f.check(t, "POST", base+"daily", token, daily, 204)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	// Stop the import after token verification but before the new samples.
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(ctx, "SELECT 1 FROM measurement_sources WHERE owner_id=$1 FOR UPDATE", owner); err != nil {
		t.Fatal(err)
	}
	start := func(method, path, bearer, body string) <-chan int {
		done := make(chan int, 1)
		go func() { done <- f.call(ctx, method, path, bearer, body).Code }()
		return done
	}
	waitForBlock := func(blocker int) int {
		t.Helper()
		for {
			var pid int
			err := f.pool.QueryRow(ctx, `SELECT coalesce(max(pid),0) FROM pg_stat_activity
     WHERE datname=current_database() AND $1=ANY(pg_blocking_pids(pid))`, blocker).Scan(&pid)
			if err != nil {
				t.Fatal(err)
			}
			if pid != 0 {
				return pid
			}
			time.Sleep(time.Millisecond)
		}
	}
	imported := start("POST", base+"individual", token, individual)
	importer := waitForBlock(int(tx.Conn().PgConn().PID()))
	deleted := start("DELETE", base+"settings", session, "")
	waitForBlock(importer)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if <-imported != 204 || <-deleted != 204 {
		t.Fatal("failed to drain import")
	}
	f.check(t, "POST", base+"individual", token, individual, 401)
	var count int
	if err := f.pool.QueryRow(ctx, "SELECT count(*) FROM measurement_sources WHERE owner_id=$1", owner).Scan(&count); err != nil || count != 0 {
		t.Fatal("deleted source restored")
	}
}
