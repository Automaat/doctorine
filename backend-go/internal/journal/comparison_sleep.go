package journal

import (
	"slices"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

// Timeline alignment resolves cross-source overlap by priority. Within a source
// there is no preferred copy, so neither overlapping total can identify a night.
func comparisonSamples(samples []measurements.Reading) []measurements.Reading {
	var sleep []int
	excluded := make([]bool, len(samples))
	for i, r := range samples {
		if r.Quality == "partial" || r.Quality == "unknown" || r.Quality == "unavailable" {
			excluded[i] = true
			continue
		}
		if r.Metric != "sleep" || r.Definition != "total" || r.Unit != "min" {
			continue
		}
		if r.ObservedAt == nil || r.EndedAt == nil || !r.ObservedAt.Before(*r.EndedAt) || r.Value <= 0 ||
			!slices.Contains([]string{"daily_total", "reported", "measured", "complete"}, r.Quality) {
			excluded[i] = true
			continue
		}
		for _, j := range sleep {
			other := samples[j]
			if r.Source == other.Source && other.ObservedAt != nil && other.EndedAt != nil &&
				r.ObservedAt.Before(*other.EndedAt) && other.ObservedAt.Before(*r.EndedAt) {
				excluded[i], excluded[j] = true, true
			}
		}
		sleep = append(sleep, i)
	}
	kept := samples[:0]
	for i, r := range samples {
		if !excluded[i] {
			kept = append(kept, r)
		}
	}
	return kept
}

type sleepKey struct {
	source             measurements.Source
	day, group, sample string
}

type sleepIndex map[sleepKey]SleepWindow

func sleepIntervals(samples []measurements.Reading) sleepIndex {
	nights := sleepIndex{}
	for _, r := range samples {
		if r.Metric != "sleep" || r.Definition != "total" || r.Unit != "min" || r.ObservedAt == nil || r.EndedAt == nil {
			continue
		}
		key := sleepKey{r.Source, r.Day, r.GroupID, r.SampleID}
		if _, duplicate := nights[key]; duplicate {
			nights[key] = SleepWindow{}
			continue
		}
		nights[key] = SleepWindow{Start: *r.ObservedAt, End: *r.EndedAt}
	}
	return nights
}

func (nights sleepIndex) selected(day *TimelineDay, sleep *TimelineReading) (SleepWindow, bool) {
	if sleep == nil || len(day.Conflicts) > 0 || slices.Contains(day.Labels, "away") || slices.Contains(day.Labels, "travel") {
		return SleepWindow{}, false
	}
	// Use the measured total's own interval. A wake date can also contain a separate nap.
	night := nights[sleepKey{sleep.Source, sleep.OriginalDay, sleep.GroupID, sleep.sampleID}]
	night.Day = day.Day
	return night, night.End.After(night.Start)
}
