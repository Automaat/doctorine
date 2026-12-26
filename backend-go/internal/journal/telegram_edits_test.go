package journal

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type fakeEdit struct {
	Chat   int64  `json:"chat_id"`
	ID     int64  `json:"message_id"`
	Text   string `json:"text"`
	Markup struct {
		Rows [][]button `json:"inline_keyboard"`
	} `json:"reply_markup"`
}

func (f *fakeTelegram) checkEdit(id int64, text string, rows [][]button) {
	f.t.Helper()
	if len(f.edits) == 0 {
		f.t.Fatal("missing Telegram edit")
	}
	got := f.edits[len(f.edits)-1]
	if got.ID != id || got.Text != text || !reflect.DeepEqual(got.Markup.Rows, rows) {
		f.t.Fatalf("got edit %+v, want %d %q %+v", got, id, text, rows)
	}
}

func TestTelegramRetryIdentity(t *testing.T) {
	retry := time.Date(2026, 1, 1, 9, 0, 0, 0, time.FixedZone("", 19800))
	queued := telegramEdit{MessageID: 2, Kind: "morning", Answered: 1, Result: "partial", Attempts: 1, Retry: retry}
	delivered := queued
	delivered.Retry = retry.In(time.FixedZone("", 19800))
	if !queued.matches(delivered) {
		t.Fatal("same retry lost after timezone change")
	}
	for _, change := range []func(*telegramEdit){
		func(e *telegramEdit) { e.Retry = e.Retry.Add(time.Nanosecond) },
		func(e *telegramEdit) { e.MessageID++ },
		func(e *telegramEdit) { e.Kind = "evening" },
		func(e *telegramEdit) { e.Answered++ },
		func(e *telegramEdit) { e.Result = "expired" },
		func(e *telegramEdit) { e.Attempts++ },
	} {
		newer := queued
		change(&newer)
		if newer.matches(delivered) {
			t.Fatal("late reply matched a different edit")
		}
	}
}

func TestTelegramEnergyEdits(t *testing.T) {
	ctx := t.Context()
	b, f, pool, _ := pairedInterview(t)
	f.checkEdit(1, "✅ Połączono", [][]button{})
	s, err := b.action(ctx, pool, "menu")
	if err != nil {
		t.Fatal(err)
	}
	undo := s.prompt + ":undo"
	f.queue = append(f.queue, f.callback(2, s.prompt+":4"), f.callback(3, s.prompt+":5"), f.callback(4, undo), f.callback(5, undo))
	if err = b.poll(ctx, pool); err != nil {
		t.Fatal(err)
	}
	f.checkEdit(2, "✅ Zapisano", [][]button{{{"Cofnij ocenę", undo}}})
	if err = fakeBot(t, f).poll(ctx, pool); err != nil {
		t.Fatal(err)
	}
	f.checkEdit(2, "↩️ Cofnięto", [][]button{})
	if err = b.poll(ctx, pool); err != nil || f.sends != 2 || f.acks != 3 || len(f.edits) != 3 {
		t.Fatal("duplicate effect", err)
	}
	entries, err := list(ctx, pool, 1, "2000-01-01", "2099-12-31", true)
	if err != nil || len(entries) != 2 {
		t.Fatal("duplicate revision", err)
	}
}

func (f *fakeTelegram) poll(b *Telegram, pool *pgxpool.Pool) {
	f.t.Helper()
	if err := b.poll(f.t.Context(), pool); err != nil {
		f.t.Fatal(err)
	}
}

