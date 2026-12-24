package homeassistant

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/journal"
)

// SleepConditions summarizes only saved, consented sensors over measured sleep intervals.
func SleepConditions(ctx context.Context, tx pgx.Tx, owner int, nights []journal.SleepWindow, purposes []string) ([]journal.SleepCondition, error) {
	var starts, ends []time.Time
	for _, night := range nights {
		starts = append(starts, night.Start.Add(-maxGap))
		ends = append(ends, night.End.Add(maxGap))
	}
	rows, err := tx.Query(ctx, `SELECT w.idx,p.purpose,p.series_id,p.observed_at,p.value
 FROM unnest($2::timestamptz[],$3::timestamptz[]) WITH ORDINALITY AS w(lo,hi,idx)
 JOIN home_context_points p ON p.observed_at BETWEEN w.lo AND w.hi
 JOIN source_consents c ON c.owner_id=p.owner_id AND c.source='home-assistant' AND c.purpose=p.purpose AND c.granted
 WHERE p.owner_id=$1 AND p.purpose=ANY($4) AND p.purpose IN ('temperature','humidity','light')
 ORDER BY w.idx,p.purpose,p.series_id,p.observed_at`, owner, starts, ends, purposes)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []journal.SleepCondition
	var current int
	var purpose string
	var series int64
	var points []contextPoint
	var ambiguous, observed bool
	flush := func() {
		if current == 0 {
			return
		}
		night := nights[current-1]
		s := summarizeContext(points, night.Start, night.End)
		if s.Average == nil && !observed {
			return
		}
		condition := journal.SleepCondition{Day: night.Day, Purpose: purpose, Partial: ambiguous || s.Gap > 0 || s.Average == nil}
		if s.Average != nil {
			condition.Average = *s.Average
		}
		result = append(result, condition)
	}
	for rows.Next() {
		var index int
		var key string
		var id int64
		var point contextPoint
		if err := rows.Scan(&index, &key, &id, &point.At, &point.Value); err != nil {
			return nil, err
		}
		if index != current || key != purpose {
			flush()
			current, purpose, series = index, key, id
			points = points[:0]
			ambiguous, observed = false, false
		}
		night := nights[index-1]
		if point.known() && !point.At.Before(night.Start) && point.At.Before(night.End) {
			observed = true
		}
		if id != series {
			// A sensor remapping must never bridge a gap in the previous series.
			ambiguous = true
			continue
		}
		points = append(points, point)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	flush()
	return result, nil
}
