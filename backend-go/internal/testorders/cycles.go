package testorders

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
)

// Update serializes changes to one cycle. Lock evidence before the order,
// matching the lock order of examination deletions.
func (s *Store) Update(ctx context.Context, id int, params UpdateParams) (Order, error) {
	var result Order
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		ids := params.EvidenceIDs
		if params.ExaminationID != nil {
			ids = []int{*params.ExaminationID}
		}
		var exams []Candidate
		var err error
		if len(ids) > 0 {
			exams, err = loadEvidence(ctx, tx, ids, id)
			if err != nil {
				return err
			}
		}
		order, err := scanOrder(tx.QueryRow(ctx, `SELECT `+orderColumns+` FROM test_orders
		    WHERE owner_id=$2 AND id=$1 AND current_review(test_orders) FOR UPDATE`, id, auth.OwnerID(ctx)))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		result, err = applyUpdate(ctx, tx, order, params, exams)
		return err
	})
	return result, err
}

func applyUpdate(ctx context.Context, tx pgx.Tx, o Order, p UpdateParams, exams []Candidate) (Order, error) {
	if p.review != (o.SupplementID != nil) {
		return Order{}, ErrConflict
	}
	if p.review && !validReviewAction(o, p) {
		return Order{}, ErrInvalidMatch
	}
	if p.Revision != nil && *p.Revision != o.Revision {
		return Order{}, ErrConflict
	}
	if o.Status != StatusRequested {
		if p.Status != nil && *p.Status == o.Status && p.Notes == nil && len(exams) == 0 && p.CompletedOn == nil {
			return o, nil
		}
		if p.Notes != nil && p.Status == nil && len(exams) == 0 && p.Plan == nil && p.DeferUntil == nil {
			return scanOrder(tx.QueryRow(ctx, `UPDATE test_orders SET notes=$2 WHERE id=$1 RETURNING `+orderColumns, o.ID, p.Notes))
		}
		return Order{}, ErrConflict
	}
	if plan := p.Plan; plan != nil {
		return scanOrder(tx.QueryRow(ctx, `
            UPDATE test_orders SET test_keys=$2,requirements=$3,
                reason=CASE WHEN supplement_id IS NULL THEN $4 ELSE reason END,due_on=$5,
                cadence_months=$6,manual_only=$7,preparation=$8,examination_id=NULL,
                supplement_digest=COALESCE($9,supplement_digest),
                date_source=CASE WHEN due_on IS DISTINCT FROM $5 THEN 'Edited' ELSE date_source END
            WHERE id=$1 RETURNING `+orderColumns, o.ID, plan.TestKeys, plan.Requirements, plan.Reason,
			plan.DueOn, plan.CadenceMonths, plan.ManualOnly, plan.Preparation, p.digest))
	}
	if p.DeferUntil != nil {
		day := p.DeferUntil.Format(time.DateOnly)
		if day <= o.Today || (o.DueOn != nil && day <= *o.DueOn) {
			return Order{}, ErrInvalidMatch
		}
		return scanOrder(tx.QueryRow(ctx, `UPDATE test_orders SET due_on=$2,date_source='Deferred'
            WHERE id=$1 RETURNING `+orderColumns, o.ID, p.DeferUntil))
	}
	if p.Status != nil && *p.Status == StatusCompleted {
		return finishCycle(ctx, tx, o, exams, p.CompletedOn, p.Notes)
	}
	if len(exams) > 0 {
		if _, err := o.completionDate(exams, nil); err != nil {
			return Order{}, err
		}
	}
	return scanOrder(tx.QueryRow(ctx, `
        UPDATE test_orders SET status=COALESCE($2,status),examination_id=COALESCE($3,examination_id),
            notes=COALESCE($4,notes) WHERE id=$1 RETURNING `+orderColumns, o.ID, p.Status, p.ExaminationID, p.Notes))
}

func finishCycle(ctx context.Context, tx pgx.Tx, o Order, exams []Candidate, manual *time.Time, notes *string) (Order, error) {
	day, err := o.completionDate(exams, manual)
	if err != nil {
		return Order{}, err
	}
	ids := make([]int, 0, len(exams))
	for _, exam := range exams {
		ids = append(ids, exam.ID)
	}
	completed, err := scanOrder(tx.QueryRow(ctx, `
        UPDATE test_orders SET status='completed',completed_on=$2,evidence_ids=$3,
            examination_id=($3::int[])[cardinality($3)],notes=COALESCE($4,notes)
        WHERE id=$1 RETURNING `+orderColumns, o.ID, day, ids, notes))
	if err != nil || o.CadenceMonths == 0 {
		return completed, err
	}
	source := "Manual confirmation"
	if len(ids) > 0 {
		source = "Examination"
	}
	explanation := fmt.Sprintf("%s %s + %d months", source, day, o.CadenceMonths)
	// Postgres clamps calendar intervals to month end, including Feb 29.
	_, err = tx.Exec(ctx, `
        INSERT INTO test_orders (owner_id,previous_id,source,test_keys,requirements,reason,requested_on,due_on,
            cadence_months,manual_only,preparation,date_source)
        SELECT owner_id,id,source,test_keys,requirements,reason,completed_on+1,
            (completed_on+make_interval(months=>cadence_months))::date,
            cadence_months,manual_only,preparation,$2
        FROM test_orders WHERE id=$1`, o.ID, explanation)
	return completed, err
}
