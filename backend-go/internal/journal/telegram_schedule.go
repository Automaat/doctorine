package journal

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type telegramRequest struct {
	AccountID int       `json:"account_id"`
	Action    string    `json:"action"`
	Revision  *int64    `json:"revision"`
	Schedule  *schedule `json:"schedule"`
}

func (r telegramRequest) valid() bool {
	switch r.Action {
	case "schedule":
		return r.Revision != nil && r.Schedule != nil && r.Schedule.valid()
	case "hide":
		return r.Revision != nil && r.Schedule == nil
	case "pair", "menu", "quick", "disconnect":
		return r.Revision == nil && r.Schedule == nil
	}
	return false
}

func (b *Telegram) view(s telegramState) any {
	if s.Status != "paired" {
		return s
	}
	return struct {
		Status   string   `json:"status"`
		Revision int64    `json:"revision"`
		Schedule schedule `json:"schedule"`
		Timezone string   `json:"timezone"`
		Shortcut bool     `json:"shortcut"`
	}{s.Status, s.revision, s.schedule, b.zone.String(), s.progress.Shortcut.Nonce != ""}
}

type schedule struct {
	Morning    string `json:"morning"`
	Daytime    int    `json:"daytime"`
	Evening    string `json:"evening"`
	QuietStart string `json:"quiet_start"`
	QuietEnd   string `json:"quiet_end"`
	Paused     bool   `json:"paused"`
}

func clockMinute(value string) int {
	t, err := time.Parse("15:04", value)
	if err != nil || len(value) != 5 {
		return -1
	}
	return t.Hour()*60 + t.Minute()
}

func (p schedule) valid() bool {
	morning, evening := clockMinute(p.Morning), clockMinute(p.Evening)
	return (p.Morning == "" || morning >= 0 && morning < 11*60) &&
		(p.Evening == "" || evening >= 18*60) && p.Daytime >= 0 && p.Daytime <= 2 &&
		clockMinute(p.QuietStart) >= 0 && clockMinute(p.QuietEnd) >= 0 && p.QuietStart != p.QuietEnd
}

func (p schedule) quiet(now time.Time) bool {
	start, end := clockMinute(p.QuietStart), clockMinute(p.QuietEnd)
	minute := now.Hour()*60 + now.Minute()
	if start > end {
		return minute >= start || minute < end
	}
	return minute >= start && minute < end
}

type shortcut struct {
	Nonce     string `json:"nonce"`
	MessageID int64  `json:"message_id"`
}

type progress struct {
	Sent      map[string]string `json:"sent,omitempty"`
	Kind      string            `json:"kind,omitempty"`
	Answered  int               `json:"answered,omitempty"`
	Snoozed   bool              `json:"snoozed,omitempty"`
	ResumeAt  time.Time         `json:"resume_at,omitzero"`
	EveningAt time.Time         `json:"evening_at,omitzero"`
	Shortcut  shortcut          `json:"shortcut,omitzero"`
	OpenUntil time.Time         `json:"open_until,omitzero"`
}

func (s *telegramState) listening(now time.Time) bool {
	return s.active(now) || s.Status == "paired" && s.progress.Shortcut.Nonce != "" && !s.schedule.Paused
}

func (b *Telegram) configure(ctx context.Context, pool *pgxpool.Pool, revision int64, p schedule, hide bool) (telegramState, error) {
	var result telegramState
	err := b.authorized(ctx, pool, func(tx pgx.Tx, s telegramState) error {
		if s.Status != "paired" || s.revision != revision {
			return ErrConflict
		}
		if hide || p.Paused {
			s.progress.Shortcut = shortcut{}
		}
		if !hide {
			s.schedule = p
			s.progress.ResumeAt = time.Time{}
		}
		s.revision++
		s.progress.OpenUntil = time.Time{}
		if s.progress.Kind != "" && s.progress.Kind != "menu" && (!hide || s.progress.Kind == "quick" || s.progress.Kind == "events") {
			s.prompt = ""
		}
		result = s
		return b.persist(ctx, tx, s)
	})
	return result, err
}

type deliveryPlan struct {
	kind, slot, day string
	snoozed         bool
}

func (p deliveryPlan) automatic() bool {
	return p.slot != "" || p.snoozed || p.kind == "events"
}

func (b *Telegram) due(s telegramState, now time.Time) deliveryPlan {
	local := now.In(b.zone)
	p := s.schedule
	if s.Status != "paired" || s.ack != "" || now.Before(s.nextSend) || now.Before(s.retryAt) || p.Paused || p.quiet(local) {
		return deliveryPlan{}
	}
	if s.progress.Shortcut.Nonce != "" && now.Before(s.progress.OpenUntil) {
		return deliveryPlan{kind: "events"}
	}
	if s.active(now) {
		return deliveryPlan{}
	}
	if at := s.progress.ResumeAt; !at.IsZero() && !now.Before(at) && now.Sub(at) < promptLifetime && at.In(b.zone).Format(time.DateOnly) == local.Format(time.DateOnly) {
		return deliveryPlan{kind: s.progress.Kind, snoozed: true}
	}
	if !p.valid() {
		return deliveryPlan{}
	}
	day := local.Format(time.DateOnly)
	minute := local.Hour()*60 + local.Minute()
	// Derive local minutes from owner and day so replicas and restarts agree.
	seed := sha256.Sum256(fmt.Appendf(nil, "%d/%s", b.owner, day))
	type window struct {
		name, kind string
		at         int
	}
	slots := []window{
		{"morning", "morning", clockMinute(p.Morning)},
		{"evening", "evening", clockMinute(p.Evening)},
	}
	for i := range p.Daytime {
		slots = append(slots, window{
			fmt.Sprintf("day%d", i), "daytime", 11*60 + i*210 + int(seed[i])*180/256,
		})
	}
	for _, slot := range slots {
		if slot.at >= 0 && minute >= slot.at && minute < slot.at+5 && s.progress.Sent[slot.name] < day {
			// A clock jump can leave the end of a nonexistent window on the new clock.
			start := local.Add(-time.Duration(minute-slot.at) * time.Minute)
			if start.Hour()*60+start.Minute() != slot.at || p.quiet(start) {
				continue
			}
			return deliveryPlan{kind: slot.kind, slot: slot.name, day: day}
		}
	}
	return deliveryPlan{}
}

// Claim before send. A crash or uncertain provider response must not send a duplicate.
func (s *telegramState) claim(plan deliveryPlan, now time.Time) {
	if plan.slot != "" {
		if s.progress.Sent == nil {
			s.progress.Sent = make(map[string]string)
		}
		s.progress.Sent[plan.slot] = plan.day
	}
	// A manual menu replaces a snoozed interview only once delivered.
	if plan.automatic() {
		s.progress.ResumeAt = time.Time{}
	}
	s.progress.OpenUntil = time.Time{}
	if plan.kind == "evening" {
		s.progress.EveningAt = now
	}
}

func (s *telegramState) delivered(plan deliveryPlan, nonce string, id int64) {
	if plan.kind == "pair" {
		s.Status = "pending"
	}
	s.messageID = id
	s.prompt = nonce
	s.rated = false
	s.expires = time.Now().Add(promptLifetime)
	s.nextSend = time.Now().Add(10 * time.Second)
	// A poll can snooze the previous interview while this send is in flight.
	s.progress.ResumeAt = time.Time{}
	s.progress.Kind = plan.kind
	s.progress.Answered = 0
	s.progress.Snoozed = plan.snoozed
	if plan.kind == "quick" {
		s.progress.Shortcut = shortcut{nonce, id}
		s.revision++
	}
}
