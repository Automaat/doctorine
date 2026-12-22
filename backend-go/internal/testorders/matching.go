package testorders

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
)

// Candidate contains only the confirmed markers relevant to a single order.
type Candidate struct {
	ID   int      `json:"id"`
	Date string   `json:"date"`
	Keys []string `json:"keys"`
}

const confirmedResult = `(r.value_numeric IS NOT NULL OR NULLIF(btrim(r.value_text),'') IS NOT NULL)`

func attachCandidates(ctx context.Context, pool orderReader, orders []Order) error {
	pending := map[int]*Order{}
	ids := []int{}
	for i := range orders {
		if orders[i].Status == StatusRequested && !orders[i].ManualOnly {
			pending[orders[i].ID] = &orders[i]
			ids = append(ids, orders[i].ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := pool.Query(ctx, `
        SELECT o.id, e.id, to_char(e.exam_date,'YYYY-MM-DD'), array_agg(r.test_key ORDER BY r.test_key)
        FROM test_orders o JOIN examination_results r ON r.owner_id=o.owner_id AND r.test_key=ANY(o.test_keys)
        JOIN examinations e ON e.id=r.examination_id
        WHERE o.owner_id=$2 AND o.id=ANY($1)
            AND e.exam_date BETWEEN o.requested_on AND (now() AT TIME ZONE COALESCE(o.supplement_zone,'utc'))::date
            AND (o.supplement_id IS NULL OR e.created_at >= o.created_at)
            AND `+confirmedResult+`
        GROUP BY o.id,e.id ORDER BY e.exam_date DESC,e.id DESC`, ids, auth.OwnerID(ctx))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var c Candidate
		if err := rows.Scan(&id, &c.ID, &c.Date, &c.Keys); err != nil {
			return err
		}
		if order, ok := pending[id]; ok {
			order.Candidates = append(order.Candidates, c)
		}
	}
	return rows.Err()
}

func covers(groups [][]string, keys []string) bool {
	for _, group := range groups {
		if !slices.ContainsFunc(group, func(key string) bool { return slices.Contains(keys, key) }) {
			return false
		}
	}
	return len(groups) > 0
}

func loadEvidence(ctx context.Context, tx pgx.Tx, ids []int, orderID int) ([]Candidate, error) {
	rows, err := tx.Query(ctx, `
        SELECT e.id, to_char(e.exam_date,'YYYY-MM-DD'),
            ARRAY(SELECT r.test_key FROM examination_results r WHERE r.owner_id=e.owner_id AND r.examination_id=e.id AND `+confirmedResult+`)
        FROM examinations e WHERE e.owner_id=$2 AND e.id=ANY($1)
            AND NOT EXISTS (SELECT FROM test_orders o WHERE o.owner_id=e.owner_id AND o.id=$3
                AND o.supplement_id IS NOT NULL AND e.created_at < o.created_at)
        ORDER BY e.exam_date,e.id FOR SHARE`, ids, auth.OwnerID(ctx), orderID)
	if err != nil {
		return nil, err
	}
	exams, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Candidate])
	if err != nil {
		return nil, err
	}
	if len(exams) != len(ids) {
		return nil, ErrExaminationNotFound
	}
	return exams, nil
}

func (o Order) completionDate(exams []Candidate, manual *time.Time) (string, error) {
	if len(exams) == 0 {
		day := o.Today
		if manual != nil {
			day = manual.Format(time.DateOnly)
		}
		if day < o.RequestedOn || day > o.Today {
			return "", ErrInvalidMatch
		}
		return day, nil
	}
	if o.ManualOnly {
		return "", ErrInvalidMatch
	}
	keys := []string{}
	for _, exam := range exams {
		if exam.Date < o.RequestedOn || exam.Date > o.Today ||
			!slices.ContainsFunc(exam.Keys, func(key string) bool { return slices.Contains(o.TestKeys, key) }) {
			return "", ErrInvalidMatch
		}
		keys = append(keys, exam.Keys...)
	}
	if !covers(o.Requirements, keys) {
		return "", ErrInvalidMatch
	}
	return exams[len(exams)-1].Date, nil
}

// CompleteMatching never trusts notification keys over persisted results. One
// document covering multiple open cycles requires a user's explicit selection.
func (s *Store) CompleteMatching(ctx context.Context, examID int, keys []string) (int, error) {
	if len(keys) == 0 {
		return 0, nil
	}
	completed := 0
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		exams, err := loadEvidence(ctx, tx, []int{examID}, 0)
		if err != nil {
			return err
		}
		// Match the deletion trigger's lock order. A separate statement after
		// the wait gives READ COMMITTED a fresh view of reopened cycles.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock('test_orders'::regclass::bigint)`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT `+orderColumns+` FROM test_orders
            WHERE owner_id=$2 AND status='requested' AND NOT manual_only AND test_keys && $1::text[]
                AND current_review(test_orders)
            ORDER BY id FOR UPDATE`, exams[0].Keys, auth.OwnerID(ctx))
		if err != nil {
			return err
		}
		orders, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Order, error) { return scanOrder(row) })
		if err != nil {
			return err
		}
		var match *Order
		for i := range orders {
			if _, err := orders[i].completionDate(exams, nil); err != nil {
				continue
			}
			if match != nil {
				return nil
			}
			match = &orders[i]
		}
		// Reviews participate in ambiguity checks, but always require explicit confirmation.
		if match == nil || match.SupplementID != nil {
			return nil
		}
		var used bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM test_orders WHERE owner_id=$2 AND $1=ANY(evidence_ids))`, examID, auth.OwnerID(ctx)).Scan(&used); err != nil {
			return err
		}
		if used {
			return nil
		}
		if _, err := finishCycle(ctx, tx, *match, exams, nil, nil); err != nil {
			return err
		}
		completed = 1
		return nil
	})
	if err != nil {
		return 0, err
	}
	return completed, nil
}
