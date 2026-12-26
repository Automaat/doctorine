package journal

import (
	"testing"
	"time"
)

func TestWakeSlot(t *testing.T) {
	b := Telegram{zone: time.UTC, owner: 1}
	ctx := t.Context()
	pool := telegramDB(t)
	now := time.Date(2026, 1, 2, 7, 0, 0, 0, time.UTC)
	s := telegramState{Status: "paired", schedule: schedule{Morning: "08:30", AfterWake: true, QuietStart: "22:00", QuietEnd: "07:00"}}
	_, err := pool.Exec(ctx, `INSERT INTO measurement_sources VALUES (1,'garmin-personal','one',1);
 INSERT INTO garmin_personal(owner_id,profile,account,generation) VALUES(1,'one','test','g');
 INSERT INTO garmin_context(owner_id,source_id,profile,group_id,revision,day,kind,started_at,ended_at,start_provenance,end_provenance,end_offset_minutes)
 VALUES(1,'garmin-personal','one','night',1,'2026-01-02','sleep','2026-01-01 22:00Z','2026-01-02 07:00Z','unknown','device',0)`)
	if err != nil {
		t.Fatal(err)
	}
	check := func(minute int, want string) deliveryPlan {
		t.Helper()
		plan := b.scheduledDue(ctx, pool, s, now.Add(time.Duration(minute)*time.Minute))
		if plan.kind != want {
			t.Fatal(minute, plan.kind, want)
		}
		return plan
	}
	check(12, "")
	check(90, "morning")
	if err := change(ctx, pool, 1, Consent{Scope: Scope{"garmin-personal", "context"}, Granted: true, Revision: 1}); err != nil {
		t.Fatal(err)
	}
	s.schedule.AfterWake = false
	check(12, "")
	s.schedule.AfterWake = true
	s.schedule.QuietEnd = "07:12"
	check(10, "")
	s.schedule.QuietEnd = "07:00"
	check(9, "")
	check(10, "morning")
	check(15, "")
	automatic := check(12, "morning")
	s.schedule.ManualWake = true
	s.progress.WakeAt = now.Add(12 * time.Minute)
	if manual := check(12, "morning"); manual != automatic {
		t.Fatal("manual and automatic paths used different slots")
	}
	s.claim(automatic, now.Add(12*time.Minute))
	if !s.progress.WakeAt.IsZero() || b.wakeView(s, now.Add(13*time.Minute)).Status != "attempted" {
		t.Fatal("automatic claim left a manual request")
	}
	check(13, "")
	check(90, "")
}

func TestMorningDetails(t *testing.T) {
	m := &Morning{}
	o := Observation{Kind: "check_in", Morning: m}
	if o.validValues("doctorine") {
		t.Fatal("empty")
	}
	no := false
	m.Fog = &no
	if !o.validValues("doctorine") || o.validValues("telegram") || o.validValues("device") {
		t.Fatal("source or explicit no")
	}
	m.Wake = "alarm"
	count := 0
	m.Snoozes = &count
	if !o.validValues("doctorine") {
		t.Fatal("zero")
	}
	count = -1
	if o.validValues("doctorine") {
		t.Fatal("negative")
	}
}
