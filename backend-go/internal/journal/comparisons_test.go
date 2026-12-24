package journal

import (
	"context"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

func comparisonFixture(n int) []comparisonDay {
	start := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	return newComparisonData(start, start.AddDate(0, 0, n-1)).days
}

func TestPairedOffsetsRequireAdjacentObservations(t *testing.T) {
	first := time.Date(2026, 3, 29, 0, 0, 0, 0, time.UTC)
	for _, missing := range []int{0, 1} {
		prior := newComparisonData(first.AddDate(0, 0, -2), first.AddDate(0, 0, -1))
		current := newComparisonData(first, first.AddDate(0, 0, 1))
		prior.days[0].addOffset(first.Add(-48*time.Hour), 60)
		current.days[1].addOffset(first.Add(24*time.Hour), 120)
		if missing == 0 {
			current.days[0].addOffset(first, 120)
		} else {
			prior.days[1].addOffset(first.Add(-24*time.Hour), 60)
		}
		current.attachPrevious(prior)
		if len(current.report.OffsetDays) != 0 {
			t.Fatal("inferred a clock change across a gap")
		}
	}
}

func TestComparisonMatchedEnergy(t *testing.T) {
	days := comparisonFixture(84)
	for i := 0; i < len(days); i += 7 {
		high := i%14 == 0
		days[i].arms["social"] = high
		score := 2.
		if high {
			score = 4
		}
		days[i+1].values["energy"] = dayValue{score, "morning"}
	}
	run := func() ComparisonResult {
		q := ComparisonResult{ComparisonQuestion: ComparisonQuestion{ID: "social", Outcome: "energy"}, Lag: "next", Readiness: "insufficient"}
		q.estimate(days, "")
		return q
	}
	got := run()
	if got.IndependentPairs != 6 || got.Readiness != "ready" || *got.Difference != 2 || *got.Uncertainty != 0 || got.Pairs[0].ExposureDates[0] != days[1].date {
		t.Fatal(got)
	}
	for i := 0; i < 84; i += 7 {
		days[i+1].values["energy"] = dayValue{3, "morning"}
	}
	if got = run(); got.Difference == nil || *got.Difference != 0 || math.IsNaN(*got.Uncertainty) {
		t.Fatal(got)
	}
	days[1].values["energy"] = dayValue{4, "evening"}
	days[15].kind = "leave"
	days[29].conflict = true
	if got = run(); got.Readiness != "insufficient" || got.Difference != nil || got.IndependentPairs != 3 {
		t.Fatal(got)
	}
	for i := 0; i < 84; i += 14 {
		delete(days[i+1].values, "energy")
	}
	if got = run(); got.IndependentPairs != 0 || got.ObservedDays != 6 || len(got.Missing) < 2 {
		t.Fatal(got)
	}
}

func TestComparisonLagBoundariesAndOverlap(t *testing.T) {
	days := comparisonFixture(90)
	for i := range days {
		days[i].values["energy"] = dayValue{float64(i), "morning"}
		days[i].kind = "workday"
		days[i].arms["engagement"] = i%3 != 0
	}
	for lag, bounds := range map[string][2]int{"next": {1, 1}, "2-7": {2, 7}, "8-14": {8, 14}, "15-28": {15, 28}} {
		q := ComparisonResult{ComparisonQuestion: ComparisonQuestion{ID: "engagement", Outcome: "energy"}, Lag: lag}
		w, ok := followUp(days, 0, q)
		if !ok || w.statistic != float64(bounds[0]+bounds[1])/2 || len(w.dates) != bounds[1]-bounds[0]+1 {
			t.Fatal(lag, w)
		}
		q.estimate(days, "run")
		if q.IndependentPairs == 0 {
			t.Fatal(lag)
		}
		used := map[string]bool{}
		for _, p := range q.Pairs {
			for _, date := range slices.Concat(p.ExposureDates, p.ReferenceDates) {
				if used[date] {
					t.Fatalf("overlap %s on %s", lag, date)
				}
				used[date] = true
			}
		}
		isolated, _ := q.collect(days, "isolated")
		if len(isolated) > 0 {
			t.Fatal("split run")
		}
	}
}

func TestYawningCoverage(t *testing.T) {
	days := comparisonFixture(2)
	coverage := map[string]int{}
	signal := Entry{Observation: Observation{Provenance: Spontaneous, Kind: "yawning", ObservedAt: "2026-01-05T07:15:00Z"}}
	days[0].addEntries([]Entry{signal}, coverage)
	if coverage["spontaneous_sleepiness"] != 0 {
		t.Fatal("inferred sleepiness from yawning alone")
	}
	signal.ObservedAt = "2026-01-06T07:15:00Z"
	signal.Scores = map[string]int{"sleepiness": 1}
	days[1].addEntries([]Entry{signal}, coverage)
	if coverage["spontaneous_sleepiness"] != 1 || coverage["routine"] != 0 || len(days[1].values) != 0 {
		t.Fatal("the explicit score belongs only to spontaneous coverage")
	}
}

func TestComparisonProvenance(t *testing.T) {
	days := comparisonFixture(2)
	coverage := map[string]int{}
	entries := []Entry{
		{Observation: Observation{Provenance: Routine, Kind: "check_in", ObservedAt: "2026-01-05T07:00:00Z", ActivityAttempt: NoOpportunity}},
		{Observation: Observation{Provenance: Routine, Kind: "check_in", ObservedAt: "2026-01-05T07:05:00Z", ActivityAttempt: NoAttempt}},
		{Observation: Observation{Kind: "check_in", Scores: map[string]int{"pleasure": 4, "energy": 5}, ObservedAt: "2026-01-05T08:00:00Z"}},
		{Observation: Observation{Provenance: Spontaneous, Kind: "sleepiness", ObservedAt: "2026-01-05T09:00:00Z"}},
	}
	days[0].addEntries(entries, coverage)
	if len(days[0].values) != 0 || coverage["unknown"] != 1 || coverage["no_attempt"] != 1 || coverage["no_opportunity"] != 1 || coverage["spontaneous_sleepiness"] != 1 || coverage["routine"] != 1 {
		t.Fatal(days, coverage)
	}
	entries = []Entry{
		{Observation: Observation{Provenance: Spontaneous, Kind: "meal", ObservedAt: "2026-01-06T08:00:00+01:00"}},
		{Observation: Observation{Provenance: Routine, Kind: "check_in", ObservedAt: "2026-01-06T10:00:00+01:00", Scores: map[string]int{"sleepiness": 4, "energy": 3}}},
		{Observation: Observation{Provenance: Routine, Kind: "check_in", ObservedAt: "2026-01-06T10:05:00+01:00", Scores: map[string]int{"energy": 5}}},
	}
	days[1].addEntries(entries, coverage)
	deriveComparisons(days)
	if days[1].values["post_meal"].value != 4 || days[1].values["energy"].value != 3 || !days[1].arms["clock"] {
		t.Fatal(days)
	}
}

func TestComparisonSleepBaseline(t *testing.T) {
	days := comparisonFixture(12)
	for i := range days {
		d := TimelineDay{}
		for j, v := range []float64{480, 300} {
			d.addReading(measurements.Reading{Source: measurements.Source{SourceID: "watch", Priority: j}, Sample: measurements.Sample{Metric: "sleep", Definition: "total", Unit: "min", Value: v}}, "source")
		}
		days[i].applyTimeline(&d)
	}
	days[7].values["sleep"] = dayValue{420, "daily"}
	days[7].arms["engagement"] = true
	days[8].values["sleep"] = dayValue{100, "daily"}
	deriveComparisons(days)
	if _, ok := days[6].arms["short_sleep"]; ok || !days[7].arms["short_sleep"] || !days[7].arms["combined"] {
		t.Fatal(days)
	}
}

type syntheticContrast struct{}

type syntheticTx struct{ pgx.Tx }

func (syntheticTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, pgx.ErrTxClosed
}

func (syntheticContrast) Questions() []ComparisonQuestion {
	return []ComparisonQuestion{{ID: "fixture", Title: "Fixture", Contrast: "Observed zero vs positive", Outcome: "energy", PrimaryLag: "next", Unit: "points"}}
}

func (syntheticContrast) Observations(_ context.Context, _ pgx.Tx, _ int, from, _ time.Time) ([]ComparisonObservation, error) {
	day := from.Format(time.DateOnly)
	return []ComparisonObservation{
		{day, "fixture", false},
		{day, "fixture", false},
		{from.AddDate(0, 0, 1).Format(time.DateOnly), "fixture", true},
		{from.AddDate(0, 0, 1).Format(time.DateOnly), "fixture", false},
		{day, "travel", true},
	}, nil
}

func TestComparisonAdapter(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 3)
	data := newComparisonData(start, end)
	if _, _, err := selectQuestions("all", false, []ComparisonAdapter{syntheticContrast{}, syntheticContrast{}}); err == nil {
		t.Fatal("duplicate catalog id")
	}
	_, sources, err := selectQuestions("fixture", false, []ComparisonAdapter{syntheticContrast{}})
	if err != nil {
		t.Fatal(err)
	}
	// The synthetic adapter must run without issuing database calls.
	if err := data.adapters(t.Context(), syntheticTx{}, 1, start, end, sources); err != nil {
		t.Fatal(err)
	}
	if exposed, ok := data.days[0].arms["fixture"]; !ok || exposed || len(data.days[1].arms) != 1 || data.days[0].arms["travel"] {
		t.Fatal(data.days)
	}
}

