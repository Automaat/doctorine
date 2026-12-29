package journal

import (
	"context"
	"errors"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The transaction lock spans one poll and commit, including across API replicas.
// Do not lock the account while waiting for updates. Disconnect must stay local.
func (b *Telegram) consumerLock(ctx context.Context, tx pgx.Tx) error {
	var locked bool
	if err := tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock($1)", -b.bot).Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return ErrConflict
	}
	return nil
}

func (b *Telegram) Run(ctx context.Context, pool *pgxpool.Pool) {
	for ctx.Err() == nil {
		delay := time.Second
		if err := b.poll(ctx, pool); err != nil {
			delay = 3 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func (b *Telegram) poll(ctx context.Context, pool *pgxpool.Pool) error {
	before, err := b.state(ctx, pool)
	if err != nil || b.now().Before(before.retryAt) {
		return err
	}
	if before.ack != "" {
		return b.acknowledge(ctx, pool)
	}
	if before.editDue(b.now()) {
		err = b.withDelivery(ctx, pool, func(_ pgx.Tx) error { return b.deliverEdit(ctx, pool) })
		if _, busy := errors.AsType[*rateLimitError](err); err != nil && !busy {
			return err
		}
		before, err = b.state(ctx, pool)
		if err != nil || b.now().Before(before.retryAt) {
			return err
		}
	}
	if b.scheduledDue(ctx, pool, before, b.now()).kind != "" {
		_, err = b.action(ctx, pool, "scheduled")
		return err
	}
	if !before.listening(b.now()) {
		return nil
	}
	var answer bool
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := b.consumerLock(ctx, tx); err != nil {
			return err
		}
		updates, transportErr := b.batch(ctx, tx, before)
		if limit, ok := errors.AsType[*rateLimitError](transportErr); ok {
			return b.backoff(ctx, pool, limit)
		}
		if transportErr != nil && !errors.Is(transportErr, errTransport) && !errors.Is(transportErr, errConsumer) {
			return transportErr
		}
		if transportErr == nil && len(updates) == 0 {
			return nil
		}
		if err := lockOwner(ctx, tx, b.owner); err != nil {
			return err
		}
		if err := RequireConsent(ctx, tx, b.owner, "telegram", "journal"); err != nil {
			return err
		}
		s, err := b.state(ctx, tx)
		if err != nil || s.prompt != before.prompt || !s.listening(b.now()) {
			return err
		}
		if transportErr != nil {
			s.failure(transportErr, b.now())
			return b.persist(ctx, tx, s)
		}
		for _, u := range updates {
			if u.ID < s.offset || u.ID < 0 || u.ID == math.MaxInt64 {
				continue
			}
			s.offset = u.ID + 1
			s.lastUpdate = b.now()
			if !b.valid(u.Callback, s, s.lastUpdate) {
				continue
			}
			open := s.openRequest(u.Callback.Data)
			action := strings.TrimPrefix(u.Callback.Data, s.prompt+":")
			accepted, err := b.apply(ctx, tx, &s, u.Callback.Data)
			if err != nil {
				return err
			}
			if accepted {
				s.progress.ReminderAt = time.Time{}
				if !open {
					s.handled(action)
				}
				s.ack = u.Callback.ID
				s.ackUntil = b.now().Add(15 * time.Second)
				answer = true
				// Leave the tail unconfirmed until this action is durable and answered.
				break
			}
		}
		return b.persist(ctx, tx, s)
	})
	if err != nil || !answer {
		return err
	}
	return b.acknowledge(ctx, pool)
}

// Retry a smaller batch at the same offset. A single oversized update must
// remain unconfirmed because its identity and contents are unknown.
func (b *Telegram) batch(ctx context.Context, tx pgx.Tx, before telegramState) ([]telegramUpdate, error) {
	for size := 20; ; size /= 2 {
		s, err := b.state(ctx, tx)
		if err != nil || s.prompt != before.prompt || s.offset != before.offset || s.ack != "" ||
			!s.listening(b.now()) || b.now().Before(s.retryAt) {
			return nil, err
		}
		var granted bool
		if err := tx.QueryRow(ctx, `SELECT granted FROM source_consents
    WHERE owner_id=$1 AND source='telegram' AND purpose='journal'`, b.owner).Scan(&granted); err != nil || !granted {
			return nil, err
		}
		updates, err := b.updates(ctx, before.offset, 10, size)
		if size == 1 || !errors.Is(err, errOversized) {
			return updates, err
		}
	}
}

// Answer only after the journal revision and cursor commit together. Retrying
// an answer after a restart must never replay the journal mutation.
func (b *Telegram) acknowledge(ctx context.Context, pool *pgxpool.Pool) error {
	return b.withDelivery(ctx, pool, func(_ pgx.Tx) error {
		var ack string
		err := b.authorized(ctx, pool, func(tx pgx.Tx, s telegramState) error {
			if s.ack == "" || b.now().Before(s.retryAt) {
				return nil
			}
			if b.now().Before(s.ackUntil) && s.Status == "paired" {
				ack = s.ack
				return nil
			}
			s.ack = ""
			return b.persist(ctx, tx, s)
		})
		if err != nil {
			return err
		}
		if ack == "" {
			return b.deliverEdit(ctx, pool)
		}
		var ok bool
		delivery := b.call(ctx, "answerCallbackQuery", map[string]string{"callback_query_id": ack}, &ok)
		if limit, ok := errors.AsType[*rateLimitError](delivery); ok {
			return b.backoff(ctx, pool, limit)
		}
		// A stale or unreachable acknowledgment cannot block the next update.
		err = b.authorized(ctx, pool, func(tx pgx.Tx, s telegramState) error {
			if s.ack != ack {
				return nil
			}
			s.ack = ""
			return b.persist(ctx, tx, s)
		})
		if err != nil {
			return err
		}
		return b.deliverEdit(ctx, pool)
	})
}

var callbackID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func (b *Telegram) valid(c telegramCallback, s telegramState, now time.Time) bool {
	m := c.Message
	if !callbackID.MatchString(c.ID) || c.Inline != "" || c.From.ID != b.user || c.From.Bot == nil || *c.From.Bot ||
		!b.matches(m.Chat) || m.Date == nil || *m.Date < 0 || *m.Date > now.Unix()+5 {
		return false
	}
	// Telegram can return only chat, message ID and date zero for an old
	// shortcut. This form may request a new menu but never record an entry.
	accessible := *m.Date > 0 && b.sentByBot(m)
	if s.openRequest(c.Data) {
		inaccessible := *m.Date == 0 && m.From == nil && m.Forward == nil && m.ForwardDate == 0 && !m.Automatic
		return (accessible || inaccessible) && m.ID == s.progress.Shortcut.MessageID && !s.schedule.Paused && !s.schedule.quiet(now.In(b.zone)) &&
			!s.active(now) && !now.Before(s.nextSend) && !now.Before(s.progress.OpenUntil)
	}
	return accessible && s.active(now) && m.ID == s.messageID &&
		now.Sub(time.Unix(*m.Date, 0)) < responseLifetime(s.progress.Kind) &&
		strings.HasPrefix(c.Data, s.prompt+":")
}

func (b *Telegram) apply(ctx context.Context, tx pgx.Tx, s *telegramState, data string) (bool, error) {
	action := strings.TrimPrefix(data, s.prompt+":")
	if s.Status == "pending" {
		if action != "pair" {
			return false, nil
		}
		s.Status = "paired"
		s.prompt = ""
		s.nextSend = time.Time{}
		return true, nil
	}
	if s.Status != "paired" {
		return false, nil
	}
	if s.openRequest(data) {
		s.progress.OpenUntil = b.now().Add(promptLifetime)
		return true, nil
	}
	if s.progress.Kind != "" && s.progress.Kind != "menu" {
		return b.applyButtons(ctx, tx, s, action)
	}
	entry := Entry{Source: "telegram", ClientID: s.prompt, Revision: 1}
	switch {
	case !s.rated && len(action) == 1 && action[0] >= '1' && action[0] <= '5':
		entry.Observation = Observation{
			Kind: "check_in", ObservedAt: b.now().In(b.zone).Format("2006-01-02T15:04:05.000000Z07:00"),
			Timezone: b.zone.String(), Scores: map[string]int{"energy": int(action[0] - '0')},
		}
		if !entry.validate() {
			return false, ErrConflict
		}
		s.rated = true
	case s.rated && action == "undo":
		entry.Revision = 2
		entry.Withdrawn = true
		s.prompt = ""
	default:
		return false, nil
	}
	var origin telegramOrigin
	if !entry.Withdrawn {
		origin = telegramOrigin{"menu", entry.ObservedAt}
	}
	if err := saveLocked(ctx, tx, b.owner, entry, origin); err != nil {
		return false, err
	}
	return true, nil
}
