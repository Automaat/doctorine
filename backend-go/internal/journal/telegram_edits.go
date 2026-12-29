package journal

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Only delivery metadata. Never persist callback data, answers or provider text.
type telegramEdit struct {
	MessageID   int64     `json:"message_id"`
	Kind        string    `json:"kind,omitempty"`
	Answered    int       `json:"answered,omitempty"`
	SignalCount int       `json:"signal_count,omitempty"`
	Result      string    `json:"result"`
	Attempts    int       `json:"attempts,omitempty"`
	Retry       time.Time `json:"retry,omitzero"`
}

func (e telegramEdit) matches(other telegramEdit) bool {
	// Decoding the same offset twice can allocate distinct time zones.
	if !e.Retry.Equal(other.Retry) {
		return false
	}
	e.Retry = other.Retry
	return e == other
}

func (p *progress) enqueue(e telegramEdit) {
	p.Edits = slices.DeleteFunc(p.Edits, func(old telegramEdit) bool { return old.MessageID == e.MessageID })
	// Prefer the latest interaction even during a prolonged provider outage.
	p.Edits = slices.Insert(p.Edits, 0, e)
	p.Edits = p.Edits[:min(len(p.Edits), 16)]
}

func (s *telegramState) queueResult(result string) {
	s.progress.enqueue(telegramEdit{
		MessageID: s.messageID, Kind: s.progress.Kind, Answered: s.progress.Answered, SignalCount: s.progress.SignalCount, Result: result,
	})
}

func (s *telegramState) handled(action string) {
	switch action {
	case "pair":
		s.queueResult("paired")
	case "undo":
		s.queueResult("undone")
	case "skip", "later":
		s.queueResult(action)
	default:
		switch {
		case s.rated:
			s.queueResult("undoable")
		case s.prompt != "":
			s.queueResult("partial")
		default:
			s.queueResult("saved")
		}
	}
}

func (s *telegramState) retirePrompt() {
	if s.prompt == "" {
		return
	}
	s.prompt = ""
	if s.rated || s.progress.Kind == daytimeV2 && s.progress.hasAnswer() {
		s.queueResult("saved")
	} else {
		s.queueResult("expired")
	}
}

func (s *telegramState) retireShortcut() {
	id := s.progress.Shortcut.MessageID
	if id == 0 {
		return
	}
	s.progress.Shortcut = shortcut{}
	for _, e := range s.progress.Edits {
		if e.MessageID == id {
			// Preserve the pending confirmation but invalidate any in-flight keyboard.
			e.Kind = "events"
			e.Attempts = 0
			e.Retry = time.Time{}
			s.progress.enqueue(e)
			return
		}
	}
	s.progress.enqueue(telegramEdit{MessageID: id, Result: "remove"})
}

func (e telegramEdit) render(s telegramState, now time.Time, signals []string) (string, [][]button) {
	rows := [][]button{}
	text := ""
	switch e.Result {
	case "paired":
		text = "✅ Połączono"
	case "undone":
		text = "↩️ Cofnięto"
	case "undoable", "saved":
		text = "✅ Zapisano"
		if e.Result == "undoable" && s.messageID == e.MessageID && s.rated && s.active(now) {
			rows = append(rows, []button{{"Cofnij ocenę", s.prompt + ":undo"}})
		}
	case "skip":
		text = "Pominięto"
	case "later":
		text = "Odłożono o 15 min"
	case "expired":
		text = "Wygasło"
	case "partial":
		if s.messageID != e.MessageID || !s.active(now) {
			text = "Wygasło"
		}
	}
	if e.Kind == daytimeV2 && text != "" {
		return text, rows
	}
	if (e.Answered != 0 || e.SignalCount != 0) && len(interviews[e.Kind]) != 0 {
		return interviewKeyboard(e.Kind, s.prompt+":", e.Answered, false, text, signals)
	}
	if link := s.progress.Shortcut; e.Kind == "quick" && link.MessageID == e.MessageID && link.Nonce != "" && !s.schedule.Paused {
		rows = append(rows, []button{{"Otwórz menu", link.Nonce + ":open"}})
	}
	return text, rows
}

