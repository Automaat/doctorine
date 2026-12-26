package journal

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

// RatingAccess describes effective permissions, independently of whether answers exist.
type RatingAccess struct {
	TelegramHistory   string `json:"telegram_history,omitempty"`
	JournalEnabled    bool   `json:"journal_enabled"`
	TelegramReporting bool   `json:"telegram_reporting"`
}

// ReadRatingAccess uses the same owner and repeatable-read transaction as ReadTelegramRatings.
// It never replaces that reader's history and revision filters.
func ReadRatingAccess(ctx context.Context, tx pgx.Tx, owner int) (RatingAccess, error) {
	grants, history, err := readGrants(ctx, tx, owner)
	if err != nil {
		return RatingAccess{}, err
	}
	return ratingAccess(grants, history), nil
}

func ratingAccess(grants map[Scope]bool, history string) RatingAccess {
	journal := grants[Scope{"doctorine", "journal"}]
	reporting := journal && grants[Scope{"telegram", "journal"}] && grants[Scope{"telegram", "reporting"}]
	if !reporting {
		history = ""
	}
	return RatingAccess{JournalEnabled: journal, TelegramReporting: reporting, TelegramHistory: history}
}

// Keep the report's original journal observations separate from the
// synthetic routine entries used for daily comparisons.
func withInterviews(entries map[string][]Entry, ratings []TelegramRating) map[string][]Entry {
	if len(ratings) == 0 {
		return entries
	}
	grouped := make(map[string][]Entry, len(entries))
	for day, observations := range entries {
		grouped[day] = slices.Clone(observations)
	}
	addInterviews(grouped, ratings)
	return grouped
}

func (r Rating) routine() bool {
	if r.Source == "telegram" {
		return r.TelegramContext == "morning" || r.TelegramContext == "daytime" || r.TelegramContext == "evening"
	}
	return r.Source == "doctorine" && r.Provenance == Routine
}

type ratingEndpoint struct {
	at       time.Time
	value    int
	conflict bool
}

type ratingSpan struct {
	first, last ratingEndpoint
}

func (s *ratingSpan) observe(at time.Time, value int) {
	if value == 0 {
		return
	}
	if s.first.value == 0 {
		s.first = ratingEndpoint{at: at, value: value}
	}
	if at.Equal(s.first.at) && value != s.first.value {
		s.first.conflict = true
	}
	if !at.Equal(s.last.at) {
		s.last = ratingEndpoint{at: at, value: value}
	} else if value != s.last.value {
		s.last.conflict = true
	}
}

// dayOffsets holds only explicit UTC offsets in seconds. No clock-only
// observation or private journal content is added to the response.
type dayOffsets map[string][]int

func (o dayOffsets) addObservation(day, observedAt string) {
	if at, ok := instant(observedAt, ""); ok && at.Format(time.DateOnly) == day {
		_, seconds := at.Zone()
		o[day] = append(o[day], seconds)
	}
}

func (o dayOffsets) addSleep(clocks []measurements.GarminContext) {
	// Each endpoint supplies evidence only on its own device-local date.
	add := func(at time.Time, minutes *int, provenance string) {
		if minutes == nil || provenance != "device" {
			return
		}
		day := at.UTC().Add(time.Duration(*minutes) * time.Minute).Format(time.DateOnly)
		o[day] = append(o[day], *minutes*60)
	}
	for _, c := range clocks {
		if c.Kind == "sleep" {
			add(c.StartedAt, c.StartOffset, c.StartProvenance)
			add(c.EndedAt, c.EndOffset, c.EndProvenance)
		}
	}
}

// Only a consistent manual or device offset can check the bot clock against
// local midnight. Never use the server's zone or guess a zone across a shift.
func (d *TimelineDay) ratingOffset(offsets []int) *time.Location {
	for _, r := range d.Ratings {
		if r.Source != "doctorine" && r.Source != "device" {
			continue
		}
		if at, ok := instant(r.ObservedAt, ""); ok {
			_, seconds := at.Zone()
			offsets = append(offsets, seconds)
		}
	}
	if len(offsets) == 0 || slices.Min(offsets) != slices.Max(offsets) {
		return nil
	}
	return time.FixedZone("", offsets[0])
}

func (s *ratingSpan) comparable(zone *time.Location) bool {
	if s.first.conflict || s.last.conflict || !s.first.at.Before(s.last.at) {
		return false
	}
	return zone == nil || s.first.at.In(zone).Format(time.DateOnly) == s.last.at.In(zone).Format(time.DateOnly)
}

// Preserve separate answers even at identical instants. Only unambiguous,
// strictly ordered routine endpoints support a first-to-last difference.
func (d *TimelineDay) orderRatings(offsets []int) {
	d.Changes = nil
	slices.SortStableFunc(d.Ratings, func(a, b Rating) int {
		left, _ := time.Parse(time.RFC3339, a.ObservedAt)
		right, _ := time.Parse(time.RFC3339, b.ObservedAt)
		return left.Compare(right)
	})
	var energy, mood, sleepiness ratingSpan
	for _, r := range d.Ratings {
		if !r.routine() {
			continue
		}
		at, err := time.Parse(time.RFC3339, r.ObservedAt)
		if err != nil {
			continue
		}
		energy.observe(at, r.Energy)
		mood.observe(at, r.Mood)
		if r.Score == "sleepiness" {
			sleepiness.observe(at, r.Value)
		} else {
			sleepiness.observe(at, r.Sleepiness)
		}
	}
	zone := d.ratingOffset(offsets)
	for key, s := range map[string]ratingSpan{"energy": energy, "mood": mood, "sleepiness": sleepiness} {
		if s.comparable(zone) {
			if d.Changes == nil {
				d.Changes = map[string]int{}
			}
			d.Changes[key] = s.last.value - s.first.value
		}
	}
}
