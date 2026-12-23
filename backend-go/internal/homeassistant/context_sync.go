package homeassistant

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/httputil"
	"github.com/Automaat/doctorine/backend-go/internal/journal"
	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

var errContextRequest = errors.New("invalid context request")

func (h handler) contextAction(schedule bool) action {
	return func(r *http.Request, tx pgx.Tx, owner int) (any, error) {
		var req struct {
			Owner    int    `json:"account_id"`
			Purpose  string `json:"purpose"`
			Revision int    `json:"revision"`
			Daily    *bool  `json:"daily"`
		}
		ctx := r.Context()
		if httputil.DecodeJSON(r, &req) != nil || r.URL.RawQuery != "" || req.Owner != owner || req.Revision < 1 || schedule != (req.Daily != nil) {
			return nil, errContextRequest
		}
		revision, err := h.contextLock(ctx, tx, owner, req.Purpose)
		if err != nil {
			return nil, err
		}
		if req.Revision != revision {
			return nil, errDisconnected
		}
		if !schedule {
			_, err = h.refreshContext(ctx, tx, req.Purpose, time.Now)
			return nil, err
		}
		_, err = tx.Exec(ctx, `INSERT INTO home_context_sync(owner_id,purpose,daily_revision,daily_mapping)
   VALUES($1,$2,CASE WHEN $3 THEN $4::integer END,CASE WHEN $3 THEN $5::text END)
   ON CONFLICT(owner_id,purpose) DO UPDATE SET daily_revision=excluded.daily_revision,daily_mapping=excluded.daily_mapping`,
			owner, req.Purpose, *req.Daily, revision, digest(h.config.entities[req.Purpose]))
		return nil, err
	}
}

// The connection and grant stay locked across the scoped recorder request and commit.
func (h handler) contextLock(ctx context.Context, tx pgx.Tx, owner int, purpose string) (int, error) {
	if h.config.entities[purpose] == "" {
		return 0, errDisconnected
	}
	if err := h.lock(ctx, tx, owner); err != nil {
		return 0, err
	}
	if err := journal.RequireConsent(ctx, tx, owner, sourceID, purpose); err != nil {
		return 0, err
	}
	var revision int
	err := tx.QueryRow(ctx, `SELECT revision FROM source_consents WHERE owner_id=$1 AND source=$2 AND purpose=$3`, owner, sourceID, purpose).Scan(&revision)
	return revision, err
}

func (h handler) refreshContext(ctx context.Context, tx pgx.Tx, purpose string, clock func() time.Time) (measurements.Report, error) {
	c := h.config
	entity := c.entities[purpose]
	now := clock()
	selected, status := c.states(ctx, now, map[string]string{purpose: entity})
	var points []contextPoint
	if status == "ok" {
		points, status = contextPoints(purpose, selected[entity], now)
	}
	report := measurements.Report{State: status, CheckedAt: clock()}
	_, err := tx.Exec(ctx, `INSERT INTO home_context_sync(owner_id,purpose,state,checked_at) VALUES($1,$2,$3,$4)
 ON CONFLICT(owner_id,purpose) DO UPDATE SET state=excluded.state,checked_at=excluded.checked_at`,
		c.owner, purpose, status, report.CheckedAt)
	if err != nil || len(points) == 0 {
		return report, err
	}

	times := make([]time.Time, len(points))
	days := make([]string, len(points))
	presence := make([]string, len(points))
	values := make([]*float64, len(points))
	for i, p := range points {
		times[i], days[i] = p.At, p.At.In(c.zone).Format(time.DateOnly)
		presence[i], values[i] = p.Presence, p.Value
	}
	_, err = tx.Exec(ctx, `INSERT INTO home_context_points(owner_id,purpose,observed_at,local_day,presence,value)
 SELECT $1,$2,at_time,day::date,nullif(label,''),reading
 FROM unnest($3::timestamptz[],$4::text[],$5::text[],$6::float8[]) AS s(at_time,day,label,reading)
 ON CONFLICT(owner_id,purpose,observed_at) DO UPDATE SET presence=excluded.presence,value=excluded.value
 WHERE (home_context_points.presence,home_context_points.value) IS DISTINCT FROM (excluded.presence,excluded.value)`,
		c.owner, purpose, times, days, presence, values)
	return report, err
}

// RunContext keeps the optional noon check independent of the room scheduler.
func (c *Config) RunContext(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) {
	if len(c.entities) == 0 {
		return
	}
	h := handler{pool, c}
	purposes := slices.Sorted(maps.Keys(c.entities))
	for ctx.Err() == nil {
		var next time.Time
		for _, purpose := range purposes {
			attempt, cancel := context.WithTimeout(ctx, time.Minute)
			wake, err := h.scheduleContext(attempt, purpose, time.Now)
			cancel()
			if err != nil && ctx.Err() == nil {
				logger.Warn("Home context scheduled sync unavailable")
			}
			if next.IsZero() || wake.Before(next) {
				next = wake
			}
		}
		waitUntil(ctx, next, time.Now)
	}
}

func (h handler) scheduleContext(ctx context.Context, purpose string, clock func() time.Time) (time.Time, error) {
	c := h.config
	now := clock().In(c.zone)
	y, m, d := now.Date()
	due := time.Date(y, m, d, 12, 0, 0, 0, c.zone)
	if now.Before(due) {
		return due, nil
	}
	next := due.AddDate(0, 0, 1)
	err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		revision, err := h.contextLock(ctx, tx, c.owner, purpose)
		if errors.Is(err, journal.ErrDenied) || errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		var report measurements.Report
		err = tx.QueryRow(ctx, `SELECT coalesce(state,''),coalesce(checked_at,'epoch')
  FROM home_context_sync WHERE owner_id=$1 AND purpose=$2 AND daily_revision=$3 AND daily_mapping=$4`,
			c.owner, purpose, revision, digest(c.entities[purpose])).Scan(&report.State, &report.CheckedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		next = nextSync(due, &report)
		if now.Before(next) {
			return nil
		}
		report, err = h.refreshContext(ctx, tx, purpose, clock)
		next = nextSync(due, &report)
		return err
	})
	if err != nil {
		next = nextSync(due, &measurements.Report{State: "failed", CheckedAt: now})
	}
	return next, err
}
