package journal

import (
	"encoding/binary"
	"errors"
	"strings"
	"testing"
	"time"
)

func customSchedule(start, end string) schedule {
	return schedule{
		Daytime: 1, QuietStart: "22:00", QuietEnd: "07:00",
		Window: daytimeWindow{Start: start, End: end},
	}
}

func TestTelegramCustomMinutes(t *testing.T) {
	day := time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		owner      int
		start, end string
		want       int
	}{
		{559, "12:45", "15:45", 12*60 + 45},
		{211, "12:45", "15:45", 15*60 + 44},
		{113, "11:00", "18:00", 17*60 + 59},
	} {
		s := telegramState{Status: "paired", schedule: customSchedule(tc.start, tc.end)}
		bot := Telegram{owner: tc.owner, zone: time.UTC}
		for i := 11*60 - 1; i <= 18*60; i++ {
			now := day.Add(time.Duration(i) * time.Minute)
			plan := bot.due(s, now)
			want := i >= tc.want && i < tc.want+5 && i < clockMinute(tc.end)
			if (plan.kind == daytimeV2) != want {
				t.Fatalf("owner %d at %v got %+v, want due %t", tc.owner, now, plan, want)
			}
		}
	}
}

func TestTelegramCustomQuietAndClaims(t *testing.T) {
	s := telegramState{Status: "paired", schedule: customSchedule("12:45", "15:45")}
	b := Telegram{owner: 1, zone: time.UTC}
	at := time.Date(2027, 1, 5, 15, 44, 0, 0, time.UTC)
	s.schedule.QuietStart, s.schedule.QuietEnd = "12:00", "15:44"
	plan := b.due(s, at)
	if plan.slot != "day0" || b.due(s, at.Add(-time.Minute)).kind != "" {
		t.Fatal("only the final minute is eligible")
	}
	s.schedule.Paused = true
	if b.due(s, at).kind != "" {
		t.Fatal("paused prompt")
	}
	s.schedule.Paused = false
	s.schedule.QuietEnd = "15:45"
	if b.due(s, at).kind != "" {
		t.Fatal("all minutes quiet")
	}
	s.schedule = customSchedule("11:00", "11:01")
	morning := time.Date(2027, 1, 5, 11, 0, 0, 0, time.UTC)
	s.claim(b.due(s, morning), morning)
	s.schedule.Window, s.schedule.Daytime = daytimeWindow{}, 2
	for i := range 7 * 60 {
		if b.due(s, morning.Add(time.Duration(i)*time.Minute)).kind != "" {
			t.Fatal("switching to two added a prompt after a custom attempt")
		}
	}
	s.schedule = customSchedule("15:44", "15:45")
	s.progress = progress{Sent: map[string]string{"day1": "2027-01-05"}}
	if b.due(s, at).kind != "" {
		t.Fatal("ignored second fixed slot")
	}
}

func TestTelegramCustomClockChanges(t *testing.T) {
	// Synthetic TZif v1. Skip 13:00 today and repeat it tomorrow.
	at := time.Date(2027, 1, 5, 13, 0, 0, 0, time.UTC)
	data := append([]byte("TZif"), make([]byte, 16)...)
	for _, n := range []uint32{0, 0, 0, 2, 2, 4, uint32(at.Unix()), uint32(at.Add(24 * time.Hour).Unix())} {
		data = binary.BigEndian.AppendUint32(data, n)
	}
	data = append(data, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 14, 16, 1, 2, 'A', 0, 'B', 0)
	zone, err := time.LoadLocationFromTZData("Synthetic", data)
	if err != nil {
		t.Fatal(err)
	}
	s := telegramState{Status: "paired", schedule: customSchedule("13:59", "14:01")}
	b := Telegram{zone: zone, owner: 1}
	if b.due(s, at).kind != daytimeV2 {
		t.Fatal("nonexistent minute displaced the only valid minute")
	}
	s.schedule = customSchedule("13:00", "13:01")
	first := at.Add(23 * time.Hour)
	plan := b.due(s, first)
	if plan.kind != daytimeV2 || b.due(s, first.Add(time.Hour)).kind != "" {
		t.Fatal("repeated minute revived an expired opportunity")
	}
	s.claim(plan, first)
	if b.due(s, first.Add(time.Hour)).kind != "" {
		t.Fatal("repeated a claimed slot")
	}
}

func TestTelegramCustomDelivery(t *testing.T) {
	ctx := t.Context()
	b, f, pool, _ := pairedInterview(t)
	now := time.Date(2027, 1, 5, 12, 45, 0, 0, time.UTC)
	f.now = func() time.Time { return now }
	b.zone, b.now = time.UTC, f.now
	save := func(revision int64, start, end string) {
		t.Helper()
		if _, err := b.configure(ctx, pool, revision, customSchedule(start, end), false); err != nil {
			t.Fatal(err)
		}
	}
	save(0, "15:44", "15:45")
	if err := b.poll(ctx, pool); err != nil || f.sends != 1 {
		t.Fatal("early send", err)
	}
	save(1, "12:45", "12:46")
	restart := fakeBot(t, f)
	restart.zone = time.UTC
	other := &fakeTelegram{t: t, now: f.now}
	replica := fakeBot(t, other)
	replica.zone = time.UTC
	contended := false
	f.onCall = func(method string) {
		if method == "getWebhookInfo" {
			_, contended = errors.AsType[*rateLimitError](replica.poll(ctx, pool))
		}
	}
	if err := restart.poll(ctx, pool); err != nil || !contended || f.sends != 2 || other.calls != 0 || !strings.Contains(f.promptText, "chce Ci się spać") {
		t.Fatal("competing daytime send", err)
	}
	f.onCall = nil
	nonce, _, _ := strings.Cut(f.buttons[0][0].Data, ":")
	f.queue = []string{f.callback(2, nonce+":later")}
	if err := restart.poll(ctx, pool); err != nil {
		t.Fatal(err)
	}
	now = now.Add(15 * time.Minute)
	if err := b.poll(ctx, pool); err != nil || f.sends != 3 {
		t.Fatal("explicit snooze outside window", err)
	}
	save(2, "15:44", "15:45")
	now = now.Add(164 * time.Minute)
	if err := replica.poll(ctx, pool); err != nil || other.calls != 1 || other.sends != 0 {
		t.Fatal("edit duplicated daytime prompt", err)
	}
	other.checkEdit(3, "Wygasło", [][]button{})
	now = now.Add(24 * time.Hour)
	f.fail = "sendMessage"
	if _, ok := errors.AsType[*rateLimitError](b.poll(ctx, pool)); !ok {
		t.Fatal("expected failed delivery")
	}
	now = now.Add(34 * time.Second)
	if err := replica.poll(ctx, pool); err != nil || other.calls != 1 {
		t.Fatal("retried uncertain delivery", err)
	}
}
