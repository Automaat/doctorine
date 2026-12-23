package garmin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

func opaque(kind, value string) string {
	h := sha256.Sum256([]byte("garmin/" + kind + "/" + value))
	return hex.EncodeToString(h[:16])
}

type batch struct {
	cfg            config
	from, to       time.Time
	samples        []measurements.Sample
	contexts       []measurements.GarminContext
	contextChanges int
	extended       []func()
	states         map[string]string
	existing       map[string]measurements.Sample
	skipped        int
}

func newBatch(cfg config, now time.Time, days int, previous []measurements.Reading) *batch {
	end := dayStart(now.In(cfg.zone), 0)
	b := &batch{cfg: cfg, from: dayStart(end, 1-days), to: end, states: map[string]string{}, existing: map[string]measurements.Sample{}}
	b.remember(previous)
	return b
}

// Some zones skip midnight. Go can normalize 00:00 into the previous
// evening, which would repeat a date and drop the last day of a range.
func dayStart(day time.Time, offset int) time.Time {
	y, m, d := day.Date()
	return localStart(time.Date(y, m, d+offset, 0, 0, 0, 0, time.UTC), day.Location())
}

func localStart(target time.Time, zone *time.Location) time.Time {
	y, m, d := target.Date()
	start := time.Date(y, m, d, 0, 0, 0, 0, zone)
	if start.Format(time.DateOnly) < target.Format(time.DateOnly) {
		_, start = start.ZoneBounds()
	}
	// Date may choose the second midnight when clocks go back. Try the
	// previous offset and use it only if it was in effect at that instant.
	if transition, _ := start.ZoneBounds(); !transition.IsZero() {
		_, previous := transition.Add(-time.Nanosecond).Zone()
		first := target.Add(-time.Duration(previous) * time.Second).In(zone)
		if _, offset := first.Zone(); offset == previous && first.Before(start) {
			return first
		}
	}
	return start
}

func parseDay(date string, zone *time.Location) (time.Time, error) {
	target, err := time.Parse(time.DateOnly, date)
	if err != nil || target.Year() < 1 {
		return time.Time{}, errConfig
	}
	day := localStart(target, zone)
	if day.Format(time.DateOnly) != date {
		return time.Time{}, errConfig
	}
	return day, nil
}

func (b *batch) loadExisting(ctx context.Context, store *measurements.Store) error {
	// A stored day uses the zone at import time. The same instant can move
	// two calendar dates across the date line after a profile zone change.
	previous, err := store.List(ctx, b.cfg.owner, dayStart(b.from, -2), dayStart(b.to, 2))
	if err != nil {
		return err
	}
	b.remember(previous)
	return nil
}

func (b *batch) remember(previous []measurements.Reading) {
	for _, r := range previous {
		if r.Profile == b.cfg.source.Profile && r.SourceID == b.cfg.source.SourceID {
			b.existing[r.SampleID] = r.Sample
		}
	}
}

func (b *batch) dates() string {
	return "startDate=" + b.from.Format(time.DateOnly) + "&endDate=" + b.to.Format(time.DateOnly)
}

func (b *batch) contains(at time.Time) bool {
	return !at.Before(b.from) && at.Before(dayStart(b.to, 1))
}

func (b *batch) add(group, metric, definition, unit string, value float64, at time.Time, end *time.Time) {
	b.addWithQuality(group, metric, definition, unit, value, at, end, "reported")
}

func (b *batch) addWithQuality(group, metric, definition, unit string, value float64, at time.Time, end *time.Time, quality string) {
	// Match PostgreSQL precision before comparing against an earlier import.
	at = at.Truncate(time.Microsecond)
	if end != nil {
		until := end.Truncate(time.Microsecond)
		end = &until
	}
	b.samples = append(b.samples, measurements.Sample{
		SampleID: group + "-" + metric, GroupID: group, Metric: metric, Definition: definition, Unit: unit,
		Value: value, ObservedAt: &at, EndedAt: end, Timezone: b.cfg.zone.String(), Quality: quality,
	})
	b.states[metric] = "ok"
}

func (b *batch) changes(revision int64) []measurements.Sample {
	var changed []measurements.Sample
	for _, s := range b.samples {
		old, ok := b.existing[s.SampleID]
		if ok && old.Value == s.Value && old.Quality == s.Quality && old.Timezone == s.Timezone && old.ObservedAt.Equal(*s.ObservedAt) &&
			((old.EndedAt == nil && s.EndedAt == nil) || (old.EndedAt != nil && s.EndedAt != nil && old.EndedAt.Equal(*s.EndedAt))) {
			continue
		}
		s.Revision = revision
		changed = append(changed, s)
	}
	return changed
}

