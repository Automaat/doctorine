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

const promptLifetime = 5 * time.Minute

type telegramState struct {
	Status            string `json:"status"`
	prompt            string
	messageID         int64
	expires           time.Time
	rated             bool
	offset            int64
	ack               string
	ackUntil          time.Time
	retryAt, nextSend time.Time
}

func (s *telegramState) active(now time.Time) bool {
	return (s.Status == "pending" || s.Status == "paired") && s.prompt != "" && now.Before(s.expires)
}

func (b *Telegram) HasOwner(ctx context.Context, pool *pgxpool.Pool) bool {
	var id int
	return pool.QueryRow(ctx, "SELECT id FROM users WHERE id=$1", b.owner).Scan(&id) == nil
}

type querier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (b *Telegram) state(ctx context.Context, q querier) (telegramState, error) {
	var s telegramState
	err := q.QueryRow(ctx, `SELECT status,prompt,message_id,expires_at,rated,next_update,retry_at,next_send,pending_ack,ack_until
 FROM journal_telegram WHERE owner_id=$1 AND binding=$2`, b.owner, b.binding[:]).Scan(
		&s.Status, &s.prompt, &s.messageID, &s.expires, &s.rated, &s.offset, &s.retryAt, &s.nextSend, &s.ack, &s.ackUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		return telegramState{Status: "disconnected"}, nil
	}
	if s.Status == "pending" && !s.active(time.Now()) {
		s.Status = "disconnected"
	}
	return s, err
}

func (b *Telegram) persist(ctx context.Context, tx pgx.Tx, s telegramState) error {
	_, err := tx.Exec(ctx, `INSERT INTO journal_telegram
 (owner_id,binding,status,prompt,message_id,expires_at,rated,next_update,retry_at,next_send,pending_ack,ack_until)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) ON CONFLICT(owner_id) DO UPDATE SET
 binding=excluded.binding,status=excluded.status,prompt=excluded.prompt,message_id=excluded.message_id,
 expires_at=excluded.expires_at,rated=excluded.rated,next_update=excluded.next_update,
 retry_at=excluded.retry_at,next_send=excluded.next_send,pending_ack=excluded.pending_ack,ack_until=excluded.ack_until`,
		b.owner, b.binding[:], s.Status, s.prompt, s.messageID, s.expires, s.rated, s.offset, s.retryAt, s.nextSend, s.ack, s.ackUntil)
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
		respond(w, state, err)
		return
	}
	var req struct {
		AccountID int    `json:"account_id"`
		Action    string `json:"action"`
	}
	if !decode(w, r, &req) || req.AccountID != owner || (req.Action != "pair" && req.Action != "menu" && req.Action != "disconnect") {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid Telegram action")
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
		respond(w, state, err)
	}
}

func (s *telegramState) failure(err error) {
	var limit *rateLimitError
	switch {
	case errors.Is(err, errConsumer):
		s.Status = "conflict"
		s.prompt = ""
	case errors.As(err, &limit):
		s.retryAt = time.Now().Add(limit.after)
	default:
		s.retryAt = time.Now().Add(5 * time.Second)
	}
}

func (b *Telegram) action(ctx context.Context, pool *pgxpool.Pool, action string) (telegramState, error) {
	var s telegramState
	var delivery error
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := lockOwner(ctx, tx, b.owner); err != nil {
			return err
		}
		if action == "disconnect" {
			s.Status = "disconnected"
			_, err := tx.Exec(ctx, "DELETE FROM journal_telegram WHERE owner_id=$1", b.owner)
			return err
		}
		if err := RequireConsent(ctx, tx, b.owner, "telegram", "journal"); err != nil {
			return err
		}
		current, err := b.state(ctx, tx)
		if err != nil {
			return err
		}
		s = current
		pair := action == "pair"
		if (pair && s.Status != "disconnected") || (!pair && s.Status != "paired") {
			return ErrConflict
		}
		if time.Now().Before(s.nextSend) || time.Now().Before(s.retryAt) {
			return &rateLimitError{}
		}
		probe := !s.active(time.Now())
		if probe {
			if err := b.consumerLock(ctx, tx); err != nil {
				return err
			}
			// Telegram can randomize the next update ID after a week without updates.
			if time.Since(s.expires) > 6*24*time.Hour {
				s.offset = 0
			}
		}
		delivery = b.issue(ctx, &s, pair, probe)
		if delivery != nil {
			s.failure(delivery)
		}
		return b.persist(ctx, tx, s)
	})
	if err != nil {
		return telegramState{}, err
	}
	return s, delivery
}

func (b *Telegram) issue(ctx context.Context, s *telegramState, pair, probe bool) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := b.verify(ctx); err != nil {
		return err
	}
	if probe {
		if _, err := b.updates(ctx, s.offset, 0); err != nil {
			return err
		}
	}
	nonce := rand.Text()
	id, err := b.send(ctx, pair, nonce)
	if err != nil {
		return err
	}
	if pair {
		s.Status = "pending"
	}
	s.messageID = id
	s.prompt = nonce
	s.rated = false
	s.expires = time.Now().Add(promptLifetime)
	s.nextSend = time.Now().Add(10 * time.Second)
	return nil
}
