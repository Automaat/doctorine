package journal

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type wakeView struct {
	Status string `json:"status"`
	Day    string `json:"day,omitempty"`
}

func (b *Telegram) wakeView(s telegramState, now time.Time) wakeView {
	if !s.schedule.ManualWake || s.schedule.Morning == "" {
		return wakeView{}
	}
	day := now.In(b.zone).Format(time.DateOnly)
	if s.progress.Sent["morning"] >= day {
		return wakeView{Status: "attempted"}
	}
	if at := s.progress.WakeAt; !at.IsZero() && at.In(b.zone).Format(time.DateOnly) == day {
		if now.Before(at.Add(promptLifetime)) && b.beforeMorning(s, now) {
			return wakeView{Status: "pending"}
		}
		return wakeView{Status: "expired"}
	}
	if b.earlyMorning(s, now).slot == "morning" {
		return wakeView{Status: "available", Day: day}
	}
	return wakeView{Status: "unavailable"}
}

// Queue under the owner lock. Only the scheduler can claim and send the slot.
func (b *Telegram) requestWake(ctx context.Context, pool *pgxpool.Pool, revision int64, day string) (telegramState, error) {
	var result telegramState
	err := b.authorized(ctx, pool, func(tx pgx.Tx, s telegramState) error {
		now := b.now()
		if s.Status != "paired" || s.revision != revision || day == "" || b.wakeView(s, now).Day != day {
			return ErrConflict
		}
		s.progress.WakeAt = now
		result = s
		return b.persist(ctx, tx, s)
	})
	return result, err
}

func (b *Telegram) beforeMorning(s telegramState, now time.Time) bool {
	local := now.In(b.zone)
	return local.Hour()*60+local.Minute() < clockMinute(s.schedule.Morning)
}

func (b *Telegram) earlyMorning(s telegramState, now time.Time) deliveryPlan {
	if !b.beforeMorning(s, now) || !s.schedule.valid() {
		return deliveryPlan{}
	}
	s.schedule.Morning = now.In(b.zone).Format("15:04")
	return b.due(s, now)
}

// Recheck the local signal at claim time. The normal morning slot also
// covers early delivery, so a late sync or restart cannot add a second one.
func (b *Telegram) scheduledDue(ctx context.Context, q querier, s telegramState, now time.Time) deliveryPlan {
	plan := b.due(s, now)
	at := s.progress.WakeAt
	manual := s.schedule.ManualWake && !at.IsZero() && !now.Before(at) && now.Sub(at) < promptLifetime
	if plan.kind != "" || (!s.schedule.AfterWake && !manual) {
		return plan
	}
	candidate := b.earlyMorning(s, now)
	if candidate.slot != "morning" {
		return plan
	}
	if manual && at.In(b.zone).Format(time.DateOnly) == candidate.day {
		return candidate
	}
	if !s.schedule.AfterWake {
		return plan
	}
	local := now.In(b.zone)
	_, offset := local.Zone()
	var eligible bool
	err := q.QueryRow(ctx, `SELECT count(*)=1 AND coalesce(bool_and(
  g.end_provenance='device' AND g.end_offset_minutes=$3
  AND g.ended_at-g.started_at >= interval '3 hours'
  AND g.ended_at <= $4::timestamptz-interval '10 minutes'
  AND g.ended_at > $4::timestamptz-interval '15 minutes'
  AND g.ended_at >= $5),false)
 FROM garmin_context g JOIN garmin_personal p USING(owner_id,profile)
 WHERE g.owner_id=$1 AND g.kind='sleep' AND g.day=$2 AND p.enabled
 AND EXISTS(SELECT FROM source_consents WHERE owner_id=$1 AND granted
 AND source='garmin-personal' AND purpose='context')`, b.owner, candidate.day, offset/60, now, time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, b.zone)).Scan(&eligible)
	if err != nil || !eligible {
		return plan
	}
	return candidate
}
