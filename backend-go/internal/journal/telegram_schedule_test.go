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

func TestTelegramResponseDeadlines(t *testing.T) {
	sent := time.Date(2026, 12, 24, 8, 30, 0, 0, time.UTC)
	for _, tc := range []struct {
		kind, action string
		minutes      int
	}{
		{"morning", "A3", 30},
		{"daytime", "B2", 30},
		{daytimeV2, "s1", 30},
		{"evening", "D5", 30},
		{"pair", "pair", 5},
		{"menu", "undo", 5},
		{"quick", "meal", 5},
		{"events", "nap", 5},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			f := &fakeTelegram{t: t, now: func() time.Time { return sent }, sends: 2}
			b := fakeBot(t, f)
			s := telegramState{Status: "paired"}
			s.delivered(deliveryPlan{kind: tc.kind}, "prompt", 2, sent)
			deadline := sent.Add(time.Duration(tc.minutes) * time.Minute)
			if !s.expires.Equal(deadline) || s.active(deadline) {
				t.Fatal("wrong stored deadline", s.expires)
			}
			var update telegramUpdate
			if err := json.Unmarshal([]byte(f.callback(2, "prompt:"+tc.action)), &update); err != nil {
				t.Fatal(err)
			}
			if !b.valid(update.Callback, s, deadline.Add(-time.Second)) {
				t.Fatal("rejected before deadline")
			}
			// A later local receipt must not extend Telegram's message age limit.
			s.expires = deadline.Add(time.Second)
			if b.valid(update.Callback, s, deadline) {
				t.Fatal("accepted at message age limit")
			}
		})
	}
}

