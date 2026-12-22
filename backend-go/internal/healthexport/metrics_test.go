package healthexport

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

const (
	day    = "2024-03-31 00:00:00 +0100"
	moment = "2024-03-31 08:30:00 +0200"
	night  = `{"date":"` + day + `","sleepStart":"2024-03-30 23:00:00 +0100","sleepEnd":"2024-03-31 07:00:00 +0200","totalSleep":6.5,"core":4,"deep":1,"rem":1.5,"asleep":0,"awake":0.5,"inBed":8,"inBedStart":"2024-03-30 22:30:00 +0100","inBedEnd":"2024-03-31 07:30:00 +0200","source":"synthetic"}`
	pair   = `{"date":"` + moment + `","start":"` + moment + `","end":"` + moment + `","systolic":118,"diastolic":75,"source":"synthetic"}`
	steps  = `{"qty":1523,"date":"` + day + `"}`
)

func payload(name, unit, points string) string {
	return `{"data":{"metrics":[{"name":"` + name + `","units":"` + unit + `","data":[` + points + `]}]}}`
}

func testParser(t *testing.T, daily bool) parser {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Warsaw")
	if err != nil {
		t.Fatal(err)
	}
	return parser{loc: loc, daily: daily, now: time.Date(2024, 4, 1, 10, 0, 0, 0, loc)}
}

func TestDailyAndIndividual(t *testing.T) {
	for _, tc := range []struct {
		name, units, data, unit string
		value                   float64
		daily                   bool
	}{
		{"step_count", "count", steps, "count", 1523, true},
		{"active_energy", "kJ", `{"date":"` + day + `","qty":418.4}`, "kcal", 100, true},
		{"apple_exercise_time", "min", `{"date":"` + day + `","qty":44}`, "min", 44, true},
		{"sleep_analysis", "hr", night, "min", 390, true},
		{"weight_body_mass", "lb", `{"date":"` + moment + `","qty":160}`, "kg", 72.5747792, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := testParser(t, tc.daily)
			samples, states, err := p.parse([]byte(payload(tc.name, tc.units, tc.data)), []string{tc.name})
			if err != nil || len(samples) != 1 || len(states) != 1 || states[0].State != "ok" {
				t.Fatalf("invalid result %v %v", states, err)
			}
			s := samples[0]
			if math.Abs(s.Value-tc.value) > 1e-8 || s.Unit != tc.unit || s.Timezone != "Europe/Warsaw" || s.ObservedAt == nil {
				t.Fatalf("wrong sample %+v", s)
			}
			if s.Metric == "sleep" && (s.EndedAt == nil || s.EndedAt.Sub(*s.ObservedAt) != 7*time.Hour) {
				t.Fatal("lost DST boundary")
			}
		})
	}
}

func TestDayStartsAfterMidnight(t *testing.T) {
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	p := parser{loc: loc, daily: true, now: time.Date(2024, 9, 9, 0, 0, 0, 0, loc)}
	const start = "2024-09-08 01:00:00 -0300"
	check := func(date, qty string, want bool) {
		t.Helper()
		raw := payload("apple_exercise_time", "min", `{"date":"`+date+`","qty":`+qty+`}`)
		_, _, err := p.parse([]byte(raw), []string{"apple_exercise_time"})
		if (err == nil) != want {
			t.Errorf("%s minutes on %s, want accepted=%v, got %v", qty, date, want, err)
		}
	}
	check(start, "1380", true)
	check(start, "1381", false)
	check("2024-09-08 01:01:00 -0300", "10", false)
	check("2024-09-08 00:00:00 -0400", "10", false)
	check("2024-09-07 00:00:00 -0400", "1440", true)
	p.now = p.now.Add(-time.Second)
	check(start, "10", false)
	p.now = time.Date(2024, 9, 7, 23, 30, 0, 0, loc)
	check("2024-09-07 00:00:00 -0400", "10", false)
}

func TestPairIdentity(t *testing.T) {
	p := testParser(t, false)
	other := strings.Replace(pair, "118", "119", 1)
	parse := func(data string) []string {
		t.Helper()
		s, _, err := p.parse([]byte(payload("blood_pressure", "mmHg", data)), []string{"blood_pressure"})
		if err != nil || len(s) != 4 || s[0].GroupID == "" || s[0].GroupID != s[1].GroupID || s[0].GroupID == s[2].GroupID ||
			s[0].SampleID == s[1].SampleID || strings.Contains(s[0].GroupID, "synthetic") {
			t.Fatalf("invalid grouping %v", err)
		}
		return []string{s[0].SampleID, s[2].SampleID}
	}
	first := parse(pair + "," + other)
	second := parse(other + "," + pair)
	if first[0] != second[1] || first[1] != second[0] {
		t.Fatal("reordering changed identity")
	}
}

func TestRejectUnsupported(t *testing.T) {
	valid := payload("step_count", "count", steps)
	for _, tc := range []struct {
		daily bool
		body  string
	}{
		{true, valid + "{}"},
		{true, strings.Replace(valid, "metrics", "workouts", 1)},
		{true, strings.Replace(valid, "1523", "-3", 1)},
		{true, strings.Replace(valid, "1523", "1523.5", 1)},
		{true, strings.Replace(valid, "1523", "null", 1)},
		{true, strings.Replace(valid, "1523", `1523,"Qty":1`, 1)},
		{true, strings.Replace(valid, day, moment, 1)},
		{true, strings.Replace(valid, day, "2024-04-01 00:00:00 +0200", 1)},
		{true, strings.Replace(valid, "+0100", "+0200", 1)},
		{true, strings.Replace(valid, `"count"`, `"km"`, 1)},
		{true, strings.Replace(valid, "1523", `1523,"owner_id":42`, 1)},
		{true, payload("sleep_analysis", "hr", strings.Replace(night, "6.5", "8", 1))},
		{true, payload("sleep_analysis", "hr", `{"start":"`+moment+`","value":"Asleep"}`)},
		{true, payload("step_count", "count", steps+","+steps)},
		{true, payload("step_count", "count", strings.Repeat(steps+",", maxPoints)+steps)},
		{false, payload("weight_body_mass", "kg", `{"date":"2024-04-02 12:00:00 +0200","qty":51}`)},
		{false, payload("blood_pressure", "kPa", pair)},
		{false, payload("blood_pressure", "mmHg", strings.Replace(pair, `"diastolic":75,`, "", 1))},
		{false, payload("blood_pressure", "mmHg", strings.Replace(pair, "08:30", "08:31", 1))},
		{false, payload("blood_pressure", "mmHg", strings.Replace(pair, "118", "74", 1))},
		{false, payload("blood_pressure", "mmHg", `{"systolic":120,"date":"`+moment+`"},{"diastolic":75,"date":"`+moment+`"}`)},
		{true, payload("unknown", "count", steps)},
	} {
		p := testParser(t, tc.daily)
		if _, _, err := p.parse([]byte(tc.body), []string{"step_count", "sleep_analysis", "blood_pressure", "weight_body_mass"}); !errors.Is(err, errShape) {
			t.Errorf("wrong error %v for %.100s", err, tc.body)
		}
	}
}
