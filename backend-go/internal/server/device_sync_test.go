package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
)

const (
	grantClient = `{"account_id":1,"scopes":{"journal":1,"calendar":1}}`
	event       = `{"source":"device","client_id":"01234567-89ab-4cde-8012-3456789abcde","revision":1,"kind":"check_in","observed_at":"2026-01-02T00:05:00+02:00","scores":{"energy":4}}`
	total       = `{"family":"calendar","day":"2026-01-02","offset_minutes":120,"revision":1,"coverage":"partial","values":{"busy_seconds":3600,"meetings":1}}`
	firstBatch  = `{"account_id":1,"cursor":0,"entries":[` + event + `],"aggregates":[` + total + `]}`
	daily       = `sync/aggregates?family=calendar&from=2026-01-02&to=2026-01-02`
)

type syncFixture struct {
	pool *pgxpool.Pool
	dir  string
	logs bytes.Buffer
	h    http.Handler
}

func newSyncFixture(t *testing.T) *syncFixture {
	t.Helper()
	f := &syncFixture{pool: accountDB(t), dir: t.TempDir()}
	seedAccounts(t, f.pool, f.dir)
	f.restart()
	return f
}

func (f *syncFixture) restart() {
	f.pool.Reset()
	f.h, _ = New(Config{UploadDir: f.dir}, slog.New(slog.NewJSONHandler(&f.logs, nil)), Deps{Pool: f.pool})
}

func (f *syncFixture) request(ctx context.Context, who, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(ctx, method, "/api/"+path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+who)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	return w
}

func (f *syncFixture) call(t *testing.T, who, method, path, body string, want int) string {
	t.Helper()
	w := f.request(t.Context(), who, method, path, body)
	if w.Code != want || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("%s %s: got %d want %d", method, path, w.Code, want)
	}
	if want >= 400 && strings.ContainsAny(w.Body.String(), "0123456789") {
		t.Fatal("unexpected data in error response")
	}
	return w.Body.String()
}

func (f *syncFixture) enroll(t *testing.T, body string) string {
	t.Helper()
	var reply struct {
		Token string `json:"token"`
	}
	raw := f.call(t, "alice", "POST", "sync/clients", body, 200)
	if json.Unmarshal([]byte(raw), &reply) != nil || !strings.HasPrefix(reply.Token, "dsync_") {
		t.Fatal("missing device key")
	}
	return reply.Token
}

func (f *syncFixture) consent(t *testing.T) {
	t.Helper()
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"doctorine","purpose":"journal","revision":1,"granted":true}`, 200)
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"device","purpose":"calendar","revision":1,"granted":true}`, 200)
}

func TestSyncPermissions(t *testing.T) {
	f := newSyncFixture(t)
	f.call(t, "alice", "POST", "sync/clients", grantClient, 403)
	f.consent(t)
	f.call(t, "bravo", "POST", "sync/clients", grantClient, 400)
	f.call(t, "alice", "POST", "sync/clients", `{"account_id":1,"scopes":{"unknown":1}}`, 403)
	f.call(t, "alice", "POST", "sync/clients", `{"account_id":1,"scopes":{"journal":2}}`, 403)
	pat := auth.PersonalTokenPrefix + "alice"
	read := auth.PersonalTokenPrefix + "read"
	if _, err := auth.NewStore(f.pool).CreatePersonalToken(t.Context(), 1, auth.HashSessionToken(read), "sync-test", auth.ScopeRead, nil); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{read, pat} {
		f.call(t, key, "POST", "sync/clients", grantClient, 403)
		f.call(t, key, "GET", "sync/clients", "", 403)
		f.call(t, key, "GET", daily, "", 403)
		f.call(t, key, "POST", "sync/v1", firstBatch, 401)
	}
	token := f.enroll(t, `{"account_id":1,"scopes":{"journal":1}}`)
	f.call(t, token, "GET", "sync/clients", "", 401)
	f.call(t, token, "GET", daily, "", 401)
	f.call(t, token, "POST", "journal", `{"account_id":1,"entry":`+event+`}`, 401)
	f.call(t, "alice", "POST", "sync/v1", firstBatch, 401)
	f.call(t, token, "POST", "sync/v1", strings.Replace(firstBatch, `"account_id":1`, `"account_id":2`, 1), 401)
	f.call(t, token, "POST", "sync/v1", firstBatch, 403)
	f.call(t, "bravo", "POST", "sync/clients/revoke", `{"account_id":2,"id":1}`, 403)
	f.call(t, "alice", "POST", "sync/clients/revoke", `{"account_id":1,"id":1}`, 200)
	f.call(t, token, "POST", "sync/v1", firstBatch, 401)
	expired := f.enroll(t, grantClient)
	if _, err := f.pool.Exec(t.Context(), "UPDATE sync_clients SET expires_at=now()"); err != nil {
		t.Fatal(err)
	}
	f.call(t, expired, "POST", "sync/v1", firstBatch, 401)
	var empty bool
	if err := f.pool.QueryRow(t.Context(), `SELECT NOT EXISTS(SELECT FROM journal_entries)
 AND NOT EXISTS(SELECT FROM sync_aggregates) AND NOT EXISTS(SELECT FROM sync_clients WHERE cursor<>0)`).Scan(&empty); err != nil || !empty {
		t.Fatal("unauthorized batch changed state", err)
	}
}

