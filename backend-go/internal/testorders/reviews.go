package testorders

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
	"github.com/Automaat/doctorine/backend-go/internal/supplements"
)

type reviewRequest struct {
	Revision     int        `json:"revision"`
	Zone         string     `json:"zone"`
	Requirements [][]string `json:"requirements"`
	DueOn        string     `json:"due_on"`
	Digest       bool       `json:"digest"`
	RequestKey   string     `json:"request_key"`
}

func reviewJSON(r *http.Request) bool {
	content, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && content == "application/json"
}

func validReviewAction(o Order, p UpdateParams) bool {
	if p.Revision == nil || p.Notes != nil || p.ExaminationID != nil || p.CompletedOn != nil {
		return false
	}
	if plan := p.Plan; plan != nil {
		return plan.DueOn != nil && plan.DueOn.Format(time.DateOnly) >= o.RequestedOn && plan.CadenceMonths == 0 && !plan.ManualOnly
	}
	return p.DeferUntil != nil || (p.Status != nil && (*p.Status == StatusCanceled || (*p.Status == StatusCompleted && len(p.EvidenceIDs) > 0)))
}

// CreateReview binds a one-time evidence review to the effective schedule.
func (s *Store) CreateReview(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var req reviewRequest
	if !reviewJSON(r) || httputil.DecodeJSON(r, &req) != nil {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid review request")
		return
	}
	plan, detail := validateCreate(createRequest{Requirements: req.Requirements, DueOn: &req.DueOn, RequestKey: &req.RequestKey})
	if detail != "" || req.Revision < 1 || plan.DueOn == nil || plan.DueOn.Year() == 0 || len(req.Zone) > 100 {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "Choose valid tests, date and schedule")
		return
	}
	var order Order
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		order, err = createReview(ctx, tx, id, req, plan)
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		httputil.WriteDetailError(w, http.StatusNotFound, "Supplement not found")
	case errors.Is(err, ErrInvalidMatch):
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "Check the timezone and review date")
	case errors.Is(err, ErrConflict):
		httputil.WriteDetailError(w, http.StatusConflict, "Schedule or review changed. Refresh before retrying.")
	case err != nil:
		httputil.WriteDetailError(w, http.StatusInternalServerError, "Cannot save review")
	default:
		httputil.WriteJSON(w, http.StatusCreated, order)
	}
}

func createReview(ctx context.Context, tx pgx.Tx, id int, req reviewRequest, plan CreateParams) (Order, error) {
	owner := auth.OwnerID(ctx)
	var item supplements.Supplement
	if err := tx.QueryRow(ctx, `SELECT name FROM supplements WHERE owner_id=$1 AND id=$2 FOR UPDATE`, owner, id).Scan(&item.Name); err != nil {
		return Order{}, err
	}
	// A retry after completion or a schedule edit must never open a new cycle.
	existing, err := scanOrder(tx.QueryRow(ctx, `SELECT `+orderColumns+` FROM test_orders
 WHERE owner_id=$1 AND request_key=$2 AND supplement_id=$3 AND request_payload=$4`, owner, req.RequestKey, id, req))
	if !errors.Is(err, pgx.ErrNoRows) {
		return existing, err
	}
	var today string
	err = tx.QueryRow(ctx, `SELECT to_char(now() AT TIME ZONE name,'YYYY-MM-DD') FROM pg_timezone_names WHERE name=$1`, req.Zone).Scan(&today)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrInvalidMatch
	}
	if err != nil {
		return Order{}, err
	}
	if plan.DueOn.Format(time.DateOnly) < today {
		return Order{}, ErrInvalidMatch
	}
	err = tx.QueryRow(ctx, `SELECT coalesce(jsonb_agg(v ORDER BY v.revision),'[]') FROM supplement_revisions v
 WHERE owner_id=$1 AND supplement_id=$2`, owner, id).Scan(&item.History)
	if err != nil {
		return Order{}, err
	}
	v, ok := item.On(today)
	if !ok || v.Plan == nil || v.Revision != req.Revision {
		return Order{}, ErrConflict
	}
	// The previous zone may still be on yesterday's revision. Retire only
	// older cycles, atomically with the new review under the product lock.
	if _, err := tx.Exec(ctx, `UPDATE test_orders SET status='canceled'
 WHERE owner_id=$1 AND supplement_id=$2 AND supplement_revision<$3 AND status='requested'`,
		owner, id, req.Revision); err != nil {
		return Order{}, err
	}
	// The supplement row serializes competing creations with different retry keys.
	result, err := scanOrder(tx.QueryRow(ctx, `
 INSERT INTO test_orders(owner_id,supplement_id,supplement_revision,supplement_zone,supplement_digest,
 source,reason,test_keys,requirements,due_on,request_key,request_payload,requested_on)
 SELECT $1,$2,$3,$4,$5,'Supplement review',$6,$7,$8,$9,$10,$11,$12::text::date
 WHERE NOT EXISTS (SELECT FROM test_orders WHERE owner_id=$1 AND supplement_id=$2
 AND status='requested' AND current_review(test_orders))
 ON CONFLICT (owner_id,request_key) DO NOTHING RETURNING `+orderColumns,
		owner, id, req.Revision, req.Zone, req.Digest, item.Name, plan.TestKeys, plan.Requirements, plan.DueOn, req.RequestKey, req, today))
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrConflict
	}
	return result, err
}