func TestComparisonFamilies(t *testing.T) {
	days := comparisonFixture(14)
	for _, i := range []int{0, 2, 4, 9} {
		days[i].values["training"] = dayValue{1, "daily"}
	}
	days[3].applyTimeline(&TimelineDay{Labels: []string{"travel"}})
	days[4].applyTimeline(&TimelineDay{AfterReturn: []int{1}})
	days[5].applyTimeline(&TimelineDay{Labels: []string{"home"}})
	high, low := 5, 1
	days[2].addEvent(Entry{Observation: Observation{Kind: "social_load", Intensity: &high}}, time.Time{})
	days[2].addEvent(Entry{Observation: Observation{Kind: "sensory_load", Intensity: &low}}, time.Time{})
	deriveComparisons(days)
	if !days[3].arms["travel"] || !days[4].arms["return"] || days[5].arms["return"] ||
		!days[6].arms["training"] || days[13].arms["variability"] || !days[2].arms["social"] || days[2].arms["sensory"] {
		t.Fatal(days)
	}
}

func TestComparisonClockOrder(t *testing.T) {
	days := comparisonFixture(3)
	for i, at := range []string{"2026-01-05T18:00:00Z", "2026-01-06T18:00:00+01:00", "2026-01-07T18:00:00+01:00"} {
		days[i].addEntries([]Entry{{Observation: Observation{ObservedAt: at, Provenance: Routine}}}, map[string]int{})
	}
	old := 0
	days[1].applyTimeline(&TimelineDay{Clocks: []measurements.GarminContext{{
		Kind: "sleep", EndedAt: time.Date(2026, 1, 6, 8, 0, 0, 0, time.UTC), EndOffset: &old, EndProvenance: "device",
	}}})
	deriveComparisons(days)
	if !days[1].arms["clock"] || days[2].arms["clock"] {
		t.Fatal("older clock shifted the change to the next day")
	}
}