func (f *syncFixture) verifyCommitted(t *testing.T, wantCursor, wantEvents, wantDays int) {
	t.Helper()
	var cursor, events, days int
	err := f.pool.QueryRow(t.Context(), `SELECT cursor,
 (SELECT count(*) FROM journal_entries WHERE owner_id=1),
 (SELECT count(*) FROM sync_aggregates WHERE owner_id=1)
 FROM sync_clients WHERE owner_id=1 AND id=1`).Scan(&cursor, &events, &days)
	if err != nil || cursor != wantCursor || events != wantEvents || days != wantDays {
		t.Fatalf("cursor %d, journal revisions %d, daily revisions %d, error %v", cursor, events, days, err)
	}
}

func TestSyncDisconnectedQueue(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	token := f.enroll(t, grantClient)
	f.call(t, token, "POST", "sync/v1", firstBatch, 200)
	// This new offline batch has never reached the server.
	queued := strings.NewReplacer(`"cursor":0`, `"cursor":1`, "01234567", "11234567", "2026-01-02", "2026-01-03").Replace(firstBatch)
	f.call(t, "alice", "POST", "sync/clients/revoke", `{"account_id":1,"id":1}`, 200)
	for range 2 {
		f.call(t, token, "POST", "sync/v1", queued, 401)
		f.call(t, token, "POST", "sync/v1", firstBatch, 401)
		f.verifyCommitted(t, 1, 1, 1)
		f.restart()
	}
}

func TestSyncPurposeChangeWithPendingBatch(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	token := f.enroll(t, grantClient)
	f.call(t, token, "POST", "sync/v1", firstBatch, 200)
	nextEvent := strings.Replace(event, "01234567", "11234567", 1)
	journalOnly := `{"account_id":1,"cursor":1,"entries":[` + nextEvent + `]`
	mixed := journalOnly + `,"aggregates":[` + strings.Replace(total, "2026-01-02", "2026-01-03", 1) + `]}`
	for _, change := range []string{
		`{"account_id":1,"source":"device","purpose":"calendar","revision":2,"granted":false}`,
		`{"account_id":1,"source":"device","purpose":"calendar","revision":3,"granted":true}`,
	} {
		f.call(t, "alice", "POST", "consents", change, 200)
		for range 2 {
			f.call(t, token, "POST", "sync/v1", mixed, 403)
			f.call(t, token, "POST", "sync/v1", firstBatch, 403)
			f.verifyCommitted(t, 1, 1, 1)
			f.restart()
		}
	}
	f.call(t, token, "POST", "sync/v1", journalOnly+"}", 200)
	f.verifyCommitted(t, 2, 2, 1)
}

