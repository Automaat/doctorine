package journal

import (
	"testing"
	"time"
)

func trendFixture(n int) *comparisonData {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	data := newComparisonData(start, start.AddDate(0, 0, n-1))
	data.entries = map[string][]Entry{}
	data.offsets = dayOffsets{}
	return data
}

func (data *comparisonData) logTrend(i int, clock string, o Observation) {
	date := data.days[i].date
	o.ObservedAt = date + "T" + clock + ":00Z"
	o.Day = date
	if o.Kind == "" {
		o.Kind = "check_in"
		o.Provenance = Routine
	}
	data.entries[date] = append(data.entries[date], Entry{Source: "doctorine", Observation: o})
	data.offsets.addObservation(date, o.ObservedAt)
}

func (data *comparisonData) trend(id string) *JournalTrend {
	q := ComparisonResult{ComparisonQuestion: ComparisonQuestion{ID: id}}
	q.describeTrend(data.days, data.trendDays(), RatingAccess{}, false)
	return q.Trend
}

func TestTrendLinkedStart(t *testing.T) {
	data := trendFixture(9)
	for i := range 4 {
		data.logTrend(i, "13:00", Observation{ActivityAttempt: Attempted, Scores: map[string]int{"initiation_difficulty": 5}, AfterStartDifficulty: new(2)})
	}
	data.logTrend(4, "13:00", Observation{ActivityAttempt: Attempted, Scores: map[string]int{"initiation_difficulty": 4}})
	data.logTrend(4, "13:01", Observation{ActivityAttempt: Attempted, AfterStartDifficulty: new(1)})
	data.logTrend(5, "12:00", Observation{ActivityAttempt: TriedNotStarted, Scores: map[string]int{"initiation_difficulty": 5}})
	for _, score := range []int{1, 5} {
		data.logTrend(6, "13:00", Observation{ActivityAttempt: Attempted, Scores: map[string]int{"initiation_difficulty": 5}, AfterStartDifficulty: &score})
	}
	m := data.trend("after_start").Metrics[0]
	if m.Readiness != "ready" || m.Exposure != 5 || m.ExposureObserved != 4 || m.Excluded != 1 || m.Difference == nil || *m.Difference != -3 || m.Uncertainty == nil || *m.Uncertainty != 0 {
		t.Fatal(m)
	}
}

func TestTrendAdjacentEnergyAndClock(t *testing.T) {
	data := trendFixture(5)
	for i := range 5 {
		data.logTrend(i, "08:00", Observation{Scores: map[string]int{"energy": 5 - i}})
		data.logTrend(i, "12:00", Observation{Kind: "absorption", SingleTopic: new(i%2 == 0), EndedAt: data.days[i].date + "T13:00:00Z"})
	}
	data.days[2].conflict = true
	m := data.trend("topic_energy").Metrics[0]
	if m.ExposureObserved != 1 || m.ReferenceObserved != 1 || m.Excluded != 3 || m.ExposureMean == nil || *m.ExposureMean != -1 || m.Difference != nil {
		t.Fatal(m)
	}
	data.interviews = []TelegramRating{{Day: data.days[0].date, ObservedAt: "2026-01-01T08:00:00Z", Key: "energy", Value: 1}}
	if data.trend("topic_energy").Metrics[0].ExposureObserved != 0 {
		t.Fatal("conflicting instant")
	}
	data.interviews[0].ObservedAt = "2026-01-01T01:00:00+05:00"
	if data.trend("topic_energy").Metrics[0].ExposureObserved != 1 {
		t.Fatal("clock crosses local midnight")
	}
	data.logTrend(0, "16:00", Observation{Kind: "absorption", SingleTopic: new(false), EndedAt: "2026-01-01T17:00:00Z"})
	if data.trend("topic_energy").Metrics[0].Exposure != 0 {
		t.Fatal("mixed topics")
	}
}

func TestTrendShortNight(t *testing.T) {
	data := trendFixture(9)
	for i, d := range data.days {
		end, _ := time.Parse(time.RFC3339, d.date+"T07:00:00Z")
		duration, energy := 480, 3
		if i == 8 {
			duration, energy = 420, 4
		}
		data.nights = append(data.nights, SleepWindow{Day: d.date, Start: end.Add(-time.Duration(duration) * time.Minute), End: end})
		d.values["sleep"] = dayValue{float64(duration), "daily"}
		data.logTrend(i, "08:00", Observation{Scores: map[string]int{"energy": energy}})
	}
	m := data.trend("short_high").Metrics[0]
	if m.ExposureObserved != 1 || m.ReferenceObserved != 1 || m.ExposureMean == nil || *m.ExposureMean != 100 || m.ReferenceMean == nil || *m.ReferenceMean != 0 || m.Difference != nil {
		t.Fatal(m)
	}
	data.days[1].conflict = true
	data.days[2].conflict = true
	if data.trend("short_high").Metrics[0].Exposure != 0 {
		t.Fatal("sparse baseline")
	}
}