func TestComparisonFocusOrder(t *testing.T) {
	days := comparisonFixture(1)
	entries := []Entry{
		{Observation: Observation{Kind: "focus", Provenance: Spontaneous, ObservedAt: "2026-01-05T07:00:00Z", EndedAt: "2026-01-05T07:30:00Z"}},
		{Observation: Observation{Kind: "check_in", Provenance: Routine, ObservedAt: "2026-01-05T08:00:00Z", Scores: map[string]int{"overload": 2}}},
		{Observation: Observation{Kind: "focus", Provenance: Spontaneous, ObservedAt: "2026-01-05T14:00:00Z", EndedAt: "2026-01-05T17:00:00Z"}},
		{Observation: Observation{Kind: "check_in", Provenance: Routine, ObservedAt: "2026-01-05T15:00:00Z", Scores: map[string]int{"overload": 3}}},
	}
	days[0].addEntries(entries, map[string]int{})
	q := ComparisonResult{ComparisonQuestion: ComparisonQuestion{ID: "focus", Outcome: "overload"}, Lag: "same"}
	if _, ok := followUp(days, 0, q); ok {
		t.Fatal("pre-session score counted")
	}
	days[0].addEntries([]Entry{{Observation: Observation{Kind: "check_in", Provenance: Routine, ObservedAt: "2026-01-05T18:00:00Z", Scores: map[string]int{"overload": 5}}}}, map[string]int{})
	if w, ok := followUp(days, 0, q); !ok || w.statistic != 5 || !days[0].arms["focus"] {
		t.Fatal(w)
	}
}

