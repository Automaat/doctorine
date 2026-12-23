package healthexport

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/httputil"
	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

const (
	maxPoints  = 1000
	dateLayout = "2006-01-02 15:04:05 -0700"
)

var (
	errShape = errors.New("unsupported Health Auto Export JSON or invalid metric data")
	errScope = errors.New("metric outside selected scope")
	errMode  = errors.New("use daily summaries for totals and individual readings for weight and pressure")
)

type metric struct {
	Name  string            `json:"name"`
	Units string            `json:"units"`
	Data  []json.RawMessage `json:"data"`
}

type export struct {
	Data struct {
		Metrics  []metric          `json:"metrics"`
		Workouts []json.RawMessage `json:"workouts"`
	} `json:"data"`
}

type specification struct {
	metric, definition, unit string
	daily                    bool
}

var supported = map[string]specification{
	"weight_body_mass":    {"weight", "body_mass", "kg", false},
	"blood_pressure":      {"blood_pressure", "", "mmHg", false},
	"step_count":          {"steps", "daily_total", "count", true},
	"active_energy":       {"active_energy", "daily_total", "kcal", true},
	"apple_exercise_time": {"activity", "exercise", "min", true},
	"sleep_analysis":      {"sleep", "total", "min", true},
}

type record struct {
	Date   string `json:"date"`
	Source string `json:"source"`
	Start  string `json:"start"`
	End    string `json:"end"`
}

type quantity struct {
	record
	Qty *float64 `json:"qty"`
}

type pressure struct {
	record
	Systolic  float64 `json:"systolic"`
	Diastolic float64 `json:"diastolic"`
}

type sleep struct {
	Date       string  `json:"date"`
	Source     string  `json:"source"`
	Start      string  `json:"sleepStart"`
	End        string  `json:"sleepEnd"`
	Total      float64 `json:"totalSleep"`
	InBedStart string  `json:"inBedStart"`
	InBedEnd   string  `json:"inBedEnd"`
	InBed      float64 `json:"inBed"`
	Awake      float64 `json:"awake"`
	Asleep     float64 `json:"asleep"`
	Core       float64 `json:"core"`
	Deep       float64 `json:"deep"`
	REM        float64 `json:"rem"`
}

type parser struct {
	loc   *time.Location
	now   time.Time
	daily bool
}

func decode(raw []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(v)
}

func (p parser) parse(raw []byte, allowed []string) ([]measurements.Sample, []measurements.Report, error) {
	var payload export
	if !httputil.ValidUploadJSON(raw) || decode(raw, &payload) != nil || len(payload.Data.Workouts) != 0 ||
		len(payload.Data.Metrics) == 0 || len(payload.Data.Metrics) > len(supported) {
		return nil, nil, errShape
	}
	var samples []measurements.Sample
	var reports []measurements.Report
	seen := make(map[string]bool)
	count := 0
	for _, m := range payload.Data.Metrics {
		spec, ok := supported[m.Name]
		count += len(m.Data)
		if !ok || seen[m.Name] || m.Data == nil || count > maxPoints || !spec.accepts(m.Units) {
			return nil, nil, errShape
		}
		if !slices.Contains(allowed, m.Name) {
			return nil, nil, errScope
		}
		if spec.daily != p.daily {
			return nil, nil, errMode
		}
		seen[m.Name] = true
		state := "missing"
		for _, point := range m.Data {
			parts, err := p.read(spec, m.Units, point)
			if err != nil {
				return nil, nil, err
			}
			for _, sample := range parts {
				if seen[sample.SampleID] {
					// Daily IDs identify a date. Individual IDs fingerprint the entire reading.
					if spec.daily {
						return nil, nil, errShape
					}
					continue
				}
				seen[sample.SampleID] = true
				samples = append(samples, sample)
			}
			state = "ok"
		}
		reports = append(reports, measurements.Report{Metric: spec.metric, State: state, CheckedAt: p.now})
	}
	return samples, reports, nil
}

func (s specification) accepts(unit string) bool {
	switch s.metric {
	case "sleep":
		return unit == "hr"
	case "weight":
		return unit == "kg" || unit == "lb"
	case "active_energy":
		return unit == "kcal" || unit == "kJ"
	default:
		return unit == s.unit
	}
}

func (p parser) instant(value string) (time.Time, bool) {
	at, err := time.Parse(dateLayout, value)
	local := at.In(p.loc)
	return local, err == nil && local.Format(dateLayout) == value && !at.After(p.now) && local.Year() >= 1900
}

