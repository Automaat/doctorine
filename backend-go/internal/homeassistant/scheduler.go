package homeassistant

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

// Run checks today's schedule on startup and waits for each local deadline.
func (c *Config) Run(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) {
	if !c.autoSync {
		return
	}
	h := handler{pool, c}
	for ctx.Err() == nil {
		attempt, cancel := context.WithTimeout(ctx, time.Minute)
		next, err := h.scheduled(attempt, time.Now)
		cancel()
		if err != nil && ctx.Err() == nil {
			logger.Warn("Home Assistant scheduled sync unavailable")
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(next)):
		}
	}
}

// A failure in the first hour gets one retry an hour later. The retry's
// checked_at falls outside that window, even across restarts and replicas.
func nextSync(due time.Time, report *measurements.Report) time.Time {
	if report == nil || report.CheckedAt.Before(due) {
		return due
	}
	if report.State == "failed" && report.CheckedAt.Before(due.Add(time.Hour)) {
		return report.CheckedAt.Add(time.Hour)
	}
	return due.AddDate(0, 0, 1)
}

func (h handler) scheduled(ctx context.Context, clock func() time.Time) (time.Time, error) {
	now := clock().In(h.config.zone)
	y, m, d := now.Date()
	due := time.Date(y, m, d, 10, 0, 0, 0, h.config.zone)
	if now.Before(due) {
		return due, nil
	}
	next := due.AddDate(0, 0, 1)
	err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		if err := h.lock(ctx, tx, h.config.owner); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		// Read after taking the same lock as manual sync, in a fresh snapshot.
		health, err := measurements.NewTxStore(tx).Health(ctx, h.config.owner)
		if err != nil {
			return err
		}
		next = nextSync(due, syncHealth(health))
		if now.Before(next) {
			return nil
		}
		report, err := h.refresh(ctx, tx, clock)
		next = nextSync(due, &report)
		return err
	})
	if err != nil {
		next = nextSync(due, &measurements.Report{State: "failed", CheckedAt: now})
	}
	return next, err
}
