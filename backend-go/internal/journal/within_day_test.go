package journal

import (
	"maps"
	"testing"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

func TestEffectiveReportingAccess(t *testing.T) {
	for bits := range 8 {
		got := ratingAccess(map[Scope]bool{
			{"doctorine", "journal"}:  bits&1 != 0,
			{"telegram", "journal"}:   bits&2 != 0,
			{"telegram", "reporting"}: bits&4 != 0,
		}, "new")
		wantHistory := ""
		if bits == 7 {
			wantHistory = "new"
		}
		if got.TelegramHistory != wantHistory || got.JournalEnabled != (bits&1 != 0) || got.TelegramReporting != (bits == 7) {
			t.Fatalf("grants %03b: %+v", bits, got)
		}
	}
}

func TestWithinDayObservedChanges(t *testing.T) {
	manual := func(at string, energy int) Rating {
		return Rating{Source: "doctorine", Provenance: Routine, ObservedAt: "2026-10-25T" + at, Energy: energy}
	}
	first := manual("02:50:00+02:00", 4)
	first.Mood = 2
	last := manual("02:10:00+01:00", 4)
	last.Sleepiness = 5
	earlier := Rating{Source: "telegram", TelegramContext: "morning", ObservedAt: first.ObservedAt, Score: "sleepiness", Value: 2}
	menu := Rating{Source: "telegram", TelegramContext: "menu", ObservedAt: "2026-10-25T08:30:00Z", Energy: 1}
	uncertain := Rating{Source: "telegram", TelegramContext: "unknown", ObservedAt: menu.ObservedAt, Score: "sleepiness", Value: 1}
	event := manual("12:00:00Z", 5)
	event.Provenance = Spontaneous
	legacy := manual("15:00:00Z", 2)
	legacy.Provenance = ""
	d := TimelineDay{Ratings: []Rating{last, menu, earlier, first, event, legacy, uncertain}}
	d.orderRatings(nil)
	if len(d.Ratings) != 7 || d.Ratings[0] != earlier || d.Ratings[1] != first || d.Ratings[2] != last ||
		!maps.Equal(d.Changes, map[string]int{"energy": 0, "sleepiness": 3}) {
		t.Fatal(d)
	}
	for _, tie := range []Rating{manual("00:50:00Z", 2), manual("01:10:00Z", 5)} {
		d.Ratings = []Rating{first, last, tie}
		d.orderRatings(nil)
		if len(d.Changes) != 0 || len(d.Ratings) != 3 {
			t.Fatal("conflicting endpoints", d)
		}
	}
	d.Ratings = []Rating{first, first}
	d.orderRatings(nil)
	if len(d.Changes) != 0 || len(d.Ratings) != 2 {
		t.Fatal("simultaneous observations must not establish change", d)
	}
}

func TestWithinDayLocalMidnight(t *testing.T) {
	const day = "2026-01-15"
	manual := Rating{Source: "doctorine", Provenance: Routine, ObservedAt: day + "T09:00:00+09:00", Sleepiness: 2}
	bot := Rating{Source: "telegram", TelegramContext: "daytime", Score: "sleepiness", Value: 4}
	for _, tc := range []struct {
		at   string
		want map[string]int
	}{
		{"15:59:59+01:00", map[string]int{"sleepiness": 2}},
		{"16:00:00+01:00", nil},
		{"17:00:00+01:00", nil},
	} {
		bot.ObservedAt = day + "T" + tc.at
		d := TimelineDay{Day: day, Ratings: []Rating{bot, manual}}
		d.orderRatings(nil)
		if !maps.Equal(d.Changes, tc.want) || d.Day != day || len(d.Ratings) != 2 || d.Ratings[0] != manual || d.Ratings[1] != bot {
			t.Fatal("local midnight must only affect the change", d)
		}
	}

	manual.ObservedAt = day + "T20:30:00-07:00"
	bot.ObservedAt = day + "T08:30:00+02:00"
	d := TimelineDay{Day: day, Ratings: []Rating{manual, bot}}
	d.orderRatings(nil)
	if len(d.Changes) != 0 {
		t.Fatal("bot answer precedes local midnight", d)
	}
}

func TestWithinDayOffsetEvidence(t *testing.T) {
	const day = "2026-01-15"
	a := Rating{Source: "telegram", TelegramContext: "morning", ObservedAt: day + "T08:30:00+01:00", Energy: 2}
	b := Rating{Source: "telegram", TelegramContext: "evening", ObservedAt: day + "T17:00:00+01:00", Energy: 4}
	device := Rating{Source: "device", ObservedAt: day + "T10:00:00+09:00", Mood: 4}
	unknown := Rating{Source: "doctorine", ObservedAt: day + "T10:00:00-00:00", Mood: 2}
	other := Rating{Source: "doctorine", ObservedAt: day + "T11:00:00+01:00", Mood: 3}
	for _, tc := range []struct {
		evidence []Rating
		want     bool
	}{
		{nil, true},
		{[]Rating{device}, false},
		{[]Rating{device, unknown}, false},
		{[]Rating{device, other}, true},
	} {
		d := TimelineDay{Day: day, Ratings: append([]Rating{a, b}, tc.evidence...)}
		d.orderRatings(nil)
		if _, ok := d.Changes["energy"]; ok != tc.want {
			t.Fatal("only use a known, consistent offset", d)
		}
	}
}

func TestWithinDaySleepOffsetDates(t *testing.T) {
	const day = "2026-01-15"
	zone := 540
	sleep := measurements.GarminContext{
		Kind: "sleep", Day: day,
		StartedAt: time.Date(2026, 1, 14, 14, 0, 0, 0, time.UTC), EndedAt: time.Date(2026, 1, 14, 22, 0, 0, 0, time.UTC),
		StartOffset: &zone, StartProvenance: "device", EndOffset: &zone, EndProvenance: "profile",
	}
	offsets := make(dayOffsets)
	offsets.addSleep([]measurements.GarminContext{sleep})
	if len(offsets[day]) != 0 || len(offsets["2026-01-14"]) != 1 {
		t.Fatal("profile or previous date affected the wake date", offsets)
	}
	sleep.EndProvenance = "device"
	offsets.addSleep([]measurements.GarminContext{sleep})
	d := TimelineDay{Day: day, Ratings: []Rating{
		{Source: "telegram", TelegramContext: "morning", ObservedAt: day + "T08:30:00+01:00", Mood: 3},
		{Source: "telegram", TelegramContext: "daytime", ObservedAt: day + "T15:00:00+01:00", Mood: 3},
	}}
	d.orderRatings(offsets[day])
	if delta, ok := d.Changes["mood"]; !ok || delta != 0 {
		t.Fatal("lost genuine same-day zero", d)
	}
	offsets.addObservation(day, day+"T11:00:00+01:00")
	if d.ratingOffset(offsets[day]) != nil {
		t.Fatal("conflicting device and journal offsets were treated as consistent")
	}
}

func TestWithinDaySpringAndPrecision(t *testing.T) {
	const before = "2026-03-29T01:59:59.999999+01:00"
	const after = "2026-03-29T03:00:00.000001+02:00"
	d := TimelineDay{Ratings: []Rating{
		{Source: "doctorine", Provenance: Routine, ObservedAt: after, Mood: 2},
		{Source: "doctorine", Provenance: Routine, ObservedAt: "2026-03-29T03:00:00+02:00", Mood: 4},
		{Source: "telegram", TelegramContext: "morning", ObservedAt: before, Mood: 5},
	}}
	d.orderRatings(nil)
	if d.Ratings[0].ObservedAt != before || d.Ratings[2].ObservedAt != after || d.Changes["mood"] != -3 {
		t.Fatal(d)
	}
}

func TestInterviewMergePreservesEvidence(t *testing.T) {
	const day = "2026-03-29"
	const at = day + "T08:00:00+02:00"
	original := make([]Entry, 1, 4)
	original[0] = Entry{Source: "doctorine", Observation: Observation{
		Day: day, ObservedAt: at, Kind: "check_in", Provenance: Routine, Scores: map[string]int{"energy": 3},
	}}
	entries := map[string][]Entry{day: original}
	ratings := []TelegramRating{
		{Day: day, ObservedAt: day + "T05:30:00Z", Key: "energy", Value: 1},
		{Day: day, ObservedAt: day + "T06:00:00Z", Key: "energy", Value: 5},
	}
	for range 2 {
		merged := withInterviews(entries, ratings)[day]
		if len(merged) != 3 || merged[0].Scores["energy"] != 1 || merged[1].Source != "doctorine" || merged[2].Scores["energy"] != 5 {
			t.Fatal("lost order or tied observations", merged)
		}
		if len(entries[day]) != 1 || original[0].Source != "doctorine" || original[:2][1].Source != "" {
			t.Fatal("interview merge modified retained evidence")
		}
	}
}
