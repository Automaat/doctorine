package homeassistant

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/journal"
)

// Presence projects only saved intervals in the timeline snapshot.
type Presence struct{}

func (Presence) Signals(ctx context.Context, tx pgx.Tx, owner int, from, to time.Time) ([]journal.Signal, error) {
	var tz string
	var now time.Time
	err := tx.QueryRow(ctx, `SELECT h.timezone, now() FROM home_assistant h
 JOIN source_consents c USING(owner_id)
 WHERE h.owner_id=$1 AND c.source='home-assistant' AND c.purpose='presence' AND c.granted`, owner).Scan(&tz, &now)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	zone, err := time.LoadLocation(tz)
	if err != nil {
		return nil, err
	}
	midnight := func(d time.Time) time.Time {
		y, m, day := d.Date()
		return time.Date(y, m, day, 0, 0, 0, 0, zone)
	}
	rows, err := tx.Query(ctx, `SELECT series_id,observed_at,presence FROM home_context_points
 WHERE owner_id=$1 AND purpose='presence' AND observed_at BETWEEN $2 AND least($3::timestamptz,now())
 ORDER BY series_id,observed_at`, owner, midnight(from).Add(-maxGap), midnight(to.AddDate(0, 0, 1)).Add(maxGap))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var signals []journal.Signal
	var series int64
	var points []contextPoint
	flush := func() {
		if len(points) < 2 {
			return
		}
		for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
			s := summarizeContext(points, midnight(d), elapsedDayEnd(midnight(d.AddDate(0, 0, 1)), now))
			if s.Covered == 0 {
				continue
			}
			day := d.Format(time.DateOnly)
			signals = append(signals, journal.Signal{
				Source: "home-assistant:" + strconv.FormatInt(series, 10), Day: day, AsOf: day, Label: "presence",
				Presence: &journal.PresenceCoverage{Home: s.Home, Away: s.Away, Gap: s.Gap},
			})
		}
	}
	for rows.Next() {
		var id int64
		var p contextPoint
		if err := rows.Scan(&id, &p.At, &p.Presence); err != nil {
			return nil, err
		}
		if id != series {
			flush()
			points = points[:0]
			series = id
		}
		points = append(points, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	flush()
	return signals, nil
}