func TestSyncRetryAndAccountLifecycle(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	token := f.enroll(t, grantClient)
	// Lose the response after commit. Only the original request survives on the client.
	if f.request(t.Context(), token, "POST", "sync/v1", firstBatch).Code != 200 {
		t.Fatal("initial write failed")
	}
	f.verifyCommitted(t, 1, 1, 1)
	f.restart()
	result := f.call(t, token, "POST", "sync/v1", firstBatch, 200)
	if strings.TrimSpace(result) != `{"cursor":1}` {
		t.Fatal("missing cursor")
	}
	f.restart()
	if f.call(t, token, "POST", "sync/v1", firstBatch, 200) != result {
		t.Fatal("restart changed receipt")
	}
	f.verifyCommitted(t, 1, 1, 1)
	f.call(t, token, "POST", "sync/v1", strings.Replace(firstBatch, "3600", "3601", 1), 409)
	f.call(t, token, "POST", "sync/v1", strings.Replace(firstBatch, `"cursor":0`, `"cursor":2`, 1), 409)
	correction := strings.NewReplacer(`"cursor":0`, `"cursor":1`, `"revision":1`, `"revision":2`, "3600", "7200").Replace(firstBatch)
	f.call(t, token, "POST", "sync/v1", correction, 200)
	f.verifyCommitted(t, 2, 2, 2)
	f.call(t, token, "POST", "sync/v1", firstBatch, 409)
	f.call(t, token, "POST", "sync/v1", strings.Replace(firstBatch, `"cursor":0`, `"cursor":2`, 1), 409)
	if body := f.call(t, "alice", "GET", daily, "", 200); !strings.Contains(body, "7200") || strings.Contains(body, "3600") {
		t.Fatal("incorrect daily total")
	}
	if body := f.call(t, "alice", "GET", daily+"&account_id=1", "", 200); !strings.Contains(body, "7200") {
		t.Fatal("account-bound read lost the owner's daily total")
	}
	f.call(t, "bravo", "GET", daily+"&account_id=1", "", 409)
	if body := f.call(t, "bravo", "GET", daily, "", 200); strings.TrimSpace(body) != "[]" {
		t.Fatal("cross-account read")
	}
	if body := f.call(t, "bravo", "GET", "sync/clients", "", 200); strings.TrimSpace(body) != "[]" {
		t.Fatal("cross-account client list")
	}
	list := f.call(t, "alice", "GET", "sync/clients", "", 200)
	if strings.Contains(list, "token") || strings.Contains(list, `"last_sync":null`) || !strings.Contains(list, `"cursor":2`) {
		t.Fatal("incorrect client list")
	}
	for _, private := range []string{token, auth.HashSessionToken(token), "01234567-89ab", "busy_seconds"} {
		if strings.Contains(f.logs.String(), private) {
			t.Fatal("private sync data in logs")
		}
	}
	data := f.call(t, "alice", "GET", "account/export", "", 200)
	checkArchive(t, []byte(data), "alice", "bravo")
	checkSyncArchive(t, data, token)
	f.call(t, "alice", "DELETE", "account", `{"id":1,"confirm":"DELETE alice"}`, 204)
	f.call(t, token, "POST", "sync/v1", firstBatch, 401)
	var clean bool
	err := f.pool.QueryRow(t.Context(), `SELECT NOT EXISTS(SELECT FROM sync_clients)
 AND NOT EXISTS(SELECT FROM journal_entries) AND NOT EXISTS(SELECT FROM sync_aggregates)`).Scan(&clean)
	if err != nil || !clean {
		t.Fatal("incomplete erasure", err)
	}
}

