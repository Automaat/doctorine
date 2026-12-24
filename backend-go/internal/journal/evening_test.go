package journal

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEveningLink(t *testing.T) {
	settings := telegramSettings()
	settings["DOCTORINE_OIDC_REDIRECT_URL"] = "https://app.example.test/api/auth/oidc/callback"
	settings["TIMEZONE"] = "Pacific/Honolulu"
	b, enabled, err := loadBot(settings)
	if err != nil || !enabled {
		t.Fatal("bot unavailable", err)
	}
	now := time.Date(2026, 12, 25, 6, 30, 0, 0, time.UTC)
	s := telegramState{Status: "paired", schedule: schedule{Morning: "08:30", Evening: "20:30", QuietStart: "22:00", QuietEnd: "07:00"}}
	plan := b.due(s, now)
	if plan.kind != "summary" || plan.day != "2026-12-24" || plan.slot != "evening" {
		t.Fatal(plan)
	}
	var sent struct {
		Protected bool `json:"protect_content"`
		Markup    struct {
			Rows [][]map[string]string `json:"inline_keyboard"`
		} `json:"reply_markup"`
	}
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sendMessage" || json.NewDecoder(r.Body).Decode(&sent) != nil {
			t.Error("wrong request")
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":5,"chat":{"type":"private","id":42},"from":{"id":71,"is_bot":true}}}`))
	}))
	defer stub.Close()
	b.endpoint = stub.URL + "/"
	s.claim(plan, now)
	id, err := b.send(t.Context(), plan, "not-in-url")
	if err != nil || id != 5 {
		t.Fatal(err)
	}
	rows := sent.Markup.Rows
	if !sent.Protected || len(rows) != 1 || len(rows[0]) != 1 {
		t.Fatal("expected one protected button")
	}
	link := rows[0][0]
	if len(link) != 2 || link["text"] != "Podsumuj dzień" || link["url"] != "https://app.example.test/journal/evening/2026-12-24" {
		t.Fatal(link)
	}
	s.delivered(plan, "unused", id, now)
	if s.active(now) || s.prompt != "" || len(s.progress.Edits) != 0 || b.due(s, now.Add(time.Minute)).kind != "" {
		t.Fatal("link became a prompt or repeated")
	}
	if b.due(s, now.Add(12*time.Hour)).kind != "morning" {
		t.Fatal("morning changed")
	}
}

func TestEveningOrigin(t *testing.T) {
	for _, value := range []string{"http://app.test", "https://name@app.test", "https://app.test/extra", "https://app.test?q=1", "https://app.test#part"} {
		if _, err := eveningOrigin(value, ""); !errors.Is(err, errConfig) {
			t.Error(value)
		}
	}
	if origin, err := eveningOrigin("https://app.test/", ""); err != nil || origin != "https://app.test" {
		t.Fatal(origin, err)
	}
	if origin, err := eveningOrigin("", ""); err != nil || origin != "" {
		t.Fatal("invalid fallback")
	}
}

func eveningFixture() Entry {
	return Entry{Source: "doctorine", ClientID: "evening.2026-05-01.0", Revision: 1, Observation: Observation{
		ObservedAt: "2026-05-01T22:00:00+02:00", Kind: "evening", Provenance: Routine,
		Evening: &Evening{Emotions: []string{"calm"}},
	}}
}

func TestEveningInputs(t *testing.T) {
	for _, change := range []func(*Entry){
		func(e *Entry) { e.Evening = nil },
		func(e *Entry) { e.Evening = &Evening{} },
		func(e *Entry) { e.Kind = "check_in" },
		func(e *Entry) { e.Source = "device" },
		func(e *Entry) { e.Source = "telegram" },
		func(e *Entry) { e.ClientID = "evening.2026-05-02.0" },
		func(e *Entry) { e.Evening.Emotions = []string{"calm", "calm"} },
		func(e *Entry) { e.Evening.Emotions = []string{"calm", "sadness", "joy"} },
		func(e *Entry) { e.Evening.Signals = []string{"none", "worry"} },
		func(e *Entry) { e.Evening.Influences = []string{"unknown"} },
		func(e *Entry) { e.Evening.Note = strings.Repeat("x", 281) },
		func(e *Entry) { e.Scores = map[string]int{"mood": 6} },
		func(e *Entry) { e.Scores = map[string]int{"libido": 1} },
	} {
		e := eveningFixture()
		change(&e)
		if e.validManual() || e.validDevice() {
			t.Error("invalid evening accepted")
		}
	}
	e := eveningFixture()
	if !e.validManual() {
		t.Fatal("one emotion is enough")
	}
	e.Evening = &Evening{Note: "A quiet day"}
	if !e.validManual() {
		t.Fatal("one note is enough")
	}
	e.Evening = &Evening{}
	e.Scores = map[string]int{"mood": 4}
	if !e.validManual() {
		t.Fatal("one score is enough")
	}
}

func TestEveningStorage(t *testing.T) {
	ctx := t.Context()
	pool := telegramDB(t)
	e := eveningFixture()
	if !e.validManual() {
		t.Fatal("invalid fixture")
	}
	if err := save(ctx, pool, 1, e); !errors.Is(err, ErrDenied) {
		t.Fatal("missing consent", err)
	}
	if err := change(ctx, pool, 1, Consent{Scope: Scope{"doctorine", "journal"}, Granted: true, Revision: 1}); err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		if err := save(ctx, pool, 1, e); err != nil {
			t.Fatal(i, err)
		}
	}
	e.Evening.Note = "Quiet"
	if err := save(ctx, pool, 1, e); !errors.Is(err, ErrConflict) {
		t.Fatal("overwrote revision", err)
	}
	e.Revision++
	if err := save(ctx, pool, 1, e); err != nil {
		t.Fatal(err)
	}
	check := func(owner int, want int) {
		t.Helper()
		entries, err := list(ctx, pool, owner, e.Day, e.Day, false)
		if err != nil || len(entries) != want {
			t.Fatal(owner, len(entries), err)
		}
		if want > 0 && !strings.Contains(string(entries[0]), "Quiet") {
			t.Fatal("note missing")
		}
	}
	check(1, 1)
	check(2, 0)
	if err := save(ctx, pool, 1, Entry{Source: e.Source, ClientID: e.ClientID, Withdrawn: true, Revision: 3}); err != nil {
		t.Fatal(err)
	}
	check(1, 0)
}