func TestTelegramConcurrentInterviewEdits(t *testing.T) {
	ctx := t.Context()
	b, f, pool, p := pairedInterview(t)
	if _, err := b.configure(ctx, pool, 0, p, false); err != nil {
		t.Fatal(err)
	}
	f.poll(b, pool)
	a, bRow, c, skip := f.buttons[0], f.buttons[1], f.buttons[2], f.buttons[6][0]
	f.queue = append(f.queue, f.callback(2, a[2].Data), f.callback(3, a[4].Data), f.callback(4, c[0].Data), f.callback(5, bRow[3].Data))
	// Commit C while the edit for A awaits a response on another replica.
	late := false
	f.onCall = func(method string) {
		if method != "editMessageText" {
			return
		}
		f.onCall = nil
		replica := fakeBot(t, f)
		replica.zone = b.zone
		if _, ok := errors.AsType[*rateLimitError](replica.poll(ctx, pool)); !ok {
			t.Fatal("second delivery must defer")
		}
		late = true
	}
	f.poll(b, pool)
	if !late {
		t.Fatal("missing concurrent edit")
	}
	const intro = "Dzień dobry! Zanim sprawdzisz pomiary, oceń swój poranek. 1 – wcale, 5 – bardzo. Wystarczy jedna odpowiedź. Masz 30 minut od wysłania."
	const legend = "\nA · Jak bardzo czujesz się wyspany? ✅\nB · Ile masz teraz energii?\nC · W jakim nastroju się obudziłeś? (1 zły, 5 dobry)"
	const tail = "\nD · Jak trudno było Ci wstać?\nE · Jak bardzo chce Ci się jeszcze spać?\nF · Jak bardzo chce Ci się zacząć dzień?\nWięcej w Doctorine → Dziennik → Dodaj wpis → Poranek."
	d, e, g := f.buttons[3], f.buttons[4], f.buttons[5]
	f.checkEdit(2, intro+legend+tail, [][]button{bRow, c, d, e, g, {skip}})
	f.poll(b, pool)
	f.checkEdit(2, intro+legend+" ✅"+tail, [][]button{bRow, d, e, g, {skip}})
	f.poll(b, pool)
	f.checkEdit(2, intro+strings.Replace(legend, "energii?", "energii? ✅", 1)+" ✅"+tail, [][]button{d, e, g, {skip}})
	entries, err := list(ctx, pool, 1, "2000-01-01", "2099-12-31", true)
	if err != nil || len(entries) != 3 || f.sends != 2 || f.acks != 4 {
		t.Fatal("lost or repeated answer", err)
	}
}

func TestTelegramEditRetries(t *testing.T) {
	for _, failure := range []string{"editMessageText", "editMessageText-timeout", "answerCallbackQuery-timeout"} {
		t.Run(failure, func(t *testing.T) {
			ctx := t.Context()
			b, f, pool, _ := pairedInterview(t)
			s, err := b.action(ctx, pool, "menu")
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now()
			f.now = func() time.Time { return now }
			b.now = f.now
			f.fail = failure
			f.queue = append(f.queue, f.callback(2, s.prompt+":2"), f.callback(3, s.prompt+":1"), f.callback(4, s.prompt+":undo"))
			f.poll(b, pool)
			latest, err := b.state(ctx, pool)
			if err != nil || latest.ack != "" || latest.offset != 3 || !latest.rated {
				t.Fatal("lost committed rating", err)
			}
			restart := fakeBot(t, f)
			f.fail = ""
			switch failure {
			case "editMessageText":
				calls := f.calls
				f.poll(restart, pool)
				if latest.retryAt.Before(now.Add(32*time.Second)) || f.calls != calls {
					t.Fatal("edit backoff lost on restart")
				}
				now = now.Add(34 * time.Second)
			case "editMessageText-timeout":
				if len(latest.progress.Edits) != 1 {
					t.Fatal("lost pending edit")
				}
			default:
				f.checkEdit(2, "✅ Zapisano", [][]button{{{"Cofnij ocenę", s.prompt + ":undo"}}})
			}
			f.poll(restart, pool)
			f.checkEdit(2, "↩️ Cofnięto", [][]button{})
			now = now.Add(time.Minute)
			calls := f.calls
			f.poll(restart, pool)
			entries, err := list(ctx, pool, 1, "2000-01-01", "2099-12-31", true)
			if err != nil || len(entries) != 2 || f.calls != calls || f.sends != 2 {
				t.Fatal("stale edit or action replayed", err)
			}
		})
	}
}