func (p parser) day(value string) (time.Time, time.Duration, bool) {
	at, ok := p.instant(value)
	if !ok || at.Add(-time.Second).Day() == at.Day() {
		return at, 0, false
	}
	// A clock change can skip midnight. Walk offset changes up to the
	// first instant outside the date instead of normalizing a missing time.
	end := at
	for end.Day() == at.Day() {
		h, m, s := end.Clock()
		midnight := end.Add(time.Duration(86400-h*3600-m*60-s) * time.Second)
		_, transition := end.ZoneBounds()
		if transition.After(end) && transition.Before(midnight) {
			end = transition
		} else {
			end = midnight
		}
	}
	return at, end.Sub(at), !end.After(p.now)
}

func (p parser) point(r record) (time.Time, bool) {
	at, ok := p.instant(r.Date)
	return at, ok && (r.Start == "" && r.End == "" || r.Start == r.Date && r.End == r.Date)
}

// Health Auto Export has no stable sample UUID. Fingerprint the complete
// individual reading, independent of array order, batch boundaries and token.
func (r record) fingerprint(values ...float64) string {
	return fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q/%q/%v", r.Source, r.Date, values)))
}

func (p parser) read(spec specification, unit string, raw []byte) ([]measurements.Sample, error) {
	s := measurements.Sample{Revision: 1, Metric: spec.metric, Definition: spec.definition, Unit: spec.unit, Timezone: p.loc.String(), Quality: "measured"}
	if s.Metric == "blood_pressure" {
		return p.pressure(s, raw)
	}
	if s.Metric == "sleep" {
		return p.sleep(s, raw)
	}
	var q quantity
	if decode(raw, &q) != nil || q.Qty == nil || *q.Qty < 0 {
		return nil, errShape
	}
	s.Value = *q.Qty
	if !spec.daily {
		at, ok := p.point(q.record)
		if unit == "lb" {
			s.Value *= 0.45359237
		}
		if !ok || s.Value <= 0 || s.Value >= 1000 {
			return nil, errShape
		}
		s.ObservedAt = &at
		s.SampleID = "weight:" + q.fingerprint(s.Value)
	} else {
		at, duration, ok := p.day(q.Date)
		if !ok || q.Start != "" || q.End != "" {
			return nil, errShape
		}
		if unit == "kJ" {
			s.Value /= 4.184
		}
		if s.Metric == "steps" && (math.Trunc(s.Value) != s.Value || s.Value > 1e6) ||
			s.Metric == "activity" && s.Value > duration.Minutes() ||
			s.Metric == "active_energy" && s.Value > 1e5 {
			return nil, errShape
		}
		s.ObservedAt = &at
		s.SampleID = s.Metric + ":" + at.Format(time.DateOnly)
		s.Quality = "daily_total"
	}
	return []measurements.Sample{s}, nil
}

func (p parser) pressure(s measurements.Sample, raw []byte) ([]measurements.Sample, error) {
	var pair pressure
	if decode(raw, &pair) != nil || pair.Diastolic <= 0 || pair.Systolic <= pair.Diastolic || pair.Systolic >= 1000 {
		return nil, errShape
	}
	at, ok := p.point(pair.record)
	if !ok {
		return nil, errShape
	}
	s.ObservedAt = &at
	s.GroupID = pair.fingerprint(pair.Systolic, pair.Diastolic)
	s.SampleID, s.Definition, s.Value = s.GroupID+":systolic", "systolic", pair.Systolic
	d := s
	d.SampleID, d.Definition, d.Value = s.GroupID+":diastolic", "diastolic", pair.Diastolic
	return []measurements.Sample{s, d}, nil
}

func (p parser) sleep(s measurements.Sample, raw []byte) ([]measurements.Sample, error) {
	var night sleep
	if decode(raw, &night) != nil {
		return nil, errShape
	}
	day, _, ok := p.day(night.Date)
	start, startOK := p.instant(night.Start)
	end, endOK := p.instant(night.End)
	if !ok || !startOK || !endOK || day.Format(time.DateOnly) != end.Format(time.DateOnly) ||
		night.Total <= 0 || night.Total > 25 || night.Total > end.Sub(start).Hours()+1.0/3600 ||
		end.Sub(start) > 25*time.Hour || min(night.Awake, night.Asleep, night.Core, night.Deep, night.REM, night.InBed) < 0 {
		return nil, errShape
	}
	if night.InBedStart != "" || night.InBedEnd != "" {
		a, aOK := p.instant(night.InBedStart)
		b, bOK := p.instant(night.InBedEnd)
		if !aOK || !bOK || !b.After(a) {
			return nil, errShape
		}
	}
	s.SampleID = "sleep:" + day.Format(time.DateOnly)
	s.ObservedAt, s.EndedAt, s.Value, s.Quality = &start, &end, night.Total*60, "daily_total"
	return []measurements.Sample{s}, nil
}
