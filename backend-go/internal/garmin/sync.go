package garmin

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

var (
	errDisconnected = errors.New("disabled or mismatched Garmin connection")
	errStorage      = errors.New("failed Garmin storage operation")
)

type connection struct {
	enabled  bool
	backfill bool
	next     time.Time
	revision int64
}

type outcome struct {
	batch   *batch
	next    time.Time
	failure error
}

// Serialize setup and removal even before the initial connection row is visible.
const lifecycleLock = "SELECT pg_advisory_xact_lock('garmin_personal'::regclass::oid::bigint)"

func (c *client) lock(ctx context.Context, tx pgx.Tx, connect bool) (connection, error) {
	var state connection
	account := opaque("account", c.cfg.name)
	if connect {
		if _, err := tx.Exec(ctx, lifecycleLock); err != nil {
			return state, err
		}
		// Use the worker's scheduling clock even if the database clock runs ahead.
		_, err := tx.Exec(ctx, `INSERT INTO garmin_personal (owner_id,profile,account,generation,next_sync) VALUES ($1,$2,$3,$4,$5)
			ON CONFLICT (singleton) DO UPDATE SET enabled=true, backfill=true, next_sync=excluded.next_sync, generation=excluded.generation
			WHERE garmin_personal.owner_id=excluded.owner_id AND garmin_personal.profile=excluded.profile
				AND garmin_personal.account=excluded.account AND NOT garmin_personal.enabled`,
			c.cfg.owner, c.cfg.source.Profile, account, rand.Text(), time.Now().Truncate(time.Microsecond))
		if err != nil {
			return state, err
		}
		c.generation = ""
	}
	return c.readConnection(ctx, tx, true)
}

type rowQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (c *client) readConnection(ctx context.Context, q rowQuerier, lock bool) (connection, error) {
	var state connection
	var generation string
	query := `SELECT enabled,backfill,next_sync,revision,generation FROM garmin_personal
		WHERE owner_id=$1 AND profile=$2 AND account=$3`
	if lock {
		query += " FOR UPDATE"
	}
	err := q.QueryRow(ctx, query, c.cfg.owner, c.cfg.source.Profile, opaque("account", c.cfg.name)).
		Scan(&state.enabled, &state.backfill, &state.next, &state.revision, &generation)
	// A sleeping worker cannot resume after disconnect and reconnect.
	stale := c.generation != "" && c.generation != generation
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (!state.enabled || stale)) {
		return state, errDisconnected
	}
	if err == nil {
		c.generation = generation
	}
	return state, err
}

// A single row lock covers the due check, network requests and commit. Waiting
// workers must recheck enabled and next_sync before issuing any new request.
func (c *client) sync(ctx context.Context, pool *pgxpool.Pool, connect bool) (outcome, error) {
	var result outcome
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		state, err := c.lock(ctx, tx, connect)
		if err != nil {
			return err
		}
		now := time.Now()
		result.next = state.next
		if state.next.After(now) {
			return nil
		}
		days := 7
		if state.backfill {
			days = 30
		}
		store := measurements.NewTxStore(tx)
		b := newBatch(c.cfg, now, days, nil)
		if err := b.loadExisting(ctx, store); err != nil {
			return err
		}
		requestCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		result.failure = c.collect(requestCtx, b)
		if result.failure == nil {
			changed, err := b.changedContexts(ctx, tx)
			if err != nil {
				return err
			}
			if err := b.saveContexts(ctx, tx, state.revision+1, changed); err != nil {
				return err
			}
			result.batch = b
			state.backfill = false
			state.revision++
			state.next = now.Add(12 * time.Hour)
		} else {
			c.failed(b, &state, result.failure)
		}
		result.next = state.next
		if len(b.states) > 0 {
			if err := b.applyExtended(ctx, tx); err != nil {
				return err
			}
			if err := store.Import(ctx, c.cfg.owner, c.cfg.source, b.changes(state.revision), b.reports(time.Now())); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE garmin_personal SET enabled=$1,backfill=$2,next_sync=$3,revision=$4
			WHERE owner_id=$5 AND profile=$6`, state.enabled, state.backfill, state.next, state.revision, c.cfg.owner, c.cfg.source.Profile)
		return err
	})
	if err != nil && ctx.Err() != nil {
		return outcome{}, ctx.Err()
	}
	if err != nil && !errors.Is(err, errDisconnected) {
		return outcome{}, errStorage
	}
	return result, err
}

func (c *client) failed(b *batch, state *connection, err error) {
	b.samples = nil
	b.contexts = nil
	b.extended = nil
	state.next = time.Now().Add(15 * time.Minute)
	if errors.Is(err, errLimited) {
		state.next = c.retryAt
	}
	status := "failed"
	if errors.Is(err, errAccess) || errors.Is(err, errProfile) {
		status = "denied"
		state.enabled = false
		c.token = ""
	}
	// Never register a new source from an unverified profile.
	if state.revision == 0 {
		clear(b.states)
		return
	}
	for _, e := range c.endpoints() {
		for _, metric := range e.metrics {
			b.states[metric] = status
		}
	}
}

func disconnect(ctx context.Context, pool *pgxpool.Pool, cfg config, remove bool) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, lifecycleLock); err != nil {
			return errStorage
		}
		// UPDATE drains any holder of the sync lock and cancels scheduled retries.
		tag, err := tx.Exec(ctx, `UPDATE garmin_personal SET enabled=false WHERE owner_id=$1 AND profile=$2`, cfg.owner, cfg.source.Profile)
		if err != nil {
			return errStorage
		}
		if tag.RowsAffected() != 1 {
			return errDisconnected
		}
		if !remove {
			return nil
		}
		if err := measurements.NewTxStore(tx).DeleteSource(ctx, cfg.owner, cfg.source.SourceID, cfg.source.Profile); err != nil {
			return errStorage
		}
		_, err = tx.Exec(ctx, `DELETE FROM garmin_personal WHERE owner_id=$1 AND profile=$2`, cfg.owner, cfg.source.Profile)
		return err
	})
}
