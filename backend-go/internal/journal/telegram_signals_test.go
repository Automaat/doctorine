package journal

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestDaytimeButtonVersions(t *testing.T) {
	legacy := interviews["daytime"]
	if len(legacy) != 3 || legacy[1].key != "interest" || legacy[2].key != "focus" {
		t.Fatal("outstanding daytime callbacks must keep their meaning")
	}
	text, rows := keyboard(deliveryPlan{kind: daytimeV2}, strings.Repeat("X", 26))
	if !strings.Contains(text, "30 minut") || len(rows) != 11 || !strings.Contains(text, "bodźce") {
		t.Fatal(text, rows)
	}
	questions, ok := interviews[daytimeV2]
	if !ok || len(questions) != 6 {
		t.Fatal("expected six daytime ratings")
	}
	for i, key := range []string{"sleepiness", "energy", "directed_focus", "initiation_difficulty", "switch_difficulty", "sensory_overload"} {
		if questions[i].key != key || len(rows[i]) != 5 || !telegramScore(key) {
			t.Fatal("wrong rating", i)
		}
		for j, b := range rows[i] {
			if !strings.HasSuffix(b.Data, fmt.Sprintf(":%c%d", 'A'+i, j+1)) {
				t.Fatal(b)
			}
		}
	}
	seen := map[string]bool{}
	for _, row := range rows {
		for _, button := range row {
			if seen[button.Data] || len(button.Data) > 64 {
				t.Fatal(button)
			}
			seen[button.Data] = true
		}
	}
	for _, s := range daySignals {
		o := Observation{Kind: s.key}
		if !o.validValues("telegram") || o.validValues("device") || o.validValues("doctorine") || telegramScore(s.key) {
			t.Fatal(s.key)
		}
	}
}

func TestDaytimeScaleDirections(t *testing.T) {
	scales := []string{
		"A · 😴 Jak bardzo chce Ci się spać?\n1 brak · 5 bardzo duża senność",
		"B · 🔋 Ile masz energii?\n1 brak · 5 bardzo dużo energii",
		"C · 🎯 Jak łatwo skupiasz się na tym, co chcesz robić?\n1 bardzo trudno · 5 bardzo łatwo",
		"D · 🚀 Jak trudno Ci zacząć zadanie?\n1 bez trudu · 5 bardzo trudno",
		"E · 🔄 Jak trudno byłoby Ci teraz zmienić zajęcie?\n1 bez trudu · 5 bardzo trudno",
		"F · 🔊 Jak mocno przytłaczają Cię bodźce?\n1 wcale · 5 bardzo mocno",
	}
	for _, plan := range []deliveryPlan{
		{kind: daytimeV2}, {kind: daytimeV2, slot: "dayReminder"}, {kind: daytimeV2, snoozed: true},
	} {
		text, _ := keyboard(plan, "nonce")
		if !strings.Contains(text, "3 to środek skali") || !strings.Contains(text, strings.Join(scales, "\n")) {
			t.Fatal("missing daytime scale guidance", text)
		}
	}
	text, rows := interviewKeyboard(daytimeV2, "nonce:", 1<<2, false, "", nil)
	if len(rows) < 3 || len(rows[2]) != 5 {
		t.Fatal("missing row for D", rows)
	}
	if !strings.Contains(text, "C · 🎯 Jak łatwo skupiasz się na tym, co chcesz robić? ✅") || strings.Contains(text, scales[2]) ||
		!strings.Contains(text, scales[3]) || rows[2][0].Data != "nonce:D1" || rows[2][4].Data != "nonce:D5" {
		t.Fatal("answering C must keep D's direction and button mapping", text, rows)
	}
}

func TestDaytimeSignalSequence(t *testing.T) {
	ctx := t.Context()
	b, f, pool, p := pairedInterview(t)
	now := time.Now().In(b.zone)
	now = time.Date(now.Year(), now.Month(), now.Day(), 13, 0, 0, 0, b.zone)
	f.now = func() time.Time { return now }
	b.now = f.now
	p.Morning = ""
	p.Daytime = 1
	p.Window = daytimeWindow{Start: "13:00", End: "13:01"}
	p.DaytimeReminder = true
	if _, err := b.configure(ctx, pool, 0, p, false); err != nil {
		t.Fatal(err)
	}
	f.poll(b, pool)
	nonce, _, _ := strings.Cut(f.buttons[0][0].Data, ":")
	id := 1
	tap := func(action string) {
		t.Helper()
		id++
		f.queue = append(f.queue, f.callback(id, nonce+":"+action))
		f.poll(b, pool)
	}
	for _, action := range []string{"done", "s0", "s9", "s11", "A0", "G1", "s7"} {
		tap(action)
	}
	last := f.edits[len(f.edits)-1]
	if last.Markup.Rows[10][0].Text != "Gotowe" || strings.Contains(fmt.Sprint(last), "ziewam") {
		t.Fatal(last)
	}
	restart := fakeBot(t, f)
	restart.zone = b.zone
	b = restart
	for _, action := range []string{"s7", "later", "skip", "s2", "C3", "C4", "A1", "B2", "D4", "E5", "F1", "done", "s3"} {
		tap(action)
	}
	f.checkEdit(2, "✅ Zapisano", [][]button{})
	var scores map[string]int
	err := pool.QueryRow(ctx, `SELECT jsonb_object_agg(k,v) FROM journal_entries, jsonb_each(payload->'scores') AS score(k,v)
 WHERE source='telegram' AND telegram_context='daytime' AND telegram_received_at IS NOT NULL`).Scan(&scores)
	if err != nil || len(scores) != 6 || scores["directed_focus"] != 3 || scores["energy"] != 2 || scores["sleepiness"] != 1 || scores["initiation_difficulty"] != 4 || scores["switch_difficulty"] != 5 || scores["sensory_overload"] != 1 {
		t.Fatal(scores, err)
	}
	var total, signals int
	err = pool.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE payload->>'kind' IN ('signal_yawning','signal_stuck') AND NOT (payload ? 'scores')) FROM journal_entries WHERE source='telegram'`).Scan(&total, &signals)
	if err != nil || total != 8 || signals != 2 {
		t.Fatal(total, signals, err)
	}
	var meta string
	if err := pool.QueryRow(ctx, "SELECT progress::text FROM journal_telegram").Scan(&meta); err != nil || strings.Contains(meta, "yawning") || strings.Contains(meta, "stuck") || strings.Contains(meta, "directed_focus") {
		t.Fatal(meta, err)
	}
}
