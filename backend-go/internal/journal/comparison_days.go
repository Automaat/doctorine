package journal

import (
	"slices"
	"time"
)

type dayValue struct {
	value  float64
	period string
}
type comparisonDay struct {
	date     string
	kind     string
	arms     map[string]bool
	values   map[string]dayValue
	offset   *int
	offsetAt time.Time
	focusEnd time.Time
	context  bool
	conflict bool
}

func newComparisonDay(date time.Time) comparisonDay {
	d := comparisonDay{date: date.Format(time.DateOnly), kind: "workday", arms: map[string]bool{}, values: map[string]dayValue{}}
	if date.Weekday() == time.Saturday || date.Weekday() == time.Sunday {
		d.kind = "weekend"
	}
	switch date.Month() {
	case 12, 1, 2:
		d.arms["season"] = false
	case 3, 4, 5:
		d.arms["spring"] = true
	case 6, 7, 8:
		d.arms["season"] = true
	case 9, 10, 11:
		d.arms["spring"] = false
	}
	return d
}

func (d *comparisonDay) rating(key string, v int) {
	if v >= 4 || v == 1 || v == 2 {
		d.arms[key] = v >= 4
	}
}

func (d *comparisonDay) addOffset(at time.Time, minutes int) {
	if d.offset != nil && *d.offset != minutes {
		d.arms["clock"] = true
	}
	if !at.Before(d.offsetAt) {
		d.offsetAt, d.offset = at, &minutes
	}
}

func (d *comparisonDay) observationBand(at time.Time, source string) string {
	if source == "telegram" {
		if d.offset == nil || d.arms["clock"] {
			return ""
		}
		at = at.UTC().Add(time.Duration(*d.offset) * time.Minute)
	}
	return []string{"00–06", "06–12", "12–18", "18–24"}[at.Hour()/6]
}

func (d *comparisonDay) addEntries(entries []Entry, coverage map[string]int) {
	// Resolve the day's clocks before banding even the earliest interview.
	// Telegram timestamps carry the bot's configured zone.
	for _, e := range entries {
		if e.Source == "telegram" {
			continue
		}
		if at, err := time.Parse(time.RFC3339, e.ObservedAt); err == nil {
			_, seconds := at.Zone()
			d.addOffset(at, seconds/60)
		}
	}
	var meal time.Time
	seen := map[string]bool{}
	for _, e := range entries {
		at, _ := time.Parse(time.RFC3339, e.ObservedAt)
		period := d.observationBand(at, e.Source)
		if e.Provenance == "" {
			seen["unknown"] = true
			continue
		}
		if e.Provenance == Spontaneous {
			seen["spontaneous"] = true
			if e.Kind == "sleepiness" || e.Kind == "yawning" && e.Scores["sleepiness"] > 0 {
				seen["spontaneous_sleepiness"] = true
			}
			if e.Kind == "meal" {
				meal = at
			}
			d.addEvent(e, at)
			continue
		}
		if e.Source == "telegram" {
			seen["telegram_interview"] = true
		} else {
			seen["routine"] = true
		}
		if e.ActivityAttempt != "" {
			seen[string(e.ActivityAttempt)] = true
		}
		for key, n := range e.Scores {
			if key == "overload" && !d.focusEnd.IsZero() && at.After(d.focusEnd) {
				if _, exists := d.values["post_focus"]; !exists {
					d.values["post_focus"] = dayValue{float64(n), period}
				}
			}
			if key == "pleasure" && e.ActivityAttempt != Attempted {
				continue
			}
			if _, exists := d.values[key]; exists {
				continue
			}
			d.values[key] = dayValue{float64(n), period}
			if key == "mood" {
				d.rating("private_mood", n)
			}
		}
		if n := e.Scores["sleepiness"]; n > 0 && !meal.IsZero() && at.After(meal) && at.Sub(meal) <= 2*time.Hour {
			if _, ok := d.values["post_meal"]; !ok {
				d.values["post_meal"] = dayValue{float64(n), period}
			}
		}
		if e.ActivityAttempt == Attempted && e.Scores["pleasure"] > 0 && e.Scores["initiation_difficulty"] > 0 {
			if _, ok := d.arms["initiation"]; !ok {
				d.rating("initiation", e.Scores["initiation_difficulty"])
				d.values["pleasure"] = dayValue{float64(e.Scores["pleasure"]), period}
			}
		}
	}
	if seen["routine"] && !seen["attempted"] && !seen["tried_not_started"] && !seen["no_attempt"] && !seen["no_opportunity"] {
		seen["attempt_missing"] = true
	}
	if seen["telegram_interview"] {
		seen["routine"] = true
	}
	for k := range seen {
		coverage[k]++
	}
}

