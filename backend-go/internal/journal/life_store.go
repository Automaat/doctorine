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
	for _, c := range selected {
		if values[c.field] != nil {
			continue
		}
		values[c.field] = lifeSeries{}
		switch c.source {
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
