package journal

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var errDaytimeWindow = errors.New("daytime window conflicts with interview count")

type telegramRequest struct {
	AccountID int       `json:"account_id"`
	Action    string    `json:"action"`
	WakeDay   string    `json:"wake_day,omitempty"`
	Revision  *int64    `json:"revision"`
	Schedule  *schedule `json:"schedule"`
}

func (r telegramRequest) valid() bool {
	if r.Action == "wake" {
		return r.Revision != nil && r.Schedule == nil && validDay(r.WakeDay)
	}
	if r.WakeDay != "" {
		return false
	}
	switch r.Action {
	case "schedule":
		return r.Revision != nil && r.Schedule != nil && r.Schedule.validFields()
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
		Status      string   `json:"status"`
		Revision    int64    `json:"revision"`
		Schedule    schedule `json:"schedule"`
		Timezone    string   `json:"timezone"`
		Shortcut    bool     `json:"shortcut"`
		EveningLink bool     `json:"evening_link,omitempty"`
		Wake        wakeView `json:"wake,omitzero"`
	}{s.Status, s.revision, s.schedule, b.zone.String(), s.progress.Shortcut.Nonce != "", b.summaryOrigin != "", b.wakeView(s, b.now())}
}

type schedule struct {
	WeeklyLink      bool          `json:"weekly_link,omitempty"`
	ManualWake      bool          `json:"manual_wake,omitempty"`
	AfterWake       bool          `json:"after_wake,omitempty"`
	Morning         string        `json:"morning"`
	Daytime         int           `json:"daytime"`
	DaytimeReminder bool          `json:"daytime_reminder,omitempty"`
	Window          daytimeWindow `json:"daytime_window,omitzero"`
	Evening         string        `json:"evening"`
	QuietStart      string        `json:"quiet_start"`
	QuietEnd        string        `json:"quiet_end"`
	Paused          bool          `json:"paused"`
}

type daytimeWindow struct {
	Start string `json:"start"`
	End   string `json:"end"`
	reset bool
}

// An omitted window comes from a legacy client. Only explicit null clears it.
func (w *daytimeWindow) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*w = daytimeWindow{reset: true}
		return nil
	}
	type fields daytimeWindow
	var value fields
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&value); err != nil {
		return err
	}
	if value.Start == "" || value.End == "" {
		return errors.New("daytime window requires both times")
	}
	*w = daytimeWindow(value)
	return nil
}

func clockMinute(value string) int {
	t, err := time.Parse("15:04", value)
	if err != nil || len(value) != 5 {
		return -1
	}
	return t.Hour()*60 + t.Minute()
}

func (p schedule) valid() bool {
	return p.validFields() && (p.Window.Start == "" || p.Daytime == 1)
}

func (p schedule) validFields() bool {
	if p.Window.Start != "" || p.Window.End != "" {
		start, end := clockMinute(p.Window.Start), clockMinute(p.Window.End)
		if start < 11*60 || start >= end || end > 18*60 {
			return false
		}
	}
	morning, evening := clockMinute(p.Morning), clockMinute(p.Evening)
	return (p.Morning == "" || morning >= 0 && morning < 11*60) &&
		(p.Evening == "" || evening >= 18*60) && p.Daytime >= 0 && p.Daytime <= 2 &&
		clockMinute(p.QuietStart) >= 0 && clockMinute(p.QuietEnd) >= 0 && p.QuietStart != p.QuietEnd
}

func (p schedule) quiet(now time.Time) bool {
	return quietMinute(now.Hour()*60+now.Minute(), clockMinute(p.QuietStart), clockMinute(p.QuietEnd))
}

func quietMinute(minute, start, end int) bool {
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
	Edits       []telegramEdit    `json:"edits,omitempty"`
	Sent        map[string]string `json:"sent,omitempty"`
	SingleDay   string            `json:"single_day,omitempty"`
	Kind        string            `json:"kind,omitempty"`
	Answered    int               `json:"answered,omitempty"`
	SignalCount int               `json:"signal_count,omitempty"`
	Snoozed     bool              `json:"snoozed,omitempty"`
	WakeAt      time.Time         `json:"wake_at,omitzero"`
	ResumeAt    time.Time         `json:"resume_at,omitzero"`
	ReminderAt  time.Time         `json:"reminder_at,omitzero"`
	EveningAt   time.Time         `json:"evening_at,omitzero"`
	Shortcut    shortcut          `json:"shortcut,omitzero"`
	OpenUntil   time.Time         `json:"open_until,omitzero"`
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
			s.retireShortcut()
		}
		if !hide {
			// Older editors echo unknown fields when switching to Off or Two.
			if p.Daytime != 1 && p.Window.Start != "" && p.Window != s.schedule.Window {
				return errDaytimeWindow
			}
			if p.Window.reset || p.Daytime != 1 {
				p.Window = daytimeWindow{}
			} else if p.Window == (daytimeWindow{}) {
				p.Window = s.schedule.Window
			}
			if p.Evening == "" || b.summaryOrigin == "" {
				p.WeeklyLink = false
			}
			if p.Morning == "" {
				p.AfterWake = false
				p.ManualWake = false
			}
			if p.Daytime != 1 {
				p.DaytimeReminder = false
			}
			s.schedule = p
			s.progress.ReminderAt = time.Time{}
			s.progress.WakeAt = time.Time{}
			s.progress.ResumeAt = time.Time{}
		}
		s.revision++
		s.progress.OpenUntil = time.Time{}
		if s.progress.Kind != "" && s.progress.Kind != "menu" && (!hide || s.progress.Kind == "quick" || s.progress.Kind == "events") {
			s.retirePrompt()
		}
		result = s
		return b.persist(ctx, tx, s)
	})
	return result, err
}

