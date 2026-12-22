package supplements

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
)

const confirmedResult = `(r.value_numeric IS NOT NULL OR NULLIF(btrim(r.value_text),'') IS NOT NULL)`

var (
	errConflict = errors.New("schedule changed or effective date precedes latest revision")
	errEvidence = errors.New("confirmed result unavailable")
)

func (s *Store) Evidence(ctx context.Context) ([]Evidence, error) {
	rows, err := s.pool.Query(ctx, `SELECT r.id,r.examination_id,to_char(e.exam_date,'YYYY-MM-DD'),r.test_key,r.name
 FROM examination_results r JOIN examinations e ON (e.owner_id,e.id)=(r.owner_id,r.examination_id)
 WHERE r.owner_id=$1 AND `+confirmedResult+` ORDER BY e.exam_date DESC,r.id DESC`, auth.OwnerID(ctx))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Evidence])
}

func (s *Store) Revise(ctx context.Context, id, expected int, c Change) (Revision, error) {
	var result Revision
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		owner := auth.OwnerID(ctx)
		// Serialize writers before reading the latest revision, including the first plan on a legacy row.
		var locked int
		if err := tx.QueryRow(ctx, `SELECT id FROM supplements WHERE owner_id=$1 AND id=$2 FOR UPDATE`, owner, id).Scan(&locked); err != nil {
			return err
		}
		var rev int
		var action, date string
		err := tx.QueryRow(ctx, `SELECT revision,action,to_char(effective_on,'YYYY-MM-DD') FROM supplement_revisions
 WHERE owner_id=$1 AND supplement_id=$2 ORDER BY revision DESC LIMIT 1`, owner, id).Scan(&rev, &action, &date)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if rev != expected {
			return errConflict
		}
		if c.Correction {
			if rev == 0 || c.Action != action {
				return errConflict
			}
			// A correction replaces only the latest event. Its lower bound is
			// the last version of the preceding event, even after repeated edits.
			var tooEarly bool
			err = tx.QueryRow(ctx, `
				SELECT EXISTS (
					SELECT FROM supplement_revisions v
					WHERE owner_id=$1 AND supplement_id=$2 AND effective_on > $3::text::date
					  AND revision = (
						SELECT max(revision)-1 FROM supplement_revisions
						WHERE owner_id=$1 AND supplement_id=$2 AND NOT correction
					  )
				)`, owner, id, c.EffectiveOn).Scan(&tooEarly)
			if err != nil {
				return err
			}
			if tooEarly {
				return errConflict
			}
		} else if c.EffectiveOn < date || !allowed(action, c.Action) {
			return errConflict
		}
		// Examination deletion locks cycles before it removes linked results.
		if _, err := tx.Exec(ctx, `SELECT id FROM test_orders WHERE owner_id=$1 AND supplement_id=$2
		    AND status IN ('requested','completed') ORDER BY id FOR UPDATE`, owner, id); err != nil {
			return err
		}
		result, err = insertRevision(ctx, tx, id, rev+1, c)
		if err != nil {
			return err
		}
		if err = reconcileReviews(ctx, tx, id, result); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE supplements SET updated_at=now() AT TIME ZONE 'utc' WHERE owner_id=$1 AND id=$2`, owner, id)
		return err
	})
	return result, err
}

func reconcileReviews(ctx context.Context, tx pgx.Tx, id int, v Revision) error {
	owner := auth.OwnerID(ctx)
	if v.Correction && v.Plan != nil {
		// A completed review can reopen on evidence deletion. Carry the latest
		// cycle with the correction and invalidate a panel that now predates it.
		if _, err := tx.Exec(ctx, `WITH cycle AS (
		    SELECT o.id, EXISTS (
		        SELECT FROM examinations e WHERE e.owner_id=o.owner_id
		        AND e.id=ANY(o.evidence_ids) AND e.exam_date < $4::text::date
		    ) AS outdated
		    FROM test_orders o WHERE o.owner_id=$1 AND o.supplement_id=$2
		    ORDER BY o.id DESC LIMIT 1
		)
		UPDATE test_orders o SET supplement_revision=$3,
		    requested_on=greatest(o.requested_on,$4::text::date),
		    status=CASE WHEN cycle.outdated THEN 'requested' ELSE o.status END,
		    completed_on=CASE WHEN NOT cycle.outdated THEN o.completed_on END,
		    examination_id=CASE WHEN NOT cycle.outdated THEN o.examination_id END,
		    evidence_ids=CASE WHEN cycle.outdated THEN '{}' ELSE o.evidence_ids END
		    FROM cycle WHERE o.id=cycle.id AND o.status IN ('requested','completed')
		    AND o.supplement_revision=$3-1 AND $4::text::date <= (now() AT TIME ZONE o.supplement_zone)::date`,
			owner, id, v.Revision, v.EffectiveOn); err != nil {
			return err
		}
	}
	// Invalidate each remaining pending digest snapshot once under delivery's
	// row lock. Future transitions are rechecked on the stored local calendar.
	_, err := tx.Exec(ctx, `UPDATE test_orders SET status=CASE WHEN current_review(test_orders)
	    THEN status ELSE 'canceled' END
	    WHERE owner_id=$1 AND supplement_id=$2 AND status='requested' AND supplement_revision<>$3`, owner, id, v.Revision)
	return err
}

func insertRevision(ctx context.Context, tx pgx.Tx, id, revision int, c Change) (Revision, error) {
	owner := auth.OwnerID(ctx)
	var recorded time.Time
	err := tx.QueryRow(ctx, `
		INSERT INTO supplement_revisions(owner_id,supplement_id,revision,effective_on,action,plan,correction)
		VALUES($1,$2,$3,$4::text::date,$5,$6,$7) RETURNING recorded_at
	`, owner, id, revision, c.EffectiveOn, c.Action, c.Plan, c.Correction).Scan(&recorded)
	if err != nil {
		return Revision{}, err
	}
	if c.ResultIDs == nil {
		c.ResultIDs = []int{}
	}
	if len(c.ResultIDs) > 0 {
		tag, err := tx.Exec(ctx, `INSERT INTO supplement_evidence(owner_id,supplement_id,revision,result_id)
 SELECT $1,$2,$3,r.id FROM examination_results r
 WHERE r.owner_id=$1 AND r.id=ANY($4::int[]) AND `+confirmedResult+` FOR SHARE`, owner, id, revision, c.ResultIDs)
		if err != nil {
			return Revision{}, err
		}
		if tag.RowsAffected() != int64(len(c.ResultIDs)) {
			return Revision{}, errEvidence
		}
	}
	return Revision{Revision: revision, RecordedAt: recorded.UTC().Format(time.RFC3339Nano), Change: c}, nil
}
