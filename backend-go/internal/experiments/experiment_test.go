package experiments

import (
	"strings"
	"testing"
	"time"
)

func fourWeeks(order string) experiment {
	x := experiment{Plan: plan{setup: setup{Threshold: 2}, Start: "2026-03-15", Order: order}, Entries: map[string]entry{}}
	start := time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)
	for day := range days {
		if day%7 >= 5 {
			continue
		}
		score := 5
		if order[day/7] == 'B' {
			score = 7
		}
		x.Entries[start.AddDate(0, 0, day).Format(time.DateOnly)] = entry{Score: score, Adhered: new(true)}
	}
	return x
}

func TestOrdersAndCoverage(t *testing.T) {
	after := time.Date(2026, 4, 12, 0, 0, 0, 0, time.UTC)
	for _, order := range []string{"ABBA", "BAAB"} {
		t.Run(order, func(t *testing.T) {
			x := fourWeeks(order)
			r := x.report(after)
			for _, comparison := range []comparison{r.All, r.Unflagged} {
				if comparison.Difference == nil || *comparison.Difference != 2 || comparison.Conclusion != "B met the improvement threshold." {
					t.Fatalf("threshold tie: %+v", comparison)
				}
				for i, w := range comparison.Weeks {
					if w.Count != 5 || w.Mean == nil || (order[i] == 'A' && *w.Mean != 5) || (order[i] == 'B' && *w.Mean != 7) {
						t.Fatalf("week %d %+v", i, w)
					}
				}
			}
			x.Plan.Threshold = 2.1
			if x.report(after).All.Conclusion != "B fell short of the improvement threshold." {
				t.Fatal("threshold ignored")
			}
			delete(x.Entries, "2026-03-30")
			sparse := x.report(after).All
			if sparse.Weeks[2].Count != 4 || sparse.Conclusion != "" || !strings.Contains(sparse.Reason, "Week 3") {
				t.Fatalf("missing day: %+v", sparse)
			}
		})
	}
}

func TestFlaggedAndMissingDays(t *testing.T) {
	x := fourWeeks("ABBA")
	x.Entries["2026-03-15"] = entry{Score: 1, Adhered: new(false)}
	x.Entries["2026-03-22"] = entry{Score: 10, Adhered: new(true), Confounder: "Travel"}
	x.Entries["2026-03-27"] = entry{Score: 10, Adhered: new(true)}
	r := x.report(time.Date(2026, 4, 12, 0, 0, 0, 0, time.UTC))
	if r.All.Difference == nil || *r.All.Difference != (83.0*10-46*11)/110 || r.All.Conclusion == "" {
		t.Fatalf("all: %+v", r.All)
	}
	if r.Unflagged.Weeks[0].Count != 4 || r.Unflagged.Weeks[1].Count != 5 || r.Unflagged.Difference == nil || *r.Unflagged.Difference != 2.3 || r.Unflagged.Conclusion != "" {
		t.Fatalf("unflagged: %+v", r.Unflagged)
	}
	x.Entries = map[string]entry{"2026-03-15": {Score: 5, Adhered: new(true)}}
	missing := x.compare(schedule{Complete: true}, false)
	if missing.Weeks[1].Mean != nil || missing.Difference != nil || missing.Conclusion != "" {
		t.Fatalf("empty B: %+v", missing)
	}
}

func TestMorningAttribution(t *testing.T) {
	for _, tc := range []struct{ instant, zone, today, due string }{
		{"2026-03-29T22:15:00Z", "Europe/Warsaw", "2026-03-30", "2026-03-29"},
		{"2026-10-25T22:50:00Z", "Europe/Warsaw", "2026-10-25", "2026-10-24"},
		{"2026-01-01T04:30:00Z", "America/Los_Angeles", "2025-12-31", "2025-12-30"},
		{"2025-12-31T12:00:00Z", "Pacific/Kiritimati", "2026-01-01", "2025-12-31"},
	} {
		now, err := time.Parse(time.RFC3339, tc.instant)
		if err != nil {
			t.Fatal(err)
		}
		date, err := localDate(now, tc.zone)
		if err != nil {
			t.Fatal(err)
		}
		x := fourWeeks("BAAB")
		x.Plan.Start = tc.due
		x.Plan.PreviousDay = true
		s := x.schedule(date)
		if s.Today != tc.today || s.LastDue != tc.due {
			t.Errorf("%s: %+v", tc.zone, s)
		}
		c := change{Date: tc.today, Entry: &entry{Score: 8, Adhered: new(true)}}
		if x.apply(c, s) {
			t.Fatal("accepted future check-in")
		}
		c.Date = tc.due
		if !x.apply(c, s) {
			t.Fatal("rejected due day")
		}
	}
}

func TestCompletionAndStop(t *testing.T) {
	x := fourWeeks("ABBA")
	x.Plan.PreviousDay = true
	today := time.Date(2026, 4, 12, 0, 0, 0, 0, time.UTC)
	s := x.schedule(today)
	if s.Complete || x.apply(change{Decision: "keep"}, s) || x.report(today).All.Conclusion != "" {
		t.Fatal("finished before last check-in was due")
	}
	if !x.apply(change{Date: "2026-04-11", Entry: &entry{Score: 4, Adhered: new(true)}}, s) {
		t.Fatal("rejected final entry")
	}
	s = x.schedule(today)
	if !s.Complete || x.apply(change{Stop: true}, s) || !x.apply(change{Decision: "keep"}, s) || x.apply(change{Decision: "drop"}, s) {
		t.Fatal("final decision must be explicit and immutable")
	}
	y := fourWeeks("BAAB")
	s = y.schedule(today.AddDate(0, 0, -2))
	if !y.apply(change{Stop: true}, s) || y.compare(s, false).Conclusion != "" || y.apply(change{Date: y.Plan.Start, Entry: &entry{Score: 8, Adhered: new(true)}}, s) || !y.apply(change{Decision: "repeat"}, s) {
		t.Fatal("invalid early stop lifecycle")
	}
}

func TestValidation(t *testing.T) {
	p := setup{Habit: "reading", Outcome: "energy", Threshold: 0.1}
	if !p.validRating() {
		t.Fatal("valid plan")
	}
	for _, threshold := range []float64{-1, 0, 0.01, 9.1} {
		p.Threshold = threshold
		if p.validRating() {
			t.Errorf("accepted threshold %g", threshold)
		}
	}
	for _, e := range []entry{{Score: 5}, {Score: 11, Adhered: new(true)}, {Score: 5, Adhered: new(true), Secondary: new(0)}, {Score: 8, Adhered: new(false), Confounder: strings.Repeat("x", 161)}} {
		if e.valid() {
			t.Fatalf("accepted invalid entry %+v", e)
		}
	}
}
