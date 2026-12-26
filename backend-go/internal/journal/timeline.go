package journal

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

// AggregateAdapter reads only consented daily summaries for this owner in the caller's snapshot.
type AggregateAdapter interface {
	Signals(context.Context, pgx.Tx, int, time.Time, time.Time) ([]Signal, error)
}

type PresenceCoverage struct {
	Home float64 `json:"home_seconds"`
	Away float64 `json:"away_seconds"`
	Gap  float64 `json:"gap_seconds"`
}

type Signal struct {
	Presence *PresenceCoverage `json:"presence,omitempty"`
	Source   string            `json:"source"`
	Day      string            `json:"day"`
	AsOf     string            `json:"as_of"`
	Label    string            `json:"label"`
}

type Timeline struct {
	RatingAccess
	AccountID int           `json:"account_id"`
	Periods   []Entry       `json:"periods"`
	Days      []TimelineDay `json:"days"`
}

type TimelineDay struct {
	Changes     map[string]int               `json:"changes,omitempty"`
	Day         string                       `json:"day"`
	Labels      []string                     `json:"labels"`
	Conflicts   []string                     `json:"conflicts"`
	AfterReturn []int                        `json:"after_return"`
	Ratings     []Rating                     `json:"ratings"`
	Signals     []Signal                     `json:"signals"`
	Clocks      []measurements.GarminContext `json:"clocks"`
	Readings    []TimelineReading            `json:"readings"`
	ClockStatus string                       `json:"clock_status"`
}

type Rating struct {
	Provenance      Provenance `json:"provenance,omitempty"`
	Sleepiness      int        `json:"sleepiness,omitempty"`
	TelegramContext string     `json:"telegram_context,omitempty"`
	ReceivedAt      string     `json:"received_at,omitempty"`
	Score           string     `json:"score,omitempty"`
	Value           int        `json:"value,omitempty"`
	Source          string     `json:"source"`
	ObservedAt      string     `json:"observed_at"`
	Mood            int        `json:"mood,omitempty"`
	Energy          int        `json:"energy,omitempty"`
	Recovery        int        `json:"recovery,omitempty"`
}

func (h handler) timeline(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	q := r.URL.Query()
	from, startErr := time.Parse(time.DateOnly, q.Get("from"))
	to, endErr := time.Parse(time.DateOnly, q.Get("to"))
	if startErr != nil || endErr != nil || from.Year() < 1 || to.Before(from) || to.After(from.AddDate(0, 0, 30)) {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Provide 1 to 31 local days")
		return
	}
	ctx := r.Context()
	var result Timeline
	err := pgx.BeginTxFunc(ctx, h.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var err error
		result, err = ReadTimeline(ctx, tx, auth.OwnerID(ctx), from, to, h.adapter)
		return err
	})
	respond(w, result, err)
}

const recoveryDays = 7

// ReadTimeline projects a bounded range of calendar dates from a single owner snapshot.
func ReadTimeline(ctx context.Context, tx pgx.Tx, owner int, from, to time.Time, adapter AggregateAdapter) (Timeline, error) {
	grants, history, err := readGrants(ctx, tx, owner)
	if err != nil {
		return Timeline{}, err
	}
	access := ratingAccess(grants, history)
	result := Timeline{RatingAccess: access, AccountID: owner, Periods: []Entry{}}
	for date := from; !date.After(to); date = date.AddDate(0, 0, 1) {
		result.Days = append(result.Days, TimelineDay{Day: date.Format(time.DateOnly), ClockStatus: "absent"})
	}
	entries, err := timelineEntries(ctx, tx, owner, from, to, access.JournalEnabled)
	if err != nil {
		return Timeline{}, err
	}
	offsets := make(dayOffsets)
	for _, e := range entries {
		if e.Kind == "context" {
			result.addPeriod(e)
		} else {
			result.addRating(e, offsets)
		}
	}
	ratings, err := ReadTelegramRatings(ctx, tx, owner, from, to, TelegramTimeline)
	if err != nil {
		return Timeline{}, err
	}
	for _, r := range ratings {
		if d := result.day(r.Day); d != nil {
			rating := Rating{Source: "telegram", ObservedAt: r.ObservedAt, ReceivedAt: r.ReceivedAt, TelegramContext: r.Context}
			switch r.Key {
			case "energy":
				rating.Energy = r.Value
			case "mood":
				rating.Mood = r.Value
			default:
				rating.Score, rating.Value = r.Key, r.Value
			}
			d.Ratings = append(d.Ratings, rating)
		}
	}
	if adapter != nil {
		signals, err := adapter.Signals(ctx, tx, owner, from, to)
		if err != nil {
			return Timeline{}, err
		}
		for _, s := range signals {
			result.addSignal(s)
		}
	}
	store := measurements.NewTxStore(tx)
	// A profile date and device date can differ by two calendar days.
	first, last := from.AddDate(0, 0, -3), to.AddDate(0, 0, 2)
	clocks, err := store.ListGarminContext(ctx, owner, first, last)
	if err != nil {
		return Timeline{}, err
	}
	samples, err := store.TimelineReadings(ctx, owner, first, last)
	if err != nil {
		return Timeline{}, err
	}
	result.align(clocks, samples)
	if grants[Scope{"garmin-personal", "context"}] {
		offsets.addSleep(clocks)
	}
	for i := range result.Days {
		d := &result.Days[i]
		d.orderRatings(offsets[d.Day])
	}
	return result, nil
}