func TestTrendEveningAndDrive(t *testing.T) {
	data := trendFixture(5)
	for i, signals := range [][]string{{"racing", "impulsivity"}, {"none"}, {"impulsivity"}, nil, {"racing"}} {
		data.logTrend(i, "08:00", Observation{Scores: map[string]int{"morning_drive": 1}})
		data.logTrend(i, "13:00", Observation{Scores: map[string]int{"desire_to_act": 4}})
		data.logTrend(i, "18:00", Observation{ActivityAttempt: NoOpportunity, Scores: map[string]int{"desire_to_act": 1}})
		data.logTrend(i, "20:00", Observation{Kind: "evening", Evening: &Evening{Signals: signals}, Scores: map[string]int{"mood_change": 2}})
	}
	data.logTrend(1, "21:00", Observation{Scores: map[string]int{"desire_to_act": 1}})
	r := data.trend("racing_thoughts")
	if r.Racing != 2 || r.Impulsive != 1 || r.Metrics[0].ExposureObserved != 0 || r.Metrics[1].ExposureObserved != 2 || r.Metrics[1].ReferenceObserved != 1 {
		t.Fatal(r)
	}
	m := data.trend("morning_reluctance").Metrics[0]
	if m.ExposureObserved != 5 || m.ExposureMean == nil || *m.ExposureMean != 20 || m.Reference != 0 || m.Difference != nil {
		t.Fatal(m)
	}
}

func TestTrendDoseAndYawning(t *testing.T) {
	data := trendFixture(8)
	for i := range 7 {
		data.logTrend(i, "08:00", Observation{Yawned: new(true), Bored: new(false)})
		data.logTrend(i, "10:00", Observation{Kind: "caffeine", Amount: new(float64(i * 100)), Unit: "mg"})
		if i == 2 {
			data.logTrend(i, "10:00", Observation{Kind: "caffeine", Amount: new(200.0), Unit: "ml"})
		}
		if i == 3 {
			data.logTrend(i, "10:00", Observation{Kind: "caffeine"})
		}
		data.logTrend(i, "10:00", Observation{Uneasy: new(true)})
		if i < 5 {
			data.logTrend(i, "14:00", Observation{Yawned: new(false), Uneasy: new(false), Scores: map[string]int{"sleepiness": 5, "energy": 2}})
		}
		data.logTrend(i, "14:01", Observation{Yawned: new(true), Uneasy: new(true)})
		data.logTrend(i, "15:00", Observation{Kind: "yawning", Bored: new(true)})
	}
	for i, clock := range []string{"2026-01-01T10:00:00Z", "2026-01-02T23:00:00Z"} {
		at, _ := time.Parse(time.RFC3339, clock)
		data.nights = append(data.nights, SleepWindow{Day: data.days[i+1].date, Start: at, End: at.Add(8 * time.Hour)})
		data.days[i+1].values["sleep"] = dayValue{480, "daily"}
	}
	r := data.trend("yawn_context")
	if r.Spontaneous != 7 || r.Bored != 7 || r.UnknownDose != 2 || r.Metrics[0].ReferenceObserved != 7 || r.Metrics[1].ExposureObserved != 5 {
		t.Fatal(r)
	}
	for _, m := range r.Metrics[2:5] {
		if m.ReferenceObserved != 1 || m.Exposure != 4 || m.ExposureObserved != 2 || m.ExposureMean == nil || m.ID != "energy" && *m.ExposureMean != 0 {
			t.Fatal(m)
		}
	}
	if m := r.Metrics[5]; m.ReferenceObserved != 0 || m.ExposureObserved != 1 {
		t.Fatal(m)
	}
}

func TestTrendMatchedZero(t *testing.T) {
	data := trendFixture(56)
	for i := 0; i < 56; i += 7 {
		data.logTrend(i, "13:00", Observation{Yawned: new(false), Bored: new(i%2 == 0)})
	}
	m := data.trend("yawn_context").Metrics[0]
	if m.Readiness != "ready" || len(m.Pairs) != 4 || m.Difference == nil || *m.Difference != 0 || m.Uncertainty == nil || *m.Uncertainty != 0 {
		t.Fatal(m)
	}
}

func TestTrendDoseAnchor(t *testing.T) {
	data := trendFixture(2)
	data.logTrend(0, "08:00", Observation{Kind: "caffeine", Amount: new(100.0), Unit: "mg"})
	data.logTrend(0, "09:00", Observation{Scores: map[string]int{"energy": 4}})
	data.logTrend(0, "20:00", Observation{Kind: "caffeine", Amount: new(0.0), Unit: "mg"})
	data.logTrend(1, "08:00", Observation{Kind: "caffeine", Amount: new(0.0), Unit: "mg"})
	data.logTrend(1, "20:00", Observation{Kind: "caffeine", Amount: new(0.0), Unit: "mg"})
	data.logTrend(1, "21:00", Observation{Scores: map[string]int{"energy": 3}})
	m := data.trend("yawn_context").Metrics[3]
	if m.ExposureObserved != 1 || m.ReferenceObserved != 1 {
		t.Fatal(m)
	}
}