func TestTelegramUndoRetirement(t *testing.T) {
	for _, reason := range []string{"expiry", "replacement", "withdrawal"} {
		t.Run(reason, func(t *testing.T) {
			ctx := t.Context()
			b, f, pool, _ := pairedInterview(t)
			s, err := b.action(ctx, pool, "menu")
			if err != nil {
				t.Fatal(err)
			}
			f.queue = append(f.queue, f.callback(2, s.prompt+":5"))
			f.poll(b, pool)
			f.checkEdit(2, "✅ Zapisano", [][]button{{{"Cofnij ocenę", s.prompt + ":undo"}}})
			now := time.Now().Add(11 * time.Second)
			f.now = func() time.Time { return now }
			b.now = f.now
			want := "✅ Zapisano"
			switch reason {
			case "expiry":
				now = now.Add(promptLifetime)
			case "replacement":
				if _, err = b.action(ctx, pool, "menu"); err != nil {
					t.Fatal(err)
				}
			case "withdrawal":
				if err = save(ctx, pool, 1, Entry{Source: "telegram", ClientID: s.prompt, Revision: 2, Withdrawn: true}); err != nil {
					t.Fatal(err)
				}
				want = "↩️ Cofnięto"
			}
			f.queue = append(f.queue, f.callback(3, s.prompt+":undo"))
			f.poll(fakeBot(t, f), pool)
			f.checkEdit(2, want, [][]button{})
			if f.acks != 2 || len(f.edits) != 3 {
				t.Fatal("stale undo accepted")
			}
		})
	}
}

func TestTelegramEditBinding(t *testing.T) {
	b, f, pool, _ := pairedInterview(t)
	s, err := b.action(t.Context(), pool, "quick")
	if err != nil {
		t.Fatal(err)
	}
	for i, parts := range [][2]string{{`"id":71`, `"id":72`}, {`"private","id":42`, `"private","id":43`}, {`"message_id":2`, `"message_id":1`}, {`"id":42`, `"id":43`}} {
		f.queue = append(f.queue, strings.Replace(f.callback(i+2, s.prompt+":meal"), parts[0], parts[1], 1))
	}
	f.poll(b, pool)
	if len(f.edits) != 1 || f.acks != 1 {
		t.Fatal("edited for foreign callback")
	}
	f.queue = append(f.queue, f.callback(6, s.prompt+":meal"))
	f.fail = "editMessageText-timeout"
	f.poll(b, pool)
	now := time.Now().Add(6 * time.Second)
	f.now = func() time.Time { return now }
	f.fail = ""
	other := fakeBot(t, f)
	other.binding[0] ^= 1
	calls := f.calls
	f.poll(other, pool)
	if f.calls != calls {
		t.Fatal("edit escaped binding")
	}
	f.poll(fakeBot(t, f), pool)
	f.checkEdit(2, "✅ Zapisano", [][]button{{{"Otwórz menu", s.prompt + ":open"}}})
	if len(f.edits) != 2 || f.sends != 2 {
		t.Fatal("extra confirmation")
	}
}

