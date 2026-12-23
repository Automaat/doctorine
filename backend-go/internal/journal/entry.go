package journal

import (
	"regexp"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode"
	"unicode/utf8"
)

type Entry struct {
	Source    string `json:"source"`
	ClientID  string `json:"client_id"`
	Revision  int32  `json:"revision"`
	Withdrawn bool   `json:"withdrawn,omitempty"`
	Observation
}

type Observation struct {
	Kind       string         `json:"kind,omitempty"`
	ObservedAt string         `json:"observed_at,omitempty"`
	EndedAt    string         `json:"ended_at,omitempty"`
	Timezone   string         `json:"timezone,omitempty"`
	Day        string         `json:"day,omitempty"`
	Scores     map[string]int `json:"scores,omitempty"`
	Activity   string         `json:"activity,omitempty"`
	Intensity  *int           `json:"intensity,omitempty"`
	Recovery   *int           `json:"recovery,omitempty"`
	Amount     *float64       `json:"amount,omitempty"`
	Unit       string         `json:"unit,omitempty"`
	Context    string         `json:"context,omitempty"`
	Confirmed  bool           `json:"confirmed,omitempty"`
}

var (
	clientID  = regexp.MustCompile(`^[a-zA-Z0-9._:-]{1,100}$`)
	timestamp = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,6})?(Z|[+-](0[0-9]|1[0-4]):[0-5][0-9])$`)
)

func instant(value, zone string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, value)
	if err != nil || !timestamp.MatchString(value) || t.Year() == 0 || strings.HasSuffix(value, "-00:00") {
		return time.Time{}, false
	}
	_, offset := t.Zone()
	if offset < -14*3600 || offset > 14*3600 {
		return time.Time{}, false
	}
	if zone != "" {
		if zone == "Local" || len(zone) > 100 || strings.ContainsRune(zone, 0) {
			return time.Time{}, false
		}
		loc, err := time.LoadLocation(zone)
		if err != nil {
			return time.Time{}, false
		}
		_, want := t.In(loc).Zone()
		if want != offset {
			return time.Time{}, false
		}
	}
	return t, true
}

func validScale(n *int) bool { return n == nil || *n >= 1 && *n <= 5 }

func (o *Observation) validValues() bool {
	if o.Kind == "context" {
		if o.Activity != "" || o.Amount != nil || o.Unit != "" || o.Intensity != nil ||
			o.Recovery != nil || len(o.Scores) != 0 || o.Timezone != "" {
			return false
		}
		switch o.Context {
		case "workday", "weekend", "leave", "home", "away":
			return !o.Confirmed
		case "travel":
			return o.Confirmed
		default:
			return false
		}
	}
	if o.Context != "" || o.Confirmed {
		return false
	}
	if !validScale(o.Intensity) || !validScale(o.Recovery) || utf8.RuneCountInString(o.Activity) > 120 ||
		strings.TrimSpace(o.Activity) != o.Activity || strings.IndexFunc(o.Activity, unicode.IsControl) >= 0 {
		return false
	}
	if o.Amount == nil && o.Unit != "" || o.Amount != nil && (*o.Amount <= 0 || *o.Amount > 100000) {
		return false
	}
	if o.Kind == "check_in" {
		for key, v := range o.Scores {
			switch key {
			case "morning_rest", "energy", "mood", "sleepiness", "interest", "focus", "initiation_difficulty", "pleasure", "overload", "day_rating", "libido":
				if !validScale(&v) {
					return false
				}
			default:
				return false
			}
		}
		return len(o.Scores) > 0 && o.Activity == "" && o.Intensity == nil && o.Recovery == nil && o.Amount == nil && o.EndedAt == ""
	}
	if len(o.Scores) > 0 {
		return false
	}
	switch o.Kind {
	case "nap", "energy", "focus", "symptom", "sensory_load", "hobby", "supplement_missed":
		return o.Amount == nil
	case "caffeine":
		return o.Amount == nil || o.Unit == "mg" || o.Unit == "ml"
	case "supplement":
		return o.Amount == nil || o.Unit == "dose" || o.Unit == "mg"
	case "meal":
		return o.Amount == nil || o.Unit == "g" || o.Unit == "kcal"
	default:
		return false
	}
}

func (o *Observation) validate() bool {
	start, ok := instant(o.ObservedAt, o.Timezone)
	if !ok || !o.validValues() {
		return false
	}
	if o.EndedAt != "" {
		end, ok := instant(o.EndedAt, o.Timezone)
		if !ok || !end.After(start) || (o.Kind != "context" && end.Sub(start) > 24*time.Hour) {
			return false
		}
	}
	day := start.Format(time.DateOnly)
	if o.Day != "" && o.Day != day {
		return false
	}
	o.Day = day
	return true
}
