package journal

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
)

func TestWeeklyShortcut(t *testing.T) {
	b, enabled, err := loadBot(telegramSettings())
	if err != nil || !enabled {
		t.Fatal(err)
	}
	b.summaryOrigin = "https://app.example.test"
	b.zone = time.FixedZone("west", -10*3600)
	sunday := time.Date(2026, 12, 28, 6, 30, 0, 0, time.UTC)
	s := telegramState{Status: "paired", schedule: schedule{Evening: "20:30", QuietStart: "22:00", QuietEnd: "07:00"}}
	if plan := b.due(s, sunday); plan.kind != "summary" || plan.weekly {
		t.Fatal("legacy schedule changed")
	}
	s.schedule.WeeklyLink = true
	for n := -6; n < 7; n++ {
		plan := b.due(s, sunday.AddDate(0, 0, n))
		if plan.kind != "summary" || plan.weekly != (n == 0) {
			t.Fatal(n, plan)
		}
	}
	s.schedule.Paused = true
	if b.due(s, sunday).kind != "" {
		t.Fatal("pause ignored")
	}
	s.schedule.Paused = false
	s.schedule.QuietStart = "20:30"
	if b.due(s, sunday).kind != "" {
		t.Fatal("quiet ignored")
	}
	s.schedule.QuietStart = "22:00"
	s.retryAt = sunday.Add(time.Minute)
	if b.due(s, sunday).kind != "" {
		t.Fatal("backoff ignored")
	}
	plan := b.due(s, s.retryAt)
	if !plan.weekly {
		t.Fatal("missing shortcut")
	}
	var sent struct {
		Text      string `json:"text"`
		Quiet     bool   `json:"disable_notification"`
		Protected bool   `json:"protect_content"`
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
	s.claim(plan, s.retryAt)
	if _, err := b.send(t.Context(), plan, "not-in-url"); err != nil {
		t.Fatal(err)
	}
	rows := sent.Markup.Rows
	if !sent.Quiet || !sent.Protected || sent.Text != "Czas na wieczorne podsumowanie w Doctorine." || len(rows) != 2 || len(rows[0]) != 1 || rows[0][0]["url"] != b.summaryOrigin+"/journal/evening/2026-12-27" || len(rows[1]) != 1 {
		t.Fatal("unexpected message")
	}
	link := rows[1][0]
	if len(link) != 2 || link["text"] != "Otwórz tydzień" || link["url"] != "https://app.example.test/weekly/summary" {
		t.Fatal(link)
	}
	if b.due(s, sunday.Add(2*time.Minute)).kind != "" {
		t.Fatal("ambiguous response retried")
	}
	b.summaryOrigin = ""
	if got := b.due(s, sunday.AddDate(0, 0, 7)); got.kind != "evening" || got.weekly {
		t.Fatal("no HTTPS origin", got)
	}
}

func TestWeeklyOwnerSnapshot(t *testing.T) {
	b, f, pool, p := pairedInterview(t)
	ctx := t.Context()
	b.summaryOrigin = "https://app.example.test"
	p.Evening = "20:30"
	p.ManualWake = true
	p.Daytime = 1
	p.Window = daytimeWindow{Start: "12:00", End: "14:30"}
	r := chi.NewRouter()
	Register(r, pool, b)
	const base = "/api/journal/"
	const report = `{"account_id":1,"from":"2026-02-01","to":"2026-02-07","question":"all","include_previous":true}`
	post := func(owner int, path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequestWithContext(auth.WithUser(ctx, &auth.User{ID: owner}), http.MethodPost, base+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("%s got %d want %d", path, w.Code, want)
		}
		return w.Body.String()
	}
	save := func(rev int, want int) {
		t.Helper()
		data, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		post(1, "telegram", fmt.Sprintf(`{"account_id":1,"action":"schedule","revision":%d,"schedule":%s}`, rev, data), want)
	}
	const weekly = "telegram/weekly"
	save(0, 200)
	post(1, weekly, report, 403)
	p.WeeklyLink = true
	save(1, 200)
	save(1, 409)
	post(1, weekly, report, 403)
	if err := change(ctx, pool, 1, Consent{Scope: Scope{"doctorine", "journal"}, Granted: true, Revision: 1}); err != nil {
		t.Fatal(err)
	}
	post(2, weekly, strings.Replace(report, `account_id":1`, `account_id":2`, 1), 403)
	post(1, weekly, strings.Replace(report, `account_id":1`, `account_id":2`, 1), 400)
	post(1, weekly, strings.Replace(report, "true", "false", 1), 400)
	post(1, weekly, strings.Replace(report, "all", "private_mood", 1), 400)
	data := post(1, weekly, report, 200)
	if !strings.Contains(data, `"previous":`) || strings.Contains(data, "private_mood") || data != post(1, "comparisons", report, 200) {
		t.Fatal("report diverged")
	}
	state, err := b.state(ctx, pool)
	if err != nil || state.schedule != p || state.revision != 2 || f.sends != 1 {
		t.Fatal("view changed schedule or sent a message", err)
	}
	p.Paused = true
	save(2, 200)
	post(1, weekly, report, 403)
	post(1, "comparisons", report, 200)
	p.Paused = false
	p.WeeklyLink = false
	save(3, 200)
	post(1, weekly, report, 403)
	p.WeeklyLink = true
	save(4, 200)
	post(1, weekly, report, 200)
	if err := change(ctx, pool, 1, Consent{Scope: Scope{"telegram", "journal"}, Revision: 2}); err != nil {
		t.Fatal(err)
	}
	post(1, weekly, report, 403)
	post(1, "comparisons", report, 200)
}