func timelineEntries(ctx context.Context, tx pgx.Tx, owner int, from, to time.Time, journal bool) ([]Entry, error) {
	rows, err := tx.Query(ctx, `SELECT payload FROM journal_entries j
 WHERE owner_id=$1 AND source IN ('doctorine','device') AND NOT withdrawn AND
 (($6 AND local_day BETWEEN $2 AND $3 AND (payload->'scores' ?| ARRAY['energy','mood','sleepiness','focus']
   OR payload->>'kind' IN ('sleepiness','meal','nap') OR payload ? 'recovery'))
   OR (payload->>'kind'='context' AND local_day <= $4 AND
    (local_day >= $5 OR left(payload->>'ended_at',10)::date >= $5 OR
     (payload->>'context'='travel' AND NOT payload ? 'ended_at'))))
 AND NOT EXISTS (SELECT FROM journal_entries n WHERE n.owner_id=j.owner_id AND n.source=j.source
 AND n.client_id=j.client_id AND n.revision>j.revision)
 ORDER BY observed_at DESC,source,client_id`, owner, from, to, to.AddDate(0, 0, 2), from.AddDate(0, 0, -recoveryDays), journal)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[Entry])
}

func (t *Timeline) day(key string) *TimelineDay {
	for i := range t.Days {
		if t.Days[i].Day == key {
			return &t.Days[i]
		}
	}
	return nil
}

func (t *Timeline) addRating(e Entry, offsets dayOffsets) {
	r := Rating{
		Source: e.Source, ObservedAt: e.ObservedAt, Provenance: e.Provenance,
		Mood: e.Scores["mood"], Energy: e.Scores["energy"], Sleepiness: e.Scores["sleepiness"],
	}
	if e.Kind == "sleepiness" && e.Intensity != nil {
		r.Sleepiness = *e.Intensity
	}
	if e.Recovery != nil {
		r.Recovery = *e.Recovery
	}
	if r.Energy == 0 && r.Mood == 0 && r.Sleepiness == 0 && r.Recovery == 0 {
		// A focus score, meal or nap supplies a clock, never an empty rating.
		offsets.addObservation(e.Day, e.ObservedAt)
		return
	}
	if d := t.day(e.Day); d != nil {
		d.Ratings = append(d.Ratings, r)
	}
}

func (t *Timeline) addPeriod(e Entry) {
	start, end := e.Day, e.Day
	var returned time.Time
	if e.EndedAt != "" {
		end = e.EndedAt[:10]
		if e.Context == "travel" {
			returned, _ = time.Parse(time.DateOnly, end)
		}
		start, end = min(start, end), max(start, end)
	} else if e.Context == "travel" {
		end = "9999-12-31"
	}
	visible := false
	for i := range t.Days {
		d := &t.Days[i]
		if start <= d.Day && d.Day <= end {
			visible = true
			d.checkConflict(e.Context)
			if !slices.Contains(d.Labels, e.Context) {
				d.Labels = append(d.Labels, e.Context)
			}
		}
		if !returned.IsZero() {
			date, _ := time.Parse(time.DateOnly, d.Day)
			if date.After(returned) && !date.After(returned.AddDate(0, 0, recoveryDays)) {
				visible = true
				d.AfterReturn = append(d.AfterReturn, int(date.Sub(returned)/(24*time.Hour)))
			}
		}
	}
	if visible {
		t.Periods = append(t.Periods, e)
	}
}

func (d *TimelineDay) conflict(reason string) {
	if !slices.Contains(d.Conflicts, reason) {
		d.Conflicts = append(d.Conflicts, reason)
	}
}

func dimension(label string) string {
	switch label {
	case "home", "away":
		return "presence"
	case "workday", "weekend", "leave":
		return "schedule"
	}
	return ""
}

func (d *TimelineDay) checkConflict(label string) {
	for _, other := range d.Labels {
		if other != label && dimension(other) == dimension(label) {
			d.conflict(dimension(label))
		}
	}
	for _, s := range d.Signals {
		if s.AsOf == d.Day && s.Label != label && dimension(s.Label) == dimension(label) {
			d.conflict(dimension(label))
		}
	}
}

func (t *Timeline) addSignal(s Signal) {
	d := t.day(s.Day)
	_, err := time.Parse(time.DateOnly, s.AsOf)
	if d == nil || err != nil || s.AsOf > s.Day || !clientID.MatchString(s.Source) || (dimension(s.Label) == "" && (s.Label != "presence" || s.Presence == nil)) {
		return
	}
	if s.Day == s.AsOf && s.Presence == nil {
		d.checkConflict(s.Label)
	}
	d.Signals = append(d.Signals, s)
}