func checkSyncArchive(t *testing.T, data, token string) {
	t.Helper()
	z, err := zip.NewReader(strings.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for file, field := range map[string]string{"sync_clients": "calendar", "journal_entries": "01234567-89ab", "sync_aggregates": "busy_seconds"} {
		reader, err := z.Open(file + ".jsonl")
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(reader)
		reader.Close()
		if err != nil || !bytes.Contains(raw, []byte(field)) || bytes.Count(raw, []byte("\n")) != map[string]int{"sync_clients": 1, "journal_entries": 2, "sync_aggregates": 2}[file] {
			t.Fatal("incorrect archive", file, err)
		}
		for _, excluded := range []string{token, auth.HashSessionToken(token), "last_batch", "token_hash"} {
			if bytes.Contains(raw, []byte(excluded)) {
				t.Fatal("credential material in export")
			}
		}
	}
}

func TestSyncSimultaneousUploads(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	first, second := f.enroll(t, grantClient), f.enroll(t, grantClient)
	result := make(chan int, 2)
	ctx := t.Context()
	for _, token := range []string{first, second} {
		go func() { result <- f.request(ctx, token, "POST", "sync/v1", firstBatch).Code }()
	}
	codes := []int{<-result, <-result}
	slices.Sort(codes)
	if !slices.Equal(codes, []int{200, 409}) {
		t.Fatal("mixed upload race", codes)
	}
	var writer int
	if err := f.pool.QueryRow(ctx, `SELECT sync_client_id FROM journal_entries`).Scan(&writer); err != nil {
		t.Fatal(err)
	}
	winner, other := first, second
	if writer == 2 {
		winner, other = other, winner
	}
	// A different journal ID succeeds first inside the transaction. The conflicting
	// aggregate must roll the entire batch back, including that entry.
	mixed := strings.Replace(firstBatch, "01234567", "11234567", 1)
	f.call(t, other, "POST", "sync/v1", mixed, 409)
	f.call(t, other, "POST", "sync/v1", strings.Replace(firstBatch, `"revision":1`, `"revision":2`, 1), 409)
	f.call(t, other, "POST", "sync/v1", strings.Replace(mixed, `"revision":1,"coverage"`, `"revision":2,"coverage"`, 1), 409)
	for range 2 {
		go func() { result <- f.request(ctx, winner, "POST", "sync/v1", firstBatch).Code }()
	}
	for range 2 {
		if code := <-result; code != 200 {
			t.Fatal("duplicate upload", code)
		}
	}
	var ok bool
	err := f.pool.QueryRow(ctx, `SELECT (SELECT count(*)=1 FROM journal_entries)
 AND (SELECT count(*)=1 FROM sync_aggregates) AND (SELECT sum(cursor)=1 FROM sync_clients)`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("non-atomic retry or conflict", err)
	}
}

func TestSyncOwnerRecovery(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	key := f.enroll(t, grantClient)
	f.call(t, key, "POST", "sync/v1", firstBatch, 200)
	f.call(t, "alice", "POST", "sync/clients/revoke", `{"account_id":1,"id":1}`, 200)
	fresh := f.enroll(t, grantClient)
	nextEvent := strings.NewReplacer(`"revision":1`, `"revision":2`, `"energy":4`, `"energy":3`).Replace(event)
	nextTotal := strings.NewReplacer(`"revision":1`, `"revision":2`, "3600", "600").Replace(total)
	editEvent := `{"account_id":1,"entry":` + nextEvent + `}`
	editTotal := `{"account_id":1,"aggregate":` + nextTotal + `}`
	f.call(t, fresh, "POST", "sync/v1", `{"account_id":1,"cursor":0,"entries":[`+nextEvent+`]}`, 409)
	f.call(t, fresh, "POST", "sync/v1", `{"account_id":1,"cursor":0,"aggregates":[`+nextTotal+`]}`, 409)
	f.call(t, fresh, "POST", "sync/aggregates", editTotal, 401)
	f.call(t, auth.PersonalTokenPrefix+"alice", "POST", "sync/aggregates", editTotal, 403)
	f.call(t, "bravo", "POST", "consents", `{"account_id":2,"source":"device","purpose":"calendar","revision":1,"granted":true}`, 200)
	f.call(t, "bravo", "POST", "sync/aggregates", strings.Replace(editTotal, `"account_id":1`, `"account_id":2`, 1), 409)
	f.call(t, "alice", "POST", "sync/aggregates", strings.Replace(editTotal, "2026-01-02", "2026-01-03", 1), 409)
	for range 2 {
		f.call(t, "alice", "POST", "sync/aggregates", editTotal, 200)
		f.call(t, "alice", "POST", "journal", editEvent, 200)
	}
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"device","purpose":"calendar","revision":2,"granted":false}`, 200)
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"doctorine","purpose":"journal","revision":2,"granted":false}`, 200)
	f.call(t, "alice", "POST", "sync/aggregates", strings.Replace(editTotal, `"revision":2`, `"revision":3`, 1), 403)
	f.call(t, "alice", "POST", "journal", strings.Replace(editEvent, `"revision":2`, `"revision":3`, 1), 403)
	for range 2 {
		f.call(t, "alice", "POST", "sync/aggregates", `{"account_id":1,"aggregate":{"family":"calendar","day":"2026-01-02","revision":3,"withdrawn":true}}`, 200)
		f.call(t, "alice", "POST", "journal", `{"account_id":1,"entry":{"source":"device","client_id":"01234567-89ab-4cde-8012-3456789abcde","revision":3,"withdrawn":true}}`, 200)
	}
	if body := f.call(t, "alice", "GET", daily, "", 200); !strings.Contains(body, "withdrawn") || strings.Contains(body, "busy_seconds") {
		t.Fatal("withdrawal not current")
	}
	var ok bool
	err := f.pool.QueryRow(t.Context(), `SELECT count(*)=6 AND bool_and(sync_client_id=1 AND owner_edit=(revision>1)) FROM
 (SELECT sync_client_id,owner_edit,revision FROM journal_entries UNION ALL SELECT sync_client_id,owner_edit,revision FROM sync_aggregates) revisions`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("lost attribution or duplicate revision", err)
	}
}