func (b *batch) reports(now time.Time) []measurements.Report {
	var reports []measurements.Report
	for metric, state := range b.states {
		reports = append(reports, measurements.Report{Metric: metric, State: state, CheckedAt: now})
	}
	return reports
}

type endpoint struct {
	scope   string
	metrics []string
	fetch   func(context.Context, *batch) error
}

func (c *client) endpoints() []endpoint {
	var enabled []endpoint
	for _, e := range []endpoint{
		{"daily", []string{
			"steps", "resting_heart_rate", "stress", "body_battery",
			"moderate_intensity", "vigorous_intensity", "distance", "sedentary_time",
			"active_energy", "body_battery_high", "body_battery_low",
		}, c.daily},
		{"sleep", sleepMetricNames, c.sleep},
		{"hrv", []string{"hrv"}, c.hrv},
		{"activities", []string{"session"}, c.activities},
		{"weight", []string{
			"weight", "body_fat", "body_water", "bmi",
			"skeletal_muscle_mass", "bone_mass", "fat_mass", "fat_free_mass",
		}, c.weights},
	} {
		if c.cfg.scopes[e.scope] {
			enabled = append(enabled, e)
		}
	}
	return enabled
}

func (c *client) collect(ctx context.Context, b *batch) error {
	return c.collectEndpoints(ctx, b, c.endpoints(), false)
}

func (c *client) collectEndpoints(ctx context.Context, b *batch, endpoints []endpoint, strict bool) error {
	if err := c.verify(ctx); err != nil {
		return err
	}
	for _, e := range endpoints {
		for _, metric := range e.metrics {
			b.states[metric] = "missing"
		}
		start := len(b.samples)
		contextStart := len(b.contexts)
		extendedStart := len(b.extended)
		err := e.fetch(ctx, b)
		if err == nil {
			continue
		}
		if strict {
			return err
		}
		state := "unsupported"
		switch {
		case errors.Is(err, errDenied):
			state = "denied"
		case errors.Is(err, errUnsupported):
		default:
			return err
		}
		b.samples = b.samples[:start]
		b.contexts = b.contexts[:contextStart]
		b.extended = b.extended[:extendedStart]
		for _, metric := range e.metrics {
			b.states[metric] = state
		}
	}
	return nil
}

// Weight records have no provider ID. Reuse an opaque group only on a unique
// match. Never guess which of several weigh-ins has moved.
func (b *batch) weightGroups(rows []weighIn) map[int64]string {
	existing := map[int64]string{}
	counts := map[int64]int{}
	for _, s := range b.existing {
		if s.Metric == "weight" {
			key := s.ObservedAt.UnixMilli()
			if _, ok := existing[key]; ok {
				existing[key] = ""
			} else {
				existing[key] = s.GroupID
			}
		}
	}
	for _, r := range rows {
		counts[r.millis()]++
	}
	unmatched := map[string]bool{}
	for key := range existing {
		if counts[key] == 0 {
			unmatched[time.UnixMilli(key).In(b.cfg.zone).Format(time.DateOnly)] = true
		}
	}
	groups := map[int64]string{}
	for _, r := range rows {
		key := r.millis()
		if key == 0 || counts[key] != 1 {
			continue
		}
		if id, found := existing[key]; found {
			groups[key] = id
		} else if !unmatched[r.Date] {
			groups[key] = rand.Text()
		}
	}
	return groups
}

func uniqueIDs[T any](rows []T, id func(T) int64) map[int64]bool {
	seen := map[int64]bool{}
	for _, r := range rows {
		key := id(r)
		_, duplicate := seen[key]
		seen[key] = key > 0 && !duplicate
	}
	return seen
}

func recordID(kind string, id int64) string {
	return opaque(kind, strconv.FormatInt(id, 10))
}

func (b *batch) summary() map[string]any {
	counts := map[string]int{}
	for _, sample := range b.samples {
		if sample.Quality != "retracted" {
			counts[sample.Metric]++
		}
	}
	summary := map[string]any{
		"days":    int(b.to.Sub(b.from).Round(24*time.Hour)/(24*time.Hour)) + 1,
		"metrics": b.states, "counts": counts, "skipped": b.skipped,
	}
	if b.cfg.contextEnabled && (b.states["sleep"] != "" || b.states["session"] != "") {
		summary["contexts"] = len(b.contexts)
	}
	return summary
}
