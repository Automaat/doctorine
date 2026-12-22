package history

import (
	"context"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
)

const confirmedResult = `(r.value_numeric IS NOT NULL OR NULLIF(btrim(r.value_text),'') IS NOT NULL)`

type result struct {
	ID         int      `json:"id"`
	ExamID     int      `json:"exam_id"`
	Date       string   `json:"date"`
	DocumentID *int     `json:"document_id,omitempty"`
	Page       *int     `json:"page,omitempty"`
	Text       string   `json:"text"`
	Number     *float64 `json:"number,omitempty"`
	Prefix     string   `json:"prefix"`
	Unit       string   `json:"unit"`
}

func (a *answer) resultHistory(ctx context.Context, tx pgx.Tx, q query) error {
	dates := 1
	if q.Question == "trend" {
		dates = 2
	}
	// Include ties before summarizing. Never choose a winner by record ID.
	rows, err := tx.Query(ctx, `
		SELECT id, examination_id, to_char(exam_date, 'YYYY-MM-DD'), source_document_id,
			CASE WHEN source_document_id IS NOT NULL THEN source_page END, coalesce(value_text,''),
			CASE WHEN value_numeric > '-Infinity' AND value_numeric < 'Infinity' THEN value_numeric END,
			coalesce(value_prefix,''), coalesce(unit,'')
		FROM (
			SELECT r.*, e.exam_date, dense_rank() OVER (ORDER BY e.exam_date DESC) AS position
			FROM examination_results r JOIN examinations e ON r.examination_id = e.id
			WHERE r.owner_id=$3 AND r.test_key=$1 AND `+confirmedResult+`
		) dated WHERE position <= $2 ORDER BY exam_date DESC, id LIMIT 21`, q.TestKey, dates, auth.OwnerID(ctx))
	if err != nil {
		return err
	}
	a.Results, err = pgx.CollectRows(rows, pgx.RowToStructByPos[result])
	if err != nil {
		return err
	}
	if len(a.Results) > 20 {
		a.Results = a.Results[:20]
		a.Message = "Ambiguous results. Only the first 20 records are shown. No comparison made."
	} else {
		a.Message = summarize(a.Results, dates)
	}
	return nil
}

func summarize(results []result, dates int) string {
	if len(results) == 0 {
		return "No confirmed result for this test."
	}
	var lastDate string
	for _, r := range results {
		if lastDate == r.Date {
			return "Ambiguous results. Multiple records share a date. No single value selected."
		}
		lastDate = r.Date
		if r.Number == nil && strings.TrimSpace(r.Text) == "" {
			return "A result is missing its value."
		}
		if r.Number != nil && !r.consistent() {
			return "Ambiguous result. Check the recorded text and numeric value."
		}
	}
	if dates == 1 {
		return "Latest confirmed result."
	}
	if len(results) < 2 {
		return "No earlier result to compare."
	}
	current, previous := results[0], results[1]
	if current.Number == nil || previous.Number == nil || current.Prefix != "" || previous.Prefix != "" ||
		strings.TrimSpace(current.Unit) == "" || current.Unit != previous.Unit {
		return "Not comparable. Both results need exact numeric values in the same known unit."
	}
	switch {
	case *current.Number > *previous.Number:
		return "The latest value was higher than the previous value."
	case *current.Number < *previous.Number:
		return "The latest value was lower than the previous value."
	default:
		return "The two most recent values were equal."
	}
}

func (r result) consistent() bool {
	if r.Text == "" {
		return true
	}
	text := strings.NewReplacer("≤", "<=", "≥", ">=", ",", ".").Replace(strings.TrimSpace(r.Text))
	text = strings.TrimSpace(strings.TrimPrefix(text, r.Prefix))
	number, err := strconv.ParseFloat(text, 64)
	return err == nil && number == *r.Number
}
