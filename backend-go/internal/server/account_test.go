package server

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/db"
	"github.com/Automaat/doctorine/backend-go/internal/testorders"
)

func accountDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DOCTORINE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	ctx := t.Context()
	admin, err := db.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	name := fmt.Sprintf("account_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE "+name); err != nil {
			t.Error(err)
		}
	})
	cfg := admin.Config()
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func seedAccounts(t *testing.T, pool *pgxpool.Pool, dir string) {
	t.Helper()
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
 INSERT INTO users (username,password_hash,is_admin) VALUES ('alice','never-export',true),('bravo','secret',false);
 INSERT INTO documents(owner_id,title,original_filename,storage_name,content_type,size_bytes,sha256_hex)
 SELECT id,username,'file.pdf',username,'application/pdf',5,repeat('a',64) FROM users;
 INSERT INTO examinations(owner_id,title,exam_date)
 SELECT id,username,'2026-01-01'::date+id FROM users;
 INSERT INTO examination_results(owner_id,examination_id,test_key,name,value_numeric,source_document_id,source_sha256,source_exam_date,source_page)
 SELECT id,id,'same',username,100+id,id,repeat('a',64),'2026-01-01',1 FROM users;
 INSERT INTO test_orders(owner_id,test_keys,request_key,reason) SELECT id,ARRAY['same'],'shared',username FROM users;
 INSERT INTO illnesses(owner_id,title) SELECT id,username FROM users;
 INSERT INTO supplements(owner_id,name,value_text,frequency) SELECT id,username,'1','daily' FROM users;
 INSERT INTO treatment_events(user_id,name,kind,instructions,document_id) SELECT id,username,'start','test',id FROM users;
 INSERT INTO telegram_preferences(user_id,chat_id) SELECT id,id FROM users;
 INSERT INTO measurement_sources(owner_id,source_id,profile,priority) SELECT id,'garmin-personal',username,10 FROM users;
 INSERT INTO garmin_context(owner_id,source_id,profile,group_id,revision,day,kind,started_at,ended_at,
     start_offset_minutes,start_provenance,end_provenance)
 SELECT id,'garmin-personal',username,'group',1,'2026-01-02','sleep','2026-01-01T22:00Z','2026-01-02T06:00Z',
     345,'device','unknown' FROM users;
 INSERT INTO health_export_connections(owner_id,token_hash,expires_at,metrics,timezone)
 SELECT id,'private-'||username,now(),ARRAY['steps'],'UTC' FROM users;`)
	if err != nil {
		t.Fatal(err)
	}
	store := auth.NewStore(pool)
	for id, name := range map[int]string{1: "alice", 2: "bravo"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := store.CreateSession(ctx, id, auth.HashSessionToken(name), time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		if _, err := store.CreatePersonalToken(ctx, id, auth.HashSessionToken(auth.PersonalTokenPrefix+name), "test", auth.ScopeFull, nil); err != nil {
			t.Fatal(err)
		}
	}
}

func checkArchive(t *testing.T, data []byte, owner, other string) string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	foundContext := false
	var samples string
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), other) || strings.Contains(string(b), "never-export") || strings.Contains(string(b), "private-") {
			t.Fatal("unscoped export", f.Name)
		}
		if strings.HasPrefix(f.Name, "files/") && string(b) == owner {
			found = true
		}
		if f.Name == "garmin_context.jsonl" && strings.Contains(string(b), owner) && strings.Contains(string(b), "345") {
			foundContext = true
		}
		if f.Name == "measurement_samples.jsonl" {
			samples = string(b)
		}
	}
	if !foundContext {
		t.Fatal("missing Garmin context")
	}
	if !found {
		t.Fatal("missing original")
	}
	return samples
}

func TestAccountBoundaries(t *testing.T) {
	pool := accountDB(t)
	dir := t.TempDir()
	seedAccounts(t, pool, dir)
	if _, err := pool.Exec(t.Context(), `
INSERT INTO measurement_samples(owner_id,source_id,profile,sample_id,revision,metric,definition,unit,value,
     observed_at,timezone,local_day,quality,room_id,group_id)
 SELECT id,'garmin-personal',username,'daily-stress_time',1,'stress_time','daily_total','min',0,
     '2026-01-02T00:00Z','UTC','2026-01-02','reported','','daily' FROM users;`); err != nil {
		t.Fatal(err)
	}
	handler, _ := New(Config{UploadDir: dir}, nil, Deps{Pool: pool})
	call := func(who, method, path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), method, "/api/"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+who)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != want || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatalf("%s %s: %d", method, path, w.Code)
		}
		return w.Body.String()
	}
	for _, path := range []string{"overview", "documents", "examinations", "illnesses", "supplements", "test-orders", "test-orders/history", "weekly/plan", "results/latest", "treatment-events", "visit-summary?from=2026-01-01&to=2026-02-01"} {
		if strings.Contains(call("alice", "GET", path, "", 200), "bravo") || strings.Contains(call("bravo", "GET", path, "", 200), "alice") {
			t.Fatal(path)
		}
	}
	const contextPath = "measurements/garmin-context?from=2026-01-02&to=2026-02-01&owner_id=2"
	call("", "GET", contextPath, "", 401)
	call("alice", "GET", "measurements/garmin-context?from=2026-01-02&to=2026-02-02", "", 400)
	if got := call("alice", "GET", contextPath, "", 200); !strings.Contains(got, `"profile":"alice"`) ||
		strings.Contains(got, "bravo") || !strings.Contains(got, `"start_offset_minutes":345`) ||
		!strings.Contains(got, `"end_offset_minutes":null`) {
		t.Fatal(got)
	}
	call("alice", "GET", "documents/2/download", "", 404)
	call("alice", "DELETE", "documents/2", "", 404)
	call("alice", "DELETE", "examinations/2", "", 404)
	call("alice", "DELETE", "test-orders/2", "", 404)
	for _, path := range []string{"treatment-events", "treatment-events/1/corrections"} {
		fields := `{"name":"test","kind":"start","instructions":"test","effective_on":null,`
		if strings.HasSuffix(path, "/corrections") {
			fields += `"revision":1,`
		}
		for _, id := range []string{"2", "2147483647"} {
			body := fields + `"document_id":` + id + "}"
			if got := call("alice", "POST", path, body, 422); strings.TrimSpace(got) != `{"detail":"Document not found"}` {
				t.Fatalf("%s: %s", path, got)
			}
		}
	}
	var events int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM treatment_events").Scan(&events); err != nil || events != 2 {
		t.Fatalf("unexpected treatment history: %d, %v", events, err)
	}
	call("alice", "POST", "documents/2/confirm", `{"exam_date":"2026-01-03","sha256_hex":"`+strings.Repeat("a", 64)+`","results":[{"test_key":"x","name":"x","value":"1","page":1,"confirmed":true}]}`, 422)
	if _, err := pool.Exec(t.Context(), "UPDATE treatment_events SET document_id=2 WHERE user_id=1"); err == nil {
		t.Fatal("cross-account document link")
	}
	if _, err := pool.Exec(t.Context(), "UPDATE examination_results SET source_document_id=2 WHERE owner_id=1"); err == nil {
		t.Fatal("foreign citation")
	}
	query := `{"question":"latest","test_key":"same"}`
	if got := call("alice", "POST", "history/query", query, 200); !strings.Contains(got, `"document_id":1`) || strings.Contains(got, "102") {
		t.Fatal(got)
	}
	pat := auth.PersonalTokenPrefix + "alice"
	call(pat, "GET", "account/export", "", 403)
	call("alice", "DELETE", "account", `{"id":2,"confirm":"DELETE bravo"}`, 400)
	erase := `{"id":1,"confirm":"DELETE alice"}`
	call(pat, "DELETE", "account", erase, 403)
	if samples := checkArchive(t, []byte(call("alice", "GET", "account/export", "", 200)), "alice", "bravo"); !strings.Contains(samples, "stress_time") {
		t.Fatal("missing extended Garmin readings")
	}
	call("alice", "DELETE", "account", erase, 204)
	call("alice", "GET", "auth/me", "", 401)
	call(pat, "GET", "overview", "", 401)
	if _, err := os.Stat(filepath.Join(dir, "alice")); !os.IsNotExist(err) {
		t.Fatal("upload retained")
	}
	if err := auth.NewStore(pool).UpsertAdmin(t.Context(), "alice", "test"); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"users", "sessions", "personal_access_tokens", "treatment_events", "telegram_preferences", "test_order_history", "measurement_sources", "measurement_samples", "garmin_context", "health_export_connections", "examination_results"} {
		var n int
		if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM "+table).Scan(&n); err != nil || n != 1 {
			t.Fatal(table, n, err)
		}
	}
	if samples := checkArchive(t, []byte(call("bravo", "GET", "account/export", "", 200)), "bravo", "alice"); !strings.Contains(samples, "stress_time") {
		t.Fatal("missing extended Garmin readings")
	}
	if got := call("bravo", "POST", "history/query", query, 200); !strings.Contains(got, `"document_id":2`) {
		t.Fatal(got)
	}
}

func blockedSession(t *testing.T, ctx context.Context, pool *pgxpool.Pool, blocker uint32) uint32 {
	t.Helper()
	for {
		var pid uint32
		err := pool.QueryRow(ctx, `SELECT COALESCE(max(pid),0) FROM pg_stat_activity
			WHERE datname=current_database() AND $1::int=ANY(pg_blocking_pids(pid))`, blocker).Scan(&pid)
		if err != nil {
			t.Fatalf("waiting for session blocked by %d: %v", blocker, err)
		}
		if pid != 0 {
			return pid
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestAccountDeletionDuringRecurringCompletion(t *testing.T) {
	for _, mode := range []string{"automatic", "manual"} {
		t.Run(mode, func(t *testing.T) {
			pool := accountDB(t)
			dir := t.TempDir()
			seedAccounts(t, pool, dir)
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			if _, err := pool.Exec(ctx, `UPDATE test_orders SET cadence_months=6,
				requested_on='2026-01-01', requirements='[["same"]]' WHERE id=1`); err != nil {
				t.Fatal(err)
			}
			// Pause the audit trigger after locking the order, before inserting its successor.
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(context.Background())
			if _, err := tx.Exec(ctx, "LOCK TABLE test_order_history IN SHARE MODE"); err != nil {
				t.Fatal(err)
			}
			store := testorders.NewStore(pool)
			completed := make(chan error, 1)
			go func() {
				ctx := auth.WithUser(ctx, &auth.User{ID: 1})
				if mode == "automatic" {
					_, err := store.CompleteMatching(ctx, 1, []string{"same"})
					completed <- err
					return
				}
				status := testorders.StatusCompleted
				_, err := store.Update(ctx, 1, testorders.UpdateParams{Status: &status})
				completed <- err
			}()
			pid := blockedSession(t, ctx, pool, tx.Conn().PgConn().PID())
			handler, _ := New(Config{UploadDir: dir}, nil, Deps{Pool: pool})
			req := httptest.NewRequestWithContext(ctx, http.MethodDelete, "/api/account",
				strings.NewReader(`{"id":1,"confirm":"DELETE alice"}`))
			req.Header.Set("Authorization", "Bearer alice")
			req.Header.Set("Content-Type", "application/json")
			deleted := make(chan int, 1)
			go func() {
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, req)
				deleted <- w.Code
			}()
			blockedSession(t, ctx, pool, pid)
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			if err, code := <-completed, <-deleted; err != nil || code != http.StatusNoContent {
				t.Fatalf("completion: %v, deletion: %d", err, code)
			}
			var remaining int
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM test_orders WHERE owner_id=1").Scan(&remaining); err != nil || remaining != 0 {
				t.Fatalf("remaining orders: %d, %v", remaining, err)
			}
		})
	}
}

func TestAccountChangeDuringWebhook(t *testing.T) {
	pool := accountDB(t)
	dir := t.TempDir()
	seedAccounts(t, pool, dir)
	sent := make(chan string, 2)
	release := make(chan struct{})
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent <- string(b)
		<-release
	}))
	defer receiver.Close()
	defer close(release)
	handler, _ := New(Config{UploadDir: dir, WebhookURL: receiver.URL, WebhookOwner: 1}, nil, Deps{Pool: pool})
	for _, who := range []string{"bravo", "alice"} {
		body := `{"title":"test","exam_date":"2026-01-02","results":[{"name":"test","test_key":"` + who + `","value_numeric":1}]}`
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/examinations", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+who)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusCreated {
			t.Fatal(w.Body.String())
		}
	}
	select {
	case got := <-sent:
		if !strings.Contains(got, "alice") || strings.Contains(got, "bravo") {
			t.Fatal(got)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("no delivery")
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO users(username,password_hash) VALUES ('third','fake')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `SELECT id FROM examinations WHERE owner_id=1 FOR UPDATE NOWAIT`); err == nil {
		t.Fatal("delivery did not serialize with deletion")
	}
}

func TestPrivateSeedAndConcurrentAccount(t *testing.T) {
	pool := accountDB(t)
	ctx := t.Context()
	users := auth.NewStore(pool)
	if err := users.UpsertAdmin(ctx, "first", "fake"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := db.SeedDemoData(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	if err := users.CreateSession(ctx, 1, auth.HashSessionToken("first"), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	handler, _ := New(Config{UploadDir: t.TempDir()}, nil, Deps{Pool: pool})
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/account/export", http.NoBody)
	req.Header.Set("Authorization", "Bearer first")
	w := &duringExport{ResponseRecorder: httptest.NewRecorder(), onWrite: func() {
		if _, err := pool.Exec(ctx, `INSERT INTO users (username,password_hash) VALUES ('newcomer','fake');
            INSERT INTO illnesses (title,owner_id) VALUES ('newcomer',2)`); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, "SELECT id FROM users WHERE id=1 FOR UPDATE NOWAIT"); err == nil {
			t.Fatal("owner not locked during export")
		}
	}}
	handler.ServeHTTP(w, req)
	if w.Code != 200 || w.onWrite != nil {
		t.Fatal("export failed", w.Code)
	}
	if err := db.SeedDemoData(ctx, pool); err == nil {
		t.Fatal("ambiguous seed")
	}
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open("illnesses.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil || len(data) == 0 || bytes.Contains(data, []byte("newcomer")) {
		t.Fatal("inconsistent export", err)
	}
}

type duringExport struct {
	*httptest.ResponseRecorder
	onWrite func()
}

func (w *duringExport) Write(p []byte) (int, error) {
	if w.onWrite != nil {
		w.onWrite()
		w.onWrite = nil
	}
	return w.ResponseRecorder.Write(p)
}
