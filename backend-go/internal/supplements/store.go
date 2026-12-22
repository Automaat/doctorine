package supplements

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
)

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) List(ctx context.Context) ([]Supplement, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, value_text, frequency, notes, created_at, updated_at,
			COALESCE((
				SELECT jsonb_agg(jsonb_build_object(
					'revision', v.revision, 'correction', v.correction, 'effective_on', v.effective_on,
					'recorded_at', v.recorded_at, 'action', v.action, 'plan', v.plan,
					'result_ids', ARRAY(SELECT l.result_id FROM supplement_evidence l
						JOIN examination_results r ON (r.owner_id,r.id)=(l.owner_id,l.result_id)
						WHERE (l.owner_id,l.supplement_id,l.revision)=(v.owner_id,v.supplement_id,v.revision)
						AND `+confirmedResult+` ORDER BY l.result_id)
				) ORDER BY v.revision)
				FROM supplement_revisions v WHERE v.owner_id=s.owner_id AND v.supplement_id=s.id
			), '[]'::jsonb)
		FROM supplements s WHERE owner_id=$1
		ORDER BY name, created_at DESC
	`, auth.OwnerID(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []Supplement{}
	for rows.Next() {
		item, err := scanSupplement(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) Create(ctx context.Context, params CreateParams) (Supplement, error) {
	var item Supplement
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Account erasure takes the exclusive lock before scanning this owner's products.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared('supplements'::regclass::int,$1)", auth.OwnerID(ctx)); err != nil {
			return err
		}
		row := tx.QueryRow(ctx, `
		INSERT INTO supplements (name, value_text, frequency, notes, owner_id)
		SELECT $1, $2, $3, $4, id FROM users WHERE id=$5
		RETURNING id, name, value_text, frequency, notes, created_at, updated_at, '[]'::jsonb
	`, params.Name, params.Value, params.Frequency, params.Notes, auth.OwnerID(ctx))
		var err error
		item, err = scanSupplement(row)
		if err != nil || params.Start == nil {
			return err
		}
		v, err := insertRevision(ctx, tx, item.ID, 1, *params.Start)
		if err != nil {
			return err
		}
		item.History = append(item.History, v)
		return nil
	})
	return item, err
}

func scanSupplement(row pgx.Row) (Supplement, error) {
	var item Supplement
	var createdAt time.Time
	var updatedAt time.Time
	if err := row.Scan(
		&item.ID,
		&item.Name,
		&item.Value,
		&item.Frequency,
		&item.Notes,
		&createdAt,
		&updatedAt,
		&item.History,
	); err != nil {
		return Supplement{}, fmt.Errorf("scan supplement: %w", err)
	}
	item.CreatedAt = createdAt.Format(time.RFC3339)
	item.UpdatedAt = updatedAt.Format(time.RFC3339)
	return item, nil
}