func TestComparisonTrainingVariation(t *testing.T) {
	days := comparisonFixture(180)
	for i := range days {
		days[i].values["energy"] = dayValue{3, "morning"}
	}
	for i := 6; i+7 < len(days); i += 21 {
		high := (i-6)%42 == 0
		days[i].arms["variability"] = high
		if high {
			for j := 2; j <= 7; j++ {
				days[i+j].values["energy"] = dayValue{float64(1 + 4*(j%2)), "morning"}
			}
		}
	}
	q := ComparisonQuestion{ID: "variability", Outcome: "energy_sd", PrimaryLag: "2-7"}
	for _, lag := range []string{"same", "next", "2-7"} {
		r := questionResult(q, ComparisonRequest{Lag: lag})
		r.estimate(days, "")
		if lag == "2-7" {
			if r.Difference == nil || math.Abs(*r.Difference-math.Sqrt(4.8)) > 1e-8 || r.Readiness != "ready" {
				t.Fatal(r)
			}
		} else if r.Difference != nil || r.Readiness != "insufficient" {
			t.Fatal(r)
		}
	}
	short := questionResult(q, ComparisonRequest{})
	short.estimate(days[:90], "")
	if !strings.Contains(short.Next, "dłuższy okres") {
		t.Fatal(short.Next)
	}
}

func TestComparisonConflictingRunTail(t *testing.T) {
	days := comparisonFixture(6)
	for i := range days {
		days[i].arms["rest"] = true
		days[i].conflict = i != 0 && i != 3
		days[i].values["morning_rest"] = dayValue{4, "morning"}
	}
	q := ComparisonResult{ComparisonQuestion: ComparisonQuestion{ID: "rest", Outcome: "morning_rest"}, Lag: "same"}
	for _, pattern := range []string{"all", "run", "isolated"} {
		w, _ := q.collect(days, pattern)
		if pattern == "isolated" {
			if len(w) != 0 {
				t.Fatal("run classified as isolated")
			}
		} else if len(w) != 1 || w[0].index != 3 || w[0].start != 0 || w[0].end != 5 {
			t.Fatal(w)
		}
	}
}

func TestComparisonSingleEpisode(t *testing.T) {
	days := comparisonFixture(57)
	for i := range days {
		score := 2.
		if i > 28 {
			score = 3
		}
		days[i].values["energy"] = dayValue{score, "morning"}
	}
	q := ComparisonResult{Readiness: "insufficient"}
	q.beforeAfter(days, days[28].date)
	if q.ObservedDays != 28 || q.IndependentPairs != 1 || *q.Difference != 1 || q.Uncertainty != nil || q.Readiness == "ready" {
		t.Fatal(q)
	}
}
