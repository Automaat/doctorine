package visit

import (
	"context"
	"encoding/json"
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

func TestPeriod(t *testing.T) {
	for raw, want := range map[string]bool{
		"from=2026-03-01&to=2026-03-31&pressure=true":                true,
		"from=2026-03-01&to=2026-03-01":                              true,
		"from=2026-03-01&to=2026-04-01&pressure=true":                false,
		"from=2026-03-01&to=2026-04-01&pressure=false":               true,
		"from=2026-02-29&to=2026-04-01":                              false,
		"from=2026-03-05&to=2026-03-01":                              false,
		"from=2026-03-01&to=2026-03-31&owner=2":                      false,
		"from=2026-03-01&to=2026-03-31&pressure=true&pressure=false": false,
	} {
		if _, ok := parsePeriod(raw); ok != want {
			t.Errorf("%s: got %t", raw, ok)
		}
	}
}

func visitDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DOCTORINE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set DOCTORINE_TEST_DATABASE_URL for visit integration tests")
	}
	admin, err := db.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	name := fmt.Sprintf("visit_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(t.Context(), "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE "+name); err != nil {
			t.Error(err)
		}
	})
	cfg := admin.Config()
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestVisitSessionAndRecords(t *testing.T) {
	pool := visitDatabase(t)
	ctx := t.Context()
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users(username,password_hash,is_admin) VALUES('synthetic','test',true)`)
	store := auth.NewStore(pool)
	if err := store.CreateSession(ctx, 1, auth.HashSessionToken("synthetic"), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	pat := auth.PersonalTokenPrefix + "synthetic"
	if _, err := store.CreatePersonalToken(ctx, 1, auth.HashSessionToken(pat), "test", auth.ScopeFull, nil); err != nil {
		t.Fatal(err)
	}
	h := auth.Authenticate(store)(auth.RequireSession(Handler{Pool: pool}))
	read := func(token string, want int) summary {
		t.Helper()
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/visit-summary?from=2026-03-01&to=2026-03-31&pressure=true", nil)
		if token != "" {
			req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != want || strings.Contains(w.Body.String(), "excluded") {
			t.Fatalf("status %d: %s", w.Code, w.Body.String())
		}
		var data summary
		if want == http.StatusOK {
			if w.Header().Get("Cache-Control") != "private, no-store" {
				t.Fatal("cacheable response")
			}
			if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil {
				t.Fatal(err)
			}
		}
		return data
	}
	read("", http.StatusUnauthorized)
	read(pat, http.StatusForbidden)
	empty := read("synthetic", http.StatusOK)
	if empty.Results == nil || empty.Events == nil || empty.Orders == nil || empty.Pressure == nil || empty.Pressure.Count != 0 || empty.Pressure.PeriodDays != 31 {
		t.Fatalf("empty summary: %+v", empty)
	}
	exec(`
 INSERT INTO examinations(owner_id,title,exam_date,notes) VALUES (1,'synthetic','2026-03-01','excluded'),(1,'synthetic','2026-02-28',null);
 INSERT INTO examination_results(owner_id,examination_id,test_key,name,value_numeric,reference_max) VALUES
 (1,1,'z','Żelazo',0,12.5),(1,1,'empty','excluded',null,null),(1,2,'z','excluded',10,null);
 INSERT INTO result_definitions(owner_id,test_key,name,reference_max) VALUES (1,'z','Żelazo',99);
 UPDATE examination_results SET definition_id=1,source_page=2,source_sha256=repeat('a',64),
 source_exam_date='2026-03-01',source_reference='<12,5' WHERE examination_id=1 AND test_key='z';
 INSERT INTO blood_pressure_entries(owner_id,observed_at,timezone,local_day,session_id,systolic,diastolic)
 VALUES (1,'2026-03-31 16:00Z','UTC','2026-03-31','',123,82);
 INSERT INTO test_orders(owner_id,test_keys,status,notes) VALUES (1,'{z}','requested','excluded'),(1,'{excluded}','completed',null);
 INSERT INTO treatment_events(id,revision,user_id,name,kind,effective_on,instructions) VALUES
 (1,1,1,'excluded','start','2026-03-01','old'),(1,2,1,'synthetic','change','2026-03-31','new'),
 (2,1,1,'excluded','stop','2026-03-20','old'),(2,2,1,'excluded','stop','2026-04-01','corrected');`)
	data := read("synthetic", http.StatusOK)
	if len(data.Results) != 1 || data.Results[0]["reference_max"] != 12.5 || data.Results[0]["value_numeric"] != 0.0 ||
		data.Results[0]["source_reference"] != "<12,5" || data.Results[0]["source_hash"] != "aaaaaaaaaa" ||
		data.Pressure == nil || data.Pressure.Count != 1 || data.Pressure.Days != 1 ||
		len(data.Events) != 1 || data.Events[0].Revision != 2 || len(data.Orders) != 1 || data.Orders[0].Requirements[0][0] != "z" {
		t.Fatalf("summary: %+v", data)
	}
	exec("UPDATE users SET is_admin=false")
	read("synthetic", http.StatusOK)
	exec("UPDATE users SET is_admin=true; INSERT INTO users(username,password_hash) VALUES ('second','synthetic')")
	read("synthetic", http.StatusOK)
}
