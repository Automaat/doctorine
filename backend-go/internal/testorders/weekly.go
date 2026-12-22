package testorders

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
)

// ReviewPlan loads the authenticated account's orders and candidate results.
func ReviewPlan(ctx context.Context, tx pgx.Tx) ([]Order, error) {
	return listOrders(ctx, tx, StatusRequested)
}

func (s *Store) WeeklyPlan(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, ok := auth.UserFrom(ctx)
	if !ok || user == nil {
		httputil.WriteDetailError(w, http.StatusUnauthorized, "Not authenticated")
		return
	}

	var orders []Order
	// Read ownership, orders and candidate results from one snapshot.
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, s.pool, opts, func(tx pgx.Tx) error {
		var err error
		orders, err = ReviewPlan(ctx, tx)
		return err
	})
	if err != nil {
		httputil.WriteDetailError(w, http.StatusInternalServerError, "Cannot load plan")
	} else {
		httputil.WriteJSON(w, http.StatusOK, orders)
	}
}
