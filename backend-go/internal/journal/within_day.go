package journal

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// RatingAccess describes effective permissions, independently of whether answers exist.
type RatingAccess struct {
	JournalEnabled    bool `json:"journal_enabled"`
	TelegramReporting bool `json:"telegram_reporting"`
}

// ReadRatingAccess uses the same owner and repeatable-read transaction as ReadTelegramRatings.
// It never replaces that reader's history and revision filters.
func ReadRatingAccess(ctx context.Context, tx pgx.Tx, owner int) (RatingAccess, error) {
	grants, err := comparisonGrants(ctx, tx, owner)
	if err != nil {
		return RatingAccess{}, err
	}
	return ratingAccess(grants), nil
}

func ratingAccess(grants map[Scope]bool) RatingAccess {
	journal := grants[Scope{"doctorine", "journal"}]
	return RatingAccess{
		JournalEnabled:    journal,
		TelegramReporting: journal && grants[Scope{"telegram", "journal"}] && grants[Scope{"telegram", "reporting"}],
	}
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

// Preserve separate answers even at identical instants. Only unambiguous,
// strictly ordered routine endpoints support a first-to-last difference.
func (d *TimelineDay) orderRatings() {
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
	for key, s := range map[string]ratingSpan{"energy": energy, "mood": mood, "sleepiness": sleepiness} {
		if !s.first.conflict && !s.last.conflict && s.first.at.Before(s.last.at) {
			if d.Changes == nil {
				d.Changes = map[string]int{}
			}
			d.Changes[key] = s.last.value - s.first.value
		}
	}
}
