package garmin

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

var errChanged = errors.New("concurrent Garmin sync during history fetch")

type historyPlan struct {
	from, to  time.Time
	days      int
	apply     bool
	endpoints []endpoint
}

func (c *client) parseHistory(args []string, now time.Time) (historyPlan, error) {
	flags := map[string]string{}
	for len(args) > 0 {
		key := args[0]
		args = args[1:]
		if _, duplicate := flags[key]; duplicate {
			return historyPlan{}, errConfig
		}
		switch key {
		case "--apply":
			flags[key] = "true"
		case "--scope", "--from", "--to":
			if len(args) == 0 {
				return historyPlan{}, errConfig
			}
			flags[key], args = args[0], args[1:]
		default:
			return historyPlan{}, errConfig
		}
	}
	start, err := parseDay(flags["--from"], c.cfg.zone)
	if err != nil {
		return historyPlan{}, errConfig
	}
	end, err := parseDay(flags["--to"], c.cfg.zone)
	if err != nil || end.Before(start) || end.After(now) {
		return historyPlan{}, errConfig
	}
	plan := historyPlan{from: start, to: end, apply: flags["--apply"] != "", days: 31}
	switch flags["--scope"] {
	case "weight":
		plan.days = 364
	case "watch":
	default:
		return historyPlan{}, errConfig
	}
	for _, e := range c.endpoints() {
		if (e.scope == "weight") == (flags["--scope"] == "weight") {
			plan.endpoints = append(plan.endpoints, e)
		}
	}
	if len(plan.endpoints) == 0 {
		return historyPlan{}, errConfig
	}
	return plan, nil
}

func (c *client) history(ctx context.Context, pool *pgxpool.Pool, plan historyPlan, output *json.Encoder, pace time.Duration) error {
	var next time.Time
	var revision int64
	c.beforeRequest = func(ctx context.Context) error {
		if wait := time.Until(next); wait > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(wait):
			}
		}
		if err := c.checkHistory(ctx, pool, revision); err != nil {
			return err
		}
		next = time.Now().Add(pace)
		return nil
	}
	defer func() { c.beforeRequest = nil }()

	for from := plan.from; !from.After(plan.to); {
		// A zone can skip an entire date. Bound the nominal provider range
		// even when its last calendar date has no local midnight.
		to := dayStart(from, plan.days).Add(-time.Nanosecond)
		if to.After(plan.to) {
			to = plan.to
		}
		b := newBatch(c.cfg, to, 1, nil)
		b.from = from
		state, err := c.readConnection(ctx, pool, false)
		revision = state.revision
		changed := 0
		if err == nil {
			changed, err = c.historyChunk(ctx, pool, plan, b, revision)
		} else {
			err = historyStorageError(err)
		}
		summary := map[string]any{}
		if ctx.Err() != nil && err != nil {
			err = ctx.Err()
		}
		if err == nil {
			summary = b.summary()
			summary["changes"] = changed
			if _, ok := summary["contexts"]; ok {
				summary["context_changes"] = b.contextChanges
			}
		} else {
			summary["error"] = err.Error()
			summary["restart_from"] = from.Format(time.DateOnly)
			if errors.Is(err, errLimited) {
				summary["retry_at"] = c.retryAt.UTC()
			}
		}
		summary["from"] = from.Format(time.DateOnly)
		summary["to"] = to.Format(time.DateOnly)
		summary["apply"] = plan.apply
		if writeErr := output.Encode(summary); writeErr != nil {
			return writeErr
		}
		if err != nil {
			return err
		}
		from = dayStart(to, 1)
	}
	return nil
}

func historyStorageError(err error) error {
	if errors.Is(err, errDisconnected) || errors.Is(err, errChanged) {
		return err
	}
	return errStorage
}

func (c *client) checkHistory(ctx context.Context, pool *pgxpool.Pool, revision int64) error {
	state, err := c.readConnection(ctx, pool, false)
	if err != nil {
		return historyStorageError(err)
	}
	if state.revision != revision {
		return errChanged
	}
	return nil
}

func (c *client) historyChunk(ctx context.Context, pool *pgxpool.Pool, plan historyPlan, b *batch, revision int64) (int, error) {
	if err := b.loadExisting(ctx, measurements.NewStore(pool)); err != nil {
		return 0, errStorage
	}
	if err := c.collectEndpoints(ctx, b, plan.endpoints, true); err != nil {
		return 0, err
	}
	changes := b.changes(revision + 1)
	total := len(changes)
	if !b.hasExtendedScope() && len(b.contexts) == 0 && (!plan.apply || total == 0) {
		return total, c.checkHistory(ctx, pool, revision)
	}
	// Fetch without holding the scheduler lock. Never apply IDs or corrections
	// derived from a snapshot superseded by sync or another backfill.
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		state, err := c.lock(ctx, tx, false)
		if err != nil {
			return err
		}
		if state.revision != revision {
			return errChanged
		}
		if b.hasExtendedScope() {
			if err := b.applyExtended(ctx, tx); err != nil {
				return err
			}
			changes = b.changes(revision + 1)
			total = len(changes)
		}
		contexts, err := b.changedContexts(ctx, tx)
		if err != nil {
			return err
		}
		total += len(contexts)
		if !plan.apply || total == 0 {
			return nil
		}
		if len(changes) > 0 {
			if err := measurements.NewTxStore(tx).Import(ctx, c.cfg.owner, c.cfg.source, changes, nil); err != nil {
				return err
			}
		}
		if err := b.saveContexts(ctx, tx, revision+1, contexts); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE garmin_personal SET revision=revision+1 WHERE owner_id=$1", c.cfg.owner)
		return err
	})
	if err != nil {
		return 0, historyStorageError(err)
	}
	return total, nil
}
