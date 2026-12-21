package measurements

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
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
