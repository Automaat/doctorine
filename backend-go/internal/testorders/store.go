package testorders

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/healthstatus"
)

var (
	ErrConflict     = errors.New("order revision or request conflict")
	ErrInvalidMatch = errors.New("invalid order match")
	ErrNotFound     = errors.New("test order not found")
	// ErrExaminationNotFound is returned when linking an order to an examination
	// id that does not exist (the FK rejects it).
	ErrExaminationNotFound = errors.New("examination not found")
)

const orderColumns = `id, source, test_keys, reason, status, requested_on, due_on,
	examination_id, notes, created_at, updated_at, requirements, cadence_months,
    manual_only, preparation, date_source, previous_id, completed_on, evidence_ids, revision,
    (now() AT TIME ZONE COALESCE(supplement_zone,'utc'))::date,supplement_id,supplement_revision,supplement_digest`

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) Create(ctx context.Context, params CreateParams) (Order, error) {
	payload, err := json.Marshal(params)
	if err != nil {
		return Order{}, err
	}
	if params.RequestKey == nil {
		payload = nil
	}
	row := s.pool.QueryRow(ctx, `
        INSERT INTO test_orders (source,test_keys,reason,due_on,notes,requirements,cadence_months,
            manual_only,preparation,request_key,request_payload,requested_on,owner_id)
        VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,COALESCE($12,(now() AT TIME ZONE 'utc')::date),$13)
        ON CONFLICT (owner_id,request_key) DO NOTHING
        RETURNING `+orderColumns, params.Source, params.TestKeys, params.Reason, params.DueOn, params.Notes,
		params.Requirements, params.CadenceMonths, params.ManualOnly, params.Preparation, params.RequestKey, payload, params.StartsOn, auth.OwnerID(ctx))
	order, err := scanOrder(row)
	if !errors.Is(err, pgx.ErrNoRows) {
		return order, err
	}
	order, err = scanOrder(s.pool.QueryRow(ctx, `SELECT `+orderColumns+` FROM test_orders
        WHERE owner_id=$3 AND request_key=$1 AND request_payload=$2`, params.RequestKey, payload, auth.OwnerID(ctx)))
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrConflict
	}
	return order, err
}

type orderReader interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

// List returns orders, newest first. An empty status returns every order.
func (s *Store) List(ctx context.Context, status string) ([]Order, error) {
	return listOrders(ctx, s.pool, status)
}

func listOrders(ctx context.Context, reader orderReader, status string) ([]Order, error) {
	rows, err := reader.Query(ctx, `
		SELECT `+orderColumns+`
		FROM test_orders
		WHERE owner_id=$2 AND ($1 = '' OR status = $1)
		  AND (status <> 'requested' OR current_review(test_orders))
		ORDER BY requested_on DESC, id DESC
	`, status, auth.OwnerID(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	orders := []Order{}
	for rows.Next() {
		order, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		orders = append(orders, order)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := attachCandidates(ctx, reader, orders); err != nil {
		return nil, err
	}
	return orders, nil
}

// Cancel is idempotent and never rewrites a completed cycle.
func (s *Store) Cancel(ctx context.Context, id int) error {
	status := StatusCanceled
	_, err := s.Update(ctx, id, UpdateParams{Status: &status})
	return err
}

func scanOrder(row pgx.Row) (Order, error) {
	var order Order
	var reason pgtype.Text
	var requestedOn pgtype.Date
	var dueOn, completedOn, today pgtype.Date
	var examinationID pgtype.Int4
	var notes pgtype.Text
	var createdAt time.Time
	var updatedAt time.Time
	if err := row.Scan(
		&order.ID,
		&order.Source,
		&order.TestKeys,
		&reason,
		&order.Status,
		&requestedOn,
		&dueOn,
		&examinationID,
		&notes,
		&createdAt,
		&updatedAt, &order.Requirements, &order.CadenceMonths, &order.ManualOnly, &order.Preparation,
		&order.DateSource, &order.PreviousID, &completedOn, &order.EvidenceIDs, &order.Revision, &today,
		&order.SupplementID, &order.SupplementRevision, &order.SupplementDigest,
	); err != nil {
		return Order{}, fmt.Errorf("scan test order: %w", err)
	}
	order.CompletedOn = healthstatus.FormatDate(completedOn)
	order.Today = healthstatus.FormatRequiredDate(today)
	order.Candidates = []Candidate{}
	if len(order.Requirements) == 0 {
		for _, key := range order.TestKeys {
			order.Requirements = append(order.Requirements, []string{key})
		}
	}
	order.Reason = pgTextPtr(reason)
	order.RequestedOn = healthstatus.FormatRequiredDate(requestedOn)
	order.DueOn = healthstatus.FormatDate(dueOn)
	order.ExaminationID = int4Ptr(examinationID)
	order.Notes = pgTextPtr(notes)
	order.CreatedAt = createdAt.Format(time.RFC3339)
	order.UpdatedAt = updatedAt.Format(time.RFC3339)
	if order.TestKeys == nil {
		order.TestKeys = []string{}
	}
	return order, nil
}

func pgTextPtr(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

func int4Ptr(value pgtype.Int4) *int {
	if !value.Valid {
		return nil
	}
	v := int(value.Int32)
	return &v
}

// History returns the original schedule and each subsequent revision, newest first.
func (s *Store) History(ctx context.Context) ([]json.RawMessage, error) {
	rows, err := s.pool.Query(ctx, `SELECT snapshot || jsonb_build_object('changed_at',changed_at,
            'available_evidence_ids',ARRAY(
                SELECT e.id FROM examinations e WHERE e.owner_id=$1
                AND e.id IN (SELECT value::int FROM jsonb_array_elements_text(snapshot->'evidence_ids'))
            ))
        FROM test_order_history WHERE order_id IN (SELECT id FROM test_orders WHERE owner_id=$1)
        ORDER BY changed_at DESC,revision DESC,order_id DESC`, auth.OwnerID(ctx))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[json.RawMessage])
}
