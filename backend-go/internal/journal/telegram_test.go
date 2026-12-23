package journal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/db"
)

func telegramSettings() map[string]string {
	return map[string]string{"ENABLED": "true", "BOT_TOKEN": "71:synthetic", "CHAT_ID": "42", "USER_ID": "42", "OWNER_ID": "1", "TIMEZONE": "UTC"}
}

func loadBot(values map[string]string) (Telegram, bool, error) {
	return LoadTelegram(func(key string) string { return values[strings.TrimPrefix(key, "DOCTORINE_JOURNAL_TELEGRAM_")] })
}

func TestTelegramConfig(t *testing.T) {
	if _, enabled, err := loadBot(nil); err != nil || enabled {
		t.Fatal("enabled by default")
	}
	for key := range telegramSettings() {
		values := telegramSettings()
		delete(values, key)
		if _, enabled, err := loadBot(values); enabled || (key != "ENABLED" && err == nil) {
			t.Errorf("accepted missing %s", key)
		}
	}
	for key, value := range map[string]string{"DOCTORINE_TELEGRAM_BOT_TOKEN": "71:different", "CHAT_ID": "-42", "USER_ID": "43", "OWNER_ID": "0", "TIMEZONE": "Local", "BOT_TOKEN": "71:bad/path"} {
		values := telegramSettings()
		values[key] = value
		if _, enabled, err := loadBot(values); enabled || !errors.Is(err, errConfig) {
			t.Errorf("accepted bad %s", key)
		}
	}
}

type fakeTelegram struct {
	t                  *testing.T
	queue              []string
	calls, sends, acks int
	lastOffset         int64
	buttons            [][]button
	block              func()
	fail               string
}

func (f *fakeTelegram) RoundTrip(req *http.Request) (*http.Response, error) {
	f.calls++
	data, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	req.Body.Close()
	if strings.Contains(string(data), "discard-me") {
		f.t.Fatal("relayed untrusted input")
	}
	method := strings.TrimPrefix(req.URL.Path, "/bot71:synthetic/")
	respond := func(code int, body string) (*http.Response, error) {
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	}
	if method == f.fail {
		return respond(429, `{"ok":false,"parameters":{"retry_after":33},"description":"discard-me"}`)
	}
	var result string
	switch method {
	case "getWebhookInfo":
		result = `{"url":""}`
		if f.fail == "hook" {
			result = `{"url":"configured"}`
		}
	case "getChat":
		result = `{"type":"private","id":42}`
		if f.fail == "group" {
			result = `{"type":"group","id":42}`
		}
	case "getUpdates":
		if f.fail == "consumer" {
			return respond(409, `{"ok":false}`)
		}
		var poll struct {
			Offset int64    `json:"offset"`
			Only   []string `json:"allowed_updates"`
		}
		if json.Unmarshal(data, &poll) != nil || len(poll.Only) != 1 || poll.Only[0] != "callback_query" {
			f.t.Fatal("unsafe subscription")
		}
		f.lastOffset = poll.Offset
		if f.block != nil {
			f.block()
		}
		result = "[]"
		// An offset confirms and permanently discards every earlier update.
		for len(f.queue) > 0 {
			var update telegramUpdate
			if err := json.Unmarshal([]byte(f.queue[0]), &update); err != nil {
				f.t.Fatal(err)
			}
			if update.ID >= poll.Offset {
				result = "[" + f.queue[0] + "]"
				break
			}
			f.queue = f.queue[1:]
		}
	case "sendMessage":
		var sent struct {
			Chat    int    `json:"chat_id"`
			Text    string `json:"text"`
			Protect bool   `json:"protect_content"`
			Markup  struct {
				Rows [][]button `json:"inline_keyboard"`
			} `json:"reply_markup"`
		}
		if json.Unmarshal(data, &sent) != nil || sent.Chat != 42 || !sent.Protect || (sent.Text != "Połączyć z Doctorine?" && sent.Text != "Energia · 1 (mało) – 5 (dużo)") {
			f.t.Fatal("unsafe prompt")
		}
		f.buttons = sent.Markup.Rows
		f.sends++
		result = f.message()
	case "answerCallbackQuery":
		f.acks++
		result = "true"
	default:
		f.t.Fatal("unexpected method")
	}
	return respond(200, `{"ok":true,"result":`+result+`}`)
}

