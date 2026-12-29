package journal

import (
	"strings"
	"testing"
	"time"
)

func TestDaytimeReminderWindow(t *testing.T) {
	b := &Telegram{zone: time.UTC}
	sent := time.Date(2026, 12, 21, 15, 59, 38, 0, time.UTC)
	s := telegramState{Status: "paired", schedule: schedule{
		Daytime: 1, DaytimeReminder: true, QuietStart: "22:00", QuietEnd: "07:00",
		Window: daytimeWindow{Start: "15:59", End: "16:00"},
	}}
	first := b.due(s, sent)
	if first.slot != "day0" {
		t.Fatal(first)
	}
	s.claim(first, sent)
	at := sent.Add(time.Hour)
	if b.due(s, at).kind != "" {
		t.Fatal("uncertain first send scheduled a reminder")
	}
	s.delivered(first, "initial", 1, sent)
	s.retirePrompt()
	for _, instant := range []time.Time{at.Add(-time.Second), at.Add(5 * time.Minute), at.AddDate(0, 0, 1)} {
		if b.due(s, instant).kind != "" {
			t.Fatal("outside the reminder window", instant)
		}
	}
	for _, change := range []func(*telegramState){
		func(x *telegramState) { x.schedule.Paused = true },
		func(x *telegramState) { x.schedule.QuietStart = "16:58" },
		func(x *telegramState) { x.schedule.DaytimeReminder = false },
		func(x *telegramState) { x.schedule.Daytime = 2 },
		func(x *telegramState) { x.progress.Answered = 1 },
		func(x *telegramState) { x.ack = "pending" },
		func(x *telegramState) { x.retryAt = at.Add(time.Minute) },
		func(x *telegramState) { x.Status = "disconnected" },
	} {
		changed := s
		change(&changed)
		if b.due(changed, at).kind != "" {
			t.Error("ignored reminder guard", changed)
		}
	}
	late := s
	late.progress.ReminderAt = time.Date(2026, 12, 21, 17, 30, 0, 0, time.UTC)
	if b.due(late, late.progress.ReminderAt).kind != "" {
		t.Fatal("reminder too close to evening")
	}
	reminder := b.due(s, at)
	if reminder.slot != "dayReminder" || !reminder.automatic() {
		t.Fatal(reminder)
	}
	s.claim(reminder, at)
	if b.due(s, at.Add(time.Minute)).kind != "" {
		t.Fatal("retried uncertain reminder")
	}
	s.delivered(reminder, "new", 2, at)
	if !s.expires.Equal(at.Add(30*time.Minute)) || b.due(s, at.Add(time.Hour)).kind != "" {
		t.Fatal("wrong deadline or repeated reminder")
	}
}

func TestDaytimeReminderAfterRestart(t *testing.T) {
	for _, action := range []string{"miss", "signal", "answer", "skip", "later", "save", "off"} {
		t.Run(action, func(t *testing.T) {
			ctx := t.Context()
			b, f, pool, p := pairedInterview(t)
			sent := time.Now().In(b.zone)
			sent = time.Date(sent.Year(), sent.Month(), sent.Day(), 13, 0, 0, 0, b.zone)
			now := sent
			f.now = func() time.Time { return now }
			b.now = f.now
			p.Morning = ""
			p.Daytime = 1
			p.Window = daytimeWindow{Start: "13:00", End: "13:01"}
			p.DaytimeReminder = action != "off"
			s, err := b.configure(ctx, pool, 0, p, false)
			if err != nil {
				t.Fatal(err)
			}
			f.poll(b, pool)
			if f.sends != 2 || len(f.buttons) != 11 {
				t.Fatal("missing initial interview")
			}
			first := f.buttons[0][0].Data
			now = sent.Add(time.Minute)
			switch action {
			case "save":
				if _, err := b.configure(ctx, pool, s.revision, p, false); err != nil {
					t.Fatal(err)
				}
			case "signal", "answer", "skip", "later":
				data := first
				if action == "signal" {
					data = f.buttons[6][0].Data
				}
				if action == "skip" {
					data = f.buttons[10][0].Data
				}
				if action == "later" {
					data = f.buttons[10][1].Data
				}
				f.queue = []string{f.callback(2, data)}
				f.poll(b, pool)
			}
			now = sent.Add(30 * time.Minute)
			f.poll(b, pool)
			restart := fakeBot(t, f)
			restart.zone = b.zone
			now = sent.Add(time.Hour)
			f.poll(restart, pool)
			if action == "miss" {
				if f.sends != 3 || !strings.HasPrefix(f.promptText, "Przypomnienie") || first == f.buttons[0][0].Data {
					t.Fatal("expected one fresh reminder", f.sends)
				}
				now = sent.Add(2 * time.Hour)
				f.poll(restart, pool)
				if f.sends != 3 {
					t.Fatal("reminder loop")
				}
			} else if f.sends != 2 {
				t.Fatal("unexpected reminder", action)
			}
		})
	}
}