func TestTelegramInterviewDeadlineAfterRestart(t *testing.T) {
	ctx := t.Context()
	b, f, pool, p := pairedInterview(t)
	sent := time.Now().Truncate(time.Second)
	now := sent
	f.now = func() time.Time { return now }
	b.now = f.now
	p.Morning = sent.In(b.zone).Format("15:04")
	if _, err := b.configure(ctx, pool, 0, p, false); err != nil {
		t.Fatal(err)
	}
	f.poll(b, pool)
	if !strings.Contains(f.promptText, "30 minut") {
		t.Fatal("missing interview deadline")
	}
	// Keep the original message date on every tap.
	f.queue = []string{f.callback(2, f.buttons[0][0].Data), f.callback(3, f.buttons[1][1].Data), f.callback(4, f.buttons[2][2].Data)}
	now = sent.Add(6 * time.Minute)
	f.poll(b, pool)
	restart := fakeBot(t, f)
	restart.zone = b.zone
	now = sent.Add(30*time.Minute - time.Second)
	f.poll(restart, pool)
	now = sent.Add(30 * time.Minute)
	f.poll(restart, pool)
	f.checkEdit(2, "Wygasło\nA · Jak bardzo czujesz się wyspany? ✅\nB · Ile masz teraz energii? ✅\nC · W jakim nastroju się obudziłeś? (1 zły, 5 dobry)\nD · Jak trudno było Ci wstać?\nE · Jak bardzo chce Ci się jeszcze spać?\nF · Jak bardzo chce Ci się zacząć dzień?", [][]button{})
	entries, err := list(ctx, pool, 1, "2000-01-01", "2099-12-31", true)
	if err != nil || len(entries) != 2 || f.sends != 2 {
		t.Fatal("wrong partial interview or duplicate delivery", err)
	}
}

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
	s.claim(plan, first)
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
				if plan.kind == daytimeV2 {
					if b.due(s, now) != plan {
						t.Fatal("unstable slot")
					}
					times[minute] = true
					s.claim(plan, now)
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
	if err := change(ctx, pool, 1, Consent{Scope: Scope{"telegram", "journal"}, Granted: true, Revision: 1}); err != nil {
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
	legacy := strings.Replace(strings.Replace(body, `"revision":0`, `"revision":1`, 1), `"daytime":0`, `"daytime":1`, 1)
	window := func(value string) string {
		return strings.Replace(legacy, `"daytime":1`, `"daytime":1,"daytime_window":`+value, 1)
	}
	for _, invalid := range []string{
		`{}`, `{"start":"12:45"}`, `{"end":"15:45"}`, `{"start":"","end":""}`,
		`{"start":"12:45:00","end":"15:45"}`, `{"start":"11:60","end":"15:45"}`,
		`{"start":"12:45","end":"12:45"}`, `{"start":"12:45","end":"11:45"}`,
		`{"start":"10:59","end":"15:45"}`, `{"start":"12:45","end":"18:01"}`,
		`{"start":"12:45","end":"15:45","extra":true}`,
	} {
		post(1, window(invalid), 400)
	}
	const interval = `{"start":"12:45","end":"15:45"}`
	custom := window(interval)
	post(1, strings.Replace(custom, `"daytime":1`, `"daytime":2`, 1), 400)
	post(1, strings.Replace(custom, `"daytime":1`, `"daytime":0`, 1), 400)
	post(2, strings.Replace(custom, `"account_id":1`, `"account_id":2`, 1), 403)
	post(1, custom, 200)
	post(1, window("null"), 409)
	legacyEdit := strings.Replace(legacy, `"revision":1`, `"revision":2`, 1)
	legacyEdit = strings.Replace(legacyEdit, `"paused":false`, `"paused":true`, 1)
	if response := post(1, legacyEdit, 200); !strings.Contains(response, interval) || !strings.Contains(response, `"paused":true`) {
		t.Fatal("legacy pause did not retain custom times")
	}
	if response := post(1, strings.Replace(window("null"), `"revision":1`, `"revision":3`, 1), 200); strings.Contains(response, "daytime_window") {
		t.Fatal("explicit clear kept custom times")
	}
	if f.sends != 1 {
		t.Fatal("configuration sent a prompt")
	}
	post(1, `{"account_id":1,"action":"disconnect"}`, 200)
	post(1, body, 409)
	if err := b.poll(t.Context(), pool); err != nil || f.sends != 1 {
		t.Fatal("sent after disconnect", err)
	}
}

func TestTelegramLegacyWindow(t *testing.T) {
	b, f, pool, _ := pairedInterview(t)
	ctx := auth.WithUser(t.Context(), &auth.User{ID: 1})
	r := chi.NewRouter()
	Register(r, pool, b)
	request := func(method, body string, want int) string {
		t.Helper()
		req := httptest.NewRequestWithContext(ctx, method, "/api/journal/telegram", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("got %d want %d", w.Code, want)
		}
		return w.Body.String()
	}
	read := func(count int, custom bool) (int64, map[string]any) {
		t.Helper()
		var view struct {
			Revision int64          `json:"revision"`
			Schedule map[string]any `json:"schedule"`
		}
		body := request(http.MethodGet, "", 200)
		if err := json.Unmarshal([]byte(body), &view); err != nil {
			t.Fatal(err)
		}
		_, hasWindow := view.Schedule["daytime_window"]
		if view.Schedule["daytime"] != float64(count) || hasWindow != custom {
			t.Fatal("unexpected saved mode or window", body)
		}
		return view.Revision, view.Schedule
	}
	now := time.Date(2027, 1, 5, 11, 0, 0, 0, time.UTC)
	f.now = func() time.Time { return now }
	b.zone, b.now = time.UTC, f.now
	for i, mode := range []int{0, 2} {
		revision, _ := read(i, false)
		if _, err := b.configure(ctx, pool, revision, customSchedule("11:00", "11:01"), false); err != nil {
			t.Fatal(err)
		}
		if err := b.poll(ctx, pool); err != nil || f.sends != i+2 {
			t.Fatal("missing initial daytime delivery", err)
		}
		for _, next := range []int{mode, 1} {
			previous := 1
			if next == 1 {
				previous = mode
			}
			rev, settings := read(previous, next != 1)
			if settings == nil {
				t.Fatal("missing schedule in paired Telegram response")
			}
			settings["daytime"] = next
			payload, err := json.Marshal(settings)
			if err != nil {
				t.Fatal(err)
			}
			body := fmt.Sprintf(`{"account_id":1,"action":"schedule","revision":%d,"schedule":%s}`, rev, payload)
			if next != 1 {
				request(http.MethodPost, strings.Replace(body, "11:01", "11:02", 1), 400)
			}
			request(http.MethodPost, body, 200)
			request(http.MethodPost, body, 409)
			if latest, _ := read(next, false); latest != rev+1 {
				t.Fatal("unexpected revision after mode switch")
			}
			s, err := b.state(ctx, pool)
			if err != nil {
				t.Fatal(err)
			}
			for minute := range 7 * 60 {
				if b.due(s, now.Add(time.Duration(minute)*time.Minute)).kind != "" {
					t.Fatal("mode switch added a same-day interview")
				}
			}
		}
		now = now.Add(24 * time.Hour)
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
	if f.sends != 2 || len(f.buttons) != 7 || !strings.Contains(f.promptText, "wyspany") {
		t.Fatal("morning missing")
	}
	nonce, _, _ := strings.Cut(f.buttons[0][0].Data, ":")
	f.queue = append(f.queue, `{"update_id":2,"message":{"text":"discard-me"}}`)
	for i, action := range []string{"libido", "A6", "A01", "G4", "supplement", "discard-me", "4", "A2", "A5", "later", "B3", "C5", "D4", "E2", "F1", "skip", "C4"} {
		f.queue = append(f.queue, f.callback(i+3, nonce+":"+action))
	}
	for range 9 {
		poll()
	}
	if f.acks != 7 || f.sends != 2 {
		t.Fatal("unexpected callbacks or prompts", f.acks, f.sends)
	}
	completed, err := b.state(ctx, pool)
	if err != nil || completed.prompt != "" || completed.progress.Answered != 63 {
		t.Fatal("completed interview still blocks the shortcut", err)
	}
	entries, err := list(ctx, pool, 1, "2000-01-01", "2099-12-31", true)
	if err != nil || len(entries) != 6 {
		t.Fatal("incorrect scores", err, len(entries))
	}
	remaining := map[string]int{"morning_rest": 2, "energy": 3, "mood": 5, "getting_up": 4, "sleepiness": 2, "morning_drive": 1}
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
	f.queue = append(f.queue, f.callback(2, f.buttons[6][1].Data))
	poll()
	f.checkEdit(2, "Odłożono o 15 min", [][]button{})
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
	if f.sends != 3 || len(f.buttons[6]) != 1 {
		t.Fatal("snoozed prompt missing")
	}
	f.queue = append(f.queue, f.callback(3, strings.TrimSuffix(f.buttons[6][0].Data, "skip")+"later"), f.callback(4, f.buttons[6][0].Data))
	poll()
	f.checkEdit(3, "Pominięto", [][]button{})
	s, err = b.state(ctx, pool)
	if err != nil || !s.progress.ResumeAt.IsZero() || s.prompt != "" || s.offset != 5 {
		t.Fatal("snoozed twice or failed skip", err)
	}
}

func TestTelegramConcurrentSnooze(t *testing.T) {
	for _, tc := range []struct{ kind, stage, failure string }{
		{"menu", "sendMessage", ""},
		{"quick", "sendMessage", ""},
		{"menu", "before", "sendMessage"},
		{"quick", "before", "sendMessage"},
		{"menu", "getWebhookInfo", "sendMessage"},
		{"quick", "getWebhookInfo", "sendMessage"},
		{"menu", "getChat", "sendMessage"},
		{"quick", "getChat", "sendMessage"},
		{"menu", "sendMessage", "sendMessage"},
		{"quick", "sendMessage", "sendMessage"},
		{"quick", "sendMessage", "unavailable"},
	} {
		t.Run(tc.kind+"/"+tc.stage+"/"+tc.failure, func(t *testing.T) {
			ctx := t.Context()
			b, f, pool, p := pairedInterview(t)
			if _, err := b.configure(ctx, pool, 0, p, false); err != nil {
				t.Fatal(err)
			}
			if err := b.poll(ctx, pool); err != nil {
				t.Fatal(err)
			}
			if _, err := pool.Exec(ctx, "UPDATE journal_telegram SET next_send='epoch'"); err != nil {
				t.Fatal(err)
			}
			replica := fakeBot(t, f)
			replica.zone = b.zone
			var deadline time.Time
			deferred := tc.stage != "before"
			snooze := func() {
				f.onCall = nil
				f.queue = append(f.queue, f.callback(2, f.buttons[6][1].Data))
				// Only an outstanding send holds the delivery lock and defers the ack.
				err := replica.poll(ctx, pool)
				if _, limited := errors.AsType[*rateLimitError](err); limited != deferred || !deferred && err != nil {
					t.Fatal("unexpected acknowledgment result", err)
				}
				s, err := b.state(ctx, pool)
				if err != nil || (s.ack != "") != deferred || time.Until(s.progress.ResumeAt) < 14*time.Minute {
					t.Fatal("snooze not accepted", err)
				}
				deadline = s.progress.ResumeAt
			}
			if deferred {
				f.onCall = func(method string) {
					if method == tc.stage {
						snooze()
					}
				}
			} else {
				snooze()
			}
			f.fail = tc.failure
			start := time.Now()
			_, sendErr := b.action(ctx, pool, tc.kind)
			f.fail = ""
			s, err := b.state(ctx, pool)
			if err != nil || deadline.IsZero() || (s.ack != "") != deferred || s.nextSend.Before(start.Add(10*time.Second)) {
				t.Fatal("lost acknowledgment or send cooldown", err)
			}
			if tc.failure == "" {
				if sendErr != nil || s.progress.Kind != tc.kind || f.sends != 3 || !s.progress.ResumeAt.IsZero() {
					t.Fatal("manual menu inherited the interview snooze", sendErr)
				}
			} else {
				backoff := 5 * time.Second
				if tc.failure == "sendMessage" {
					backoff = 33 * time.Second
					if _, ok := errors.AsType[*rateLimitError](sendErr); !ok {
						t.Fatal("expected 429", sendErr)
					}
				} else if !errors.Is(sendErr, errTransport) {
					t.Fatal("expected transport error", sendErr)
				}
				if s.retryAt.Before(start.Add(backoff)) || !s.progress.ResumeAt.Equal(deadline) || s.progress.Kind != "morning" || f.sends != 2 {
					t.Fatal("failed delivery lost snooze or cooldown")
				}
				calls := f.calls
				if err := replica.poll(ctx, pool); err != nil || f.calls != calls {
					t.Fatal("provider traffic before retry deadline", err)
				}
				t.Logf("backoff at least %s, zero early requests", backoff)
				if _, err := pool.Exec(ctx, "UPDATE journal_telegram SET retry_at='epoch'"); err != nil {
					t.Fatal(err)
				}
			}
			if err := replica.poll(ctx, pool); err != nil || f.acks != 2 {
				t.Fatal("missing deferred ack", err)
			}
			checkSnoozeWindow(t, replica, pool, f, s, deadline, tc.failure != "")
			if _, err := pool.Exec(ctx, `UPDATE journal_telegram SET next_send='epoch',expires_at='epoch',
 progress=CASE WHEN progress ? 'resume_at' THEN jsonb_set(progress,'{resume_at}',to_jsonb(now()-interval '1 second')) ELSE progress END`); err != nil {
				t.Fatal(err)
			}
			if err := replica.poll(ctx, pool); err != nil {
				t.Fatal(err)
			}
			after, err := b.state(ctx, pool)
			if err != nil || f.sends != 3 || after.revision != s.revision || after.progress.Shortcut != s.progress.Shortcut {
				t.Fatal("unexpected automatic menu or shortcut replacement", err)
			}
			if tc.failure != "" && (after.progress.Kind != "morning" || !after.progress.Snoozed || !strings.Contains(f.promptText, "wyspany")) {
				t.Fatal("snoozed interview did not resume")
			}
		})
	}
}

func checkSnoozeWindow(t *testing.T, b *Telegram, pool *pgxpool.Pool, f *fakeTelegram, s telegramState, deadline time.Time, failed bool) {
	t.Helper()
	ctx := t.Context()
	sends := f.sends
	for _, delta := range []time.Duration{-time.Nanosecond, 0, promptLifetime - time.Nanosecond, promptLifetime, promptLifetime + time.Second} {
		current, err := b.state(ctx, pool)
		if err != nil || current.ack != "" || current.revision != s.revision || current.progress.Shortcut != s.progress.Shortcut || f.sends != sends {
			t.Fatal("changed menu or shortcut", err)
		}
		want := deliveryPlan{}
		if failed && delta >= 0 && delta < promptLifetime {
			want = deliveryPlan{kind: "morning", snoozed: true}
		}
		if got := b.due(current, deadline.Add(delta)); got != want {
			t.Fatalf("at snooze deadline %s got %+v, want %+v", delta, got, want)
		}
		t.Logf("tap + %s: due=%q sends=%d revision=%d shortcut unchanged", 15*time.Minute+delta, want.kind, f.sends, current.revision)
	}
	if failed {
		if _, err := pool.Exec(ctx, `UPDATE journal_telegram SET next_send='epoch',
 progress=jsonb_set(progress,'{resume_at}',to_jsonb(now()-interval '301 seconds'))`); err != nil {
			t.Fatal(err)
		}
		if err := b.poll(ctx, pool); err != nil || f.sends != sends {
			t.Fatal("expired snooze sent", err)
		}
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
	aged := fmt.Sprintf(`{"update_id":8,"callback_query":{"id":"query-8","from":{"id":42,"is_bot":false},"data":%q,"message":{"message_id":2,"date":0,"chat":{"type":"private","id":42}}}}`, open)
	f.queue = append(f.queue, stale, strings.Replace(f.callback(7, open), `"message_id":2`, `"message_id":3`, 1), aged)
	poll()
	poll()
	if f.sends != 3 || len(f.buttons) != 2 {
		t.Fatal("did not open fresh menu")
	}
	f.queue = append(f.queue, f.callback(9, old), f.callback(10, f.buttons[1][0].Data))
	poll()
	f.checkEdit(3, "✅ Zapisano", [][]button{})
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
	if f.calls != calls+1 {
		t.Fatal("shortcut remained active")
	}
	f.checkEdit(2, "", [][]button{})
}

func TestTelegramAgedShortcut(t *testing.T) {
	b := fakeBot(t, &fakeTelegram{t: t})
	now := time.Date(2026, time.January, 1, 13, 0, 0, 0, time.UTC)
	s := telegramState{Status: "paired", messageID: 2, progress: progress{Shortcut: shortcut{"menu", 2}}}
	const tap = `{"id":"tap","from":{"id":42,"is_bot":false},"data":"menu:open","message":{"message_id":2,"date":0,"chat":{"type":"private","id":42}}}`
	valid := func(raw string) bool {
		t.Helper()
		var c telegramCallback
		if err := json.Unmarshal([]byte(raw), &c); err != nil {
			t.Fatal(err)
		}
		return b.valid(c, s, now)
	}
	if !valid(tap) {
		t.Fatal("verified shortcut rejected")
	}
	for _, bad := range []string{
		strings.Replace(tap, `"id":42`, `"id":43`, 1),
		strings.Replace(tap, "private", "group", 1),
		strings.Replace(tap, "menu:open", "other:open", 1),
		strings.Replace(tap, `"message_id":2`, `"message_id":3`, 1),
		strings.Replace(tap, `"date":0,`, "", 1),
		strings.Replace(tap, `"date":0`, `"date":0,"from":{"id":71,"is_bot":true}`, 1),
		strings.Replace(tap, `"date":0`, `"date":0,"forward_origin":{}`, 1),
	} {
		if valid(bad) {
			t.Fatal("accepted malformed shortcut")
		}
	}
	s.schedule = schedule{QuietStart: "12:00", QuietEnd: "14:00"}
	if valid(tap) {
		t.Fatal("ignored quiet hours")
	}
	s.schedule = schedule{Paused: true}
	if valid(tap) {
		t.Fatal("ignored pause")
	}
	s.schedule = schedule{}
	s.nextSend = now.Add(time.Second)
	if valid(tap) {
		t.Fatal("ignored cooldown")
	}
	s.nextSend = time.Time{}
	s.prompt = "menu"
	s.expires = now.Add(promptLifetime)
	if valid(tap) || valid(strings.Replace(tap, "menu:open", "menu:nap", 1)) {
		t.Fatal("replaced active prompt or accepted event")
	}
}

func TestTelegramEveningMidnight(t *testing.T) {
	ctx := t.Context()
	b, _, pool, _ := pairedInterview(t)
	at := time.Date(2026, time.January, 1, 23, 58, 0, 0, b.zone)
	for _, snoozed := range []bool{false, true} {
		plan := deliveryPlan{kind: "evening", snoozed: snoozed}
		var s telegramState
		s.claim(plan, at)
		s.delivered(plan, fmt.Sprintf("evening-%t", snoozed), 2, at)
		s.lastUpdate = at.Add(3 * time.Minute)
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		ok, err := b.applyButtons(ctx, tx, &s, "D4")
		if !ok || err != nil {
			tx.Rollback(ctx)
			t.Fatal("late rating rejected", err)
		}
		if err = tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := list(ctx, pool, 1, "2026-01-01", "2026-01-01", false)
	if err != nil || len(entries) != 2 {
		t.Fatal("evening rating moved to the following day", err)
	}
	for _, row := range entries {
		var e Entry
		if json.Unmarshal(row, &e) != nil || e.Scores["day_rating"] != 4 || !strings.Contains(e.ObservedAt, "T23:58:00") {
			t.Fatal("invalid evening observation")
		}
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
		"morning": {"morning_rest", "energy", "mood", "getting_up", "sleepiness", "morning_drive"},
		"daytime": {"sleepiness", "interest", "focus"},
		"evening": {"initiation_difficulty", "pleasure", "overload", "day_rating"},
	} {
		text, rows := keyboard(deliveryPlan{kind: kind}, "nonce")
		if len(rows) != len(keys)+1 || strings.Contains(text, "libido") || !strings.Contains(text, "Doctorine") {
			t.Fatal("unexpected questions")
		}
		questions, ok := interviews[kind]
		if !ok || len(questions) == 0 || len(questions) != len(keys) {
			t.Fatal("unexpected interview")
		}
		for i, key := range keys {
			if questions[i].key != key || len(rows[i]) != 5 {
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
	if err = b.poll(ctx, pool); err != nil || f.calls != calls+1 {
		t.Fatal("expected only retirement of paused shortcut", err)
	}
	f.checkEdit(2, "Wygasło", [][]button{})
	calls = f.calls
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
