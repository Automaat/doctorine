package homeassistant

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var trackerID = regexp.MustCompile(`^(person|device_tracker)\.[a-z0-9_]{1,200}$`)

func contextEntities(raw string, seen map[string]bool) (map[string]string, error) {
	// Decode keys individually so duplicate purposes cannot silently replace a selection.
	if !json.Valid([]byte(raw)) {
		return nil, errConfig
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, errConfig
	}
	entities := map[string]string{}
	for decoder.More() {
		key, err := decoder.Token()
		purpose, ok := key.(string)
		var entity string
		if err != nil || !ok || entities[purpose] != "" || decoder.Decode(&entity) != nil || seen[entity] {
			return nil, errConfig
		}
		switch purpose {
		case "presence":
			if !trackerID.MatchString(entity) {
				return nil, errConfig
			}
		case "temperature", "humidity", "light":
			if !entityID.MatchString(entity) {
				return nil, errConfig
			}
		default:
			return nil, errConfig
		}
		entities[purpose] = entity
		seen[entity] = true
	}
	if len(entities) == 0 {
		return nil, errConfig
	}
	return entities, nil
}

type contextPoint struct {
	At       time.Time
	Presence string
	Value    *float64
}

func normalize(purpose string, s state) contextPoint {
	p := contextPoint{At: s.Updated}
	if purpose == "presence" {
		switch s.State {
		case "home":
			p.Presence = "home"
		case "not_home":
			p.Presence = "away"
		default:
			p.Presence = "unknown"
		}
		return p
	}
	v, err := strconv.ParseFloat(s.State, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return p
	}
	unit, class := s.Attributes.Unit, s.Attributes.Class
	switch purpose {
	case "temperature":
		if unit == "°F" {
			v = (v - 32) * 5 / 9
		} else if unit != "°C" {
			return p
		}
		if (class != "" && class != "temperature") || v < -273.15 || v > 1e6 {
			return p
		}
	case "humidity":
		if unit != "%" || (class != "" && class != "humidity") || v < 0 || v > 100 {
			return p
		}
	case "light":
		if (unit != "lx" && unit != "lux") || (class != "" && class != "illuminance") || v < 0 || v > 1e9 {
			return p
		}
	default:
		return p
	}
	p.Value = &v
	return p
}

func (p contextPoint) known() bool {
	return p.Value != nil || p.Presence == "home" || p.Presence == "away"
}

func contextPoints(purpose string, states []state, now time.Time) ([]contextPoint, string) {
	slices.SortStableFunc(states, func(a, b state) int { return a.Updated.Compare(b.Updated) })
	points := make([]contextPoint, 0, len(states))
	for _, s := range states {
		p := normalize(purpose, s)
		if n := len(points); n > 0 && points[n-1].At.Equal(p.At) {
			points[n-1] = p
		} else {
			points = append(points, p)
		}
	}
	if n := len(points); n == 0 || !points[n-1].known() || now.Sub(points[n-1].At) > maxGap {
		return points, "missing"
	}
	return points, "ok"
}

type contextSummary struct {
	Duration    float64  `json:"duration_seconds"`
	Covered     float64  `json:"covered_seconds"`
	Gap         float64  `json:"gap_seconds"`
	Average     *float64 `json:"average"`
	Home        float64  `json:"home_seconds"`
	Away        float64  `json:"away_seconds"`
	Transitions int      `json:"transitions"`
}

func summarizeContext(points []contextPoint, start, end time.Time) contextSummary {
	duration := max(0, end.Sub(start))
	summary := contextSummary{Duration: duration.Seconds()}
	var covered time.Duration
	var weighted float64
	for i := 1; i < len(points); i++ {
		p, q := points[i-1], points[i]
		if !p.known() || !q.known() || q.At.Sub(p.At) > maxGap {
			continue
		}
		if p.Presence != q.Presence && !q.At.Before(start) && q.At.Before(end) {
			summary.Transitions++
		}
		left, right := p.At, q.At
		if left.Before(start) {
			left = start
		}
		if right.After(end) {
			right = end
		}
		if !right.After(left) {
			continue
		}
		span := right.Sub(left)
		covered += span
		seconds := span.Seconds()
		switch p.Presence {
		case "home":
			summary.Home += seconds
		case "away":
			summary.Away += seconds
		default:
			weighted += *p.Value * seconds
		}
	}
	summary.Covered = covered.Seconds()
	summary.Gap = max(0, duration-covered).Seconds()
	if summary.Covered > 0 && summary.Home+summary.Away == 0 {
		v := weighted / summary.Covered
		summary.Average = &v
	}
	return summary
}
