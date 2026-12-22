package reminders

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Run polls on startup as well as on the minute so restarts can recover pending work.
func (t *Telegram) Run(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		attempt, cancel := context.WithTimeout(ctx, 20*time.Second)
		err := t.tick(attempt, pool, time.Now)
		cancel()
		if err != nil && ctx.Err() == nil {
			logger.Warn("Telegram reminder check failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (t *Telegram) day(now time.Time) string {
	local := now.In(t.zone)
	if local.Hour() < 9 || local.Hour() >= 21 {
		return ""
	}
	return local.Format(time.DateOnly)
}

const soleOwner = `u.is_admin AND NOT EXISTS (SELECT FROM users other WHERE other.id <> u.id)`

// The installation has one verified destination. Only its sole admin may opt in.
const scheduled = `
 SELECT p.user_id, o.id, o.revision
 FROM telegram_preferences p
 JOIN users u ON u.id=p.user_id
 JOIN test_orders o ON o.owner_id=p.user_id
 WHERE ` + soleOwner + `
   AND p.chat_id=$1 AND (p.snooze_until IS NULL OR p.snooze_until <= $2::date)
   AND o.status='requested' AND o.due_on IS NOT NULL AND o.requested_on <= $2::date
   AND (o.supplement_id IS NULL OR (o.supplement_digest AND current_review(o)
        AND (o.date_source <> 'Deferred' OR o.due_on <= $2::date)))
   AND ((NOT p.mute_dates AND o.due_on - $2::date IN (-7,0,7))
     OR (NOT p.mute_recap AND extract(isodow FROM $2::date)=7 AND o.due_on <= $2::date + 7))
 ORDER BY o.id`

const enqueue = `
 INSERT INTO telegram_deliveries(user_id,local_day,state,cycles)
 SELECT user_id,$2::date,'pending',jsonb_agg(jsonb_build_array(id,revision) ORDER BY id)
 FROM (` + scheduled + `) eligible
 GROUP BY user_id
 ON CONFLICT (user_id,local_day) DO UPDATE
 SET cycles=excluded.cycles,state='pending',updated_at=now()
 WHERE telegram_deliveries.state IN ('pending','canceled')
 RETURNING user_id,cycles`

func (t *Telegram) tick(ctx context.Context, pool *pgxpool.Pool, now func() time.Time) error {
	day := t.day(now())
	if day == "" {
		return nil
	}
	if _, err := pool.Exec(ctx, `UPDATE telegram_deliveries SET state='canceled',cycles=NULL,updated_at=now()
  WHERE state='pending' AND local_day<>$1::date`, day); err != nil {
		return err
	}
	var owner int
	var cycles json.RawMessage
	err := pool.QueryRow(ctx, enqueue, t.chat, day).Scan(&owner, &cycles)
	if errors.Is(err, pgx.ErrNoRows) {
		_, err = pool.Exec(ctx, `UPDATE telegram_deliveries SET state='canceled',cycles=NULL,updated_at=now()
   WHERE state='pending' AND local_day=$1::date`, day)
		return err
	}
	if err != nil {
		return err
	}
	if !t.verify(ctx) {
		return errors.New("private chat verification failed")
	}

	// Commit the attempt BEFORE contacting sendMessage. A crash or lost response
	// must leave an uncertain delivery that no other process can reclaim.
	tag, err := pool.Exec(ctx, `UPDATE telegram_deliveries SET state='uncertain',cycles=NULL,updated_at=now()
  WHERE user_id=$1 AND local_day=$2::date AND state='pending' AND cycles=$3::jsonb`, owner, day, cycles)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return t.deliver(ctx, tx, owner, day, cycles, now)
	})
}

func (t *Telegram) deliver(ctx context.Context, tx pgx.Tx, owner int, day string, cycles []byte, now func() time.Time) error {
	// Serialize consent changes and cycle corrections with the bounded send.
	if _, err := tx.Exec(ctx, `LOCK TABLE users IN SHARE MODE`); err != nil {
		return err
	}
	var count int
	err := tx.QueryRow(ctx, `
  SELECT count(*) FROM (`+scheduled+` FOR SHARE) eligible
  WHERE user_id=$3
  HAVING jsonb_agg(jsonb_build_array(id,revision) ORDER BY id)=$4::jsonb`,
		t.chat, day, owner, json.RawMessage(cycles)).Scan(&count)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	state := "canceled"
	if count > 0 && t.day(now()) == day {
		if !t.send(ctx, count) {
			return errors.New("Telegram delivery uncertain")
		}
		state = "sent"
	}
	_, err = tx.Exec(ctx, `UPDATE telegram_deliveries SET state=$3,updated_at=now()
  WHERE user_id=$1 AND local_day=$2::date AND state='uncertain'`, owner, day, state)
	return err
}