type deliveryPlan struct {
	kind, slot, day string
	snoozed         bool
	weekly          bool
}

func (p deliveryPlan) automatic() bool {
	return p.slot != "" || p.snoozed || p.kind == "events"
}

// Choose from the whole local day, independent of poll time or service uptime.
func (p schedule) customDue(local time.Time, seed uint64) bool {
	start, end := clockMinute(p.Window.Start), clockMinute(p.Window.End)
	minute := local.Hour()*60 + local.Minute()
	if minute < start || minute >= end {
		return false
	}
	quietStart, quietEnd := clockMinute(p.QuietStart), clockMinute(p.QuietEnd)
	year, month, day := local.Date()
	eligible := make([]time.Time, 0, end-start)
	for i := start; i < end; i++ {
		if quietMinute(i, quietStart, quietEnd) {
			continue
		}
		at := time.Date(year, month, day, i/60, i%60, 0, 0, local.Location())
		if at.Day() != day || at.Hour()*60+at.Minute() != i {
			continue
		}
		// If Date picked the later occurrence of a folded minute, use the first.
		if transition, _ := at.ZoneBounds(); !transition.IsZero() {
			_, before := transition.Add(-time.Second).Zone()
			_, after := at.Zone()
			earlier := at.Add(time.Duration(after-before) * time.Second)
			if before > after && earlier.Before(transition) {
				at = earlier
			}
		}
		eligible = append(eligible, at)
	}
	if len(eligible) == 0 {
		return false
	}
	at := eligible[seed%uint64(len(eligible))]
	return !local.Before(at) && local.Sub(at) < promptLifetime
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
	if p.DaytimeReminder && p.Daytime == 1 && (s.progress.Kind == "daytime" || s.progress.Kind == daytimeV2) &&
		s.progress.Sent["day0"] == day && s.progress.Sent["dayReminder"] < day &&
		!s.progress.hasAnswer() && !s.progress.Snoozed &&
		s.progress.ResumeAt.IsZero() && minute < 17*60+30 {
		at := s.progress.ReminderAt.In(b.zone)
		if !at.IsZero() && at.Format(time.DateOnly) == day && !now.Before(at) && now.Sub(at) < promptLifetime && !p.quiet(at) {
			return deliveryPlan{kind: daytimeV2, slot: "dayReminder", day: day}
		}
	}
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
	if p.Window.Start != "" {
		if s.progress.Sent["day0"] < day && s.progress.Sent["day1"] < day && p.customDue(local, binary.BigEndian.Uint64(seed[:])) {
			return deliveryPlan{kind: daytimeV2, slot: "day0", day: day}
		}
	} else if s.progress.SingleDay < day {
		for i := range p.Daytime {
			slots = append(slots, window{
				fmt.Sprintf("day%d", i), daytimeV2, 11*60 + i*210 + int(seed[i])*180/256,
			})
		}
	}
	for _, slot := range slots {
		if slot.at >= 0 && minute >= slot.at && minute < slot.at+5 && s.progress.Sent[slot.name] < day {
			// A clock jump can leave the end of a nonexistent window on the new clock.
			start := local.Add(-time.Duration(minute-slot.at) * time.Minute)
			if start.Hour()*60+start.Minute() != slot.at || p.quiet(start) {
				continue
			}
			kind := slot.kind
			if kind == "evening" && b.summaryOrigin != "" {
				kind = "summary"
			}
			return deliveryPlan{
				kind: kind, slot: slot.name, day: day,
				weekly: kind == "summary" && p.WeeklyLink && local.Weekday() == time.Sunday,
			}
		}
	}
	return deliveryPlan{}
}

// Claim before send. A crash or uncertain provider response must not send a duplicate.
func (s *telegramState) claim(plan deliveryPlan, now time.Time) {
	s.progress.ReminderAt = time.Time{}
	if plan.slot != "" {
		if s.progress.Sent == nil {
			s.progress.Sent = make(map[string]string)
		}
		s.progress.Sent[plan.slot] = plan.day
		if plan.slot == "morning" {
			s.progress.WakeAt = time.Time{}
		}
		if plan.kind == daytimeV2 && s.schedule.Window.Start != "" {
			s.progress.SingleDay = plan.day
		}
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

func (s *telegramState) delivered(plan deliveryPlan, nonce string, id int64, now time.Time) {
	s.retirePrompt()
	if plan.kind == "summary" {
		// A link has no callback, no timer and no expiry edit.
		s.progress.ResumeAt = time.Time{}
		s.nextSend = now.Add(10 * time.Second)
		return
	}
	if plan.kind == "quick" {
		s.retireShortcut()
	}
	if plan.kind == "pair" {
		s.Status = "pending"
	}
	s.messageID = id
	s.prompt = nonce
	s.rated = false
	s.expires = now.Add(responseLifetime(plan.kind))
	s.nextSend = now.Add(10 * time.Second)
	// A poll can snooze the previous interview while this send is in flight.
	s.progress.ResumeAt = time.Time{}
	s.progress.Kind = plan.kind
	s.progress.Answered = 0
	s.progress.SignalCount = 0
	s.progress.Snoozed = plan.snoozed
	if plan.slot == "day0" && s.schedule.Daytime == 1 && s.schedule.DaytimeReminder {
		s.progress.ReminderAt = now.Add(time.Hour)
	}
	if plan.kind == "quick" {
		s.progress.Shortcut = shortcut{nonce, id}
		s.revision++
	}
}
