package homeassistant

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

type contextDay struct {
	Owner      int           `json:"account_id"`
	Day        string        `json:"day"`
	SleepStart time.Time     `json:"sleep_start"`
	SleepEnd   time.Time     `json:"sleep_end"`
	Fallback   bool          `json:"fallback"`
	Types      []contextType `json:"types"`
}

type contextType struct {
	Purpose   string         `json:"purpose"`
	Series    int64          `json:"series_id"`
	Available bool           `json:"available"`
	Granted   bool           `json:"granted"`
	Revision  int            `json:"revision"`
	Daily     bool           `json:"daily"`
	State     string         `json:"state"`
	CheckedAt *time.Time     `json:"checked_at"`
	Day       contextSummary `json:"day"`
	Sleep     contextSummary `json:"sleep"`
}

func (h handler) contextDay(r *http.Request, tx pgx.Tx, owner int) (any, error) {
	return h.contextDayAt(r, tx, owner, time.Now())
}

func (h handler) contextDayAt(r *http.Request, tx pgx.Tx, owner int, now time.Time) (any, error) {
	ctx := r.Context()
	result := contextDay{Owner: owner, Types: []contextType{}}
	var tz, id string
	var connected bool
	err := tx.QueryRow(ctx, `SELECT timezone,config_id,connected FROM home_assistant WHERE owner_id=$1`, owner).Scan(&tz, &id, &connected)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	zone, err := time.LoadLocation(tz)
	if err != nil {
		return nil, err
	}
	now = now.In(zone)
	result.Day = r.URL.Query().Get("day")
	if result.Day == "" {
		result.Day = now.Format(time.DateOnly)
	}
	day, err := time.Parse(time.DateOnly, result.Day)
	if err != nil || day.Year() < 1 || result.Day > now.Format(time.DateOnly) {
		return nil, errContextRequest
	}
	active := connected && owner == h.config.owner && id == h.config.id
	result.Types, err = h.contextTypes(ctx, tx, owner, active)
	if err != nil || len(result.Types) == 0 {
		return result, err
	}

	readings, err := measurements.NewTxStore(tx).List(ctx, owner, day.AddDate(0, 0, -3), day.AddDate(0, 0, 2))
	if err != nil {
		return nil, err
	}
	night := summarize(day, day, zone, "", nil, readings)[0]
	if night.End.After(now) {
		night.End = now
	}
	result.SleepStart, result.SleepEnd, result.Fallback = night.Start, night.End, night.Fallback
	y, m, d := day.Date()
	start := time.Date(y, m, d, 0, 0, 0, 0, zone)
	end := time.Date(y, m, d+1, 0, 0, 0, 0, zone)
	end = elapsedDayEnd(end, now)
	left, right := start, end
	if night.Start.Before(left) {
		left = night.Start
	}
	if night.End.After(right) {
		right = night.End
	}
	for i := range result.Types {
		t := &result.Types[i]
		rows, err := tx.Query(ctx, `SELECT observed_at,coalesce(presence,''),value
  FROM home_context_points WHERE owner_id=$1 AND purpose=$2 AND series_id=$3
  AND observed_at BETWEEN $4 AND least($5::timestamptz,$6::timestamptz) ORDER BY observed_at`,
			owner, t.Purpose, t.Series, left.Add(-maxGap), right.Add(maxGap), now)
		if err != nil {
			return nil, err
		}
		points, err := pgx.CollectRows(rows, pgx.RowToStructByPos[contextPoint])
		if err != nil {
			return nil, err
		}
		t.Day = summarizeContext(points, start, end)
		t.Sleep = summarizeContext(points, night.Start, night.End)
	}
	return result, nil
}

func (h handler) contextTypes(ctx context.Context, tx pgx.Tx, owner int, active bool) ([]contextType, error) {
	var purposes, mappings []string
	if active {
		for purpose, entity := range h.config.entities {
			purposes = append(purposes, purpose)
			mappings = append(mappings, digest(entity))
		}
	}
	rows, err := tx.Query(ctx, `WITH configured AS (
 SELECT * FROM unnest($3::text[],$4::text[]) AS cfg(purpose,mapping_id)
 ), series AS (
 SELECT purpose,mapping_id FROM configured
 UNION SELECT purpose,mapping_id FROM home_context_sync WHERE owner_id=$1
 )
 SELECT p.purpose,coalesce(c.granted,false),coalesce(c.revision,0),
 coalesce(s.series_id,0),coalesce(s.daily_revision=c.revision,false),cfg.purpose IS NOT NULL,
 coalesce(s.state,''),s.checked_at FROM series p
 LEFT JOIN configured cfg USING (purpose,mapping_id)
 LEFT JOIN source_consents c ON c.owner_id=$1 AND c.source=$2 AND c.purpose=p.purpose
 LEFT JOIN home_context_sync s ON s.owner_id=$1 AND s.purpose=p.purpose AND s.mapping_id=p.mapping_id
 ORDER BY array_position(ARRAY['presence','temperature','humidity','light'],p.purpose),cfg.purpose IS NULL,s.series_id`,
		owner, sourceID, purposes, mappings)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	types := []contextType{}
	for rows.Next() {
		var t contextType
		var scheduled bool
		if err := rows.Scan(&t.Purpose, &t.Granted, &t.Revision, &t.Series, &scheduled, &t.Available, &t.State, &t.CheckedAt); err != nil {
			return nil, err
		}
		t.Daily = t.Available && t.Granted && scheduled
		types = append(types, t)
	}
	return types, rows.Err()
}

func elapsedDayEnd(midnight, now time.Time) time.Time {
	if now.Before(midnight) {
		return now
	}
	return midnight
}
