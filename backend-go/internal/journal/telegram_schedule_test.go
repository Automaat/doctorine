package journal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
)

func TestTelegramWindows(t *testing.T) {
	zone, err := time.LoadLocation("EST5EDT")
	if err != nil {
		t.Fatal(err)
	}
	b := Telegram{zone: zone, owner: 1}
	s := telegramState{Status: "paired"}
	instant := func(value string) time.Time {
		t.Helper()
		at, err := time.Parse(time.RFC3339, value)
		if err != nil {
			t.Fatal(err)
		}
		return at
	}
	first := instant("2026-11-01T01:30:00-04:00")
	if b.due(s, first).kind != "" {
		t.Fatal("enabled by default")
	}
	s.schedule = schedule{Morning: "01:30", Evening: "19:30", Daytime: 2, QuietStart: "22:00", QuietEnd: "01:00"}
	plan := b.due(s, first)
	if plan.kind != "morning" || b.due(s, first.Add(promptLifetime)).kind != "" {
		t.Fatal("morning window")
	}
	s.claim(plan)
	if b.due(s, first.Add(time.Hour)).kind != "" {
		t.Fatal("repeated local time sent twice")
	}
	s.schedule.Morning = "02:58"
	if b.due(s, instant("2027-03-14T03:01:00-04:00")).kind != "" {
		t.Fatal("nonexistent local window")
	}
	evening := instant("2027-03-14T19:31:00-04:00")
	if b.due(s, evening).kind != "evening" {
		t.Fatal("evening window")
	}
	s.schedule.Paused = true
	if b.due(s, evening).kind != "" {
		t.Fatal("sent during pause")
	}
	s.schedule.Paused = false
	s.schedule.QuietStart = "19:30"
	if b.due(s, evening).kind != "" {
		t.Fatal("overnight quiet hours")
	}
	s.schedule.QuietStart = "19:00"
	s.schedule.QuietEnd = "20:00"
	if b.due(s, evening).kind != "" {
		t.Fatal("daytime quiet hours")
	}
	for count := 1; count <= 2; count++ {
		s.progress = progress{}
		s.schedule.Daytime = count
		times := map[int]bool{}
		for day := 1; day <= 3; day++ {
			sent := 0
			for minute := 11 * 60; minute < 18*60; minute++ {
				now := time.Date(2026, time.January, day, 0, minute, 0, 0, zone)
				plan := b.due(s, now)
				if plan.kind == "daytime" {
					if b.due(s, now) != plan {
						t.Fatal("unstable slot")
					}
					times[minute] = true
					s.claim(plan)
					sent++
				}
			}
			if sent != count {
				t.Fatal("wrong daily count", sent)
			}
		}
		if len(times) <= count {
			t.Fatal("no variation")
		}
	}
}

