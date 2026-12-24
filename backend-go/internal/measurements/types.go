package measurements

import (
	"errors"
	"math"
	"strings"
	"time"
	_ "time/tzdata"
)

var (
	ErrInvalid  = errors.New("invalid measurement batch")
	ErrConflict = errors.New("conflicting sample revision")
)

// Source identifies one configured connection and provider profile. Lower priority wins.
type Source struct {
	SourceID string `json:"source_id"`
	Profile  string `json:"profile"`
	Priority int    `json:"priority"`
}

// Sample keeps a stable SampleID across corrections, unique across metrics
// in one profile. GroupID links related readings, such as a blood pressure pair.
type Sample struct {
	SampleID          string     `json:"sample_id"`
	Revision          int64      `json:"revision"`
	Metric            string     `json:"metric"`
	Definition        string     `json:"definition"`
	Unit              string     `json:"unit"`
	Value             float64    `json:"value"`
	ObservedAt        *time.Time `json:"observed_at"`
	EndedAt           *time.Time `json:"ended_at,omitempty"`
	Timezone          string     `json:"timezone,omitempty"`
	Quality           string     `json:"quality"`
	RoomID            string     `json:"room_id,omitempty"`
	GroupID           string     `json:"group_id,omitempty"`
	SessionID         string     `json:"session_id,omitempty"`
	HealthKitClientID *int       `json:"-"`
}

type Reading struct {
	Source
	Sample
	Day              string  `json:"day"`
	ActivityCategory *string `json:"activity_category,omitempty"`
}

type Report struct {
	Metric    string    `json:"metric"`
	State     string    `json:"state"`
	CheckedAt time.Time `json:"checked_at"`
}

type Health struct {
	Source
	Report
	LastSuccess *time.Time `json:"last_success"`
	LagSeconds  *int64     `json:"lag_seconds"`
}

func validID(s string) bool {
	return s != "" && len(s) <= 256 && strings.TrimSpace(s) == s
}

func (s Sample) localDay() (string, error) {
	if !validID(s.SampleID) || s.Revision <= 0 || !validID(s.Metric) || !validID(s.Definition) ||
		!validID(s.Unit) || !validID(s.Quality) || math.IsNaN(s.Value) || math.IsInf(s.Value, 0) ||
		s.ObservedAt == nil || s.ObservedAt.IsZero() || !validID(s.Timezone) || s.Timezone == "Local" ||
		(s.RoomID != "" && !validID(s.RoomID)) || (s.GroupID != "" && !validID(s.GroupID)) ||
		(s.SessionID != "" && !validID(s.SessionID)) {
		return "", ErrInvalid
	}
	loc, err := time.LoadLocation(s.Timezone)
	if err != nil || (s.EndedAt != nil && s.EndedAt.UnixMicro() <= s.ObservedAt.UnixMicro()) {
		return "", ErrInvalid
	}
	at := s.ObservedAt
	switch s.Metric {
	case "weight", "steps", "hrv", "session":
		if s.RoomID != "" {
			return "", ErrInvalid
		}
	}
	switch s.Metric {
	case "blood_pressure":
		if !validPressureComponent(s) || s.Quality == "manual" {
			return "", ErrInvalid
		}
	case "steps":
		if s.Definition != "daily_total" || s.Unit != "count" || s.Value < 0 || math.Trunc(s.Value) != s.Value {
			return "", ErrInvalid
		}
	case "weight":
		if s.Definition != "body_mass" || s.Unit != "kg" || s.Value <= 0 || s.Value >= 1000 {
			return "", ErrInvalid
		}
	case "session":
		if s.EndedAt == nil {
			return "", ErrInvalid
		}
	case "sleep", "sleep_score", "sleep_awake", "sleep_awakenings", "sleep_heart_rate", "sleep_respiration", "sleep_stress":
		if s.EndedAt == nil || s.RoomID != "" {
			return "", ErrInvalid
		}
		at = s.EndedAt
	case "co2":
		if s.RoomID == "" || s.Unit != "ppm" {
			return "", ErrInvalid
		}
	}
	return at.In(loc).Format(time.DateOnly), nil
}
