package journal

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestCaffeineDoseAndUnits(t *testing.T) {
	for _, tc := range []struct {
		kind                  string
		amount                *float64
		unit                  string
		manual, device, known bool
	}{
		{"caffeine", nil, "", true, true, false},
		{"caffeine", new(250.0), "ml", true, true, false},
		{"caffeine", new(42.5), "mg", true, true, true},
		{"caffeine", new(0.0), "mg", true, false, true},
		{"caffeine", new(0.0), "ml", false, false, false},
		{"caffeine", new(-1.0), "mg", false, false, false},
		{"caffeine", new(100001.0), "mg", false, false, false},
		{"caffeine", nil, "mg", false, false, false},
		{"caffeine", new(20.0), "", false, false, false},
		{"caffeine", new(20.0), "g", false, false, false},
		{"supplement", new(5.0), "mg", true, true, false},
		{"supplement", new(0.0), "mg", false, false, false},
		{"meal", new(0.0), "g", false, false, false},
	} {
		e := Entry{
			Source: "doctorine", ClientID: "00000000-0000-4000-8000-000000000001", Revision: 1,
			Observation: Observation{Kind: tc.kind, ObservedAt: "2026-10-25T02:10:00.000123+01:00", Amount: tc.amount, Unit: tc.unit},
		}
		if e.validManual() != tc.manual {
			t.Errorf("unexpected manual acceptance for %+v", tc)
		}
		if tc.manual {
			dose, known := e.CaffeineDoseMG()
			if known != tc.known || known && (tc.amount == nil || dose != *tc.amount) {
				t.Errorf("unexpected dose for %+v", tc)
			}
		}
		e.Source = "device"
		if e.validDevice() != tc.device {
			t.Errorf("unexpected device acceptance for %+v", tc)
		}
	}
}

func TestOptionalObservationEvidence(t *testing.T) {
	const start = "2026-10-25T02:30:00.123456+02:00"
	const end = "2026-10-25T02:30:00.123456+01:00"
	entry := func(o Observation) Entry {
		o.ObservedAt = start
		return Entry{Source: "doctorine", ClientID: "sample", Revision: 1, Observation: o}
	}
	for _, o := range []Observation{
		{Kind: "check_in", ActivityAttempt: TriedNotStarted},
		{Kind: "check_in", ActivityAttempt: Attempted, AfterStartDifficulty: new(1), Scores: map[string]int{"initiation_difficulty": 5}},
		{Kind: "check_in", ActivityAttempt: Attempted, AfterStartDifficulty: new(5)},
		{Kind: "check_in", Yawned: new(false)},
		{Kind: "check_in", Bored: new(false)},
		{Kind: "check_in", Uneasy: new(false)},
		{Kind: "check_in", Uneasy: new(true), Yawned: new(true), Bored: new(false), Scores: map[string]int{"sleepiness": 2}},
		{Kind: "yawning", Provenance: Spontaneous, Bored: new(false)},
		{Kind: "absorption", Provenance: Spontaneous, EndedAt: end, SingleTopic: new(true)},
	} {
		e := entry(o)
		if !e.validManual() {
			t.Fatalf("rejected observation %+v", o)
		}
		raw, err := json.Marshal(e)
		var restored Entry
		if err != nil || json.Unmarshal(raw, &restored) != nil || !reflect.DeepEqual(e, restored) {
			t.Fatalf("lost observation %+v", o)
		}
		for _, source := range []string{"telegram", "device"} {
			e.Source = source
			if e.validate() {
				t.Errorf("accepted private observation via %s", source)
			}
		}
	}
	for _, o := range []Observation{
		{Kind: "check_in", ActivityAttempt: TriedNotStarted, Scores: map[string]int{"pleasure": 3}},
		{Kind: "check_in", ActivityAttempt: TriedNotStarted, AfterStartDifficulty: new(2)},
		{Kind: "check_in", ActivityAttempt: Attempted, AfterStartDifficulty: new(0)},
		{Kind: "check_in", ActivityAttempt: Attempted, AfterStartDifficulty: new(6)},
		{Kind: "check_in", Scores: map[string]int{"initiation_difficulty": 4}, AfterStartDifficulty: new(2)},
		{Kind: "check_in", SingleTopic: new(true), Bored: new(true)},
		{Kind: "caffeine", Bored: new(false)},
		{Kind: "caffeine", Uneasy: new(true)},
		{Kind: "yawning", Provenance: Spontaneous, Yawned: new(false)},
		{Kind: "focus", SingleTopic: new(true)},
	} {
		e := entry(o)
		if e.validManual() {
			t.Errorf("accepted contradictory observation %+v", o)
		}
	}
}

func TestAttemptWithoutStartHasSeparateCoverage(t *testing.T) {
	day := comparisonFixture(1)[0]
	coverage := map[string]int{}
	e := Entry{Source: "doctorine", Observation: Observation{
		ObservedAt: "2026-01-05T10:00:00Z", Kind: "check_in", Provenance: Routine, ActivityAttempt: TriedNotStarted,
	}}
	day.addEntries([]Entry{e, e}, coverage)
	if coverage["tried_not_started"] != 1 || coverage["attempted"] != 0 || coverage["attempt_missing"] != 0 || coverage["no_attempt"] != 0 {
		t.Fatal("attempt misclassified", coverage)
	}
}
