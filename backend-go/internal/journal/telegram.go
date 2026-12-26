package journal

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
)

const (
	promptLifetime    = 5 * time.Minute
	interviewLifetime = 30 * time.Minute
)

func responseLifetime(kind string) time.Duration {
	if len(interviews[kind]) > 0 {
		return interviewLifetime
	}
	return promptLifetime
}

type telegramState struct {
	Status            string `json:"status"`
	schedule          schedule
	revision          int64
	progress          progress
	bound             bool
	prompt            string
	messageID         int64
	expires           time.Time
	rated             bool
	offset            int64
	lastUpdate        time.Time
	ack               string
	ackUntil          time.Time
	retryAt, nextSend time.Time
}

func (s *telegramState) active(now time.Time) bool {
	return (s.Status == "pending" || s.Status == "paired") && s.prompt != "" && now.Before(s.expires)
}

func (b *Telegram) HasOwner(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	var exists bool
	err := pool.QueryRow(ctx, "SELECT EXISTS(SELECT FROM users WHERE id=$1)", b.owner).Scan(&exists)
	return exists, err
}

type querier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (b *Telegram) state(ctx context.Context, q querier) (telegramState, error) {
	var s telegramState
	err := q.QueryRow(ctx, `SELECT status,binding=$2,prompt,message_id,expires_at,rated,next_update,retry_at,next_send,pending_ack,ack_until,last_update_at,schedule,schedule_revision,progress
 FROM journal_telegram WHERE owner_id=$1 AND (binding=$2 OR (status='disconnected' AND length(binding)=0))`, b.owner, b.binding[:]).Scan(
		&s.Status, &s.bound, &s.prompt, &s.messageID, &s.expires, &s.rated, &s.offset, &s.retryAt, &s.nextSend, &s.ack, &s.ackUntil, &s.lastUpdate, &s.schedule, &s.revision, &s.progress)
	if errors.Is(err, pgx.ErrNoRows) {
		return telegramState{Status: "disconnected"}, nil
	}
	if s.Status == "pending" && !s.active(b.now()) {
		s.Status = "disconnected"
	}
	// After a quiet week Telegram can choose a lower ID. A high offset
	// permanently confirms it, so reset before any probe or long poll.
	if b.now().Sub(s.lastUpdate) > 6*24*time.Hour {
		s.offset = 0
	}
	return s, err
}

func (b *Telegram) persist(ctx context.Context, tx pgx.Tx, s telegramState) error {
	_, err := tx.Exec(ctx, `INSERT INTO journal_telegram
 (owner_id,binding,status,prompt,message_id,expires_at,rated,next_update,retry_at,next_send,pending_ack,ack_until,last_update_at,schedule,schedule_revision,progress)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16) ON CONFLICT(owner_id) DO UPDATE SET
 binding=excluded.binding,status=excluded.status,prompt=excluded.prompt,message_id=excluded.message_id,
 expires_at=excluded.expires_at,rated=excluded.rated,next_update=excluded.next_update,
 retry_at=excluded.retry_at,next_send=excluded.next_send,pending_ack=excluded.pending_ack,ack_until=excluded.ack_until,
 last_update_at=excluded.last_update_at,schedule=excluded.schedule,schedule_revision=excluded.schedule_revision,progress=excluded.progress`,
		b.owner, b.binding[:], s.Status, s.prompt, s.messageID, s.expires, s.rated, s.offset, s.retryAt, s.nextSend, s.ack, s.ackUntil, s.lastUpdate, s.schedule, s.revision, s.progress)
	return err
}

// Keep only the account's cooldowns. Re-pairing cannot shorten a provider backoff.
func disconnectTelegram(ctx context.Context, tx pgx.Tx, owner int) error {
	_, err := tx.Exec(ctx, `UPDATE journal_telegram SET status='disconnected',binding='',prompt='',message_id=0,
 expires_at='epoch',rated=false,next_update=0,last_update_at='epoch',pending_ack='',ack_until='epoch',
 schedule='{}',progress='{}',schedule_revision=schedule_revision+1
 WHERE owner_id=$1`, owner)
	return err
}

