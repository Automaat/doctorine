package journal

import (
	"math"
	"slices"
	"strconv"
	"time"
)

// JournalTrend keeps outcomes with different denominators separate.
type JournalTrend struct {
	Metrics     []TrendMetric `json:"metrics"`
	Spontaneous int           `json:"spontaneous"`
	Bored       int           `json:"bored"`
	BoredKnown  int           `json:"bored_known"`
	Sleepy      int           `json:"sleepy"`
	SleepyKnown int           `json:"sleepy_known"`
	UnknownDose int           `json:"unknown_dose"`
	Racing      int           `json:"racing"`
	Impulsive   int           `json:"impulsive"`
}

type TrendMetric struct {
	ExposureMean      *float64    `json:"exposure_mean,omitempty"`
	ReferenceMean     *float64    `json:"reference_mean,omitempty"`
	ID                string      `json:"id"`
	Unit              string      `json:"unit"`
	Window            string      `json:"window"`
	Readiness         string      `json:"readiness"`
	Telegram          string      `json:"telegram,omitempty"`
	Garmin            *bool       `json:"garmin,omitempty"`
	Days              int         `json:"days"`
	Excluded          int         `json:"excluded"`
	Exposure          int         `json:"exposure"`
	Reference         int         `json:"reference"`
	ExposureObserved  int         `json:"exposure_observed"`
	ReferenceObserved int         `json:"reference_observed"`
	Difference        *float64    `json:"difference,omitempty"`
	Uncertainty       *float64    `json:"uncertainty,omitempty"`
	Pairs             []TrendPair `json:"pairs"`
}

type TrendPair struct {
	First     string  `json:"first"`
	Second    string  `json:"second"`
	Value     float64 `json:"value"`
	Reference float64 `json:"reference"`
}

type trendSample struct {
	arm      *bool
	value    *float64
	band     string
	excluded bool
}

func percent(yes bool) *float64 {
	if yes {
		return new(100.0)
	}
	return new(0.0)
}

func band(at time.Time) string { return strconv.Itoa(at.Hour() / 6) }

func (q *ComparisonResult) describeTrend(days []comparisonDay, rows []trendDay, access RatingAccess, garmin bool) {
	t := &JournalTrend{}
	q.Trend = t

	q.Next = "Sprawdź wymagane wpisy i okna czasowe"
	add := func(id, unit, window string, interviews, sleep bool) {
		m := TrendMetric{ID: id, Unit: unit, Window: window, Readiness: "insufficient", Pairs: []TrendPair{}, Days: len(days)}
		if sleep {
			m.Garmin = &garmin
		}
		if interviews {
			m.Telegram = "off"
			if access.TelegramReporting {
				m.Telegram = access.TelegramHistory
			}
		}
		if id == "difficulty" {
			m.starts(rows)
		} else {
			m.compare(days, rows)
		}
		if m.Readiness == "ready" {
			q.Readiness = "ready"
			q.Next = ""
		}
		t.Metrics = append(t.Metrics, m)
	}
	switch q.ID {
	case "topic_energy":
		add("change", "pkt", "next", true, false)
	case "short_high":
		add("high", "pp", "wake", true, true)
	case "racing_thoughts":
		add("sleep", "min", "wake", false, true)
		add("mood_change", "pkt", "evening", false, false)
		for i := range rows {
			d := &rows[i]
			if r := d.racing(); r != nil && *r && d.evening != nil {
				t.Racing++
				if slices.Contains(d.evening.Signals, "impulsivity") {
					t.Impulsive++
				}
			}
		}
	case "after_start":
		add("difficulty", "pkt", "linked", false, false)
	case "morning_reluctance":
		add("low_drive", "pp", "later", true, false)
	case "yawn_context":
		add("bored", "pp", "check", false, false)
		add("sleepy", "pp", "check", false, false)
		add("yawned", "pp", "four_hours", false, false)
		add("energy", "pkt", "four_hours", true, false)
		add("uneasy", "pp", "four_hours", false, false)
		add("next_sleep", "min", "next", false, true)
		for i := range rows {
			d := &rows[i]
			t.Spontaneous += d.spontaneous
			t.Bored += d.bored
			t.BoredKnown += d.boredKnown
			t.Sleepy += d.sleepy
			t.SleepyKnown += d.sleepyKnown
			if arm, _ := d.doseGroup(); arm == nil && len(d.caffeine) > 0 {
				t.UnknownDose++
			}
		}
	}
	if q.Readiness != "ready" {
		q.Missing = append(q.Missing, q.Next)
	}
}

func (m *TrendMetric) summarize(differences []float64) {
	if len(differences) < 4 || 2*m.ExposureObserved < m.Exposure || 2*m.ReferenceObserved < m.Reference {
		return
	}
	m.Difference = new(average(differences))
	m.Uncertainty = new(deviation(differences) / math.Sqrt(float64(len(differences))))
	m.Readiness = "ready"
}

func (m *TrendMetric) starts(rows []trendDay) {
	var differences []float64
	for i := range rows {
		d := &rows[i]
		if d.excluded {
			m.Excluded++
			continue
		}
		before, after, started, conflict := d.start()
		if conflict {
			m.Excluded++
			continue
		}
		if !started {
			continue
		}
		m.Exposure++
		m.Reference++
		if after == 0 {
			continue
		}
		m.ExposureObserved++
		m.ReferenceObserved++
		m.Pairs = append(m.Pairs, TrendPair{d.date, d.date, float64(after), float64(before)})
		differences = append(differences, float64(after-before))
	}
	if len(m.Pairs) > 0 {
		var a, b float64
		for _, p := range m.Pairs {
			a += p.Value
			b += p.Reference
		}
		m.ExposureMean, m.ReferenceMean = new(a/float64(len(m.Pairs))), new(b/float64(len(m.Pairs)))
	}
	m.summarize(differences)
}

func observedMean(group []observationWindow) *float64 {
	if len(group) == 0 {
		return nil
	}
	var sum float64
	for _, w := range group {
		sum += w.statistic
	}
	return new(sum / float64(len(group)))
}

func (m *TrendMetric) compare(days []comparisonDay, rows []trendDay) {
	var high, low []observationWindow
	values := map[string]float64{}
	for i, d := range rows {
		end := i
		if m.Window == "next" {
			end++
		}
		if d.excluded || end >= len(rows) || rows[end].excluded {
			m.Excluded++
			continue
		}
		s := sample(rows, i, m.ID)
		if s.excluded {
			m.Excluded++
			continue
		}
		if s.arm == nil {
			continue
		}
		if *s.arm {
			m.Exposure++
		} else {
			m.Reference++
		}
		if s.value == nil {
			continue
		}
		values[d.date] = *s.value
		w := observationWindow{index: i, start: i, end: end, kind: days[i].kind + "/" + days[end].kind, period: s.band, statistic: *s.value, dates: []string{rows[end].date}}
		if *s.arm {
			high = append(high, w)
		} else {
			low = append(low, w)
		}
	}
	m.ExposureObserved, m.ReferenceObserved = len(high), len(low)
	m.ExposureMean, m.ReferenceMean = observedMean(high), observedMean(low)
	var matched ComparisonResult
	differences := matched.match(days, high, low)
	for _, p := range matched.Pairs {
		m.Pairs = append(m.Pairs, TrendPair{p.Exposed, p.Reference, values[p.Exposed], values[p.Reference]})
	}
	m.summarize(differences)
}
