package testorders

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/db"
)

type weeklyAuth int

func (id weeklyAuth) SessionUser(context.Context, string) (*auth.User, error) {
	return &auth.User{ID: int(id)}, nil
}

func (id weeklyAuth) PersonalTokenUser(context.Context, string) (*auth.User, string, error) {
	return nil, "", auth.ErrNotFound
}

func TestWeeklyPlanOwnership(t *testing.T) {
	dsn := os.Getenv("DOCTORINE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable DOCTORINE_TEST_DATABASE_URL")
	}
	ctx := t.Context()
	admin, err := db.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	// Isolate the user count from other packages sharing the test database.
	name := fmt.Sprintf("weekly_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(ctx, "DROP DATABASE "+name); err != nil {
			t.Error(err)
		}
	}()
	cfg := admin.Config()
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := NewStore(pool)
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users (id,username,password_hash) VALUES (10,'one','synthetic');
	INSERT INTO test_orders(test_keys,status) VALUES ('{synthetic_marker}','requested'), ('{ignored_marker}','canceled')`)
	check := func(id weeklyAuth, want int) {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/weekly/plan?owner_id=10", http.NoBody)
		req.Header.Set("Authorization", "Bearer synthetic")
		auth.Authenticate(id)(http.HandlerFunc(store.WeeklyPlan)).ServeHTTP(rec, req)
		body := rec.Body.String()
		if rec.Code != want || strings.Contains(body, "synthetic_marker") != (want == http.StatusOK) || strings.Contains(body, "ignored_marker") {
			t.Fatalf("user %d: status=%d body=%s", id, rec.Code, body)
		}
	}
	check(10, http.StatusForbidden)
	exec("UPDATE users SET is_admin=true WHERE id=10")
	check(10, http.StatusOK)
	exec("INSERT INTO users (id,username,password_hash) VALUES (20,'two','synthetic')")
	check(10, http.StatusForbidden)
	check(20, http.StatusForbidden)
}
