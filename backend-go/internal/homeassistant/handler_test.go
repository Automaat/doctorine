package homeassistant

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/db"
	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

type testAuth int

func (a testAuth) SessionUser(context.Context, string) (*auth.User, error) {
	return &auth.User{ID: int(a)}, nil
}

func (a testAuth) PersonalTokenUser(context.Context, string) (*auth.User, string, error) {
	return &auth.User{ID: int(a)}, auth.ScopeFull, nil
}

func TestSettingsRequireSession(t *testing.T) {
	router := chi.NewRouter()
	Register(router, nil, nil)
	for method, path := range map[string]string{
		http.MethodGet: "", http.MethodPost: "/sync", http.MethodPatch: "/room", http.MethodDelete: "",
	} {
		req := httptest.NewRequestWithContext(t.Context(), method, "/api/home-assistant"+path, http.NoBody)
		req.Header.Set("Authorization", "Bearer "+auth.PersonalTokenPrefix+"synthetic")
		rec := httptest.NewRecorder()
		auth.Authenticate(testAuth(1))(router).ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s: %d", method, path, rec.Code)
		}
	}
}

type fixture struct {
	pool   *pgxpool.Pool
	config *Config
	owner  int
	router chi.Router
}

func setup(t *testing.T, serverURL string) fixture {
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
	var owner int
	err = pool.QueryRow(ctx, `INSERT INTO users (username,password_hash) VALUES ($1,'fake') RETURNING id`,
		fmt.Sprintf("rooms-%d", time.Now().UnixNano())).Scan(&owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "DELETE FROM users WHERE id=$1", owner); err != nil {
			t.Error(err)
		}
	})
	cfg := syntheticConfig(t, serverURL, owner)
	router := chi.NewRouter()
	Register(router, pool, cfg)
	return fixture{pool, cfg, owner, router}
}

