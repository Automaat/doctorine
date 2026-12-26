package journal

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Only bot writers supply this. Never populate it by decoding an Entry.
type telegramOrigin struct {
	kind, receivedAt string
}

// TelegramUse controls whether uncertain and individual ratings can be returned.
type TelegramUse int

const (
	TelegramTimeline TelegramUse = iota + 1
	TelegramComparisons
)

// TelegramRating keeps the journal clock and callback receipt separate.
// Prompt and ID are owner-local correlation keys, never part of report JSON.
type TelegramRating struct {
	ID                          string `json:"-"`
	Prompt                      string `json:"-"`
	Revision                    int32
	Day, ObservedAt, ReceivedAt string
	Context, Key                string
	Value                       int
}

var historicalPrompt = regexp.MustCompile(`^[A-Z2-7]{26}$`)

// Frozen writer formats through migration 031. Morning and daytime both
// used .sleepiness. A time of day cannot disambiguate them.
func legacyContext(prompt, suffix, key string, dotted bool) string {
	if !historicalPrompt.MatchString(prompt) {
		return "unknown"
	}
	if !dotted && key == "energy" {
		return "menu"
	}
	if suffix != key {
		return "unknown"
	}
	switch key {
	case "morning_rest", "energy", "mood", "getting_up", "morning_drive":
		return "morning"
	case "interest", "focus":
		return "daytime"
	case "initiation_difficulty", "pleasure", "overload", "day_rating":
		return "evening"
	}
	return "unknown"
}

func (r *TelegramRating) classify() {
	prompt, suffix, dotted := strings.Cut(r.ID, ".")
	if r.Context == "" {
		r.Context = legacyContext(prompt, suffix, r.Key, dotted)
	}
	switch r.Context {
	case "morning", "daytime", "evening":
		if prompt != "" && dotted && suffix == r.Key {
			r.Prompt = prompt
		} else {
			r.Context = "unknown"
		}
	case "menu":
		if dotted || r.Key != "energy" {
			r.Context = "unknown"
		}
	default:
		r.Context = "unknown"
	}
}

// ReadTelegramRatings reads one owner's current, authorized answers in
// observation order. Use a fresh snapshot for every report, including both
// halves of a paired view. Missing grants reveal neither answers nor counts.
func ReadTelegramRatings(ctx context.Context, tx pgx.Tx, owner int, from, to time.Time, use TelegramUse) ([]TelegramRating, error) {
	if use != TelegramTimeline && use != TelegramComparisons {
		return nil, ErrDenied
	}
	rows, err := tx.Query(ctx, `SELECT j.client_id,j.revision,j.local_day::text,j.payload->>'observed_at',
 coalesce(j.telegram_received_at,''),coalesce(j.telegram_context,''),j.payload->'scores'
 FROM journal_entries j
 JOIN source_consents c ON c.owner_id=j.owner_id AND c.source='telegram' AND c.purpose='reporting' AND c.granted
 WHERE j.owner_id=$1 AND j.source='telegram' AND j.local_day BETWEEN $2 AND $3
 AND (c.report_history='all' OR (c.report_history='new' AND c.revision=j.report_revision))
 AND EXISTS (SELECT FROM source_consents WHERE owner_id=$1 AND source='telegram' AND purpose='journal' AND granted)
 AND EXISTS (SELECT FROM source_consents WHERE owner_id=$1 AND source='doctorine' AND purpose='journal' AND granted)
 AND NOT j.withdrawn AND j.payload->>'kind'='check_in'
 AND NOT EXISTS (SELECT FROM journal_entries n WHERE n.owner_id=j.owner_id AND n.source=j.source
 AND n.client_id=j.client_id AND n.revision>j.revision)
 ORDER BY j.observed_at,j.client_id`, owner, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []TelegramRating
	for rows.Next() {
		var r TelegramRating
		var scores map[string]int
		if err := rows.Scan(&r.ID, &r.Revision, &r.Day, &r.ObservedAt, &r.ReceivedAt, &r.Context, &scores); err != nil {
			return nil, err
		}
		if len(scores) != 1 {
			continue
		}
		for key, value := range scores {
			if value < 1 || value > 5 || !telegramScore(key) {
				continue
			}
			r.Key, r.Value = key, value
			r.classify()
			if use == TelegramComparisons && r.Prompt == "" {
				continue
			}
			result = append(result, r)
		}
	}
	return result, rows.Err()
}

func telegramScore(key string) bool {
	for _, questions := range interviews {
		for _, q := range questions {
			if q.key == key {
				return true
			}
		}
	}
	return false
}