func (d *comparisonDay) addEvent(e Entry, at time.Time) {
	switch e.Kind {
	case "absorption", "focus":
		end, err := time.Parse(time.RFC3339, e.EndedAt)
		if err != nil {
			return
		}
		key := "focus"
		if e.Kind == "absorption" {
			key = "engagement"
		}
		long := end.Sub(at) >= 90*time.Minute
		if previous, known := d.arms[key]; !known || (long && !previous) {
			d.arms[key] = long
			if key == "focus" {
				d.focusEnd = end
				delete(d.values, "post_focus")
			}
		}
	case "social_load", "sensory_load":
		if e.Intensity != nil {
			key := "social"
			if e.Kind == "sensory_load" {
				key = "sensory"
			}
			if !d.arms[key] {
				d.rating(key, *e.Intensity)
			}
		}
	}
}

func (d *comparisonDay) applyTimeline(day *TimelineDay) *TimelineReading {
	var sleep *TimelineReading
	d.conflict = len(day.Conflicts) > 0
	for _, label := range day.Labels {
		if dimension(label) == "schedule" {
			d.kind = label
		}
	}
	if d.kind != "leave" {
		d.arms["weekend"] = d.kind == "weekend"
	}
	if d.kind != "weekend" {
		d.arms["leave"] = d.kind == "leave"
	}
	travel := slices.Contains(day.Labels, "travel")
	home := slices.Contains(day.Labels, "home")
	d.context = travel || len(day.AfterReturn) > 0 || d.kind == "leave"
	if travel || (home && len(day.AfterReturn) == 0) {
		d.arms["travel"] = travel
	}
	if !travel && (slices.Contains(day.AfterReturn, 1) || (home && len(day.AfterReturn) == 0)) {
		d.arms["return"] = len(day.AfterReturn) > 0
	}
	for i, r := range day.Readings {
		if r.Alignment == "stale" || r.Quality == "partial" {
			continue
		}
		switch {
		case r.Metric == "sleep" && r.Definition == "total" && r.Unit == "min" && r.Value > 0:
			// Preserve source priority, then prefer the main sleep over a later nap.
			if sleep == nil || (sleep.Source == r.Source && r.Value > sleep.Value) {
				sleep = &day.Readings[i]
			}
		case r.Metric == "hrv" && r.Unit == "ms":
			if _, ok := d.values["hrv"]; !ok {
				d.values["hrv"] = dayValue{r.Value, r.Definition}
			}
		case r.Metric == "steps" && r.Unit == "count" && r.Definition == "daily_total":
			d.values["steps"] = dayValue{r.Value, "daily"}
			d.arms["meal"] = r.Value >= 5000
			d.arms["private_activity"] = r.Value >= 5000
		case r.Metric == "session" && r.Definition == "training_duration" && r.Value > 0:
			d.values["training"] = dayValue{1, "daily"}
			for _, c := range day.Clocks {
				if c.GroupID == r.GroupID && c.Profile == r.Profile && c.SourceID == r.SourceID && c.Category != nil && *c.Category != "other" {
					d.arms["strength"] = d.arms["strength"] || *c.Category == "strength_training"
				}
			}
		}
	}
	if sleep != nil {
		d.values["sleep"] = dayValue{sleep.Value, "daily"}
		if sleep.Value <= 540 {
			d.arms["rest"] = sleep.Value < 420
			d.arms["private_sleep"] = sleep.Value < 420
		}
	}
	for _, c := range day.Clocks {
		if c.StartOffset != nil && c.StartProvenance == "device" {
			d.addOffset(c.StartedAt, *c.StartOffset)
		}
		if c.EndOffset != nil && c.EndProvenance == "device" {
			d.addOffset(c.EndedAt, *c.EndOffset)
		}
	}
	return sleep
}

func deriveComparisons(days []comparisonDay) {
	for i := range days {
		d := &days[i]
		if i > 0 && days[i-1].offset != nil && d.offset != nil {
			d.arms["clock"] = d.arms["clock"] || *days[i-1].offset != *d.offset
		}
		if sleep, ok := d.values["sleep"]; ok {
			var history []float64
			for _, prior := range days[max(0, i-28):i] {
				if s, found := prior.values["sleep"]; found && !prior.conflict {
					history = append(history, s.value)
				}
			}
			if len(history) >= 7 {
				delta := sleep.value - average(history)
				if delta <= -60 || delta >= 0 {
					d.arms["short_sleep"] = delta <= -60
					if long, known := d.arms["engagement"]; known && long == d.arms["short_sleep"] {
						d.arms["combined"] = long
					}
				}
			}
		}
		date, _ := time.Parse(time.DateOnly, d.date)
		if date.Weekday() == time.Sunday && i >= 6 {
			count := 0
			for _, prior := range days[i-6 : i+1] {
				if _, ok := prior.values["training"]; ok && !prior.conflict {
					count++
				}
			}
			if count == 1 || count >= 3 {
				d.arms["training"] = count >= 3
				d.arms["variability"] = count >= 3
			}
		}
	}
}
