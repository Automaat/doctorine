package journal

import (
	"slices"
	"testing"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

func TestTimelineManualPrecedence(t *testing.T) {
	const day = "2026-02-01"
	result := Timeline{Days: []TimelineDay{{Day: day}, {Day: "2026-02-02"}}}
	for _, label := range []string{"workday", "home", "leave"} {
		e := Entry{Source: "doctorine", ClientID: label, Revision: 1, Observation: Observation{
			Kind: "context", Context: label, ObservedAt: day + "T08:00:00Z",
		}}
		if !e.validManual() {
			t.Fatalf("invalid %s", label)
		}
		result.addPeriod(e)
	}
	result.addSignal(Signal{Day: day, Source: "aggregate", Label: "away", AsOf: "2026-01-31"})
	result.addSignal(Signal{Day: day, Source: "aggregate", Label: "travel", AsOf: day})
	d := &result.Days[0]
	if len(d.Signals) != 1 || !slices.Equal(d.Conflicts, []string{"schedule"}) {
		t.Fatal("stale or unsupported signal affected labels", d)
	}
	result.addSignal(Signal{Day: day, Source: "aggregate", Label: "away", AsOf: day})
	if !slices.Equal(d.Labels, []string{"workday", "home", "leave"}) || !slices.Equal(d.Conflicts, []string{"schedule", "presence"}) || len(result.Days[1].Labels) != 0 {
		t.Fatal("expected manual labels with conflict", result)
	}
}

func TestTimelineOpenAndReversedDates(t *testing.T) {
	result := Timeline{Days: []TimelineDay{{Day: "2026-02-01"}, {Day: "2026-02-02"}, {Day: "2026-02-03"}}}
	e := Entry{Source: "doctorine", ClientID: "x", Revision: 1, Observation: Observation{Kind: "context", Context: "travel", Confirmed: true, ObservedAt: "2026-02-02T00:15:00+14:00"}}
	if !e.validManual() {
		t.Fatal("open period rejected")
	}
	device := e
	device.Source = "device"
	device.ClientID = "00000000-0000-4000-8000-000000000001"
	if device.validDevice() {
		t.Fatal("device could confirm a trip")
	}
	result.addPeriod(e)
	if len(result.Days[0].Labels) != 0 || len(result.Days[2].Labels) != 1 || len(result.Days[2].AfterReturn) != 0 {
		t.Fatal("invented return", result)
	}
	e.EndedAt = "2026-02-01T22:00:00-03:30"
	if !e.validManual() {
		t.Fatal("elapsed time must use instants")
	}
	result.addPeriod(e)
	if len(result.Days[0].Labels) != 1 || !slices.Equal(result.Days[2].AfterReturn, []int{2}) {
		t.Fatal("return day drift", result)
	}
	e.Activity = "anything"
	if e.validManual() {
		t.Fatal("accepted free text")
	}
	e.Activity = ""
	e.Context = "weekend"
	if e.validManual() {
		t.Fatal("confirmation is only for travel")
	}
}

func TestTimelineRealignedSleepPriority(t *testing.T) {
	start := time.Date(2026, 3, 5, 12, 0, 0, 0, time.UTC)
	end := start.Add(8 * time.Hour)
	offset := 540
	clock := measurements.GarminContext{
		SourceID: "garmin-personal", Profile: "a", GroupID: "sleep", Kind: "sleep", Day: "2026-03-05",
		StartedAt: start, EndedAt: end, EndOffset: &offset, EndProvenance: "device",
	}
	watch := measurements.Reading{
		Source: measurements.Source{SourceID: clock.SourceID, Profile: clock.Profile, Priority: 10},
		Sample: measurements.Sample{
			Metric: "sleep", Definition: "total", Unit: "min", Value: 400,
			GroupID: clock.GroupID, ObservedAt: &start, EndedAt: &end,
		},
		Day: clock.Day,
	}
	phone := watch
	phone.Source = measurements.Source{SourceID: "health-auto-export", Profile: "b", Priority: 20}
	for _, days := range [][]TimelineDay{
		{{Day: clock.Day}}, {{Day: clock.Day}, {Day: "2026-03-06"}},
	} {
		result := Timeline{Days: days}
		result.align([]measurements.GarminContext{clock}, []measurements.Reading{phone, watch})
		if len(days[0].Readings) != 0 {
			t.Fatal("secondary copy counted on vacated profile date")
		}
		if len(days) == 2 && (len(days[1].Readings) != 1 || days[1].Readings[0].Source != watch.Source) {
			t.Fatal("missing preferred reading on device wake date")
		}
	}
	phone.Definition = "other"
	result := Timeline{Days: []TimelineDay{{Day: clock.Day}}}
	result.align([]measurements.GarminContext{clock}, []measurements.Reading{phone, watch})
	if len(result.Days[0].Readings) != 1 {
		t.Fatal("suppressed a distinct series")
	}
}

func TestTimelineClockProvenance(t *testing.T) {
	const day = "2026-02-02"
	start := time.Date(2026, 2, 1, 23, 30, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	offset, zero, other := 345, 0, -60
	clock := measurements.GarminContext{
		SourceID: "garmin-personal", Profile: "a", GroupID: "x", Kind: "activity", Day: "2026-02-01",
		StartedAt: start, EndedAt: end, StartOffset: &offset, StartProvenance: "device", EndOffset: &zero, EndProvenance: "profile",
	}
	r := measurements.Reading{
		Source: measurements.Source{SourceID: clock.SourceID, Profile: clock.Profile, Priority: 10},
		Sample: measurements.Sample{Metric: "session", GroupID: "x", ObservedAt: &start, EndedAt: &end, Value: 50}, Day: clock.Day,
	}
	backup := r
	backup.Day = day
	backup.Priority = 20
	backup.Profile = "b"
	result := Timeline{Days: []TimelineDay{{Day: day}}}
	result.align([]measurements.GarminContext{clock}, []measurements.Reading{backup, r})
	d := result.Days[0]
	if len(d.Readings) != 1 || d.Readings[0].Profile != "a" || d.Readings[0].Alignment != "device" || len(d.Labels)+len(d.Conflicts) != 0 {
		t.Fatal("wrong activity day, priority or inference", d)
	}
	duplicate := clock
	duplicate.GroupID = "y"
	duplicate.StartOffset = &other
	stale := end.Add(time.Minute)
	r.EndedAt = &stale
	result = Timeline{Days: []TimelineDay{{Day: clock.Day}, {Day: day}}}
	result.align([]measurements.GarminContext{clock, duplicate}, []measurements.Reading{r})
	if !slices.Contains(result.Days[0].Conflicts, "device offsets") || !slices.Contains(result.Days[1].Conflicts, "device offsets") ||
		len(result.Days[0].Readings) != 1 || result.Days[0].Readings[0].Alignment != "stale" {
		t.Fatal("missed conflict or stale pairing", result)
	}
	clock.StartOffset = nil
	clock.StartProvenance = "unknown"
	if got, p := clockDay(clock); got != clock.Day || p != "unknown" {
		t.Fatal("unknown offset treated as UTC")
	}
}
