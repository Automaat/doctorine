package journal

import (
	"cmp"
	"slices"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

type TimelineReading struct {
	measurements.Source
	Metric      string  `json:"metric"`
	Definition  string  `json:"definition"`
	Unit        string  `json:"unit"`
	Value       float64 `json:"value"`
	Quality     string  `json:"quality"`
	OriginalDay string  `json:"original_day"`
	Alignment   string  `json:"alignment"`
	GroupID     string  `json:"group_id,omitempty"`
	sampleID    string
}

type clockKey struct{ source, profile, group string }

func clockDay(c measurements.GarminContext) (string, string) {
	at, offset, provenance := c.StartedAt, c.StartOffset, c.StartProvenance
	if c.Kind == "sleep" {
		at, offset, provenance = c.EndedAt, c.EndOffset, c.EndProvenance
	}
	if offset == nil {
		return c.Day, "unknown"
	}
	return at.UTC().Add(time.Duration(*offset) * time.Minute).Format(time.DateOnly), provenance
}

func (t *Timeline) align(clocks []measurements.GarminContext, samples []measurements.Reading) []measurements.Reading {
	byGroup := make(map[clockKey]measurements.GarminContext, len(clocks))
	seen := map[string]bool{}
	conflicting := conflictingOffsets(clocks)
	for _, c := range clocks {
		byGroup[clockKey{c.SourceID, c.Profile, c.GroupID}] = c
		day, provenance := clockDay(c)
		seen[day] = true
		if d := t.day(day); d != nil {
			d.Clocks = append(d.Clocks, c)
			if (c.StartProvenance == "device" && conflicting[c.StartedAt]) ||
				(c.EndProvenance == "device" && conflicting[c.EndedAt]) {
				d.conflict("device offsets")
			}
			if provenance == "device" || d.ClockStatus == "absent" || d.ClockStatus == "unknown" {
				d.ClockStatus = provenance
			}
		}
	}
	for i := range t.Days {
		d := &t.Days[i]
		date, _ := time.Parse(time.DateOnly, d.Day)
		if !seen[d.Day] && seen[date.AddDate(0, 0, -1).Format(time.DateOnly)] {
			d.ClockStatus = "stale"
		}
	}
	// Select duplicate intervals before clipping to the requested days. A preferred
	// sleep can move outside the range while its secondary copy stays inside.
	samples = measurements.ExcludeHealthKitOverlaps(samples)
	slices.SortStableFunc(samples, func(a, b measurements.Reading) int {
		return cmp.Or(cmp.Compare(a.Priority, b.Priority), cmp.Compare(a.SourceID, b.SourceID), cmp.Compare(a.Profile, b.Profile))
	})
	var sleeps []measurements.Reading
	for _, r := range samples {
		if r.Metric == "sleep" && r.ObservedAt != nil && r.EndedAt != nil {
			if slices.ContainsFunc(sleeps, func(other measurements.Reading) bool {
				return other.ObservedAt != nil && other.EndedAt != nil && other.Source != r.Source &&
					other.Definition == r.Definition && other.Unit == r.Unit &&
					other.ObservedAt.Before(*r.EndedAt) && r.ObservedAt.Before(*other.EndedAt)
			}) {
				continue
			}
			sleeps = append(sleeps, r)
		}
		c, found := byGroup[clockKey{r.SourceID, r.Profile, r.GroupID}]
		day, alignment := r.Day, "source"
		if found && (r.Metric == "sleep" && c.Kind == "sleep" || r.Metric == "session" && c.Kind == "activity") {
			if r.ObservedAt != nil && r.EndedAt != nil && r.ObservedAt.Equal(c.StartedAt) && r.EndedAt.Equal(c.EndedAt) {
				day, alignment = clockDay(c)
			} else {
				alignment = "stale"
				if d := t.day(r.Day); d != nil {
					d.conflict("stale clock")
				}
			}
		}
		if d := t.day(day); d != nil {
			d.addReading(r, alignment)
		}
	}
	return samples
}

// Only simultaneous device observations contradict one another. A clock change is not a trip.
func conflictingOffsets(clocks []measurements.GarminContext) map[time.Time]bool {
	offsets := map[time.Time]int{}
	conflicts := map[time.Time]bool{}
	check := func(at time.Time, offset *int, provenance string) {
		if offset == nil || provenance != "device" {
			return
		}
		if previous, ok := offsets[at]; ok && previous != *offset {
			conflicts[at] = true
		}
		offsets[at] = *offset
	}
	for _, c := range clocks {
		check(c.StartedAt, c.StartOffset, c.StartProvenance)
		check(c.EndedAt, c.EndOffset, c.EndProvenance)
	}
	return conflicts
}

func (d *TimelineDay) addReading(r measurements.Reading, alignment string) {
	for _, old := range d.Readings {
		if old.Metric == r.Metric && old.Definition == r.Definition && old.Unit == r.Unit &&
			(old.Source != r.Source || r.Metric == "steps") {
			return
		}
	}
	d.Readings = append(d.Readings, TimelineReading{
		Source: r.Source, Metric: r.Metric, Definition: r.Definition, Unit: r.Unit, Value: r.Value, Quality: r.Quality,
		OriginalDay: r.Day, Alignment: alignment, GroupID: r.GroupID, sampleID: r.SampleID,
	})
}
