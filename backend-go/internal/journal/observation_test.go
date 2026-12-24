package journal

import "testing"

func TestObservationContract(t *testing.T) {
	const start = "2026-02-01T22:30:00.123456-03:00"
	const end = "2026-02-01T23:30:00-03:00"
	entry := func(o Observation) Entry {
		o.ObservedAt = start
		return Entry{Source: "doctorine", ClientID: "00000000-0000-4000-8000-000000000001", Revision: 2, Observation: o}
	}
	for _, o := range []Observation{
		{Kind: "check_in", Provenance: Routine, ActivityAttempt: NoOpportunity},
		{Kind: "check_in", Provenance: Spontaneous, ActivityAttempt: NoAttempt},
		{Kind: "check_in", ActivityAttempt: Attempted},
		{Kind: "check_in", Provenance: Routine, Scores: map[string]int{"sleepiness": 5, "energy": 5}},
		{Kind: "check_in", Scores: map[string]int{"desire_to_act": 1, "interest": 5}},
		{Kind: "check_in", ActivityAttempt: Attempted, Scores: map[string]int{"pleasure": 1}},
		{Kind: "social_load", Provenance: Spontaneous, Intensity: new(4)},
		{Kind: "rest", Provenance: Spontaneous, EndedAt: end},
		{Kind: "absorption", Provenance: Spontaneous, EndedAt: end},
		{Kind: "sleepiness", Provenance: Spontaneous, Intensity: new(2)},
		{Kind: "yawning", Provenance: Spontaneous},
		{Kind: "yawning", Provenance: Spontaneous, Scores: map[string]int{"sleepiness": 1}},
		{Kind: "yawning", Provenance: Spontaneous, Scores: map[string]int{"sleepiness": 5}},
	} {
		e := entry(o)
		if !e.validManual() || e.Day != "2026-02-01" || e.ObservedAt != start || len(e.Scores) != len(o.Scores) {
			t.Errorf("invalid owner round trip: %+v", e)
		}
		for _, source := range []string{"device", "telegram"} {
			e.Source = source
			if e.validManual() || e.validDevice() || e.validate() {
				t.Errorf("accepted private observation via %s: %+v", source, o)
			}
			e.Provenance = ""
			if (o.Kind != "check_in" || o.ActivityAttempt != "" || o.Scores["desire_to_act"] != 0) && e.validate() {
				t.Errorf("accepted unmarked private observation via %s: %+v", source, o)
			}
			e.Provenance = o.Provenance
		}
	}
	legacy := entry(Observation{Kind: "check_in", Scores: map[string]int{"pleasure": 3}})
	if !legacy.validManual() || legacy.Provenance != "" || legacy.ActivityAttempt != "" {
		t.Fatal("legacy pleasure reclassified")
	}
	legacy.Source = "device"
	if !legacy.validDevice() || !legacy.validManual() {
		t.Fatal("old device contract lost")
	}
	for _, o := range []Observation{
		{Kind: "check_in", Provenance: Routine},
		{Kind: "context", Context: "travel", Confirmed: true, Provenance: Spontaneous},
		{Kind: "context", Context: "home", ActivityAttempt: NoAttempt},
		{Kind: "check_in", Context: "travel", Confirmed: true, ActivityAttempt: Attempted},
		{Kind: "sleepiness", Confirmed: true, Provenance: Spontaneous, Intensity: new(4)},
		{Kind: "check_in", ActivityAttempt: "unknown"},
		{Kind: "check_in", Provenance: "device", Scores: map[string]int{"energy": 3}},
		{Kind: "check_in", ActivityAttempt: NoOpportunity, Scores: map[string]int{"pleasure": 2}},
		{Kind: "check_in", ActivityAttempt: NoAttempt, Scores: map[string]int{"pleasure": 1}},
		{Kind: "check_in", Provenance: Routine, Scores: map[string]int{"pleasure": 1}},
		{Kind: "check_in", Provenance: Spontaneous, Scores: map[string]int{"pleasure": 5}},
		{Kind: "check_in", Scores: map[string]int{"desire_to_act": 0}},
		{Kind: "check_in", Scores: map[string]int{"desire_to_act": 6}},
		{Kind: "focus", ActivityAttempt: Attempted},
		{Kind: "rest", Provenance: Routine, EndedAt: end},
		{Kind: "rest", Provenance: Spontaneous},
		{Kind: "absorption", Provenance: Spontaneous},
		{Kind: "social_load", Provenance: Spontaneous, Scores: map[string]int{"energy": 2}},
		{Kind: "sleepiness", Provenance: Spontaneous, Intensity: new(0)},
		{Kind: "sleepiness", Provenance: Spontaneous},
		{Kind: "sleepiness", Provenance: Spontaneous, Intensity: new(1), EndedAt: end},
		{Kind: "yawning"},
		{Kind: "yawning", Provenance: Routine},
		{Kind: "yawning", Provenance: Spontaneous, EndedAt: end},
		{Kind: "yawning", Provenance: Spontaneous, Intensity: new(3)},
		{Kind: "yawning", Provenance: Spontaneous, Activity: "extra"},
		{Kind: "yawning", Provenance: Spontaneous, Scores: map[string]int{"sleepiness": 0}},
		{Kind: "yawning", Provenance: Spontaneous, Scores: map[string]int{"sleepiness": 6}},
		{Kind: "yawning", Provenance: Spontaneous, Scores: map[string]int{"mood": 2}},
		{Kind: "yawning", Provenance: Spontaneous, Scores: map[string]int{"sleepiness": 1, "energy": 3}},
	} {
		e := entry(o)
		if e.validManual() {
			t.Errorf("accepted invalid observation: %+v", o)
		}
	}
}