type telegramHandler struct {
	pool *pgxpool.Pool
	bot  *Telegram
}

func (h telegramHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	ctx := r.Context()
	owner := auth.OwnerID(ctx)
	if h.bot == nil || h.bot.owner != owner {
		if r.Method == http.MethodGet {
			respond(w, telegramState{Status: "unavailable"}, nil)
		} else {
			respond(w, nil, ErrDenied)
		}
		return
	}
	if r.Method == http.MethodGet {
		if r.URL.RawQuery != "" {
			httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid Telegram request")
			return
		}
		state, err := h.bot.state(ctx, h.pool)
		respond(w, h.bot.view(state), err)
		return
	}
	var req telegramRequest
	if !decode(w, r, &req) || req.AccountID != owner || !req.valid() {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid Telegram action")
		return
	}
	if req.Action == "wake" {
		state, err := h.bot.requestWake(ctx, h.pool, *req.Revision, req.WakeDay)
		respond(w, h.bot.view(state), err)
		return
	}
	if req.Revision != nil {
		var settings schedule
		if req.Schedule != nil {
			settings = *req.Schedule
		}
		state, err := h.bot.configure(ctx, h.pool, *req.Revision, settings, req.Action == "hide")
		if errors.Is(err, errDaytimeWindow) {
			httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid Telegram action")
			return
		}
		respond(w, h.bot.view(state), err)
		return
	}
	state, err := h.bot.action(ctx, h.pool, req.Action)
	var limit *rateLimitError
	switch {
	case errors.As(err, &limit):
		httputil.WriteDetailError(w, http.StatusTooManyRequests, "Please wait before retrying")
	case errors.Is(err, errConsumer), errors.Is(err, errTransport):
		httputil.WriteDetailError(w, http.StatusServiceUnavailable, "Telegram unavailable")
	default:
		respond(w, h.bot.view(state), err)
	}
}

func (s *telegramState) failure(err error, now time.Time) {
	if errors.Is(err, errConsumer) {
		s.Status = "conflict"
		s.prompt = ""
		return
	}
	// A send and an existing long poll can fail concurrently.
	if until := now.Add(5 * time.Second); until.After(s.retryAt) {
		s.retryAt = until
	}
}

