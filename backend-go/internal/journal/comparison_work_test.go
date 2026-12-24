package journal

import "testing"

func TestContextWorkReservation(t *testing.T) {
	days := comparisonFixture(13)
	for i, d := range days {
		days[i].kind = "workday"
		d.values["energy"] = dayValue{3, "morning"}
	}
	for _, id := range []string{"work_energy", "work_interest", "work_sleep"} {
		for _, i := range []int{2, 3, 7, 10} {
			days[i].arms[id] = i < 4
		}
		q := questionResult(lifeQuestion(t, id).question, ComparisonRequest{Pattern: "run"})
		for i := range days {
			days[i].values[q.Outcome] = dayValue{3, "morning"}
		}
		q.estimate(days, "run")
		if q.EligibleDays != 10 || q.IndependentPairs != 1 || q.Pairs[0].Reference != days[10].date || q.Difference != nil {
			t.Fatal("reference reuses run follow-up or its separation day", q)
		}
		days[2].arms[id] = false
		days[3].arms[id] = false
		days[7].arms[id] = true
		days[8].arms[id] = true
		q = questionResult(q.ComparisonQuestion, ComparisonRequest{})
		q.estimate(days, "run")
		if q.IndependentPairs != 1 || q.Pairs[0].Reference != days[2].date {
			t.Fatal("missing lookback before first run day", q)
		}
	}
}

func TestContextWorkOffsetGap(t *testing.T) {
	days := comparisonFixture(4)
	series := lifeSeries{}
	for i, d := range days {
		offset := 0
		if i > 0 {
			offset = 60
		}
		series[d.date] = lifeValue{number: 8 * 3600, offset: &offset}
	}
	rows, coverage := lifeQuestion(t, "work_energy").classify(days, series)
	if len(rows) != 1 || rows[0].Day != days[3].date || coverage.Excluded != 3 || coverage.OffsetChanges != 1 {
		t.Fatal(rows, coverage)
	}
}
