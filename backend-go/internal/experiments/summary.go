package experiments

import (
	"strconv"
	"time"
)

type sample struct {
	Count int      `json:"count"`
	Mean  *float64 `json:"mean"`
	sum   int
}

func (s *sample) add(score int) {
	s.sum += score
	s.Count++
	mean := float64(s.sum) / float64(s.Count)
	s.Mean = &mean
}

type comparison struct {
	Weeks      [4]sample `json:"weeks"`
	Difference *float64  `json:"difference"`
	Conclusion string    `json:"conclusion"`
	Reason     string    `json:"reason"`
}

type report struct {
	experiment
	schedule
	All       comparison `json:"all"`
	Unflagged comparison `json:"unflagged"`
}

func (x *experiment) report(today time.Time) report {
	s := x.schedule(today)
	return report{experiment: *x, schedule: s, All: x.compare(s, false), Unflagged: x.compare(s, true)}
}

func (x *experiment) compare(s schedule, excludeFlagged bool) comparison {
	var result comparison
	var a, b sample
	start, _ := time.Parse(time.DateOnly, x.Plan.Start)
	for day := range days {
		date := start.AddDate(0, 0, day).Format(time.DateOnly)
		e, ok := x.Entries[date]
		if !ok || (excludeFlagged && e.flagged()) {
			continue
		}
		week := day / 7
		result.Weeks[week].add(e.Score)
		if x.Plan.Order[week] == 'A' {
			a.add(e.Score)
		} else {
			b.add(e.Score)
		}
	}
	// Pool observed days within each condition. Missing days carry no weight.
	numerator := b.sum*a.Count - a.sum*b.Count
	denominator := a.Count * b.Count
	if denominator > 0 {
		difference := float64(numerator) / float64(denominator)
		result.Difference = &difference
	}
	if x.StoppedOn != "" {
		result.Reason = "Stopped early."
		return result
	}
	for i, week := range result.Weeks {
		if week.Count < 5 {
			result.Reason = "Week " + strconv.Itoa(i+1) + " has fewer than 5 entries."
			return result
		}
	}
	if !s.Complete {
		result.Reason = "The four weeks are still in progress."
		return result
	}
	// Compare before rounding for display, including exact threshold ties.
	if 10*numerator >= int(x.Plan.Threshold*10)*denominator {
		result.Conclusion = "B met the improvement threshold."
	} else {
		result.Conclusion = "B fell short of the improvement threshold."
	}
	return result
}
