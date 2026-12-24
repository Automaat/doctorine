package journal

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// SleepWindow uses the same measured interval and local wake day as the sleep outcome.
type SleepWindow struct {
	Day        string
	Start, End time.Time
}

// SleepCondition is a time-weighted mean over one measured night, without identifiers.
type SleepCondition struct {
	Day, Purpose string
	Average      float64
	Partial      bool
}

type SleepReader func(context.Context, pgx.Tx, int, []SleepWindow, []string) ([]SleepCondition, error)

type LifeCoverage struct {
	Playbacks     *int   `json:"observed_playbacks,omitempty"`
	Watching      *int   `json:"observed_seconds,omitempty"`
	Source        string `json:"source"`
	Complete      int    `json:"complete"`
	Zero          int    `json:"zero"`
	Partial       int    `json:"partial"`
	Missing       int    `json:"missing"`
	Excluded      int    `json:"excluded"`
	OffsetChanges int    `json:"offset_changes"`
}

// LifeContext is copied per report. Its inputs never outlive the read-only snapshot.
type LifeContext struct {
	Home     SleepReader
	ids      []string
	days     []comparisonDay
	nights   []SleepWindow
	coverage map[string]LifeCoverage
}

var _ ComparisonAdapter = LifeContext{}

func (a LifeContext) forReport(data *comparisonData, ids []string) ComparisonAdapter {
	data.coverage = make(map[string]LifeCoverage, len(ids))
	a.ids, a.days, a.nights, a.coverage = ids, data.days, data.nights, data.coverage
	return a
}

type lifeContrast struct {
	question      ComparisonQuestion
	source, field string
	threshold     float64
}

func lifeCatalog() []lifeContrast {
	return []lifeContrast{
		{ComparisonQuestion{"work_energy", "Praca i energia", "Pomiar aktywności przez 3 dni, ≥18 vs <18 godz. łącznie", "energy", "pkt", "next", false}, "work", "active_seconds", 18 * 3600},
		{ComparisonQuestion{"work_interest", "Praca i zainteresowanie", "Pomiar aktywności przez 3 dni, ≥18 vs <18 godz. łącznie", "interest", "pkt", "next", false}, "work", "active_seconds", 18 * 3600},
		{ComparisonQuestion{"work_sleep", "Praca i krótki sen", "≥18 godz. pracy w 3 dni i sen ≥60 min poniżej własnej średniej vs <18 godz. i sen od średniej", "energy", "pkt", "next", false}, "work", "active_seconds", 18 * 3600},
		{ComparisonQuestion{"work_switches", "Zmiany aplikacji", "≥30 vs <30 zarejestrowanych zmian aplikacji", "focus", "pkt", "next", false}, "work", "switches", 30},
		{ComparisonQuestion{"work_breaks", "Przerwy w aktywności", "≥3 vs <3 zarejestrowane przerwy", "focus", "pkt", "next", false}, "work", "breaks", 3},
		{ComparisonQuestion{"calendar_busy", "Zajętość w kalendarzu", "≥4 vs <4 godz. zajętego czasu", "morning_rest", "pkt", "next", false}, "calendar", "busy_seconds", 4 * 3600},
		{ComparisonQuestion{"calendar_leave", "Wolne w kalendarzu", "Oznaczone wolne vs oznaczony dzień roboczy", "morning_rest", "pkt", "next", false}, "calendar", "leave", 1},
		{ComparisonQuestion{"reading_regularity", "Regularność czytania", "≥4 vs <4 dni z odnotowanym czytaniem w 7 dniach", "energy", "pkt", "next", false}, "reading", "reading_seconds", 4},
		{ComparisonQuestion{"nutrition_energy", "Energia z zapisanych posiłków", "≥1500 vs <1500 zapisanych kcal", "energy", "pkt", "next", false}, "nutrition", "energy_kcal", 1500},
		{ComparisonQuestion{"monitor_pressure", "Ciśnienie skurczowe z pomiarów", "Średnia dzienna ≥120 vs <120 mmHg", "energy", "pkt", "next", false}, "pressure", "systolic_mmhg", 120},
		{ComparisonQuestion{"monitor_pulse", "Tętno z pomiarów", "Średnia dzienna ≥70 vs <70 uderzeń/min", "energy", "pkt", "next", false}, "pressure", "pulse_bpm", 70},
		{ComparisonQuestion{"movie_playbacks", "Zaobserwowane odtworzenia", "≥2 vs <2 zaobserwowane odtworzenia", "energy", "pkt", "next", false}, "movies", "movies", 2},
		{ComparisonQuestion{"reading_time", "Czytanie", "≥30 vs <30 min czytania", "energy", "pkt", "next", false}, "reading", "reading_seconds", 1800},
		{ComparisonQuestion{"music_time", "Muzyka", "≥30 vs <30 min słuchania", "energy", "pkt", "next", false}, "music", "listening_seconds", 1800},
		{ComparisonQuestion{"movie_time", "Oglądanie filmów", "≥60 vs <60 min oglądania, bez liczenia filmów", "energy", "pkt", "next", false}, "movies", "watching_seconds", 3600},
		{ComparisonQuestion{"photo_time", "Fotografia · pomiar", "≥30 vs <30 min zarejestrowanej aktywności", "energy", "pkt", "next", false}, "photography", "observed_seconds", 1800},
		{ComparisonQuestion{"photo_inferred", "Fotografia · oszacowanie", "≥30 vs <30 min szacowanej aktywności", "energy", "pkt", "next", false}, "photography", "inferred_seconds", 1800},
		{ComparisonQuestion{"home_temperature", "Temperatura w domu podczas snu", "Średnia w czasie snu ≥21 vs <21 °C", "sleep", "min", "same", false}, "temperature", "temperature", 21},
		{ComparisonQuestion{"home_humidity", "Wilgotność w domu podczas snu", "Średnia w czasie snu ≥50 vs <50%", "sleep", "min", "same", false}, "humidity", "humidity", 50},
		{ComparisonQuestion{"home_light", "Światło w domu podczas snu", "Średnia w czasie snu ≥10 vs <10 lx", "sleep", "min", "same", false}, "light", "light", 10},
		{ComparisonQuestion{"outdoor_temperature", "Temperatura na zewnątrz", "Średnia dobowa ≥20 vs <20 °C", "sleep", "min", "next", false}, "weather", "temperature_2m", 20},
		{ComparisonQuestion{"outdoor_air", "Powietrze na zewnątrz", "Średnie dobowe PM2,5 ≥15 vs <15 μg/m³", "sleep", "min", "next", false}, "air", "pm2_5", 15},
	}
}