func TestTrendEveningEnergy(t *testing.T) {
	data := trendFixture(3)
	data.logTrend(0, "10:00", Observation{Kind: "absorption", SingleTopic: new(true), EndedAt: "2026-01-01T11:00:00Z"})
	for i, clock := range []string{"19:30", "18:00", "17:00"} {
		data.logTrend(i, "16:00", Observation{Kind: "caffeine", Amount: new(100.0), Unit: "mg"})
		data.logTrend(i, clock, Observation{Kind: "evening", Provenance: Routine, Evening: &Evening{}, Scores: map[string]int{"energy": 2 + i}})
	}
	if m := data.trend("topic_energy").Metrics[0]; m.ExposureMean == nil || *m.ExposureMean != 1 {
		t.Fatal(m)
	}
	if m := data.trend("yawn_context").Metrics[3]; m.ExposureObserved != 3 {
		t.Fatal(m)
	}
}

func TestTrendNeutralFirst(t *testing.T) {
	data := trendFixture(1)
	data.logTrend(0, "08:00", Observation{Yawned: new(false), Scores: map[string]int{"sleepiness": 3}})
	data.logTrend(0, "20:00", Observation{Yawned: new(true), Scores: map[string]int{"sleepiness": 5}})
	if m := data.trend("yawn_context").Metrics[1]; m.Exposure+m.Reference != 0 {
		t.Fatal(m)
	}
}

func TestTrendYawnCoverage(t *testing.T) {
	data := trendFixture(56)
	for i := range 56 {
		if i%7 == 0 {
			n := 1
			if i%2 == 0 {
				n = 5
			}
			data.logTrend(i, "14:00", Observation{Yawned: new(false), Bored: new(i%2 == 0), Scores: map[string]int{"sleepiness": n}})
		} else if i < 12 {
			data.logTrend(i, "08:00", Observation{Bored: new(true), Scores: map[string]int{"sleepiness": 4}})
			data.logTrend(i, "10:00", Observation{Yawned: new(true)})
		}
	}
	for _, m := range data.trend("yawn_context").Metrics[:2] {
		if m.Exposure != 14 || m.ExposureObserved != 4 || m.ReferenceObserved != 4 || len(m.Pairs) != 4 || m.Readiness != "insufficient" || m.Difference != nil {
			t.Fatal(m)
		}
	}
}

func TestTrendEnergyCeiling(t *testing.T) {
	data := trendFixture(8)
	for i, d := range data.days {
		end, _ := time.Parse(time.RFC3339, d.date+"T07:00:00Z")
		data.nights = append(data.nights, SleepWindow{Day: d.date, Start: end.Add(-8 * time.Hour), End: end})
		d.values["sleep"] = dayValue{480, "daily"}
		energy := 4
		if i == 7 {
			energy = 5
		}
		data.logTrend(i, "08:00", Observation{Scores: map[string]int{"energy": energy}})
	}
	if m := data.trend("short_high").Metrics[0]; m.ReferenceMean == nil || *m.ReferenceMean != 100 {
		t.Fatal(m)
	}
	entries, ok := data.entries[data.days[0].date]
	if !ok || len(entries) != 1 {
		t.Fatal("expected one baseline rating")
	}
	entries[0].Scores = map[string]int{"energy": 5}
	if m := data.trend("short_high").Metrics[0]; m.ReferenceMean != nil || m.ReferenceObserved != 0 {
		t.Fatal(m)
	}
}

func TestTrendSplitDose(t *testing.T) {
	for _, tc := range []struct {
		doses    [3]float64
		exposure int
	}{
		{[3]float64{33.4, 33.3, 33.3}, 1},
		{[3]float64{33.3, 33.4, 33.3}, 1},
		{[3]float64{33.3, 33.3, 33.4}, 1},
		{[3]float64{30.9, 33.8, 35.3}, 1},
		{[3]float64{30.9, 35.3, 33.8}, 1},
		{[3]float64{33.8, 30.9, 35.3}, 1},
		{[3]float64{33.8, 35.3, 30.9}, 1},
		{[3]float64{35.3, 30.9, 33.8}, 1},
		{[3]float64{35.3, 33.8, 30.9}, 1},
		{[3]float64{33.3, 33.3, 33.39999999999999}, 0},
		{[3]float64{33.3, 33.3, 33.40000000000001}, 1},
	} {
		data := trendFixture(2)
		for i, clock := range []string{"08:00", "09:00", "10:00"} {
			data.logTrend(0, clock, Observation{Kind: "caffeine", Amount: &tc.doses[i], Unit: "mg"})
		}
		for _, m := range data.trend("yawn_context").Metrics[2:] {
			if m.Exposure != tc.exposure || m.Reference != 1-tc.exposure {
				t.Errorf("%s doses %v: got exposure=%d reference=%d, want exposure=%d", m.ID, tc.doses, m.Exposure, m.Reference, tc.exposure)
			}
		}
	}
}
