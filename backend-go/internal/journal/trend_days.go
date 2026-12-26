package journal

import (
	"slices"
	"time"

	"github.com/shopspring/decimal"
)

type trendDay struct {
	date                 string
	excluded             bool
	night                SleepWindow
	sleep                float64
	entries              []timedEntry
	energy, drive, later ratingSpan
	topic                *bool
	topicEnd             time.Time
	topicConflict        bool
	evening              *Evening
	moodChange           int
	eveningAt            time.Time
	eveningConflict      bool
	caffeine             []timedEntry

	spontaneous, bored, boredKnown int
	sleepy, sleepyKnown            int
}

type timedEntry struct {
	Entry
	at time.Time
}

func (data *comparisonData) trendDays() []trendDay {
	grouped := withInterviews(data.entries, data.interviews)
	nights := map[string]SleepWindow{}
	for _, n := range data.nights {
		nights[n.Day] = n
	}
	days := make([]trendDay, len(data.days))
	for i, day := range data.days {
		d := &days[i]
		d.date, d.night, d.sleep = day.date, nights[day.date], day.values["sleep"].value
		zone := (&TimelineDay{}).ratingOffset(data.offsets[day.date])
		d.excluded = day.conflict || len(data.offsets[day.date]) > 0 && zone == nil
		if d.excluded {
			continue
		}
		for _, e := range grouped[day.date] {
			at, ok := instant(e.ObservedAt, "")
			if !ok {
				continue
			}
			if e.Source == "telegram" {
				if zone == nil {
					continue
				}
				at = at.In(zone)
			}
			if at.Format(time.DateOnly) != day.date {
				continue
			}
			d.add(timedEntry{e, at})
		}
	}
	return days
}

func (d *trendDay) add(e timedEntry) {
	if e.Provenance == Routine && (e.Kind == "check_in" || e.Kind == "evening") {
		d.energy.observe(e.at, e.Scores["energy"])
		d.entries = append(d.entries, e)
	}
	switch e.Kind {
	case "absorption":
		end, ok := instant(e.EndedAt, "")
		if !ok || !end.After(e.at) || end.Format(time.DateOnly) != d.date || e.SingleTopic == nil || d.topic != nil && *d.topic != *e.SingleTopic {
			d.topicConflict = true
			return
		}
		d.topic = e.SingleTopic
		if end.After(d.topicEnd) {
			d.topicEnd = end
		}
	case "evening":
		if e.Evening == nil || e.at.Hour() < 18 {
			return
		}
		if d.evening != nil {
			d.eveningConflict = true
		}
		d.evening, d.eveningAt, d.moodChange = e.Evening, e.at, e.Scores["mood_change"]
	case "yawning":
		d.spontaneous++
		if e.Bored != nil {
			d.boredKnown++
			if *e.Bored {
				d.bored++
			}
		}
		if n := e.Scores["sleepiness"]; n > 0 {
			d.sleepyKnown++
			if n >= 4 {
				d.sleepy++
			}
		}
	case "caffeine":
		d.caffeine = append(d.caffeine, e)
	case "check_in":
		if e.Provenance != Routine {
			return
		}
		if e.ActivityAttempt == NoOpportunity {
			return
		}
		if e.at.Hour() >= 5 && e.at.Hour() < 12 {
			d.drive.observe(e.at, e.Scores["morning_drive"])
		} else if e.at.Hour() >= 12 {
			d.later.observe(e.at, e.Scores["desire_to_act"])
		}
	}
}

func (d *trendDay) racing() *bool {
	if d.evening == nil || d.eveningConflict {
		return nil
	}
	if slices.Contains(d.evening.Signals, "racing") {
		return new(true)
	}
	if slices.Contains(d.evening.Signals, "none") {
		return new(false)
	}
	return nil
}

// An unknown dose makes a daily total indeterminate, even alongside a measured dose.
func (d *trendDay) doseGroup() (*bool, time.Time) {
	var mg decimal.Decimal
	var last time.Time
	for i := range d.caffeine {
		e := &d.caffeine[i]
		n, known := e.CaffeineDoseMG()
		if !known {
			return nil, time.Time{}
		}
		// Decimal sums keep split doses on the same side of 100 mg in any order.
		mg = mg.Add(decimal.NewFromFloat(n))
		// Zero-only days use the last explicit zero as their reference time.
		if n > 0 || mg.IsZero() {
			last = e.at
		}
	}
	if last.IsZero() {
		return nil, time.Time{}
	}
	return new(mg.GreaterThanOrEqual(decimal.NewFromInt(100))), last
}

func (d *trendDay) wakingEnergy() (float64, bool) {
	e := d.energy.first
	return float64(e.value), !d.night.End.IsZero() && e.at.After(d.night.End) && !e.conflict
}

func (d *trendDay) start() (int, int, bool, bool) {
	var before, after int
	var started, conflict bool
	var at time.Time
	for _, e := range d.entries {
		if e.ActivityAttempt != Attempted {
			continue
		}
		started = true
		v := e.Scores["initiation_difficulty"]
		if v == 0 || e.AfterStartDifficulty == nil {
			continue
		}
		if !at.IsZero() {
			if e.at.After(at) {
				break
			}
			if v != before || *e.AfterStartDifficulty != after {
				conflict = true
			}
		}
		before, after, at = v, *e.AfterStartDifficulty, e.at
	}
	return before, after, started, conflict
}