func (f fixture) request(ctx context.Context, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(ctx, method, "/api/home-assistant"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer fake")
	rec := httptest.NewRecorder()
	auth.Authenticate(testAuth(f.owner))(f.router).ServeHTTP(rec, req)
	return rec
}

func (f fixture) check(t *testing.T, method, path, body string, want int) string {
	t.Helper()
	rec := f.request(t.Context(), method, path, body)
	if rec.Code != want || strings.Contains(rec.Body.String(), "synthetic-only") || strings.Contains(rec.Body.String(), "sensor.") {
		t.Fatalf("%s %s status=%d body=%s", method, path, rec.Code, rec.Body)
	}
	return rec.Body.String()
}

func TestLifecycle(t *testing.T) {
	var calls atomic.Int32
	now := time.Now().UTC().Truncate(time.Second)
	date := now.In(syntheticConfig(t, "http://localhost", 1).zone)
	day := date.Format(time.DateOnly)
	prev := date.AddDate(0, 0, -1).Format(time.DateOnly)
	path := "/nights?from=" + prev + "&to=" + day
	start := now.Add(-15 * time.Minute)
	last := now.Add(-5 * time.Minute)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		items := []state{point("east", start, "650")}
		attempt := (calls.Add(1)-1)/8 + 1
		items = append(items, items[0])
		if attempt > 1 {
			items = append(items, point("east", last, "750"))
		}
		if attempt > 3 {
			items = append(items, point("east", start.Add(time.Minute), "unavailable"))
		}
		json.NewEncoder(w).Encode([][]state{items, {point("west", start, "850"), point("west", last, "900")}})
	}))
	defer server.Close()
	f := setup(t, server.URL)
	other := f
	other.owner++
	other.check(t, "POST", "/connect", `{"room_id":"east"}`, 409)
	if body := other.check(t, "GET", "", "", 200); strings.Contains(body, "east") {
		t.Fatal("rooms exposed")
	}
	f.check(t, "POST", "/sync", "", 409)
	f.check(t, "POST", "/connect", `{"room_id":"missing"}`, 400)
	f.check(t, "POST", "/connect", `{"room_id":"east","entity":"sensor.other"}`, 400)
	f.check(t, "POST", "/connect", `{"room_id":"east"}`, 204)
	ctx := t.Context()
	store := measurements.NewStore(f.pool)
	sleep := measurements.Sample{
		SampleID: "sleep", Revision: 1, Metric: "sleep", Definition: "total", Unit: "min",
		Value: 15, ObservedAt: &start, EndedAt: &now, Timezone: f.config.zone.String(), Quality: "measured",
	}
	err := store.Import(ctx, f.owner, measurements.Source{SourceID: "watch", Profile: "one", Priority: 1}, []measurements.Sample{sleep}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		f.check(t, "POST", "/sync", "", 204)
	}
	if body := f.check(t, "GET", "", "", 200); !strings.Contains(body, `"state":"ok"`) {
		t.Fatal(body)
	}
	if body := other.check(t, "GET", path, "", 200); strings.TrimSpace(body) != "[]" {
		t.Fatal(body)
	}
	var count int
	err = f.pool.QueryRow(ctx, "SELECT count(*) FROM measurement_samples WHERE owner_id=$1 AND source_id=$2", f.owner, sourceID).Scan(&count)
	if err != nil || count != 5 {
		t.Fatalf("revisions=%d, err=%v", count, err)
	}
	if body := f.check(t, "GET", path, "", 200); !strings.Contains(body, `"average_ppm":650`) {
		t.Fatal(body)
	}
	f.check(t, "POST", "/sync", "", 204)
	if body := f.check(t, "GET", path, "", 200); strings.Contains(body, `"average_ppm":650`) || !strings.Contains(body, `"peak_ppm":750`) {
		t.Fatalf("late outage: %s", body)
	}
	f.check(t, "PATCH", "/room", `{"room_id":"west","day":"`+day+`"}`, 204)
	var nights []Night
	if err := json.Unmarshal([]byte(f.check(t, "GET", path, "", 200)), &nights); err != nil {
		t.Fatal(err)
	}
	if len(nights) != 2 || nights[0].RoomID != "east" || nights[1].RoomID != "west" || nights[1].Average == nil || *nights[1].Average != 850 {
		t.Fatal(nights)
	}
	f.check(t, "POST", "/disconnect", "", 204)
	f.check(t, "POST", "/sync", "", 409)
	if calls.Load() != 4*8 {
		t.Fatal("sync ran after disconnect")
	}
	if body := f.check(t, "GET", path, "", 200); !strings.Contains(body, `"average_ppm":850`) {
		t.Fatal(body)
	}
	f.check(t, "POST", "/connect", `{"room_id":"west"}`, 204)
	f.check(t, "DELETE", "", "", 204)
	f.check(t, "POST", "/sync", "", 409)
	readings, err := store.List(ctx, f.owner, now.AddDate(0, 0, -1), now.AddDate(0, 0, 1))
	if err != nil || len(readings) != 1 || readings[0].Metric != "sleep" {
		t.Fatalf("deleted unrelated data %v %v", readings, err)
	}
}

func TestDrainBeforeDelete(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := sync.OnceFunc(func() { close(release) })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		once.Do(func() { close(entered) })
		select {
		case <-r.Context().Done():
			return
		case <-release:
		}
		json.NewEncoder(w).Encode([][]state{{point("east", time.Now().Add(-time.Minute), "700")}})
	}))
	defer server.Close()
	defer unblock()
	f := setup(t, server.URL)
	f.check(t, "POST", "/connect", `{"room_id":"east"}`, 204)
	ctx := t.Context()
	syncing, removed := make(chan int, 1), make(chan int, 1)
	go func() { syncing <- f.request(ctx, "POST", "/sync", "").Code }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("sync not started")
	}
	f.check(t, "POST", "/sync", "", 409)
	readCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if rec := f.request(readCtx, "GET", "/nights?from=2026-03-28&to=2026-03-29", ""); rec.Code != http.StatusOK {
		unblock()
		t.Fatalf("nightly snapshot blocked by HA fetch: %d", rec.Code)
	}
	go func() { removed <- f.request(ctx, "DELETE", "", "").Code }()
	select {
	case code := <-removed:
		t.Fatalf("delete returned before drain: %d", code)
	case <-time.After(100 * time.Millisecond):
	}
	unblock()
	if <-syncing != 204 || <-removed != 204 {
		t.Fatal("sync or removal failed")
	}
	f.check(t, "POST", "/sync", "", 409)
	var n int
	err := f.pool.QueryRow(ctx, "SELECT count(*) FROM measurement_sources WHERE owner_id=$1", f.owner).Scan(&n)
	if err != nil || n != 0 {
		t.Fatalf("source recreated after deletion count=%d, err=%v", n, err)
	}
}