func TestSyncOwnerRace(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	key := f.enroll(t, grantClient)
	f.call(t, key, "POST", "sync/v1", firstBatch, 200)
	next := strings.NewReplacer(`"cursor":0`, `"cursor":1`, `"revision":1`, `"revision":2`, "3600", "1800").Replace(firstBatch)
	correction := `{"account_id":1,"aggregate":` + strings.NewReplacer(`"revision":1`, `"revision":2`, "3600", "1200").Replace(total) + `}`
	result := make(chan int, 2)
	ctx := t.Context()
	go func() { result <- f.request(ctx, key, "POST", "sync/v1", next).Code }()
	go func() { result <- f.request(ctx, "alice", "POST", "sync/aggregates", correction).Code }()
	codes := []int{<-result, <-result}
	slices.Sort(codes)
	if !slices.Equal(codes, []int{200, 409}) {
		t.Fatal("same-revision owner race", codes)
	}
	var ownerWon bool
	if err := f.pool.QueryRow(ctx, `SELECT owner_edit FROM sync_aggregates WHERE revision=2`).Scan(&ownerWon); err != nil {
		t.Fatal(err)
	}
	last := firstBatch
	if !ownerWon {
		f.call(t, "alice", "POST", "sync/aggregates", correction, 409)
		correction = strings.Replace(correction, `"revision":2`, `"revision":3`, 1)
		last = next
	}
	f.call(t, "alice", "POST", "sync/aggregates", correction, 200)
	f.call(t, key, "POST", "sync/v1", last, 409)
	withdraw := `{"account_id":1,"aggregate":{"family":"calendar","day":"2026-01-02","revision":3,"withdrawn":true}}`
	if !ownerWon {
		withdraw = strings.Replace(withdraw, `"revision":3`, `"revision":4`, 1)
	}
	f.call(t, "alice", "POST", "sync/aggregates", withdraw, 200)
	f.call(t, key, "POST", "sync/v1", last, 409)
	f.call(t, "alice", "POST", "sync/aggregates", correction, 409)
	var valid bool
	err := f.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM journal_entries)=cursor
 AND (SELECT count(*) FROM sync_aggregates)=cursor+2 FROM sync_clients`).Scan(&valid)
	if err != nil || !valid {
		t.Fatal("stale upload mutated revisions", err)
	}
}

func TestSyncConsentChangeDuringUpload(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	token := f.enroll(t, grantClient)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE source_consents SET revision=2,granted=false WHERE owner_id=1 AND purpose='calendar'`); err != nil {
		t.Fatal(err)
	}
	result := make(chan int, 1)
	go func() { result <- f.request(ctx, token, "POST", "sync/v1", firstBatch).Code }()
	for {
		var waiting bool
		err := f.pool.QueryRow(ctx, `SELECT EXISTS(SELECT FROM pg_stat_activity WHERE datname=current_database()
 AND $1::bigint=ANY(pg_blocking_pids(pid)))`, int64(tx.Conn().PgConn().PID())).Scan(&waiting)
		if err != nil {
			t.Fatal("upload did not wait for consent", err)
		}
		if waiting {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if code := <-result; code != 403 {
		t.Fatal("consent changed mid-batch", code)
	}
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"device","purpose":"calendar","revision":3,"granted":true}`, 200)
	f.call(t, token, "POST", "sync/v1", firstBatch, 403)
	f.call(t, "alice", "POST", "sync/clients", grantClient, 403)
	fresh := f.enroll(t, strings.Replace(grantClient, `"calendar":1`, `"calendar":3`, 1))
	f.call(t, fresh, "POST", "sync/v1", firstBatch, 200)
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"doctorine","purpose":"journal","revision":2,"granted":false}`, 200)
	f.call(t, fresh, "POST", "sync/v1", firstBatch, 403)
	f.call(t, "alice", "POST", "journal", `{"account_id":1,"entry":{"source":"device","client_id":"01234567-89ab-4cde-8012-3456789abcde","revision":2,"withdrawn":true}}`, 200)
}
