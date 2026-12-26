package journal

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
)

type unexpectedWakeQuery struct{ t *testing.T }

func (q unexpectedWakeQuery) QueryRow(context.Context, string, ...any) pgx.Row {
	q.t.Helper()
	q.t.Error("manual wake must not query Garmin context")
	return q
}

func (unexpectedWakeQuery) Scan(...any) error { return pgx.ErrNoRows }

func TestManualWakeEligibility(t *testing.T) {
	b := Telegram{zone: time.UTC, owner: 1}
	now := time.Date(2026, 1, 2, 7, 0, 0, 0, time.UTC)
	s := telegramState{Status: "paired", schedule: schedule{Morning: "08:30", QuietStart: "22:00", QuietEnd: "07:00"}}
	if b.wakeView(s, now) != (wakeView{}) {
		t.Fatal("enabled by default")
	}
	s.schedule.ManualWake = true
	if b.wakeView(s, now) != (wakeView{Status: "available", Day: "2026-01-02"}) {
		t.Fatal("unavailable at quiet end")
	}
	for name, disable := range map[string]func(*telegramState){
		"off":        func(s *telegramState) { s.schedule.ManualWake = false },
		"paused":     func(s *telegramState) { s.schedule.Paused = true },
		"unpaired":   func(s *telegramState) { s.Status = "disconnected" },
		"no morning": func(s *telegramState) { s.schedule.Morning = "" },
		"past":       func(s *telegramState) { s.schedule.Morning = "06:45" },
		"quiet":      func(s *telegramState) { s.schedule.QuietEnd = "07:01" },
		"invalid":    func(s *telegramState) { s.schedule.Morning = "11:30" },
		"active":     func(s *telegramState) { s.prompt, s.expires = "busy", now.Add(time.Minute) },
		"cooldown":   func(s *telegramState) { s.nextSend = now.Add(time.Second) },
		"backoff":    func(s *telegramState) { s.retryAt = now.Add(time.Second) },
		"attempted":  func(s *telegramState) { s.progress.Sent = map[string]string{"morning": "2026-01-02"} },
	} {
		blocked := s
		disable(&blocked)
		if b.wakeView(blocked, now).Day != "" {
			t.Error(name, "enabled click")
		}
		blocked.progress.WakeAt = now
		if plan := b.scheduledDue(t.Context(), unexpectedWakeQuery{t}, blocked, now); plan.kind != "" {
			t.Error(name, "delivered", plan)
		}
	}
	s.progress.WakeAt = now
	for _, elapsed := range []time.Duration{-time.Second, promptLifetime, 24 * time.Hour} {
		if plan := b.scheduledDue(t.Context(), unexpectedWakeQuery{t}, s, now.Add(elapsed)); plan.kind != "" {
			t.Error("invalid request age", elapsed)
		}
	}
	if b.wakeView(s, now.Add(promptLifetime)).Status != "expired" {
		t.Fatal("request can be replayed")
	}
	if plan := b.scheduledDue(t.Context(), unexpectedWakeQuery{t}, s, now.Add(90*time.Minute)); plan.slot != "morning" {
		t.Fatal("missed request lost the normal slot")
	}
}

func TestManualWakeClockChanges(t *testing.T) {
	zone, err := time.LoadLocation("Europe/Warsaw")
	if err != nil {
		t.Fatal(err)
	}
	b := Telegram{zone: zone, owner: 1}
	for _, request := range []time.Time{
		time.Date(2026, 3, 29, 0, 59, 0, 0, time.UTC),
		time.Date(2026, 10, 25, 0, 59, 0, 0, time.UTC),
	} {
		s := telegramState{Status: "paired", schedule: schedule{ManualWake: true, Morning: "04:00", QuietStart: "22:00", QuietEnd: "01:00"}}
		s.progress.WakeAt = request
		now := request.Add(2 * time.Minute)
		plan := b.scheduledDue(t.Context(), unexpectedWakeQuery{t}, s, now)
		if plan.slot != "morning" || plan.day != request.In(zone).Format(time.DateOnly) {
			t.Fatal("lost request over clock change", plan)
		}
		s.claim(plan, now)
		local := request.In(zone)
		normal := time.Date(local.Year(), local.Month(), local.Day(), 4, 0, 0, 0, zone)
		if b.wakeView(s, now).Day != "" || b.scheduledDue(t.Context(), unexpectedWakeQuery{t}, s, normal).kind != "" {
			t.Fatal("duplicate across clock change")
		}
	}
}

