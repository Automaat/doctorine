package measurements

import (
	"cmp"
	"context"
	"math"
	"slices"
	"time"
)

type PressureReading struct {
	Source
	GroupID       string    `json:"group_id"`
	SessionID     string    `json:"session_id"`
	ObservedAt    time.Time `json:"observed_at"`
	Timezone      string    `json:"timezone"`
	Day           string    `json:"day"`
	Systolic      float64   `json:"systolic"`
	Diastolic     float64   `json:"diastolic"`
	Pulse         *float64  `json:"pulse"`
	DeviceAverage bool      `json:"device_average"`
	Included      bool      `json:"included"`
}

type PressureSummary struct {
	Count         int      `json:"count"`
	Days          int      `json:"days"`
	PeriodDays    int      `json:"period_days"`
	MeanSystolic  *float64 `json:"mean_systolic"`
	MeanDiastolic *float64 `json:"mean_diastolic"`
}

type PressureSession struct {
	Source
	SessionID string `json:"session_id"`
	PressureSummary
}

type PressureHistory struct {
	Readings []PressureReading `json:"readings"`
	Sessions []PressureSession `json:"sessions"`
	Summary  PressureSummary   `json:"summary"`
}

func validPressureValue(v float64) bool {
	return v > 0 && v < 1000
}

func validPressureComponent(s Sample) bool {
	if !validID(s.GroupID) || s.RoomID != "" || s.EndedAt != nil || !validPressureValue(s.Value) {
		return false
	}
	if s.Quality != "measured" && s.Quality != "device_average" && s.Quality != "manual" {
		return false
	}
	switch s.Definition {
	case "systolic", "diastolic":
		return s.Unit == "mmHg"
	case "pulse":
		return s.Unit == "bpm"
	default:
		return false
	}
}

type pressureKey struct {
	source, profile, id string
}

// Pressure assembles complete pairs before applying daily source precedence.
func (s *Store) Pressure(ctx context.Context, owner int, from, to time.Time) (PressureHistory, error) {
	rows, err := s.List(ctx, owner, from, to)
	if err != nil {
		return PressureHistory{}, err
	}
	return pressureHistory(rows, int(to.Sub(from)/(24*time.Hour))+1), nil
}

func pressureHistory(rows []Reading, periodDays int) PressureHistory {
	groups := make(map[pressureKey][]Reading)
	for _, r := range rows {
		if r.Metric == "blood_pressure" {
			k := pressureKey{r.SourceID, r.Profile, r.GroupID}
			groups[k] = append(groups[k], r)
		}
	}
	h := PressureHistory{Readings: []PressureReading{}, Sessions: []PressureSession{}}
	for _, parts := range groups {
		if pair, ok := pressurePair(parts); ok {
			h.Readings = append(h.Readings, pair)
		}
	}
	slices.SortFunc(h.Readings, func(a, b PressureReading) int {
		return cmp.Or(b.ObservedAt.Compare(a.ObservedAt), compareSources(a.Source, b.Source), cmp.Compare(a.GroupID, b.GroupID))
	})
	winners := make(map[string]Source)
	for _, pair := range h.Readings {
		if old, ok := winners[pair.Day]; !pair.DeviceAverage && (!ok || compareSources(pair.Source, old) < 0) {
			winners[pair.Day] = pair.Source
		}
	}
	var total pressureTotals
	sessions := make(map[pressureKey]int)
	var totals []pressureTotals
	for i, pair := range h.Readings {
		if pair.DeviceAverage {
			continue
		}
		if pair.Source == winners[pair.Day] {
			h.Readings[i].Included = true
			total.add(pair)
		}
		if pair.SessionID == "" {
			continue
		}
		k := pressureKey{pair.SourceID, pair.Profile, pair.SessionID}
		idx, ok := sessions[k]
		if !ok {
			idx = len(h.Sessions)
			sessions[k] = idx
			h.Sessions = append(h.Sessions, PressureSession{Source: pair.Source, SessionID: pair.SessionID})
			totals = append(totals, pressureTotals{})
		}
		totals[idx].add(pair)
	}
	for i, t := range totals {
		h.Sessions[i].PressureSummary = t.summary(periodDays)
	}
	h.Summary = total.summary(periodDays)
	return h
}

func compareSources(a, b Source) int {
	return cmp.Or(cmp.Compare(a.Priority, b.Priority), cmp.Compare(a.SourceID, b.SourceID), cmp.Compare(a.Profile, b.Profile))
}

func pressurePair(parts []Reading) (PressureReading, bool) {
	first := parts[0]
	if first.ObservedAt == nil {
		return PressureReading{}, false
	}
	p := PressureReading{
		Source: first.Source, GroupID: first.GroupID, SessionID: first.SessionID,
		ObservedAt: *first.ObservedAt, Timezone: first.Timezone, Day: first.Day,
		DeviceAverage: first.Quality == "device_average",
	}
	for _, part := range parts {
		if !validPressureComponent(part.Sample) || part.ObservedAt == nil || !part.ObservedAt.Equal(p.ObservedAt) ||
			part.Timezone != p.Timezone || part.Day != p.Day || part.SessionID != p.SessionID || part.Quality != first.Quality {
			return PressureReading{}, false
		}
		switch part.Definition {
		case "systolic":
			if p.Systolic != 0 {
				return PressureReading{}, false
			}
			p.Systolic = part.Value
		case "diastolic":
			if p.Diastolic != 0 {
				return PressureReading{}, false
			}
			p.Diastolic = part.Value
		case "pulse":
			if p.Pulse != nil {
				return PressureReading{}, false
			}
			p.Pulse = &part.Value
		}
	}
	return p, p.Systolic != 0 && p.Diastolic != 0
}

type pressureTotals struct {
	days     map[string]bool
	count    int
	sys, dia float64
}

func (t *pressureTotals) add(p PressureReading) {
	if t.days == nil {
		t.days = make(map[string]bool)
	}
	t.days[p.Day] = true
	t.count++
	t.sys += p.Systolic
	t.dia += p.Diastolic
}

func (t *pressureTotals) summary(periodDays int) PressureSummary {
	summary := PressureSummary{Count: t.count, Days: len(t.days), PeriodDays: periodDays}
	if t.count > 0 {
		sys := math.Round(t.sys/float64(t.count)*10) / 10
		dia := math.Round(t.dia/float64(t.count)*10) / 10
		summary.MeanSystolic, summary.MeanDiastolic = &sys, &dia
	}
	return summary
}