func TestTelegramRevokeDuringEdit(t *testing.T) {
	ctx := t.Context()
	b, f, pool, _ := pairedInterview(t)
	s, err := b.action(ctx, pool, "menu")
	if err != nil {
		t.Fatal(err)
	}
	f.queue = append(f.queue, f.callback(2, s.prompt+":2"))
	f.onCall = func(method string) {
		if method == "editMessageText" {
			if err := change(ctx, pool, 1, Consent{Scope: Scope{"telegram", "journal"}, Granted: false, Revision: 2}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err = b.poll(ctx, pool); !errors.Is(err, ErrDenied) {
		t.Fatal("expected revoked grant", err)
	}
	calls := f.calls
	f.poll(fakeBot(t, f), pool)
	var clean bool
	if err = pool.QueryRow(ctx, `SELECT status='disconnected' AND length(binding)=0 AND progress='{}'
 AND pending_ack='' AND (SELECT count(*) FROM journal_entries)=1 FROM journal_telegram WHERE owner_id=1`).Scan(&clean); err != nil || !clean || f.calls != calls {
		t.Fatal("late edit restored state or lost committed entry", err)
	}
}

func TestTelegramSettingsDuringSend(t *testing.T) {
	for _, kind := range []string{"menu", "quick", "scheduled"} {
		t.Run(kind, func(t *testing.T) {
			ctx := t.Context()
			b, f, pool, p := pairedInterview(t)
			var revision int64
			if kind == "scheduled" {
				if _, err := b.configure(ctx, pool, 0, p, false); err != nil {
					t.Fatal(err)
				}
				revision++
			}
			f.onCall = func(method string) {
				if method == "sendMessage" {
					if _, err := b.configure(ctx, pool, revision, schedule{}, true); err != nil {
						t.Fatal(err)
					}
				}
			}
			if _, err := b.action(ctx, pool, kind); !errors.Is(err, ErrConflict) {
				t.Fatal("expected changed settings", err)
			}
			f.onCall = nil
			f.queue = append(f.queue, f.callback(2, f.buttons[0][0].Data))
			f.poll(b, pool)
			f.checkEdit(2, "Wygasło", [][]button{})
			s, err := b.state(ctx, pool)
			if err != nil || s.revision != revision+1 || s.prompt != "" || s.progress.Shortcut.Nonce != "" || f.sends != 2 || f.acks != 1 {
				t.Fatal("superseded prompt became active", err)
			}
		})
	}
}

func TestTelegramRetireShortcutEdits(t *testing.T) {
	for _, when := range []string{"settled", "in flight", "retrying"} {
		t.Run(when, func(t *testing.T) {
			ctx := t.Context()
			b, f, pool, _ := pairedInterview(t)
			now := time.Now()
			f.now = func() time.Time { return now }
			b.now = f.now
			s, err := b.action(ctx, pool, "quick")
			if err != nil {
				t.Fatal(err)
			}
			hide := func() {
				if _, err := b.configure(ctx, pool, s.revision, schedule{}, true); err != nil {
					t.Fatal(err)
				}
			}
			f.queue = append(f.queue, f.callback(2, s.prompt+":nap"))
			switch when {
			case "settled":
				f.poll(b, pool)
				f.checkEdit(2, "✅ Zapisano", [][]button{{{"Otwórz menu", s.prompt + ":open"}}})
				now = now.Add(11 * time.Second)
				if _, err = b.action(ctx, pool, "quick"); err != nil {
					t.Fatal(err)
				}
				f.poll(b, pool)
				f.checkEdit(2, "", [][]button{})
				return
			case "in flight":
				f.onCall = func(method string) {
					if method == "editMessageText" {
						f.onCall = nil
						hide()
					}
				}
				f.poll(b, pool)
				f.checkEdit(2, "✅ Zapisano", [][]button{{{"Otwórz menu", s.prompt + ":open"}}})
			case "retrying":
				f.fail = "editMessageText-timeout"
				f.poll(b, pool)
				now = now.Add(6 * time.Second)
				f.poll(b, pool)
				hide()
				f.poll(b, pool)
				now = now.Add(6 * time.Second)
				f.fail = ""
			}
			f.poll(b, pool)
			f.checkEdit(2, "✅ Zapisano", [][]button{})
		})
	}
}

func TestTelegramHideInvalidSnooze(t *testing.T) {
	b, f, pool, p := pairedInterview(t)
	now := time.Date(2027, 1, 1, 21, 50, 0, 0, b.zone)
	f.now = func() time.Time { return now }
	b.now = f.now
	p.Evening = "21:50"
	if _, err := b.configure(t.Context(), pool, 0, p, false); err != nil {
		t.Fatal(err)
	}
	f.poll(b, pool)
	if len(f.buttons) != 5 || len(f.buttons[4]) != 1 || f.buttons[4][0].Text != "Pomiń" {
		t.Fatal("offered snooze into quiet hours")
	}
}
