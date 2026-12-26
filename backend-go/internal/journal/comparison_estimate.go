package journal

import (
	"math"
	"slices"
	"strconv"
	"time"
)

type observationWindow struct {
	index     int
	start     int
	end       int
	dates     []string
	statistic float64
	period    string
	kind      string
}

func average(values []float64) float64 {
	var total float64
	for _, v := range values {
		total += v
	}
	return total / float64(len(values))
}

func deviation(values []float64) float64 {
	mean := average(values)
	var sum float64
	for _, v := range values {
		sum += (v - mean) * (v - mean)
	}
	return math.Sqrt(sum / float64(len(values)-1))
}

func followUp(days []comparisonDay, i int, q ComparisonResult) (observationWindow, bool) {
	lag := windows[q.Lag]
	w := observationWindow{index: i, start: i, end: i + lag[1], kind: days[i].kind}
	dayTypeContrast := q.ID == "weekend" || q.ID == "leave" || q.ID == "calendar_leave"
	if dayTypeContrast {
		w.kind = ""
	}
	outcome := q.Outcome
	if outcome == "energy_sd" {
		outcome = "energy"
	}
	if q.ID == "focus" && q.Lag == "same" {
		outcome = "post_focus"
	}
	var values []float64
	for j := i + lag[0]; j <= w.end; j++ {
		d := days[j]
		if d.conflict {
			return w, false
		}
		v, ok := d.values[outcome]
		if !ok || v.period == "" {
			continue
		}
		if w.period == "" {
			w.period = v.period
		}
		if v.period != w.period {
			continue
		}
		if !dayTypeContrast {
			w.kind += "/" + strconv.Itoa(j-i) + d.kind
		}
		w.dates = append(w.dates, d.date)
		values = append(values, v.value)
	}
	if len(values)*2 < lag[1]-lag[0]+1 {
		return w, false
	}
	if q.Outcome == "energy_sd" {
		if len(values) < 2 {
			return w, false
		}
		w.statistic = deviation(values)
	} else {
		w.statistic = average(values)
	}
	return w, true
}

func (q *ComparisonResult) collect(days []comparisonDay, pattern string) ([]observationWindow, []observationWindow) {
	var exposed, reference []observationWindow
	last := len(days) - windows[q.Lag][1]
	seasonal := q.ID == "season" || q.ID == "spring"
	lookback := exposureLookback(q.ID)
	for i := lookback; i < last; i++ {
		d := days[i]
		if seasonal && i%7 != 0 {
			continue
		}
		if q.ID == "training" || q.ID == "variability" {
			date, _ := time.Parse(time.DateOnly, d.date)
			if i < 6 || date.Weekday() != time.Sunday {
				continue
			}
		}
		q.EligibleDays++
		high, ok := d.arms[q.ID]
		if !ok || d.conflict {
			continue
		}
		runEnd := i
		if high {
			lastUsable := i
			for !seasonal && runEnd+1 < len(days) && days[runEnd+1].arms[q.ID] {
				runEnd++
				if !days[runEnd].conflict {
					lastUsable = runEnd
				}
			}
			if lastUsable != i {
				continue
			}
			run := runEnd > i || i > 0 && days[i-1].arms[q.ID]
			if (pattern == "run" && !run) || (pattern == "isolated" && run) {
				continue
			}
			q.ExposureDays++
		} else {
			q.ReferenceDays++
		}
		w, ok := followUp(days, i, *q)
		if !ok {
			continue
		}
		if high && !seasonal {
			w.end = max(w.end, runEnd)
			for w.start > 0 && days[w.start-1].arms[q.ID] {
				w.start--
			}
		}
		if q.ID == "training" || q.ID == "variability" {
			w.start = i - 6
		}
		// Reserve the inputs of the first rolling total, even for a run or reference.
		w.start = max(0, w.start-lookback)
		q.ObservedDays++
		if high {
			exposed = append(exposed, w)
		} else {
			reference = append(reference, w)
		}
	}
	return exposed, reference
}

func independent(w observationWindow, used []bool) bool {
	return !slices.Contains(used[w.start:w.end+1], true)
}

func occupy(w observationWindow, used []bool) {
	for i := max(0, w.start-1); i <= min(len(used)-1, w.end+1); i++ {
		used[i] = true
	}
}

func (q *ComparisonResult) match(days []comparisonDay, high, low []observationWindow) []float64 {
	used := make([]bool, len(days))
	var differences []float64
	for _, h := range high {
		if !independent(h, used) {
			continue
		}
		var closest observationWindow
		distance := len(days)
		for _, l := range low {
			if h.period != l.period || h.kind != l.kind || !independent(l, used) ||
				(l.end+1 >= h.start && h.end+1 >= l.start) {
				continue
			}
			gap := max(l.index-h.index, h.index-l.index)
			if gap < distance {
				distance = gap
				closest = l
			}
		}
		if distance == len(days) {
			continue
		}
		l := closest
		occupy(h, used)
		occupy(l, used)
		q.Pairs = append(q.Pairs, ComparisonPair{days[h.index].date, days[l.index].date, h.dates, l.dates})
		differences = append(differences, h.statistic-l.statistic)
	}
	return differences
}

