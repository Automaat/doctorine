package journal

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

type lifeValues map[string]lifeSeries

func (a LifeContext) load(ctx context.Context, tx pgx.Tx, owner int, from, to time.Time, selected []lifeContrast) (lifeValues, error) {
	values := lifeValues{}
	var devices, outdoors, home []string
	var pressure bool
	for _, c := range selected {
		if values[c.field] != nil {
			continue
		}
		values[c.field] = lifeSeries{}
		switch c.source {
		case "pressure":
			pressure = true
		case "weather", "air":
			outdoors = append(outdoors, c.source)
		case "temperature", "humidity", "light":
			home = append(home, c.source)
		default:
			if !slices.Contains(devices, c.source) {
				devices = append(devices, c.source)
			}
		}
	}
	if pressure {
		if err := values.loadPressure(ctx, tx, owner, from, to); err != nil {
			return nil, err
		}
	}
	if slices.Contains(devices, "movies") {
		values["movies"], values["watching_seconds"] = lifeSeries{}, lifeSeries{}
	}
	if len(devices) > 0 {
		rows, err := tx.Query(ctx, `SELECT DISTINCT ON (family,local_day) payload FROM sync_aggregates a
 JOIN source_consents c ON c.owner_id=a.owner_id AND c.source='device' AND c.purpose=a.family AND c.granted
 WHERE a.owner_id=$1 AND family=ANY($2) AND local_day BETWEEN $3 AND $4
 ORDER BY family,local_day,a.revision DESC`, owner, devices, from, to)
		if err != nil {
			return nil, err
		}
		totals, err := pgx.CollectRows(rows, pgx.RowTo[aggregate])
		if err != nil {
			return nil, err
		}
		for _, item := range totals {
			values.device(item)
		}
	}
	if len(outdoors) > 0 {
		rows, err := tx.Query(ctx, `SELECT payload FROM outdoor_days d
 JOIN source_consents c ON c.owner_id=d.owner_id AND c.source='open_meteo' AND c.purpose=d.purpose AND c.granted
 WHERE d.owner_id=$1 AND d.purpose=ANY($2) AND local_day BETWEEN $3 AND $4
 AND NOT withdrawn AND NOT retired AND NOT no_coverage AND payload IS NOT NULL`, owner, outdoors, from, to)
		if err != nil {
			return nil, err
		}
		summaries, err := pgx.CollectRows(rows, pgx.RowTo[summary])
		if err != nil {
			return nil, err
		}
		for _, s := range summaries {
			values.outdoor(s)
		}
	}
	if len(home) > 0 && a.Home != nil && len(a.nights) > 0 {
		conditions, err := a.Home(ctx, tx, owner, a.nights, home)
		if err != nil {
			return nil, err
		}
		for _, s := range conditions {
			if field := values[s.Purpose]; field != nil {
				field[s.Day] = lifeValue{number: s.Average, partial: s.Partial}
			}
		}
	}
	return values, nil
}

func (values lifeValues) device(item aggregate) {
	if item.Withdrawn || !item.valid() {
		return
	}
	for key, n := range item.Values {
		field := values[key]
		if field == nil || n == nil {
			continue
		}
		value := lifeValue{number: float64(*n), partial: item.Coverage != "complete", offset: item.Offset}
		if key == "leave" {
			work := item.Values["workday"]
			if work == nil {
				continue
			}
			value.excluded = *work == *n
		}
		field[item.Day] = value
	}
}

func (values lifeValues) outdoor(s summary) {
	if s.Source != "open_meteo" || s.Hours < 1 {
		return
	}
	for _, r := range s.Readings {
		field := values[r.Name]
		if field == nil || r.Value == nil || r.Samples <= 0 {
			continue
		}
		if (r.Name == "temperature_2m" && r.Unit == "°C") || (r.Name == "pm2_5" && r.Unit == "μg/m³") {
			field[s.Day] = lifeValue{number: *r.Value, partial: r.Quality != "complete" || r.Samples != s.Hours}
		}
	}
}

func (series lifeSeries) observedTotal() *int {
	if len(series) == 0 {
		return nil
	}
	total := 0
	for _, v := range series {
		total += int(v.number)
	}
	return &total
}

func (values lifeValues) loadPressure(ctx context.Context, tx pgx.Tx, owner int, from, to time.Time) error {
	// Select current readings before grouping. A correction can move a reading out of the range.
	rows, err := tx.Query(ctx, `SELECT to_char(p.local_day,'YYYY-MM-DD'),
 avg((p.payload->>'systolic_mmhg')::float8),avg((p.payload->>'pulse_bpm')::float8)
 FROM sync_pressures p
 JOIN source_consents c ON c.owner_id=p.owner_id AND c.source='device' AND c.purpose='pressure' AND c.granted
 WHERE p.owner_id=$1 AND p.local_day BETWEEN $2 AND $3
 AND NOT EXISTS (SELECT FROM sync_pressures n WHERE n.owner_id=p.owner_id AND n.monitor_id=p.monitor_id
 AND n.reading_id=p.reading_id AND n.revision>p.revision)
 GROUP BY p.local_day`, owner, from, to)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var day string
		var systolic, pulse *float64
		if err := rows.Scan(&day, &systolic, &pulse); err != nil {
			return err
		}
		if field := values["systolic_mmhg"]; field != nil && systolic != nil {
			field[day] = lifeValue{number: *systolic}
		}
		if field := values["pulse_bpm"]; field != nil && pulse != nil {
			field[day] = lifeValue{number: *pulse}
		}
	}
	return rows.Err()
}
