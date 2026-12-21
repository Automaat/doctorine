package reminders

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func config() map[string]string {
	return map[string]string{
		"DOCTORINE_TELEGRAM_ENABLED":          "true",
		"DOCTORINE_TELEGRAM_BOT_TOKEN":        "123:synthetic",
		"DOCTORINE_TELEGRAM_VERIFIED_CHAT_ID": "4242",
		"DOCTORINE_TELEGRAM_ORIGIN":           "https://demo.invalid",
		"DOCTORINE_TELEGRAM_TIMEZONE":         "Europe/Warsaw",
	}
}

func TestOptIn(t *testing.T) {
	for key, invalid := range map[string]string{
		"DOCTORINE_TELEGRAM_ENABLED":          "",
		"DOCTORINE_TELEGRAM_BOT_TOKEN":        "123:synthetic/other",
		"DOCTORINE_TELEGRAM_VERIFIED_CHAT_ID": "-42",
		"DOCTORINE_TELEGRAM_ORIGIN":           "https://demo.invalid/login?token=synthetic",
		"DOCTORINE_TELEGRAM_TIMEZONE":         "Local",
	} {
		c := config()
		c[key] = invalid
		_, enabled, err := Load(func(k string) string { return c[k] })
		if enabled || (err == nil) != (invalid == "") || err != nil && strings.Contains(err.Error(), "synthetic") {
			t.Errorf("accepted or exposed invalid %s", key)
		}
	}
}

type fakeAPI struct {
	checks    atomic.Int32
	sends     atomic.Int32
	verify    func(http.ResponseWriter)
	send      func(http.ResponseWriter)
	wantCount int
}

func (f *fakeAPI) bot(t *testing.T) *Telegram {
	t.Helper()
	c := config()
	bot, enabled, err := Load(func(k string) string { return c[k] })
	if !enabled || err != nil {
		t.Fatal("valid synthetic config rejected")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Error("expected POST")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		expected := map[string]any{"chat_id": float64(4242)}
		switch r.URL.Path {
		case "/getChat":
			f.checks.Add(1)
			if f.verify != nil {
				f.verify(w)
			} else {
				fmt.Fprint(w, private)
			}
		case "/sendMessage":
			f.sends.Add(1)
			expected["text"] = fmt.Sprintf("Reminders: %d\nSign in: https://demo.invalid/login", f.wantCount)
			expected["protect_content"] = true
			expected["link_preview_options"] = map[string]any{"is_disabled": true}
			if f.send != nil {
				f.send(w)
			} else {
				fmt.Fprint(w, `{"ok":true,"result":{"message_id":7,"chat":{"type":"private","id":4242}}}`)
			}
		default:
			t.Error("unexpected Telegram method")
		}
		if !reflect.DeepEqual(body, expected) {
			t.Errorf("unexpected Telegram request: %v", body)
		}
	}))
	t.Cleanup(server.Close)
	bot.endpoint = server.URL + "/"
	return &bot
}

const private = `{"ok":true,"result":{"type":"private","id":4242}}`

func TestPrivateChatAndRedactedDigest(t *testing.T) {
	for _, reply := range []string{
		`{"ok":true,"result":{"type":"group","id":4242}}`,
		`{"ok":true,"result":{"type":"private","id":41}}`,
		`{"ok":false,"description":"synthetic"}`,
	} {
		f := fakeAPI{verify: func(w http.ResponseWriter) { fmt.Fprint(w, reply) }}
		if f.bot(t).verify(t.Context()) {
			t.Error("wrong chat accepted")
		}
	}
	f := fakeAPI{wantCount: 3}
	bot := f.bot(t)
	if !bot.verify(t.Context()) || !bot.send(t.Context(), 3) {
		t.Fatal("private send failed")
	}
}

func TestLocalWindowAcrossDST(t *testing.T) {
	api := fakeAPI{}
	bot := api.bot(t)
	for instant, day := range map[string]string{
		"2026-03-28T07:59:59Z": "",
		"2026-03-28T08:00:00Z": "2026-03-28",
		"2026-03-29T06:59:59Z": "",
		"2026-03-29T07:00:00Z": "2026-03-29",
		"2026-03-29T19:00:00Z": "",
		"2026-10-25T00:30:00Z": "",
		"2026-10-25T01:30:00Z": "",
		"2026-10-25T07:59:59Z": "",
		"2026-10-25T08:00:00Z": "2026-10-25",
		"2026-10-25T19:59:59Z": "2026-10-25",
		"2026-10-25T20:00:00Z": "",
	} {
		at, err := time.Parse(time.RFC3339, instant)
		if err != nil || bot.day(at) != day {
			t.Errorf("%s got %s, want %s", instant, bot.day(at), day)
		}
	}
}
