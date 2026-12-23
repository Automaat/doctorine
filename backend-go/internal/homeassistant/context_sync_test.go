package homeassistant

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
)

func TestContextScheduledImport(t *testing.T) {
	var calls atomic.Int32
	zone := syntheticConfig(t, "http://localhost", 1).zone
	due := time.Date(2026, 3, 29, 12, 0, 0, 0, zone)
	midnight := time.Date(2026, 3, 29, 0, 0, 0, 0, zone)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Query().Get("filter_entity_id") != "person.test" {
			t.Error("scheduled another type")
		}
		json.NewEncoder(w).Encode([][]state{{
			{Entity: "person.test", State: "home", Updated: midnight.Add(-time.Minute)},
			{Entity: "person.test", State: "not_home", Updated: midnight.Add(time.Minute)},
			{Entity: "person.test", State: "home", Updated: due.Add(-time.Minute)},
		}})
	}))
	defer server.Close()
	f := setupContext(t, server.URL)
	f.grantContext(t, "presence", true)
	f.grantContext(t, "temperature", true)
	f.check(t, "POST", "/context/schedule", f.contextBody("presence", 1, `,"daily":true`), 204)
	for _, purpose := range []string{"presence", "temperature", "presence"} {
		h := handler{f.pool, f.config}
		next, err := h.scheduleContext(t.Context(), purpose, func() time.Time { return due })
		if err != nil || !next.Equal(due.AddDate(0, 0, 1)) {
			t.Fatal(next, err)
		}
	}
	if calls.Load() != 8 {
		t.Fatal("duplicate refresh or unexpected scope", calls.Load())
	}
	var result contextDay
	if err := json.Unmarshal([]byte(f.check(t, "GET", "/context?day=2026-03-29", "", 200)), &result); err != nil {
		t.Fatal(err)
	}
	p := result.Types[0]
	if p.State != "ok" || p.Day.Duration != 23*3600 || p.Day.Home != 60 || p.Day.Transitions != 1 || p.Sleep.Home != 120 {
		t.Fatal("local day or sleep boundary", p)
	}
}

func TestContextSchedule(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("filter_entity_id") != "person.test" {
			t.Error("wrong request")
		}
		if calls.Add(1) <= 2 {
			w.WriteHeader(http.StatusBadGateway)
		} else {
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer server.Close()
	f := setupContext(t, server.URL)
	h := handler{f.pool, f.config}
	due := time.Date(2026, 1, 1, 12, 0, 0, 0, f.config.zone)
	tomorrow := due.AddDate(0, 0, 1)
	run := func(at, want time.Time, count int32) {
		t.Helper()
		next, err := h.scheduleContext(t.Context(), "presence", func() time.Time { return at })
		if err != nil || !next.Equal(want) || calls.Load() != count {
			t.Fatal("schedule", at, next, calls.Load(), err)
		}
	}
	const path = "/context/schedule"
	body := f.contextBody("presence", 1, `,"daily":true`)
	f.check(t, "POST", path, body, 403)
	f.grantContext(t, "presence", true)
	run(due, tomorrow, 0)
	f.check(t, "POST", path, body, 204)
	run(due.Add(-time.Minute), due, 0)
	run(due, due.Add(time.Hour), 1)
	run(due.Add(30*time.Minute), due.Add(time.Hour), 1)
	run(due.Add(time.Hour), tomorrow, 2)
	run(due.Add(3*time.Hour), tomorrow, 2)
	run(tomorrow, tomorrow.AddDate(0, 0, 1), 3)
	if !strings.Contains(f.check(t, "GET", "/context", "", 200), `"state":"denied"`) {
		t.Fatal("denial hidden")
	}
	due = tomorrow.AddDate(0, 0, 1)
	tomorrow = due.AddDate(0, 0, 1)
	f.grantContext(t, "presence", false)
	run(due, tomorrow, 3)
	f.grantContext(t, "presence", true)
	run(due, tomorrow, 3)
	f.check(t, "POST", path, body, 409)
	if strings.Contains(f.check(t, "GET", "/context", "", 200), `"daily":true`) {
		t.Fatal("old opt-in resumed")
	}
	body = f.contextBody("presence", 3, `,"daily":true`)
	f.check(t, "POST", path, body, 204)
	f.config.entities["presence"] = "person.changed"
	run(due, tomorrow, 3)
	f.config.entities["presence"] = "person.test"
	f.check(t, "POST", path, f.contextBody("presence", 3, `,"daily":false`), 204)
	run(due, tomorrow, 3)
	f.check(t, "POST", path, body, 204)
	f.check(t, "POST", "/disconnect", "", 204)
	run(due, tomorrow, 3)
	f.check(t, "POST", "/connect", `{"room_id":"east"}`, 204)
	run(due, tomorrow, 3)
	if strings.Contains(f.check(t, "GET", "", "", 200), `"state":"denied"`) {
		t.Fatal("CO2 health changed")
	}
}

func TestContextConcurrency(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(started)
			<-release
		}
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()
	defer once.Do(func() { close(release) })
	f := setupContext(t, server.URL)
	f.grantContext(t, "presence", true)
	body := f.contextBody("presence", 1, "")
	const path = "/context/sync"
	ctx := t.Context()
	done := make(chan int, 1)
	go func() { done <- f.request(ctx, "POST", path, body).Code }()
	select {
	case <-started:
	case code := <-done:
		t.Fatal("premature response", code)
	case <-time.After(5 * time.Second):
		t.Fatal("request did not start")
	}
	f.check(t, "POST", path, body, 409)
	_, err := f.pool.Exec(ctx, `SELECT FROM source_consents WHERE owner_id=$1 AND source=$2 AND purpose='presence' FOR UPDATE NOWAIT`, f.owner, sourceID)
	if !lockBusy(err) {
		t.Fatal("grant not locked", err)
	}
	disconnect := make(chan int, 1)
	go func() { disconnect <- f.request(ctx, "POST", "/disconnect", "").Code }()
	once.Do(func() { close(release) })
	if <-done != 204 || <-disconnect != 204 {
		t.Fatal("request failed")
	}
	f.check(t, "POST", path, body, 409)
	if calls.Load() != 1 {
		t.Fatal("concurrent provider request")
	}
}

func TestContextSession(t *testing.T) {
	f := setupContext(t, "http://localhost")
	for _, path := range []string{"/context", "/context/sync", "/context/schedule"} {
		method := "POST"
		if path == "/context" {
			method = "GET"
		}
		req := httptest.NewRequestWithContext(t.Context(), method, "/api/home-assistant"+path, http.NoBody)
		req.Header.Set("Authorization", "Bearer "+auth.PersonalTokenPrefix+"synthetic")
		rec := httptest.NewRecorder()
		auth.Authenticate(testAuth(f.owner))(f.router).ServeHTTP(rec, req)
		if rec.Code != 403 {
			t.Fatalf("%s returned %d", path, rec.Code)
		}
	}
}