func (a LifeContext) Questions() []ComparisonQuestion {
	var questions []ComparisonQuestion
	for _, c := range lifeCatalog() {
		questions = append(questions, c.question)
	}
	return questions
}

func exposureLookback(id string) int {
	switch id {
	case "reading_regularity":
		return 6
	case "work_energy", "work_interest", "work_sleep":
		return 2
	default:
		return 0
	}
}

type lifeValue struct {
	number   float64
	partial  bool
	excluded bool
	offset   *int
}

type lifeSeries map[string]lifeValue

func (c lifeContrast) classify(days []comparisonDay, series lifeSeries) ([]ComparisonObservation, LifeCoverage) {
	id := c.question.ID
	coverage := LifeCoverage{Source: c.source}
	var result []ComparisonObservation
	for i, d := range days {
		v, ok := series[d.date]
		if !ok {
			coverage.Missing++
			continue
		}
		if v.partial {
			coverage.Partial++
			if !c.recordedOnly() {
				continue
			}
		} else {
			coverage.Complete++
			if v.number == 0 {
				coverage.Zero++
			}
		}
		if !v.partial && i > 0 && v.offset != nil {
			prev := series[days[i-1].date]
			if prev.offset != nil && !prev.partial && *prev.offset != *v.offset {
				coverage.OffsetChanges++
			}
		}
		if exposed, known := c.arm(days, series, i); known {
			result = append(result, ComparisonObservation{Day: d.date, Question: id, Exposed: exposed})
		} else if !v.partial {
			coverage.Excluded++
		}
	}
	return result, coverage
}

// These questions concern records themselves, never an inferred full-day total.
func (c lifeContrast) recordedOnly() bool {
	switch c.question.ID {
	case "reading_regularity", "movie_playbacks", "nutrition_energy":
		return true
	}
	return false
}

func (c lifeContrast) arm(days []comparisonDay, series lifeSeries, i int) (bool, bool) {
	start := i - exposureLookback(c.question.ID)
	if start < 0 {
		return false, false
	}
	if c.question.ID == "reading_regularity" {
		return c.recordedReading(days[start:i+1], series)
	}
	var total float64
	for j, d := range days[start : i+1] {
		v, ok := series[d.date]
		if !ok || (v.partial && !c.recordedOnly()) || v.excluded || d.conflict {
			return false, false
		}
		// Totals alone cannot establish disjoint activity across a clock shift.
		if j > 0 {
			previous := series[days[start+j-1].date]
			if previous.offset != nil && v.offset != nil && *previous.offset != *v.offset {
				return false, false
			}
		}
		total += v.number
	}
	exposed := total >= c.threshold
	if c.question.ID == "work_sleep" {
		short, known := days[i].arms["short_sleep"]
		if !known || short != exposed {
			return false, false
		}
	}
	return exposed, true
}

// Timer exports omit silent days. Compare lower bounds only between recorded endpoints.
func (c lifeContrast) recordedReading(window []comparisonDay, series lifeSeries) (bool, bool) {
	var offset *int
	count := 0
	for i, d := range window {
		v, ok := series[d.date]
		if d.conflict || v.excluded || (!ok && (i == 0 || i == len(window)-1)) {
			return false, false
		}
		if !ok {
			continue
		}
		if v.offset != nil {
			if offset != nil && *offset != *v.offset {
				return false, false
			}
			offset = v.offset
		}
		if v.number > 0 {
			count++
		}
	}
	return float64(count) >= c.threshold, true
}

func (a LifeContext) Observations(ctx context.Context, tx pgx.Tx, owner int, from, to time.Time) ([]ComparisonObservation, error) {
	var selected []lifeContrast
	for _, c := range lifeCatalog() {
		if slices.Contains(a.ids, c.question.ID) {
			selected = append(selected, c)
		}
	}
	values, err := a.load(ctx, tx, owner, from, to, selected)
	if err != nil {
		return nil, err
	}
	var observations []ComparisonObservation
	for _, c := range selected {
		rows, coverage := c.classify(a.days, values[c.field])
		if c.source == "movies" {
			coverage.Playbacks = values["movies"].observedTotal()
			coverage.Watching = values["watching_seconds"].observedTotal()
		}
		a.coverage[c.question.ID] = coverage
		observations = append(observations, rows...)
	}
	return observations, nil
}