func wakeInterview(t *testing.T) (*Telegram, *fakeTelegram, *pgxpool.Pool, *time.Time) {
	t.Helper()
	ctx := t.Context()
	pool := telegramDB(t)
	now := time.Date(2026, 1, 2, 7, 0, 0, 0, time.UTC)
	f := &fakeTelegram{t: t, now: func() time.Time { return now }}
	b := fakeBot(t, f)
	if err := change(ctx, pool, 1, Consent{Scope: Scope{"telegram", "journal"}, Granted: true, Revision: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.action(ctx, pool, "pair"); err != nil {
		t.Fatal(err)
	}
	f.queue = []string{f.callback(1, f.buttons[0][0].Data)}
	f.poll(b, pool)
	f.poll(b, pool)
	p := schedule{ManualWake: true, Morning: "08:30", Evening: "20:00", QuietStart: "22:00", QuietEnd: "07:00"}
	if _, err := b.configure(ctx, pool, 0, p, false); err != nil {
		t.Fatal(err)
	}
	return b, f, pool, &now
}

func TestManualWakeAPI(t *testing.T) {
	b, f, pool, now := wakeInterview(t)
	ctx := t.Context()
	r := chi.NewRouter()
	Register(r, pool, b)
	post := func(owner int, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(auth.WithUser(ctx, &auth.User{ID: owner}), http.MethodPost, "/api/journal/telegram", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	const body = `{"account_id":1,"action":"wake","revision":1,"wake_day":"2026-01-02"}`
	calls := f.calls
	if post(2, body).Code != 403 || post(1, strings.Replace(body, "id\":1", "id\":2", 1)).Code != 400 ||
		post(1, strings.Replace(body, "revision\":1", "revision\":0", 1)).Code != 409 ||
		post(1, strings.Replace(body, "01-02", "01-01", 1)).Code != 409 ||
		post(1, strings.Replace(body, "wake_day", "wake_at", 1)).Code != 400 {
		t.Fatal("accepted wrong owner, stale request or client clock")
	}
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { results <- post(1, body) }()
	}
	first, second := <-results, <-results
	if second.Code == 200 {
		first, second = second, first
	}
	if first.Code != 200 || !strings.Contains(first.Body.String(), `"status":"pending"`) || second.Code != 409 || f.calls != calls {
		t.Fatal("expected one queued request without delivery", first.Code, second.Code)
	}
	restart := fakeBot(t, f)
	f.poll(restart, pool)
	if f.sends != 2 || !strings.HasPrefix(f.promptText, "Dzień dobry!") || post(1, body).Code != 409 {
		t.Fatal("expected one morning interview")
	}
	*now = now.Add(90 * time.Minute)
	f.poll(b, pool)
	if f.sends != 2 {
		t.Fatal("normal fallback repeated the morning interview")
	}
	*now = now.Add(11*time.Hour + 30*time.Minute)
	f.poll(b, pool)
	if f.sends != 3 {
		t.Fatal("evening slot lost")
	}
}

func TestManualWakeCancellation(t *testing.T) {
	b, f, pool, _ := wakeInterview(t)
	ctx := t.Context()
	const day = "2026-01-02"
	s, err := b.requestWake(ctx, pool, 1, day)
	if err != nil {
		t.Fatal(err)
	}
	p := s.schedule
	p.Paused = true
	if _, err := b.configure(ctx, pool, 1, p, false); err != nil {
		t.Fatal(err)
	}
	if _, err := b.requestWake(ctx, pool, 2, day); !errors.Is(err, ErrConflict) {
		t.Fatal("paused", err)
	}
	if _, err := b.configure(ctx, pool, 2, s.schedule, false); err != nil {
		t.Fatal(err)
	}
	f.poll(b, pool)
	if _, err := b.requestWake(ctx, pool, 3, day); err != nil {
		t.Fatal(err)
	}
	if err := change(ctx, pool, 1, Consent{Scope: Scope{"telegram", "journal"}, Revision: 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.requestWake(ctx, pool, 3, day); !errors.Is(err, ErrDenied) {
		t.Fatal("revoked", err)
	}
	f.poll(b, pool)
	if f.sends != 1 {
		t.Fatal("sent a canceled request")
	}
}

func TestManualWakeFailure(t *testing.T) {
	for _, failure := range []string{"getChat", "sendMessage-timeout"} {
		t.Run(failure, func(t *testing.T) {
			b, f, pool, now := wakeInterview(t)
			ctx := t.Context()
			if _, err := b.requestWake(ctx, pool, 1, "2026-01-02"); err != nil {
				t.Fatal(err)
			}
			attempts := 0
			f.onCall = func(method string) {
				if method == "sendMessage" {
					attempts++
				}
			}
			f.fail = failure
			if err := b.poll(ctx, pool); err == nil {
				t.Fatal("expected delivery failure")
			}
			f.fail = ""
			*now = now.Add(time.Minute)
			f.poll(b, pool)
			if attempts != 1 {
				t.Fatal("wrong number of attempts during early window", attempts)
			}
			*now = now.Add(89 * time.Minute)
			f.poll(b, pool)
			if attempts != 1 || (failure == "getChat" && f.sends != 2) {
				t.Fatal("wrong number of attempts", attempts, f.sends)
			}
		})
	}
}

func TestManualWakeRechecksQuietHoursBeforeClaim(t *testing.T) {
	b, f, pool, now := wakeInterview(t)
	ctx := t.Context()
	p := schedule{ManualWake: true, Morning: "08:30", QuietStart: "07:01", QuietEnd: "08:00"}
	if _, err := b.configure(ctx, pool, 1, p, false); err != nil {
		t.Fatal(err)
	}
	if _, err := b.requestWake(ctx, pool, 2, "2026-01-02"); err != nil {
		t.Fatal(err)
	}
	f.onCall = func(method string) {
		if method == "getChat" {
			*now = now.Add(time.Minute)
		}
	}
	if err := b.poll(ctx, pool); !errors.Is(err, ErrConflict) || f.sends != 1 {
		t.Fatal("sent after quiet hours began", err)
	}
	f.onCall = nil
	*now = now.Add(89 * time.Minute)
	f.poll(b, pool)
	if f.sends != 2 {
		t.Fatal("missed request blocked normal send")
	}
}
