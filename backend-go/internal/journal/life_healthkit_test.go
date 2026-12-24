package journal

import (
	"testing"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

func TestLifeSelectedSleepInterval(t *testing.T) {
	wake := time.Date(2026, 3, 8, 23, 30, 0, 0, time.UTC)
	local := wake.Add(2 * time.Hour)
	sample := func(id string, at, end time.Time, minutes float64) measurements.Reading {
		return measurements.Reading{
			Source: measurements.Source{SourceID: "fixture", Profile: "test", Priority: 20},
			Sample: measurements.Sample{
				SampleID: id, Metric: "sleep", Definition: "total", Unit: "min",
				ObservedAt: &at, EndedAt: &end, Value: minutes, Quality: "measured",
			},
			Day: local.Format(time.DateOnly),
		}
	}
	start := wake.Add(-8 * time.Hour)
	night := sample("night", start, wake, 435)
	nap := sample("nap", wake.Add(12*time.Hour), wake.Add(13*time.Hour), 55)
	phone := sample("sleep:2026-03-08", start.Add(time.Hour), wake, 390)
	phone.Source = measurements.Source{SourceID: "healthkit", Profile: "personal", Priority: 40}
	phone.Day = "2026-03-08"
	partial := sample("partial", wake.Add(14*time.Hour), wake.Add(15*time.Hour), 50)
	partial.Quality = "partial"
	timeline := Timeline{Days: []TimelineDay{{Day: phone.Day}, {Day: night.Day}}}
	// Database order is latest first, so the shorter nap arrives before the night.
	samples := timeline.align(nil, comparisonSamples([]measurements.Reading{partial, phone, nap, night}))
	if len(samples) != 2 || samples[0].SampleID != "nap" || samples[1].SampleID != "night" || len(timeline.Days[0].Readings) != 0 {
		t.Fatal("wrong post-consent, compacted intervals")
	}
	d := newComparisonDay(local)
	selected := d.applyTimeline(&timeline.Days[1])
	interval, ok := sleepIntervals(samples).selected(&timeline.Days[1], selected)
	if !ok || !interval.Start.Equal(start) || !interval.End.Equal(wake) || interval.Day != night.Day ||
		d.values["sleep"].value != 435 || d.arms["rest"] || d.arms["private_sleep"] || d.offset != nil {
		t.Fatal("session, source date or measured minutes changed", interval, d.values)
	}
}