func (s *telegramState) editDue(now time.Time) bool {
	if !s.bound || s.Status == "conflict" || now.Before(s.retryAt) {
		return false
	}
	return s.prompt != "" && !now.Before(s.expires) || s.progress.nextEdit(now).MessageID != 0
}

func (p *progress) nextEdit(now time.Time) telegramEdit {
	for _, e := range p.Edits {
		if !now.Before(e.Retry) {
			return e
		}
	}
	return telegramEdit{}
}

func (b *Telegram) edit(ctx context.Context, e telegramEdit, s telegramState, signals []string) error {
	text, rows := e.render(s, b.now(), signals)
	params := map[string]any{"chat_id": b.chat, "message_id": e.MessageID, "reply_markup": map[string]any{"inline_keyboard": rows}}
	method := "editMessageReplyMarkup"
	if text != "" {
		method = "editMessageText"
		params["text"] = text
	}
	var m telegramMessage
	if err := b.call(ctx, method, params, &m); err != nil {
		return err
	}
	if m.ID != e.MessageID || !b.matches(m.Chat) || !b.sentByBot(m) {
		return errTransport
	}
	return nil
}

// Under the delivery lock, re-read after each network wait. A second replica
// can commit an answer or a settings change while an edit is in flight.
func (b *Telegram) deliverEdit(ctx context.Context, pool *pgxpool.Pool) error {
	var e telegramEdit
	var snapshot telegramState
	var signals []string
	err := b.authorized(ctx, pool, func(tx pgx.Tx, s telegramState) error {
		now := b.now()
		if !s.editDue(now) || s.ack != "" {
			return nil
		}
		expired := s.prompt != "" && !now.Before(s.expires)
		if expired {
			s.retirePrompt()
		}
		e = s.progress.nextEdit(now)
		snapshot = s
		if e.Kind == daytimeV2 && e.Result == "partial" && e.MessageID == s.messageID && !expired {
			var err error
			signals, err = b.selectedSignals(ctx, tx, s)
			return err
		}
		if expired {
			return b.persist(ctx, tx, s)
		}
		return nil
	})
	if err != nil || e.MessageID == 0 {
		return err
	}
	delivery := b.edit(ctx, e, snapshot, signals)
	limit, limited := errors.AsType[*rateLimitError](delivery)
	if limited {
		if err := b.backoff(ctx, pool, limit); err != nil {
			return err
		}
	}
	return b.authorized(ctx, pool, func(tx pgx.Tx, s telegramState) error {
		i := slices.IndexFunc(s.progress.Edits, e.matches)
		if i < 0 {
			return nil
		}
		if delivery != nil && e.Attempts < 2 {
			e.Attempts++
			if !limited {
				e.Retry = b.now().Add(time.Duration(e.Attempts) * 5 * time.Second)
			}
			s.progress.Edits[i] = e
		} else {
			s.progress.Edits = slices.Delete(s.progress.Edits, i, i+1)
		}
		return b.persist(ctx, tx, s)
	})
}

// A withdrawal in Doctorine invalidates the same undo as a Telegram click.
func retireEnergyUndo(ctx context.Context, tx pgx.Tx, owner int, prompt string) error {
	var s telegramState
	err := tx.QueryRow(ctx, `SELECT message_id, progress FROM journal_telegram
 WHERE owner_id=$1 AND status='paired' AND rated AND prompt=$2 AND prompt<>''`, owner, prompt).Scan(&s.messageID, &s.progress)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	s.queueResult("undone")
	_, err = tx.Exec(ctx, `UPDATE journal_telegram SET prompt='',progress=$2 WHERE owner_id=$1`, owner, s.progress)
	return err
}