func (f *fakeTelegram) message() string {
	return fmt.Sprintf(`{"message_id":%d,"date":%d,"chat":{"type":"private","id":42},"from":{"id":71,"is_bot":true},"text":"discard-me"}`, f.sends, time.Now().Unix())
}

func (f *fakeTelegram) callback(id int, data string) string {
	return fmt.Sprintf(`{"update_id":%d,"callback_query":{"id":"query-%d","data":%q,"from":{"id":42,"is_bot":false},"message":%s}}`, id, id, data, f.message())
}

func fakeBot(t *testing.T, f *fakeTelegram) *Telegram {
	t.Helper()
	bot, enabled, err := loadBot(telegramSettings())
	if !enabled || err != nil {
		t.Fatal("invalid fixture")
	}
	bot.client.Transport = f
	return &bot
}

func TestTelegramTransport(t *testing.T) {
	f := &fakeTelegram{t: t}
	b := fakeBot(t, f)
	for _, failure := range []string{"hook", "group", "consumer", "getChat", "sendMessage"} {
		f.fail = failure
		if err := b.issue(t.Context(), &telegramState{}, true, true); err == nil || strings.Contains(err.Error(), "discard-me") || f.sends != 0 {
			t.Errorf("unsafe failure: %s", failure)
		}
	}
	f.fail = ""
	if err := b.issue(t.Context(), &telegramState{}, false, true); err != nil {
		t.Fatal(err)
	}
	if len(f.buttons) != 2 || len(f.buttons[0]) != 5 || len(f.buttons[1]) != 1 || f.buttons[1][0].Text != "Cofnij ocenę" {
		t.Fatal("unexpected actions")
	}
	for i, b := range f.buttons[0] {
		if b.Text != strconv.Itoa(i+1) || !strings.HasSuffix(b.Data, ":"+b.Text) {
			t.Fatal("invalid score")
		}
	}
}

