package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/journal"
)

func TestJournalConsentLock(t *testing.T) {
	pool := accountDB(t)
	ctx := t.Context()
	seedAccounts(t, pool, t.TempDir())
	if _, err := pool.Exec(ctx, `INSERT INTO source_consents(owner_id,source,purpose,granted,revision)
 VALUES (1,'doctorine','journal',true,1),(1,'unknown','journal',true,1)`); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := journal.RequireConsent(ctx, tx, 1, "unknown", "journal"); !errors.Is(err, journal.ErrDenied) {
		t.Fatal("unknown source allowed", err)
	}
	if err := journal.RequireConsent(ctx, tx, 1, "doctorine", "journal"); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, "SELECT FROM source_consents WHERE owner_id=1 AND source='doctorine' FOR UPDATE NOWAIT")
	var locked *pgconn.PgError
	if !errors.As(err, &locked) || locked.Code != "55P03" {
		t.Fatal("grant was not locked through commit", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE source_consents SET granted=false WHERE owner_id=1"); err != nil {
		t.Fatal(err)
	}
}

func journalCaller(t *testing.T, h http.Handler) func(string, string, string, string, int) []byte {
	t.Helper()
	return func(who, method, path, body string, want int) []byte {
		t.Helper()
		r := httptest.NewRequestWithContext(t.Context(), method, "/api/"+path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+who)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatalf("%s %s: got %d want %d", method, path, w.Code, want)
		}
		return w.Body.Bytes()
	}
}

