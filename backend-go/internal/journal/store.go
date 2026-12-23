package journal

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Serialize first revisions as well as corrections, in account deletion lock order.
func lockOwner(ctx context.Context, tx pgx.Tx, owner int) error {
	var id int
	return tx.QueryRow(ctx, "SELECT id FROM users WHERE id=$1 FOR NO KEY UPDATE", owner).Scan(&id)
}

func save(ctx context.Context, pool *pgxpool.Pool, owner int, e Entry) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := lockOwner(ctx, tx, owner); err != nil {
			return err
		}
		return saveLocked(ctx, tx, owner, e)
	})
}

func saveLocked(ctx context.Context, tx pgx.Tx, owner int, e Entry) error {
	if !e.Withdrawn {
		if err := RequireConsent(ctx, tx, owner, e.Source, "journal"); err != nil {
			return err
		}
		if _, sensitive := e.Scores["libido"]; sensitive {
			if err := RequireConsent(ctx, tx, owner, e.Source, "sensitive"); err != nil {
				return err
			}
		}
	}
	var latest Entry
	err := tx.QueryRow(ctx, `SELECT payload FROM journal_entries WHERE owner_id=$1 AND source=$2 AND client_id=$3
 ORDER BY revision DESC LIMIT 1`, owner, e.Source, e.ClientID).Scan(&latest)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if e.Revision <= latest.Revision {
		var old Entry
		err := tx.QueryRow(ctx, `SELECT payload FROM journal_entries WHERE owner_id=$1 AND source=$2 AND client_id=$3 AND revision=$4`,
			owner, e.Source, e.ClientID, e.Revision).Scan(&old)
		if err != nil {
			return err
		}
		if reflect.DeepEqual(e, old) {
			return nil
		}
		return ErrConflict
	}
	if e.Revision != latest.Revision+1 || latest.Withdrawn || (e.Withdrawn && latest.Revision == 0) {
		return ErrConflict
	}
	when := e.Observation
	if e.Withdrawn {
		when = latest.Observation
	}
	_, err = tx.Exec(ctx, `INSERT INTO journal_entries(owner_id,source,client_id,revision,observed_at,local_day,withdrawn,payload)
 VALUES($1,$2,$3,$4,$5::text::timestamptz,$6::text::date,$7,$8)`,
		owner, e.Source, e.ClientID, e.Revision, when.ObservedAt, when.Day, e.Withdrawn, e)
	return err
}

func list(ctx context.Context, pool *pgxpool.Pool, owner int, from, to string, history bool) ([]json.RawMessage, error) {
	rows, err := pool.Query(ctx, `SELECT payload FROM journal_entries j
 WHERE owner_id=$1 AND local_day BETWEEN $2::text::date AND $3::text::date
 AND ($4 OR (NOT withdrawn AND NOT EXISTS (
 SELECT FROM journal_entries n WHERE n.owner_id=j.owner_id AND n.source=j.source
 AND n.client_id=j.client_id AND n.revision>j.revision)))
 ORDER BY observed_at DESC,source,client_id,revision DESC`, owner, from, to, history)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[json.RawMessage])
}