// A provider cooldown outlives consent. Never recreate the row or touch
// the binding, cursor or journal when a late 429 arrives.
func (b *Telegram) backoff(ctx context.Context, pool *pgxpool.Pool, limit *rateLimitError) error {
	until := b.now().Add(limit.after)
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := lockOwner(ctx, tx, b.owner); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE journal_telegram SET retry_at=$3 WHERE owner_id=$1
 AND (binding=$2 OR (status='disconnected' AND length(binding)=0)) AND retry_at<$3`,
			b.owner, b.binding[:], until)
		return err
	})
}

// Serialize outbound requests across replicas without holding account rows
// during network I/O. Disconnect and revocation never take this lock.
func (b *Telegram) withDelivery(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var locked bool
		if err := tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock('journal_telegram'::regclass::int,$1)", b.owner).Scan(&locked); err != nil {
			return err
		}
		if !locked {
			return &rateLimitError{}
		}
		return fn(tx)
	})
}

func (b *Telegram) authorized(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx, telegramState) error) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := lockOwner(ctx, tx, b.owner); err != nil {
			return err
		}
		if err := RequireConsent(ctx, tx, b.owner, "telegram", "journal"); err != nil {
			return err
		}
		s, err := b.state(ctx, tx)
		if err != nil {
			return err
		}
		return fn(tx, s)
	})
}

func (b *Telegram) action(ctx context.Context, pool *pgxpool.Pool, action string) (telegramState, error) {
	if action == "disconnect" {
		return telegramState{Status: "disconnected"}, pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if err := lockOwner(ctx, tx, b.owner); err != nil {
				return err
			}
			return disconnectTelegram(ctx, tx, b.owner)
		})
	}

	pair := action == "pair"
	plan := deliveryPlan{kind: action}
	var s telegramState
	err := b.withDelivery(ctx, pool, func(lock pgx.Tx) error {
		var probe bool
		err := b.authorized(ctx, pool, func(tx pgx.Tx, current telegramState) error {
			s = current
			if action == "scheduled" {
				plan = b.scheduledDue(ctx, tx, s, b.now())
				if plan.kind == "" {
					return ErrConflict
				}
			} else if (pair && s.Status != "disconnected") || (!pair && ((action != "menu" && action != "quick") || s.Status != "paired")) {
				return ErrConflict
			}
			if action == "quick" && s.schedule.Paused {
				return ErrConflict
			}
			if b.now().Before(s.nextSend) || b.now().Before(s.retryAt) {
				return &rateLimitError{}
			}
			probe = !s.listening(b.now())
			if probe || action == "scheduled" {
				if err := b.consumerLock(ctx, lock); err != nil {
					if errors.Is(err, ErrConflict) {
						return &rateLimitError{}
					}
					return err
				}
			}
			// Even a first pairing needs a binding that disconnect can invalidate.
			if pair {
				return b.persist(ctx, tx, s)
			}
			return nil
		})
		if err != nil {
			return err
		}
		return b.issue(ctx, pool, &s, plan, probe)
	})
	return s, err
}

func (b *Telegram) issue(ctx context.Context, pool *pgxpool.Pool, s *telegramState, plan deliveryPlan, probe bool) error {
	requestCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	steps := []func(context.Context) error{b.checkWebhook, b.checkChat}
	if probe {
		steps = append(steps, func(ctx context.Context) error {
			_, err := b.updates(ctx, s.offset, 0, 1)
			return err
		})
	}
	nonce := rand.Text()
	var id int64
	steps = append(steps, func(ctx context.Context) error {
		var err error
		visible := plan
		visible.snoozed = plan.snoozed || !s.schedule.canSnooze(b.now().In(b.zone))
		id, err = b.send(ctx, visible, nonce)
		return err
	})

	// A poll can commit while a menu is being sent. Always use its latest
	// cursor, rating, acknowledgment and backoff rather than the old snapshot.
	var delivery error
	for i, step := range steps {
		err := b.authorized(requestCtx, pool, func(tx pgx.Tx, current telegramState) error {
			if !current.bound || current.Status != s.Status || current.revision != s.revision {
				return ErrConflict
			}
			now := b.now()
			if plan.automatic() && b.scheduledDue(requestCtx, tx, current, now) != plan {
				return ErrConflict
			}
			if b.now().Before(current.retryAt) {
				return &rateLimitError{}
			}
			if i == len(steps)-1 {
				current.claim(plan, now)
				current.nextSend = now.Add(10 * time.Second)
				return b.persist(requestCtx, tx, current)
			}
			return nil
		})
		if err != nil {
			return err
		}
		if delivery = step(requestCtx); delivery != nil {
			break
		}
	}
	if limit, ok := errors.AsType[*rateLimitError](delivery); ok {
		if err := b.backoff(ctx, pool, limit); err != nil {
			return err
		}
		return delivery
	}
	err := b.authorized(ctx, pool, func(tx pgx.Tx, current telegramState) error {
		if !current.bound || current.Status != s.Status {
			return ErrConflict
		}
		if current.revision != s.revision {
			if id == 0 || current.Status != "paired" {
				return ErrConflict
			}
			// Commit cleanup of the delivered but superseded menu before reporting the conflict.
			current.progress.enqueue(telegramEdit{MessageID: id, Result: "expired"})
			delivery = ErrConflict
			return b.persist(ctx, tx, current)
		}
		if delivery != nil {
			current.failure(delivery, b.now())
		} else {
			current.delivered(plan, nonce, id, b.now())
		}
		*s = current
		return b.persist(ctx, tx, current)
	})
	if err != nil {
		return err
	}
	return delivery
}
