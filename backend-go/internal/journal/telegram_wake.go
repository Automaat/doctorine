package journal

import (
	"context"
	"time"
)

// Recheck the local signal at claim time. The normal morning slot also
// covers early delivery, so a late sync or restart cannot add a second one.
func (b *Telegram) scheduledDue(ctx context.Context, q querier, s telegramState, now time.Time) deliveryPlan {
	plan := b.due(s, now)
	local := now.In(b.zone)
	if plan.kind != "" || !s.schedule.AfterWake || clockMinute(s.schedule.Morning) <= local.Hour()*60+local.Minute() || !s.schedule.valid() {
		return plan
	}
	s.schedule.Morning = local.Format("15:04")
	candidate := b.due(s, now)
	if candidate.slot != "morning" {
		return plan
	}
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
