package treatments

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Automaat/doctorine/backend-go/internal/healthstatus"
)

type Event struct {
	ID       int `json:"id"`
	Revision int `json:"revision"`
	Details
	RecordedAt time.Time `json:"recorded_at"`
}

type Details struct {
	Name         string  `json:"name"`
	Kind         string  `json:"kind"`
	EffectiveOn  *string `json:"effective_on"`
	Instructions string  `json:"instructions"`
	DocumentID   *int32  `json:"document_id"`
}

type Filter struct {
	IDs  []int32
	From *string
	To   *string
}

type database interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type Store struct {
	pool database
}

func NewStore(pool database) *Store {
	return &Store{pool: pool}
}

const columns = "id, revision, name, kind, effective_on, instructions, document_id, recorded_at"

// List filters dates after selecting current revisions so an old date cannot resurrect a corrected event.
func (s *Store) List(ctx context.Context, userID int, filter Filter) ([]Event, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT * FROM (
			SELECT DISTINCT ON (id) `+columns+`
			FROM treatment_events
			WHERE user_id = $1 AND ($2::integer[] IS NULL OR id = ANY($2))
			ORDER BY id, revision DESC
		) current_events
		WHERE ($3::date IS NULL OR effective_on >= $3)
		  AND ($4::date IS NULL OR effective_on <= $4)
		ORDER BY effective_on NULLS LAST, id`, userID, filter.IDs, filter.From, filter.To)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanEvent)
}

func (s *Store) Revisions(ctx context.Context, userID int, id int32) ([]Event, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+columns+` FROM treatment_events
		WHERE user_id = $1 AND id = $2 ORDER BY revision`, userID, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanEvent)
}

func (s *Store) Create(ctx context.Context, userID int, d Details) (Event, error) {
	row := s.pool.QueryRow(ctx, `
		INSERT INTO treatment_events (user_id, name, kind, effective_on, instructions, document_id)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING `+columns, userID, d.Name, d.Kind, d.EffectiveOn, d.Instructions, d.DocumentID)
	return readEvent(row)
}

// Correct appends only to an owned revision. The primary key admits exactly one successor, even under concurrent edits.
func (s *Store) Correct(ctx context.Context, userID int, id int32, revision int32, d Details) (Event, error) {
	row := s.pool.QueryRow(ctx, `
		INSERT INTO treatment_events (id, revision, user_id, name, kind, effective_on, instructions, document_id)
		SELECT id, revision + 1, user_id, $4, $5, $6, $7, $8
		FROM treatment_events WHERE user_id = $1 AND id = $2 AND revision = $3
		ON CONFLICT (id, revision) DO NOTHING
		RETURNING `+columns, userID, id, revision, d.Name, d.Kind, d.EffectiveOn, d.Instructions, d.DocumentID)
	return readEvent(row)
}

func scanEvent(row pgx.CollectableRow) (Event, error) {
	return readEvent(row)
}

func readEvent(row pgx.Row) (Event, error) {
	var e Event
	var date pgtype.Date
	err := row.Scan(&e.ID, &e.Revision, &e.Name, &e.Kind, &date, &e.Instructions, &e.DocumentID, &e.RecordedAt)
	e.EffectiveOn = healthstatus.FormatDate(date)
	return e, err
}