func telegramDB(t *testing.T) *pgxpool.Pool {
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
	name := fmt.Sprintf("journal_test_%d", time.Now().UnixNano())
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
	if _, err := pool.Exec(ctx, `INSERT INTO users(username,password_hash) VALUES ('first','fake'),('second','fake')`); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestTelegramJournal(t *testing.T) {
	ctx := t.Context()
	pool := telegramDB(t)
	f := &fakeTelegram{t: t}
	b := fakeBot(t, f)
	r := chi.NewRouter()
	Register(r, pool, b)
	post := func(owner int, path, body string, want int) {
		t.Helper()
		req := httptest.NewRequestWithContext(auth.WithUser(ctx, &auth.User{ID: owner}), http.MethodPost, "/api/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want || strings.Contains(w.Body.String(), "synthetic") {
			t.Fatalf("status %d, want %d", w.Code, want)
		}
	}
	const route = "journal/telegram"
	const pair = `{"account_id":1,"action":"pair"}`
	const menu = `{"account_id":1,"action":"menu"}`
	const disconnect = `{"account_id":1,"action":"disconnect"}`
	const grant = `{"account_id":1,"source":"telegram","purpose":"journal","granted":true,"revision":1}`
	poll := func(update string) {
		t.Helper()
		if update != "" {
			f.queue = append(f.queue, update)
		}
		// Recreate the consumer each time to exercise persistent progress.
		if err := fakeBot(t, f).poll(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	post(1, route, pair, 403)
	post(2, route, `{"account_id":2,"action":"pair"}`, 403)
	post(1, "consents", grant, 200)
	post(1, route, menu, 409)
	post(1, route, `{"account_id":1,"action":"pair","text":"discard-me"}`, 400)
	poll("")
	if f.calls != 0 {
		t.Fatal("traffic before explicit pairing")
	}
	post(1, route, pair, 200)
	if len(f.buttons) != 1 || len(f.buttons[0]) != 1 || f.buttons[0][0].Text != "Połącz" {
		t.Fatal("pairing must use one button")
	}
	proof := f.buttons[0][0].Data
	post(1, route, pair, 409)
	poll(`{"update_id":3,"message":{"text":"discard-me"}}`)
	poll(strings.Replace(f.callback(4, proof), `"id":42`, `"id":43`, 1))
	poll(strings.Replace(f.callback(5, proof), `"type":"private"`, `"type":"group"`, 1))
	poll(strings.Replace(f.callback(6, proof), `"text":`, `"forward_origin":{},"text":`, 1))
	poll(strings.Replace(f.callback(7, proof), `"date":`, `"date":1,"ignored":`, 1))
	poll(f.callback(8, "discard-me"))
	post(1, route, menu, 409)
	if f.acks != 0 {
		t.Fatal("unverified pairing accepted")
	}
	poll(f.callback(9, proof))
	if f.acks != 1 || f.lastOffset != 9 {
		t.Fatal("pairing failed")
	}
	post(1, route, menu, 200)
	post(1, route, menu, 429)
	rating, undo := f.buttons[0][3].Data, f.buttons[1][0].Data
	poll(f.callback(10, proof))
	poll(f.callback(11, strings.TrimSuffix(rating, "4")+"libido"))
	poll(f.callback(12, strings.TrimSuffix(rating, "4")+"6"))
	poll(strings.Replace(f.callback(13, rating), `"message_id":2`, `"message_id":1`, 1))
	f.fail = "answerCallbackQuery"
	poll(f.callback(14, rating))
	pending, err := b.state(ctx, pool)
	if err != nil || pending.offset != 15 || pending.ack == "" || !pending.rated {
		t.Fatal("lost accepted rating during acknowledgment failure", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE journal_telegram SET retry_at=now() WHERE owner_id=1`); err != nil {
		t.Fatal(err)
	}
	f.fail = ""
	poll("")
	poll(f.callback(14, rating))
	poll(f.callback(15, f.buttons[0][0].Data))
	if f.lastOffset != 15 || f.acks != 2 {
		t.Fatal("rating replayed or missing")
	}
	rows, err := list(ctx, pool, 1, "2000-01-01", "2099-12-31", false)
	var entry Entry
	if err != nil || len(rows) != 1 || json.Unmarshal(rows[0], &entry) != nil || entry.Source != "telegram" || entry.Scores["energy"] != 4 || entry.Timezone != "UTC" {
		t.Fatal("incorrect rating")
	}
	poll(f.callback(16, undo))
	poll(f.callback(17, undo))
	if f.acks != 3 {
		t.Fatal("invalid undo count")
	}
	var ok bool
	if err := pool.QueryRow(ctx, `SELECT count(*)=2 AND bool_and(owner_id=1 AND source='telegram' AND withdrawn=(revision=2)
 AND payload::text NOT LIKE '%discard-me%') FROM journal_entries`).Scan(&ok); err != nil || !ok {
		t.Fatal("incorrect history", err)
	}
	post(1, route, disconnect, 200)
	count := f.calls
	poll(f.callback(18, rating))
	post(1, route, menu, 409)
	if f.calls != count {
		t.Fatal("traffic after disconnect")
	}
}

func TestTelegramRevocationDuringPoll(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	pool := telegramDB(t)
	f := &fakeTelegram{t: t}
	b := fakeBot(t, f)
	consent := Consent{Scope: Scope{"telegram", "journal"}, Granted: true, Revision: 1}
	if err := change(ctx, pool, 1, consent); err != nil {
		t.Fatal(err)
	}
	if _, err := b.action(ctx, pool, "pair"); err != nil {
		t.Fatal(err)
	}
	f.queue = append(f.queue, f.callback(1, f.buttons[0][0].Data))
	if err := b.poll(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := b.action(ctx, pool, "menu"); err != nil {
		t.Fatal(err)
	}
	f.queue = append(f.queue, f.callback(2, f.buttons[0][0].Data))
	started, release := make(chan struct{}), make(chan struct{})
	f.block = func() {
		close(started)
		select {
		case <-release:
		case <-ctx.Done():
		}
	}
	done := make(chan error, 1)
	go func() { done <- b.poll(ctx, pool) }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("poll did not start")
	}
	if err := fakeBot(t, &fakeTelegram{t: t}).poll(ctx, pool); !errors.Is(err, ErrConflict) {
		t.Error("allowed concurrent poller", err)
	}
	consent.Granted = false
	consent.Revision++
	if err := change(ctx, pool, 1, consent); err != nil {
		t.Error("revocation blocked", err)
	}
	close(release)
	if err := <-done; !errors.Is(err, ErrDenied) {
		t.Fatal("accepted after revocation", err)
	}
	f.block = nil
	calls := f.calls
	consent.Granted = true
	consent.Revision++
	if err := change(ctx, pool, 1, consent); err != nil {
		t.Fatal(err)
	}
	if err := b.poll(ctx, pool); err != nil || f.calls != calls {
		t.Fatal("regrant resumed collection")
	}
	var empty bool
	if err := pool.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM journal_entries) AND NOT EXISTS(
 SELECT FROM journal_telegram WHERE status!='disconnected' OR length(binding)>0 OR prompt!=''
 OR message_id!=0 OR rated OR pending_ack!='' OR next_update!=0)`).Scan(&empty); err != nil || !empty {
		t.Fatal("retained revoked state", err)
	}
}

func TestTelegramRetries(t *testing.T) {
	ctx := t.Context()
	pool := telegramDB(t)
	f := &fakeTelegram{t: t}
	b := fakeBot(t, f)
	if err := change(ctx, pool, 1, Consent{Scope: Scope{"telegram", "journal"}, Granted: true, Revision: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.action(ctx, pool, "pair"); err != nil {
		t.Fatal(err)
	}
	proof := f.buttons[0][0].Data
	f.fail = "getUpdates"
	if err := b.poll(ctx, pool); err != nil {
		t.Fatal(err)
	}
	s, err := b.state(ctx, pool)
	if err != nil || s.offset != 0 || time.Until(s.retryAt) < 30*time.Second {
		t.Fatal("missing backoff", err)
	}
	f.fail = ""
	f.queue = append(f.queue, f.callback(10, proof))
	calls := f.calls
	if err := fakeBot(t, f).poll(ctx, pool); err != nil || f.calls != calls {
		t.Fatal("lost rate limit on restart")
	}
	if _, err := pool.Exec(ctx, `UPDATE journal_telegram SET expires_at=now(),retry_at=now() WHERE owner_id=1`); err != nil {
		t.Fatal(err)
	}
	if err := b.poll(ctx, pool); err != nil || f.calls != calls {
		t.Fatal("expired proof accepted")
	}
	if _, err := pool.Exec(ctx, `UPDATE journal_telegram SET next_send=now() WHERE owner_id=1`); err != nil {
		t.Fatal(err)
	}
	if _, err := b.action(ctx, pool, "pair"); err != nil {
		t.Fatal(err)
	}
	if err := b.poll(ctx, pool); err != nil || f.acks != 0 {
		t.Fatal("accepted queued expired proof")
	}
	f.queue = append(f.queue, f.callback(11, proof))
	if err := b.poll(ctx, pool); err != nil || f.acks != 0 {
		t.Fatal("replayed replaced proof")
	}
	f.fail = "consumer"
	if err := b.poll(ctx, pool); err != nil {
		t.Fatal(err)
	}
	calls = f.calls
	if err := b.poll(ctx, pool); err != nil || f.calls != calls {
		t.Fatal("polling conflict did not stop consumer")
	}
	s, err = b.state(ctx, pool)
	if err != nil || s.Status != "conflict" || s.offset != 12 {
		t.Fatal("lost conflict or cursor", err)
	}
}

func TestTelegramQuietWeek(t *testing.T) {
	ctx := t.Context()
	pool := telegramDB(t)
	f := &fakeTelegram{t: t}
	b := fakeBot(t, f)
	if err := change(ctx, pool, 1, Consent{Scope: Scope{"telegram", "journal"}, Granted: true, Revision: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.action(ctx, pool, "pair"); err != nil {
		t.Fatal(err)
	}
	f.queue = append(f.queue, f.callback(900000001, f.buttons[0][0].Data))
	poll := func() {
		t.Helper()
		if err := fakeBot(t, f).poll(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	poll()
	advanceFourDays := func() {
		t.Helper()
		if _, err := pool.Exec(ctx, `UPDATE journal_telegram SET expires_at=expires_at-interval '4 days',
    next_send=now(), last_update_at=last_update_at-interval '4 days'`); err != nil {
			t.Fatal(err)
		}
	}
	advanceFourDays()
	if _, err := b.action(ctx, pool, "menu"); err != nil || f.lastOffset != 900000002 || len(f.queue) != 0 {
		t.Fatal("prior update not confirmed", err)
	}
	staleUndo := f.buttons[1][0].Data
	advanceFourDays()
	if _, err := fakeBot(t, f).action(ctx, pool, "menu"); err != nil {
		t.Fatal(err)
	}
	rating := f.buttons[0][4].Data
	f.queue = append(f.queue, f.callback(1234, rating))
	poll()
	if f.lastOffset != 0 || f.acks != 2 || len(f.queue) != 1 {
		t.Fatal("first lower ID lost after ignored menu")
	}
	// A new consumer confirms the rating. A later offset reset cannot restore it.
	poll()
	if f.lastOffset != 1235 || len(f.queue) != 0 {
		t.Fatal("rating was not permanently confirmed")
	}
	if updates, err := b.updates(ctx, 0, 0); err != nil || len(updates) != 0 {
		t.Fatal("confirmed update resurfaced", err)
	}
	f.queue = append(f.queue, f.callback(1235, rating), f.callback(1236, staleUndo))
	poll()
	poll()
	var valid bool
	if err := pool.QueryRow(ctx, `SELECT count(*)=1 AND bool_and(owner_id=1 AND source='telegram'
 AND revision=1 AND NOT withdrawn AND payload->'scores'->>'energy'='5') FROM journal_entries`).Scan(&valid); err != nil || !valid || f.acks != 2 {
		t.Fatal("rating replayed, missing or withdrawn by stale button", err)
	}
}

func TestTelegramDisconnectCooldown(t *testing.T) {
	ctx := t.Context()
	pool := telegramDB(t)
	f := &fakeTelegram{t: t, fail: "sendMessage"}
	b := fakeBot(t, f)
	consent := Consent{Scope: Scope{"telegram", "journal"}, Granted: true, Revision: 1}
	if err := change(ctx, pool, 1, consent); err != nil {
		t.Fatal(err)
	}
	var limited *rateLimitError
	if _, err := b.action(ctx, pool, "pair"); !errors.As(err, &limited) {
		t.Fatal(err)
	}
	calls := f.calls
	if _, err := b.action(ctx, pool, "disconnect"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.action(ctx, pool, "pair"); !errors.As(err, &limited) || f.calls != calls {
		t.Fatal("backoff lost on disconnect")
	}
	for _, grant := range []bool{false, true} {
		consent.Granted = grant
		consent.Revision++
		if err := change(ctx, pool, 1, consent); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := fakeBot(t, f).action(ctx, pool, "pair"); !errors.As(err, &limited) || f.calls != calls {
		t.Fatal("backoff lost on revoke")
	}
	if _, err := pool.Exec(ctx, "UPDATE journal_telegram SET retry_at=now()"); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := b.consumerLock(ctx, tx); err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	Register(r, pool, b)
	req := httptest.NewRequestWithContext(auth.WithUser(ctx, &auth.User{ID: 1}), http.MethodPost, "/api/journal/telegram", strings.NewReader(`{"account_id":1,"action":"pair"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusTooManyRequests || f.calls != calls {
		t.Fatal("busy poll should request a retry", w.Code)
	}
}
