package journal

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Run checks completed local dates. Manual refresh shares the same cooldown.
func (o Outdoors) Run(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) {
	if len(o.areas) == 0 {
		return
	}
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if err := o.RefreshDue(ctx, pool); err != nil && ctx.Err() == nil {
			logger.Warn("outdoor refresh unavailable")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (o Outdoors) RefreshDue(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, `SELECT owner_id,purpose,area_id,revision FROM outdoor_settings WHERE area_id IS NOT NULL`)
	if err != nil {
		return err
	}
	type subscription struct {
		Owner       int
		Purpose, ID string
		Revision    int
	}
	subs, err := pgx.CollectRows(rows, pgx.RowToStructByPos[subscription])
	if err != nil {
		return err
	}
	var failure error
	for _, s := range subs {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		a := o.lookup(s.ID)
		if a == nil {
			continue
		}
		_, day := a.dates(time.Now())
		req := outdoorRequest{Account: s.Owner, Purpose: s.Purpose, Day: day, Selection: a.token, Settings: s.Revision, Action: "refresh"}
		err = o.apply(ctx, pool, req, true)
		if err != nil && !errors.Is(err, errCooldown) && !errors.Is(err, ErrConflict) && !errors.Is(err, errBoundary) && !errors.Is(err, ErrDenied) {
			failure = err
		}
	}
	return failure
}
