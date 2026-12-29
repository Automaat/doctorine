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

type (
	Provenance      string
	ActivityAttempt string
)

const (
	Routine         Provenance      = "routine"
	Spontaneous     Provenance      = "spontaneous"
	Attempted       ActivityAttempt = "attempted"
	TriedNotStarted ActivityAttempt = "tried_not_started"
	NoAttempt       ActivityAttempt = "no_attempt"
	NoOpportunity   ActivityAttempt = "no_opportunity"
)

type Observation struct {
	Morning              *Morning        `json:"morning,omitempty"`
	Evening              *Evening        `json:"evening,omitempty"`
	Kind                 string          `json:"kind,omitempty"`
	Provenance           Provenance      `json:"provenance,omitempty"`
	ActivityAttempt      ActivityAttempt `json:"activity_attempt,omitempty"`
	AfterStartDifficulty *int            `json:"after_start_difficulty,omitempty"`
	Yawned               *bool           `json:"yawned,omitempty"`
	Bored                *bool           `json:"bored,omitempty"`
	Uneasy               *bool           `json:"uneasy,omitempty"`
	SingleTopic          *bool           `json:"single_topic,omitempty"`
	ObservedAt           string          `json:"observed_at,omitempty"`
	EndedAt              string          `json:"ended_at,omitempty"`
	Timezone             string          `json:"timezone,omitempty"`
	Day                  string          `json:"day,omitempty"`
	Scores               map[string]int  `json:"scores,omitempty"`
	Activity             string          `json:"activity,omitempty"`
	Intensity            *int            `json:"intensity,omitempty"`
	Recovery             *int            `json:"recovery,omitempty"`
	Amount               *float64        `json:"amount,omitempty"`
	Unit                 string          `json:"unit,omitempty"`
	Context              string          `json:"context,omitempty"`
	Confirmed            bool            `json:"confirmed,omitempty"`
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

func (o *Observation) validCheckIn(source string) bool {
	switch o.ActivityAttempt {
	case "", Attempted, TriedNotStarted, NoAttempt, NoOpportunity:
	default:
		return false
	}
	// Older clients recorded general pleasure without an activity question.
	_, pleasure := o.Scores["pleasure"]
	_, desire := o.Scores["desire_to_act"]
	legacy := o.ActivityAttempt == "" && o.Provenance == "" && !desire
	if o.AfterStartDifficulty != nil && (o.ActivityAttempt != Attempted || !validScale(o.AfterStartDifficulty)) {
		return false
	}
	if pleasure && o.ActivityAttempt != Attempted && !legacy {
		return false
	}
	for key, v := range o.Scores {
		switch key {
		case "directed_focus", "switch_difficulty", "sensory_overload":
			if source != "telegram" || !validScale(&v) {
				return false
			}
		case "getting_up", "morning_drive", "morning_rest", "energy", "mood", "sleepiness", "interest", "desire_to_act", "focus",
			"initiation_difficulty", "pleasure", "overload", "day_rating", "libido":
			if !validScale(&v) {
				return false
			}
		default:
			return false
		}
	}
	return (o.hasCheckInAnswer() || o.Morning != nil) && o.Activity == "" && o.Intensity == nil &&
		o.Recovery == nil && o.Amount == nil && o.EndedAt == ""
}

func (o *Observation) hasCheckInAnswer() bool {
	return len(o.Scores) > 0 || o.ActivityAttempt != "" || o.Yawned != nil || o.Bored != nil || o.Uneasy != nil
}

// CaffeineDoseMG distinguishes a reported dose (including zero) from drink volume.
func (o *Observation) CaffeineDoseMG() (float64, bool) {
	if o.Kind != "caffeine" || o.Unit != "mg" || o.Amount == nil {
		return 0, false
	}
	return *o.Amount, true
}

func (o *Observation) validValues(source string) bool {
	ownerCheckIn := source == "doctorine" && o.Kind == "check_in"
	if !ownerCheckIn && (o.AfterStartDifficulty != nil || o.Yawned != nil || o.Uneasy != nil) {
		return false
	}
	if o.Bored != nil && !ownerCheckIn && (source != "doctorine" || o.Kind != "yawning") {
		return false
	}
	if o.SingleTopic != nil && (source != "doctorine" || o.Kind != "absorption") {
		return false
	}
	if o.Morning != nil && (source != "doctorine" || o.Kind != "check_in" || o.Evening != nil || !o.Morning.valid()) {
		return false
	}
	if o.Evening != nil || o.Kind == "evening" {
		return source == "doctorine" && o.validEvening()
	}
	if o.Kind == "context" {
		if o.Provenance != "" || o.ActivityAttempt != "" || o.Activity != "" || o.Amount != nil || o.Unit != "" || o.Intensity != nil ||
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
	_, desire := o.Scores["desire_to_act"]
	if source != "doctorine" && (o.Provenance != "" || o.ActivityAttempt != "" || desire) {
		return false
	}
	switch o.Provenance {
	case "", Spontaneous:
	case Routine:
		if o.Kind != "check_in" {
			return false
		}
	default:
		return false
	}
	if !validScale(o.Intensity) || !validScale(o.Recovery) || utf8.RuneCountInString(o.Activity) > 120 ||
		strings.TrimSpace(o.Activity) != o.Activity || strings.IndexFunc(o.Activity, unicode.IsControl) >= 0 {
		return false
	}
	if o.Amount == nil && o.Unit != "" || o.Amount != nil && (*o.Amount < 0 || *o.Amount > 100000) {
		return false
	}
	if o.Amount != nil && *o.Amount == 0 && (source != "doctorine" || o.Kind != "caffeine" || o.Unit != "mg") {
		return false
	}
	if o.Kind == "check_in" {
		return o.validCheckIn(source)
	}
	if o.Kind == "yawning" {
		sleepiness := o.Scores["sleepiness"]
		return source == "doctorine" && o.Provenance == Spontaneous && o.EndedAt == "" &&
			o.Activity == "" && o.ActivityAttempt == "" && o.Intensity == nil && o.Recovery == nil &&
			o.Amount == nil && (len(o.Scores) == 0 || len(o.Scores) == 1 && sleepiness >= 1 && sleepiness <= 5)
	}
	if len(o.Scores) > 0 || o.ActivityAttempt != "" {
		return false
	}
	if source == "telegram" {
		for _, signal := range daySignals {
			if o.Kind == signal.key {
				return o.EndedAt == "" && o.Activity == "" && o.Intensity == nil && o.Recovery == nil && o.Amount == nil
			}
		}
	}
	switch o.Kind {
	case "sleepiness":
		return o.Provenance == Spontaneous && o.Intensity != nil && o.EndedAt == "" &&
			o.Activity == "" && o.Recovery == nil && o.Amount == nil
	case "absorption", "rest":
		return o.Provenance == Spontaneous && o.EndedAt != "" && o.Amount == nil
	case "social_load":
		return o.Provenance == Spontaneous && o.Amount == nil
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

func (e *Entry) validate() bool {
	o := &e.Observation
	start, ok := instant(o.ObservedAt, o.Timezone)
	if !ok || !o.validValues(e.Source) {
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
	if o.Evening != nil && !strings.HasPrefix(e.ClientID, "evening."+day+".") {
		return false
	}
	o.Day = day
	return true
}
