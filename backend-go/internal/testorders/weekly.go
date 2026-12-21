package testorders

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
)

// ReviewPlan checks ownership in the same snapshot as the legacy orders and results.
func ReviewPlan(ctx context.Context, tx pgx.Tx, owner int) ([]Order, bool, error) {
	var soleAdmin bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT FROM users WHERE id=$1 AND is_admin AND NOT EXISTS (SELECT FROM users WHERE id<>$1)
	)`, owner).Scan(&soleAdmin)
	if err != nil || !soleAdmin {
		return nil, false, err
	}
	orders, err := listOrders(ctx, tx, StatusRequested)
	return orders, true, err
}

// WeeklyPlan keeps legacy orders and their evidence out of multi-account reviews.
func (s *Store) WeeklyPlan(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, ok := auth.UserFrom(ctx)
	if !ok || user == nil {
		httputil.WriteDetailError(w, http.StatusUnauthorized, "Not authenticated")
		return
	}
	var soleAdmin bool
	var orders []Order
	// Read ownership, orders and candidate results from one snapshot.
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, s.pool, opts, func(tx pgx.Tx) error {
		var err error
		orders, soleAdmin, err = ReviewPlan(ctx, tx, user.ID)
		return err
	})
	switch {
	case err != nil:
		httputil.WriteDetailError(w, http.StatusInternalServerError, "Cannot load plan")
	case !soleAdmin:
		httputil.WriteDetailError(w, http.StatusForbidden, "Plan ownership unavailable")
	default:
		httputil.WriteJSON(w, http.StatusOK, orders)
	}
}