func TestJournalBoundaries(t *testing.T) {
	pool := accountDB(t)
	dir := t.TempDir()
	seedAccounts(t, pool, dir)
	var logs bytes.Buffer
	h, _ := New(Config{UploadDir: dir}, slog.New(slog.NewJSONHandler(&logs, nil)), Deps{Pool: pool})
	call := journalCaller(t, h)
	const grant = `{"account_id":1,"source":"doctorine","purpose":"journal","granted":true,"revision":1}`
	const entry = `{"account_id":1,"entry":{"source":"doctorine","client_id":"shared","revision":1,"observed_at":"2026-01-02T00:05:00+05:30","kind":"hobby","activity":"alice-only"}}`
	const day = "journal?from=2026-01-02&to=2026-01-02"
	const next = "journal?from=2026-01-03&to=2026-01-03"
	const private = `{"account_id":1,"entry":{"source":"doctorine","client_id":"score","revision":1,"observed_at":"2026-01-02T17:00:00Z","kind":"check_in","scores":{"libido":3,"mood":1}}}`
	pat := auth.PersonalTokenPrefix + "alice"
	call("", "GET", day, "", 401)
	call(pat, "GET", day, "", 403)
	call(pat, "POST", "consents", grant, 403)
	call("", "GET", "journal/telegram", "", 401)
	call(pat, "POST", "journal/telegram", `{"account_id":1,"action":"pair"}`, 403)
	call("alice", "POST", "journal/telegram", `{"account_id":1,"action":"pair"}`, 403)
	call(pat, "POST", "journal", entry, 403)
	call("bravo", "POST", "consents", grant, 400)
	call("bravo", "POST", "journal", entry, 400)
	call("alice", "POST", "consents", strings.Replace(grant, "journal", "unknown", 1), 400)
	if strings.Contains(string(call("alice", "GET", "consents", "", 200)), "true") {
		t.Fatal("implicit grant")
	}
	call("alice", "POST", "journal", entry, 403)
	call("alice", "POST", "consents", grant, 200)
	call("alice", "POST", "consents", grant, 200)
	call("alice", "POST", "journal", private, 403)
	call("alice", "POST", "consents", strings.Replace(grant, "journal", "sensitive", 1), 200)
	call("alice", "POST", "consents", strings.Replace(grant, "doctorine", "telegram", 1), 200)
	for _, body := range []string{private, entry, strings.Replace(private, "libido", "focus", 1)} {
		call("alice", "POST", "journal", strings.Replace(body, "doctorine", "telegram", 1), 400)
	}
	call("alice", "POST", "journal", strings.Replace(entry, `"activity"`, `"text"`, 1), 400)
	call("alice", "POST", "journal", private, 200)
	call("alice", "POST", "journal", entry, 200)
	call("alice", "POST", "journal", entry, 200)
	call("alice", "POST", "journal", strings.Replace(entry, "alice-only", "changed", 1), 409)
	call("alice", "POST", "journal", strings.Replace(entry, `"revision":1`, `"revision":3`, 1), 409)
	read := func(who, path string, n int) []journal.Entry {
		t.Helper()
		var rows []journal.Entry
		if err := json.Unmarshal(call(who, "GET", path, "", 200), &rows); err != nil || rows == nil || len(rows) != n {
			t.Fatalf("expected %d, got %d: %v", n, len(rows), err)
		}
		return rows
	}
	read("alice", day, 2)
	read("bravo", day+"&history=true", 0)
	other := strings.NewReplacer(`"account_id":1`, `"account_id":2`, "alice-only", "bravo-only")
	call("bravo", "POST", "journal", other.Replace(entry), 403)
	call("bravo", "POST", "consents", other.Replace(grant), 200)
	call("bravo", "POST", "journal", other.Replace(entry), 200)
	corrected := strings.NewReplacer(`"revision":1`, `"revision":2`, "01-02", "01-03").Replace(entry)
	call("alice", "POST", "journal", corrected, 200)
	call("alice", "POST", "journal", entry, 200)
	read("alice", day, 1)
	read("alice", day+"&history=true", 2)
	read("alice", next, 1)
	const supplementDay = "journal?from=2026-01-04&to=2026-01-04"
	const missed = `{"account_id":1,"entry":{"source":"doctorine","client_id":"dose","revision":1,"observed_at":"2026-01-04T10:00:00Z","kind":"supplement_missed"}}`
	taken := strings.NewReplacer(`"revision":1`, `"revision":2`, "supplement_missed", "supplement").Replace(missed)
	read("alice", supplementDay, 0)
	call("alice", "POST", "journal", strings.Replace(missed, "doctorine", "telegram", 1), 400)
	call("alice", "POST", "journal", strings.Replace(missed, `"kind"`, `"amount":1,"unit":"dose","kind"`, 1), 400)
	call("alice", "POST", "journal", strings.Replace(taken, `"kind"`, `"amount":0,"unit":"dose","kind"`, 1), 400)
	call("alice", "POST", "journal", missed, 200)
	call("alice", "POST", "journal", missed, 200)
	if read("alice", supplementDay, 1)[0].Kind != "supplement_missed" {
		t.Fatal("missed dose not preserved")
	}
	call("alice", "POST", "journal", taken, 200)
	call("alice", "POST", "journal", missed, 200)
	if read("alice", supplementDay, 1)[0].Kind != "supplement" {
		t.Fatal("replay overwrote confirmed dose")
	}
	const withdrawDose = `{"account_id":1,"entry":{"source":"doctorine","client_id":"dose","revision":3,"withdrawn":true}}`
	call("alice", "POST", "journal", withdrawDose, 200)
	call("alice", "POST", "journal", taken, 200)
	read("alice", supplementDay, 0)
	read("alice", supplementDay+"&history=true", 3)
	revoke := strings.NewReplacer("true", "false", `"revision":1`, `"revision":2`).Replace(grant)
	call("alice", "POST", "consents", revoke, 200)
	call("alice", "POST", "consents", grant, 409)
	call("alice", "POST", "journal", entry, 403)
	const undo = `{"account_id":1,"entry":{"source":"doctorine","client_id":"shared","revision":3,"withdrawn":true}}`
	call("alice", "POST", "journal", undo, 200)
	call("alice", "POST", "journal", undo, 200)
	read("alice", next, 0)
	read("alice", next+"&history=true", 2)
	if strings.Contains(logs.String(), "alice-only") || strings.Contains(logs.String(), "libido") {
		t.Fatal("private content in logs")
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO journal_telegram
 (owner_id,binding,status,prompt,message_id,expires_at,rated,next_update,retry_at,next_send,schedule,progress)
 VALUES(1,'binding','paired','private-prompt',42,now(),false,9,now(),now(),'{"morning":"08:15","evening":"20:30","weekly_link":true}','{"shortcut":{"nonce":"private-nonce"}}')`); err != nil {
		t.Fatal(err)
	}
	call("alice", "POST", "consents", `{"account_id":1,"source":"telegram","purpose":"reporting","revision":1,"granted":true,"history":"new"}`, 200)
	if _, err := pool.Exec(t.Context(), `INSERT INTO journal_entries(owner_id,source,client_id,revision,observed_at,local_day,withdrawn,payload,telegram_context,telegram_received_at,report_revision)
 VALUES(1,'telegram','export.energy',1,now(),current_date,false,'{"scores":{"energy":4}}','morning','2026-02-01T10:00:00Z',1)`); err != nil {
		t.Fatal(err)
	}
	data := call("alice", "GET", "account/export", "", 200)
	checkArchive(t, data, "alice", "bravo")
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"source_consents.jsonl": "sensitive", "journal_entries.jsonl": "alice-only", "journal_telegram.jsonl": "08:15"} {
		file, err := z.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(file)
		file.Close()
		if name == "journal_telegram.jsonl" && !strings.Contains(string(b), "weekly_link") {
			t.Fatal("missing weekly preference")
		}
		if name == "source_consents.jsonl" && (!strings.Contains(string(b), "reporting") || !strings.Contains(string(b), "new")) ||
			name == "journal_entries.jsonl" && (!strings.Contains(string(b), "morning") || !strings.Contains(string(b), "2026-02-01T10:00:00Z")) {
			t.Fatal("missing reporting fields", name)
		}
		if err != nil || !strings.Contains(string(b), want) || bytes.Contains(b, []byte("private-")) {
			t.Fatal("missing", name)
		}
	}
	call("alice", "DELETE", "account", `{"id":1,"confirm":"DELETE alice"}`, 204)
	var clean bool
	err = pool.QueryRow(t.Context(), `SELECT NOT EXISTS(SELECT FROM journal_entries WHERE owner_id=1)
 AND NOT EXISTS(SELECT FROM journal_telegram WHERE owner_id=1)
 AND NOT EXISTS(SELECT FROM source_consents WHERE owner_id=1)`).Scan(&clean)
	if err != nil || !clean || read("bravo", day, 1)[0].Activity != "bravo-only" {
		t.Fatal("incorrect erasure", err)
	}
}

func TestTelegramOwnerErasureRestart(t *testing.T) {
	pool := accountDB(t)
	dir := t.TempDir()
	seedAccounts(t, pool, dir)
	settings := map[string]string{
		"ENABLED": "true", "BOT_TOKEN": "71:synthetic", "CHAT_ID": "42", "USER_ID": "42", "OWNER_ID": "2", "TIMEZONE": "UTC",
	}
	restart := func(wantEnabled bool) http.Handler {
		t.Helper()
		bot, enabled, err := journal.LoadTelegram(func(key string) string { return settings[strings.TrimPrefix(key, "DOCTORINE_JOURNAL_TELEGRAM_")] })
		if err != nil || !enabled {
			t.Fatal("invalid configuration", err)
		}
		cfg := Config{UploadDir: dir, JournalTelegram: &bot}
		if err := cfg.ResolveJournalOwner(t.Context(), pool, slog.Default()); err != nil || (cfg.JournalTelegram != nil) != wantEnabled {
			t.Fatal("incorrect worker availability", err)
		}
		h, _ := New(cfg, slog.New(slog.DiscardHandler), Deps{Pool: pool})
		return h
	}
	h := restart(true)
	call := func(who, method, path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+who)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s: got %d want %d", path, w.Code, want)
		}
		return w.Body.String()
	}
	const route = "/api/journal/telegram"
	if !strings.Contains(call("bravo", "GET", route, "", 200), "disconnected") {
		t.Fatal("configured owner unavailable")
	}
	call("bravo", "DELETE", "/api/account", `{"id":2,"confirm":"DELETE bravo"}`, 204)
	h = restart(false)
	call("alice", "GET", "/health", "", 200)
	call("alice", "GET", "/api/auth/me", "", 200)
	if !strings.Contains(call("alice", "GET", route, "", 200), "unavailable") {
		t.Fatal("reassigned deleted owner's integration")
	}
	call("alice", "POST", route, `{"account_id":1,"action":"pair"}`, 403)
	call("bravo", "GET", route, "", 401)
}
