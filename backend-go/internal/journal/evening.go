package journal

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Evening details belong to the owner's journal, never to Telegram or device uploads.
type Evening struct {
	Emotions   []string `json:"emotions,omitempty"`
	Signals    []string `json:"signals,omitempty"`
	Influences []string `json:"influences,omitempty"`
	Note       string   `json:"note,omitempty"`
}

func validChoices(values []string, allowed ...string) bool {
	for i, v := range values {
		if !slices.Contains(allowed, v) || slices.Contains(values[:i], v) {
			return false
		}
	}
	return true
}

func (o *Observation) validEvening() bool {
	e := o.Evening
	if e == nil || o.Kind != "evening" || o.Provenance != Routine || o.Context != "" || o.Confirmed ||
		o.Activity != "" || o.ActivityAttempt != "" || o.Intensity != nil || o.Recovery != nil || o.Amount != nil || o.Unit != "" || o.EndedAt != "" {
		return false
	}
	if len(e.Emotions) > 2 || !validChoices(e.Emotions, "joy", "calm", "excitement", "indifference", "boredom", "emptiness", "sadness", "anxiety", "frustration", "anger", "overwhelm", "other") ||
		!validChoices(e.Signals, "racing", "hyperfocus", "switching", "impulsivity", "confidence", "motivation", "anhedonia", "apathy", "worry", "none") ||
		(len(e.Signals) > 1 && slices.Contains(e.Signals, "none")) ||
		!validChoices(e.Influences, "work", "relationships", "health", "sleep", "exercise", "hobby", "chores", "events", "thoughts", "other") {
		return false
	}
	if utf8.RuneCountInString(e.Note) > 280 || strings.TrimSpace(e.Note) != e.Note || strings.IndexFunc(e.Note, unicode.IsControl) >= 0 {
		return false
	}
	for k, n := range o.Scores {
		if !slices.Contains([]string{"day_rating", "mood", "energy", "initiation_difficulty", "pleasure", "overload", "involvement", "satisfaction", "tension", "mood_change"}, k) || !validScale(&n) {
			return false
		}
	}
	return len(o.Scores)+len(e.Emotions)+len(e.Signals)+len(e.Influences) > 0 || e.Note != ""
}