func pairedInterview(t *testing.T) (*Telegram, *fakeTelegram, *pgxpool.Pool, schedule) {
	t.Helper()
	ctx := t.Context()
	pool := telegramDB(t)
	f := &fakeTelegram{t: t}
	b := fakeBot(t, f)
	// Keep the synthetic clock in the morning at any UTC test time.
	shift := (8-time.Now().UTC().Hour()+36)%24 - 12
	zone, err := time.LoadLocation(fmt.Sprintf("Etc/GMT%+d", -shift))
	if err != nil {
		t.Fatal(err)
	}
	b.zone = zone
	if err := change(ctx, pool, 1, Consent{Scope{"telegram", "journal"}, true, 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.action(ctx, pool, "pair"); err != nil {
		t.Fatal(err)
	}
	f.queue = []string{f.callback(1, f.buttons[0][0].Data)}
	if err := b.poll(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return b, f, pool, schedule{Morning: time.Now().In(zone).Format("15:04"), QuietStart: "22:00", QuietEnd: "06:00"}
}

func TestTelegramScheduleAPI(t *testing.T) {
	b, f, pool, p := pairedInterview(t)
	r := chi.NewRouter()
	Register(r, pool, b)
	post := func(owner int, body string, want int) string {
		t.Helper()
		req := httptest.NewRequestWithContext(auth.WithUser(t.Context(), &auth.User{ID: owner}), http.MethodPost, "/api/journal/telegram", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("got %d want %d", w.Code, want)
		}
		return w.Body.String()
	}
	settings, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"account_id":1,"action":"schedule","revision":0,"schedule":%s}`, settings)
	post(2, strings.Replace(body, "account_id\":1", "account_id\":2", 1), 403)
	post(1, strings.Replace(body, p.Morning, "25:00", 1), 400)
	post(1, strings.Replace(body, "daytime\":0", "daytime\":3", 1), 400)
	post(1, strings.Replace(body, "morning", "libido", 1), 400)
	post(1, `{"account_id":1,"action":"scheduled"}`, 400)
	if response := post(1, body, 200); !strings.Contains(response, p.Morning) || strings.Contains(response, "nonce") {
		t.Fatal("schedule response")
	}
	post(1, body, 409)
	if f.sends != 1 {
		t.Fatal("configuration sent a prompt")
	}
	post(1, `{"account_id":1,"action":"disconnect"}`, 200)
	post(1, body, 409)
	if err := b.poll(t.Context(), pool); err != nil || f.sends != 1 {
		t.Fatal("sent after disconnect", err)
	}
}

func TestTelegramInterview(t *testing.T) {
	ctx := t.Context()
	b, f, pool, p := pairedInterview(t)
	if _, err := b.configure(ctx, pool, 0, p, false); err != nil {
		t.Fatal(err)
	}
	poll := func() {
		t.Helper()
		restart := fakeBot(t, f)
		restart.zone = b.zone
		if err := restart.poll(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	poll()
	if f.sends != 2 || len(f.buttons) != 4 || !strings.Contains(f.promptText, "Wypoczęcie") {
		t.Fatal("morning missing")
	}
	nonce, _, _ := strings.Cut(f.buttons[0][0].Data, ":")
	f.queue = append(f.queue, `{"update_id":2,"message":{"text":"discard-me"}}`)
	for i, action := range []string{"libido", "A6", "A01", "D4", "supplement", "discard-me", "4", "A2", "A5", "later", "B3", "C5", "skip", "C4"} {
		f.queue = append(f.queue, f.callback(i+3, nonce+":"+action))
	}
	for range 6 {
		poll()
	}
	if f.acks != 5 || f.sends != 2 {
		t.Fatal("unexpected callbacks or prompts", f.acks, f.sends)
	}
	entries, err := list(ctx, pool, 1, "2000-01-01", "2099-12-31", true)
	if err != nil || len(entries) != 3 {
		t.Fatal("incorrect scores", err, len(entries))
	}
	remaining := map[string]int{"morning_rest": 2, "energy": 3, "mood": 5}
	for _, data := range entries {
		var e Entry
		if json.Unmarshal(data, &e) != nil || len(e.Scores) != 1 || e.Timezone != b.zone.String() || e.Source != "telegram" {
			t.Fatal("bad entry")
		}
		for key, value := range e.Scores {
			if remaining[key] != value {
				t.Fatal("unexpected score")
			}
			delete(remaining, key)
		}
	}
	if _, err := pool.Exec(ctx, "UPDATE journal_telegram SET next_send='epoch'"); err != nil {
		t.Fatal(err)
	}
	poll()
	if f.sends != 2 {
		t.Fatal("resent on restart")
	}
	var clean bool
	if err := pool.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM journal_entries WHERE owner_id<>1 OR payload::text LIKE '%discard-me%')
 AND NOT EXISTS(SELECT FROM journal_telegram t WHERE t::text LIKE '%discard-me%')`).Scan(&clean); err != nil || !clean {
		t.Fatal("untrusted data recorded", err)
	}
}

func TestTelegramScheduledDisconnect(t *testing.T) {
	ctx := t.Context()
	for _, stage := range []string{"getChat", "sendMessage"} {
		t.Run(stage, func(t *testing.T) {
			b, f, pool, p := pairedInterview(t)
			if _, err := b.configure(ctx, pool, 0, p, false); err != nil {
				t.Fatal(err)
			}
			f.onCall = func(method string) {
				if method == stage {
					deadline, cancel := context.WithTimeout(ctx, 2*time.Second)
					defer cancel()
					if _, err := b.action(deadline, pool, "disconnect"); err != nil {
						t.Fatal("disconnect blocked", err)
					}
				}
			}
			if err := b.poll(ctx, pool); !errors.Is(err, ErrConflict) {
				t.Fatal("late delivery accepted", err)
			}
			calls := f.calls
			if err := b.poll(ctx, pool); err != nil || f.calls != calls || stage == "getChat" && f.sends != 1 {
				t.Fatal("delivery after disconnect", err)
			}
			state, err := b.state(ctx, pool)
			if err != nil || state.bound || state.schedule.valid() || state.prompt != "" {
				t.Fatal("restored stale binding", err)
			}
		})
	}
}

func TestTelegramSnooze(t *testing.T) {
	ctx := t.Context()
	b, f, pool, p := pairedInterview(t)
	if _, err := b.configure(ctx, pool, 0, p, false); err != nil {
		t.Fatal(err)
	}
	poll := func() {
		t.Helper()
		if err := b.poll(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	poll()
	f.queue = append(f.queue, f.callback(2, f.buttons[3][1].Data))
	poll()
	s, err := b.state(ctx, pool)
	if err != nil || s.prompt != "" || time.Until(s.progress.ResumeAt) < 14*time.Minute || time.Until(s.progress.ResumeAt) > 15*time.Minute {
		t.Fatal("not snoozed", err)
	}
	poll()
	if f.sends != 2 {
		t.Fatal("snooze fired early")
	}
	if _, err := pool.Exec(ctx, `UPDATE journal_telegram SET next_send='epoch',progress=jsonb_set(progress,'{resume_at}',to_jsonb(now()-interval '1 second'))`); err != nil {
		t.Fatal(err)
	}
	poll()
	if f.sends != 3 || len(f.buttons[3]) != 1 {
		t.Fatal("snoozed prompt missing")
	}
	f.queue = append(f.queue, f.callback(3, strings.TrimSuffix(f.buttons[3][0].Data, "skip")+"later"), f.callback(4, f.buttons[3][0].Data))
	poll()
	s, err = b.state(ctx, pool)
	if err != nil || !s.progress.ResumeAt.IsZero() || s.prompt != "" || s.offset != 5 {
		t.Fatal("snoozed twice or failed skip", err)
	}
}

func TestTelegramShortcut(t *testing.T) {
	ctx := t.Context()
	b, f, pool, _ := pairedInterview(t)
	s, err := b.action(ctx, pool, "quick")
	if err != nil || len(f.buttons) != 3 {
		t.Fatal("missing shortcut", err)
	}
	poll := func() {
		t.Helper()
		if err := fakeBot(t, f).poll(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	old := f.buttons[0][0].Data
	open := f.buttons[2][0].Data
	f.queue = append(f.queue, f.callback(2, s.prompt+":symptom"), f.callback(3, s.prompt+":libido"), f.callback(4, old), f.callback(5, old))
	poll()
	poll()
	if f.acks != 2 {
		t.Fatal("accepted replay or private action")
	}
	if _, err = pool.Exec(ctx, "UPDATE journal_telegram SET next_send='epoch'"); err != nil {
		t.Fatal(err)
	}
	stale := strings.Replace(f.callback(6, old), `"date":`, `"date":1,"ignored":`, 1)
	f.queue = append(f.queue, stale, strings.Replace(f.callback(7, open), `"message_id":2`, `"message_id":3`, 1), f.callback(8, open))
	poll()
	poll()
	if f.sends != 3 || len(f.buttons) != 2 {
		t.Fatal("did not open fresh menu")
	}
	f.queue = append(f.queue, f.callback(9, old), f.callback(10, f.buttons[1][0].Data))
	poll()
	entries, err := list(ctx, pool, 1, "2000-01-01", "2099-12-31", true)
	if err != nil || len(entries) != 2 || !strings.Contains(string(entries[0]), "hobby") || !strings.Contains(string(entries[1]), "nap") {
		t.Fatal("invalid events", err)
	}
	if _, err = b.configure(ctx, pool, s.revision, schedule{}, true); err != nil {
		t.Fatal(err)
	}
	calls := f.calls
	f.queue = append(f.queue, f.callback(11, open))
	poll()
	if f.calls != calls {
		t.Fatal("shortcut remained active")
	}
}

func TestTelegramScheduledBackoff(t *testing.T) {
	ctx := t.Context()
	b, f, pool, p := pairedInterview(t)
	if _, err := b.configure(ctx, pool, 0, p, false); err != nil {
		t.Fatal(err)
	}
	f.fail = "sendMessage"
	if _, ok := errors.AsType[*rateLimitError](b.poll(ctx, pool)); !ok {
		t.Fatal("scheduled 429 ignored")
	}
	s, err := b.state(ctx, pool)
	if err != nil || s.prompt != "" || time.Until(s.retryAt) < 30*time.Second {
		t.Fatal("missing backoff", err)
	}
	f.fail = ""
	if _, err = pool.Exec(ctx, "UPDATE journal_telegram SET next_send='epoch',retry_at='epoch'"); err != nil {
		t.Fatal(err)
	}
	calls := f.calls
	if err = b.poll(ctx, pool); err != nil || f.calls != calls {
		t.Fatal("duplicate send after uncertain response", err)
	}
}

func TestTelegramInterviewKeyboards(t *testing.T) {
	for kind, keys := range map[string][]string{
		"daytime": {"sleepiness", "interest", "focus"},
		"evening": {"initiation_difficulty", "pleasure", "overload", "day_rating"},
	} {
		text, rows := keyboard(deliveryPlan{kind: kind}, "nonce")
		if len(rows) != len(keys)+1 || strings.Contains(text, "libido") || !strings.Contains(text, "Doctorine") {
			t.Fatal("unexpected questions")
		}
		for i, key := range keys {
			if interviews[kind][i].key != key || len(rows[i]) != 5 {
				t.Fatal("wrong question")
			}
			for j, b := range rows[i] {
				if b.Data != fmt.Sprintf("nonce:%c%d", 'A'+i, j+1) {
					t.Fatal("unexpected action")
				}
			}
		}
	}
}

func TestTelegramPauseDisablesShortcut(t *testing.T) {
	ctx := t.Context()
	b, f, pool, p := pairedInterview(t)
	s, err := b.action(ctx, pool, "quick")
	if err != nil {
		t.Fatal(err)
	}
	f.queue = append(f.queue, f.callback(2, f.buttons[0][0].Data), f.callback(3, f.buttons[2][0].Data))
	p.Paused = true
	s, err = b.configure(ctx, pool, s.revision, p, false)
	if err != nil || s.progress.Shortcut.Nonce != "" || s.prompt != "" {
		t.Fatal("pause retained controls", err)
	}
	calls := f.calls
	if err = b.poll(ctx, pool); err != nil || f.calls != calls {
		t.Fatal("traffic while paused", err)
	}
	if _, err = b.action(ctx, pool, "quick"); !errors.Is(err, ErrConflict) {
		t.Fatal("shortcut enabled while paused")
	}
	p.Paused = false
	p.Morning = ""
	if _, err = b.configure(ctx, pool, s.revision, p, false); err != nil {
		t.Fatal(err)
	}
	if err = b.poll(ctx, pool); err != nil || f.calls != calls {
		t.Fatal("resumed old shortcut", err)
	}
}
