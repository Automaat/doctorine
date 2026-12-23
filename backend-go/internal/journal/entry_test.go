package journal

import (
	"testing"
)

func TestEntryValidation(t *testing.T) {
	valid := func() Entry {
		return Entry{Source: "doctorine", ClientID: "id", Revision: 1, Observation: Observation{
			Kind: "nap", ObservedAt: "2026-01-02T00:05:00+05:30", EndedAt: "2026-01-02T00:15:00+05:30",
		}}
	}
	v := valid()
	if !v.validManual() || v.Day != "2026-01-02" {
		t.Fatal("offset day lost")
	}
	v.ObservedAt = "2026-10-25T02:45:00+02:00"
	v.EndedAt = "2026-10-25T02:15:00+01:00"
	v.Timezone = "Europe/Warsaw"
	v.Day = ""
	if !v.validManual() {
		t.Fatal("valid fall-back interval")
	}
	for _, invalid := range []func(*Entry){
		func(e *Entry) { e.Source = "telegram" },
		func(e *Entry) { e.Source = "unknown" },
		func(e *Entry) { e.ObservedAt = "2026-01-01T22:00:00" },
		func(e *Entry) { e.ObservedAt = "2026-01-01T22:00:00+02:60" },
		func(e *Entry) { e.EndedAt = e.ObservedAt },
		func(e *Entry) { e.EndedAt = "2026-01-01T17:00:00Z" },
		func(e *Entry) { e.EndedAt = "2026-01-03T19:00:00Z" },
		func(e *Entry) { e.Timezone = "UTC" },
		func(e *Entry) { e.Timezone = "Unavailable" },
		func(e *Entry) { e.Day = "2026-01-01" },
		func(e *Entry) { e.Intensity = new(0) },
		func(e *Entry) { e.Recovery = new(6) },
		func(e *Entry) { e.Amount = new(20.0) },
		func(e *Entry) { e.Kind = "meal"; e.Amount = new(20.0); e.Unit = "mg" },
		func(e *Entry) { e.Kind = "check_in"; e.EndedAt = ""; e.Scores = map[string]int{"energy": 6} },
		func(e *Entry) { e.Kind = "check_in"; e.EndedAt = ""; e.Scores = map[string]int{"unknown": 3} },
		func(e *Entry) { e.Kind = "check_in"; e.EndedAt = "" },
		func(e *Entry) { e.Withdrawn = true },
	} {
		e := valid()
		invalid(&e)
		if e.validManual() {
			t.Errorf("accepted invalid synthetic entry: %+v", e)
		}
	}
}
