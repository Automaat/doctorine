package measurements

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/weights"
)

type testAuth struct {
	id int
}

func (a testAuth) SessionUser(context.Context, string) (*auth.User, error) {
	return &auth.User{ID: a.id}, nil
}

func (a testAuth) PersonalTokenUser(context.Context, string) (*auth.User, string, error) {
	return &auth.User{ID: a.id}, auth.ScopeRead, nil
}

func TestReadGuards(t *testing.T) {
	store := &Store{}
	for _, read := range []http.HandlerFunc{store.Read, store.ReadDaily, store.ReadHealth, store.ReadPressure, store.WritePressure} {
		rec := httptest.NewRecorder()
		read(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("missing owner: %d", rec.Code)
		}
	}
	for _, query := range []string{"", "from=invalid&to=2026-01-01", "from=2026-01-02&to=2026-01-01", "from=2026-01-01&to=2026-02-01"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?"+query, http.NoBody)
		req.Header.Set("Authorization", "Bearer synthetic")
		auth.Authenticate(testAuth{1})(http.HandlerFunc(store.Read)).ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("range %s: %d", query, rec.Code)
		}
	}
}

func TestReadUsesAuthenticatedOwner(t *testing.T) {
	store, owner, other := setup(t)
	sample := weighIn("sample")
	reports := []Report{{"weight", "ok", time.Now()}}
	if err := store.Import(t.Context(), owner, Source{"scale", "synthetic", 1}, []Sample{sample}, reports); err != nil {
		t.Fatal(err)
	}
	for _, read := range []http.HandlerFunc{store.Read, store.ReadDaily, store.ReadHealth} {
		for _, id := range []int{owner, other} {
			rec := httptest.NewRecorder()
			path := fmt.Sprintf("/?from=2026-10-25&to=2026-10-25&owner_id=%d", owner)
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody)
			req.Header.Set("Authorization", "Bearer "+auth.PersonalTokenPrefix+"synthetic")
			auth.Authenticate(testAuth{id})(read).ServeHTTP(rec, req)
			body := strings.TrimSpace(rec.Body.String())
			if rec.Code != http.StatusOK || (id == owner && !strings.Contains(body, `"profile":"synthetic"`)) ||
				(id == other && body != "[]") {
				t.Fatalf("status=%d body=%s", rec.Code, body)
			}
		}
	}
}

func TestReviewMetrics(t *testing.T) {
	store, owner, _ := setup(t)
	day := time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC)
	if _, err := weights.NewStore(store.pool).Create(t.Context(), owner, weights.CreateParams{MeasuredOn: day, WeightKg: 70}); err != nil {
		t.Fatal(err)
	}
	steps := weighIn("steps")
	steps.Metric, steps.Definition, steps.Unit = "steps", "daily_total", "count"
	room := weighIn("room")
	room.Metric, room.Definition, room.Unit, room.RoomID = "co2", "ambient", "ppm", "east"
	if err := store.Import(t.Context(), owner, Source{"band", "one", 1}, []Sample{steps, weighIn("weight"), room}, nil); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		read   http.HandlerFunc
		filter string
		want   string
	}{
		{store.Read, "weight", "manual band"},
		{store.ReadDaily, "steps,weight", "band manual"},
		{store.ReadDaily, "steps", "band"},
		{store.Read, "sleep", ""},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?from=2026-10-25&to=2026-10-25&metrics="+tc.filter, http.NoBody)
		req.Header.Set("Authorization", "Bearer synthetic")
		auth.Authenticate(testAuth{owner})(tc.read).ServeHTTP(rec, req)
		var rows []Reading
		if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
		}
		var sources []string
		for _, row := range rows {
			sources = append(sources, row.SourceID)
		}
		if strings.Join(sources, " ") != tc.want {
			t.Fatalf("%s: got %+v", tc.filter, rows)
		}
	}
}