func nextObservation(id string) string {
	switch id {
	case "short_sleep", "combined":
		return "Potrzebne są co najmniej 7 nocy odniesienia i kolejny pomiar snu"
	case "engagement":
		return "Zapisz początek i koniec okresu pochłonięcia"
	case "travel", "return":
		return "Oznacz pobyt w domu i potwierdzoną podróż z datą powrotu"
	case "training", "variability":
		return "Potrzebne są zapisane treningi z pełnych tygodni"
	case "social":
		return "Oceń natężenie obciążenia społecznego"
	case "sensory":
		return "Oceń natężenie obciążenia sensorycznego"
	case "rest", "private_sleep":
		return "Potrzebny jest pomiar długości snu"
	case "clock":
		return "Potrzebne są datowane przesunięcia czasu UTC i HRV o tej samej definicji"
	case "strength":
		return "Potrzebne są treningi ze znanym rodzajem"
	case "meal":
		return "Zapisz posiłek i rutynową senność do 2 godzin później, potrzebny jest też pomiar kroków"
	case "focus":
		return "Zapisz początek i koniec sesji skupienia"
	case "initiation":
		return "Oceń trudność rozpoczęcia i przyjemność przy tej samej próbie"
	case "leave":
		return "Oznacz dni wolne w historii"
	case "weekend", "season", "spring":
		return "Sprawdź zakres dat i typy dni"
	case "private_mood":
		return "Oceń nastrój przy rutynowym wpisie"
	case "private_activity":
		return "Potrzebne są dzienne pomiary kroków"
	case "thyroid":
		return "Potrzebne są kolejne potwierdzone wyniki w tej samej jednostce"
	default:
		return "Sprawdź dostępność obserwacji w obu grupach"
	}
}

func (q *ComparisonResult) estimate(days []comparisonDay, pattern string) {
	high, low := q.collect(days, pattern)
	differences := q.match(days, high, low)
	q.IndependentPairs = len(differences)
	if q.ExposureDays == 0 {
		q.Missing = append(q.Missing, "Brak obserwacji w pierwszej grupie")
	}
	if q.ReferenceDays == 0 {
		q.Missing = append(q.Missing, "Brak obserwacji w grupie odniesienia")
	}
	if len(high)*2 < q.ExposureDays || len(low)*2 < q.ReferenceDays {
		q.Missing = append(q.Missing, "Wynik w co najmniej połowie okien każdej grupy")
	}
	if len(differences) < 4 {
		q.Missing = append(q.Missing, "Co najmniej 4 niezależne pary z wynikiem z podobnej pory i typu dnia")
	}
	if len(q.Missing) > 0 {
		q.Next = nextObservation(q.ID)
		if q.ExposureDays > 0 && q.ReferenceDays > 0 {
			q.Next = "Uzupełnij wynik w porównywalnych oknach"
			if len(high) == q.ExposureDays && len(low) == q.ReferenceDays {
				q.Next = "Wybierz dłuższy okres z porównywalnymi dniami"
			}
		}
		if q.Outcome == "energy_sd" && (q.Lag == "same" || q.Lag == "next") {
			q.Next = "Wybierz okno obejmujące co najmniej dwa dni"
		}
		return
	}
	mean, se := average(differences), deviation(differences)/math.Sqrt(float64(len(differences)))
	q.Difference = &mean
	q.Uncertainty = &se
	q.Readiness = "ready"
	q.Next = "Kontynuuj w porównywalnych porach"
}

// One selected event is a single episode even with many paired observation days.
func (q *ComparisonResult) beforeAfter(days []comparisonDay, date string) {
	q.Next = "Wybierz zapisaną datę z okresu raportu"
	if date == "" {
		q.Missing = append(q.Missing, q.Next)
		return
	}
	var differences []float64
	for i, d := range days {
		if d.date != date {
			continue
		}
		for j := 1; j <= 28 && i+j < len(days); j++ {
			// Match weekdays in mirrored weeks, nearest week first.
			previous := i - 7*((j-1)/7+1) + (j % 7)
			if previous < 0 {
				continue
			}
			after, before := days[i+j], days[previous]
			q.EligibleDays++
			a, ok := after.values["energy"]
			b, found := before.values["energy"]
			if !ok || !found || after.conflict || before.conflict || a.period == "" || a.period != b.period || after.kind != before.kind {
				continue
			}
			q.ObservedDays++
			differences = append(differences, a.value-b.value)
			q.Pairs = append(q.Pairs, ComparisonPair{after.date, before.date, []string{after.date}, []string{before.date}})
		}
	}
	if len(differences) >= 4 {
		mean := average(differences)
		q.Difference = &mean
		q.IndependentPairs = 1
	}
	q.Next = "Jedno zdarzenie · tylko opis, za mało danych do oszacowania niepewności"
	q.Missing = append(q.Missing, q.Next)
}
