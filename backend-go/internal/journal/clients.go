package journal

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
)

const devicePrefix = "dsync_"

type healthStatus struct {
	Cursor   int64     `json:"cursor"`
	LastSync time.Time `json:"last_sync"`
}

type client struct {
	ID        int                     `json:"id"`
	AccountID int                     `json:"account_id"`
	Scopes    map[string]int32        `json:"scopes"`
	CreatedAt time.Time               `json:"created_at"`
	ExpiresAt time.Time               `json:"expires_at"`
	LastSync  *time.Time              `json:"last_sync"`
	RevokedAt *time.Time              `json:"revoked_at"`
	Cursor    int64                   `json:"cursor"`
	HealthKit map[string]healthStatus `json:"healthkit,omitempty"`
	Token     string                  `json:"token,omitempty"`
}

func (h handler) registerClients(r chi.Router) {
	r.Method(http.MethodGet, "/api/sync/clients", auth.RequireSession(http.HandlerFunc(h.clients)))
	r.Method(http.MethodPost, "/api/sync/clients", auth.RequireSession(http.HandlerFunc(h.enroll)))
	r.Method(http.MethodPost, "/api/sync/clients/revoke", auth.RequireSession(http.HandlerFunc(h.revoke)))
	r.Method(http.MethodGet, "/api/sync/aggregates", auth.RequireSession(http.HandlerFunc(h.aggregates)))
	r.Method(http.MethodPost, "/api/sync/aggregates", auth.RequireSession(http.HandlerFunc(h.correctAggregate)))
	r.Method(http.MethodPost, "/api/sync/pressures", auth.RequireSession(http.HandlerFunc(h.correctPressure)))
}

func (h handler) clients(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid request")
		return
	}
	rows, err := h.pool.Query(r.Context(), `SELECT id,owner_id,scopes,created_at,expires_at,last_sync,revoked_at,cursor,
 (SELECT jsonb_object_agg('healthkit_' || s.metric, jsonb_build_object('cursor',s.cursor,'last_sync',s.last_sync))
  FROM healthkit_streams s WHERE (s.owner_id,s.sync_client_id)=(c.owner_id,c.id))
 FROM sync_clients c WHERE owner_id=$1 ORDER BY id DESC`, auth.OwnerID(r.Context()))
	if err != nil {
		respond(w, nil, err)
		return
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (client, error) {
		var c client
		err := row.Scan(&c.ID, &c.AccountID, &c.Scopes, &c.CreatedAt, &c.ExpiresAt, &c.LastSync, &c.RevokedAt, &c.Cursor, &c.HealthKit)
		return c, err
	})
	respond(w, list, err)
}

// Bind every grant to the exact consent shown when it was approved.
func checkPurpose(ctx context.Context, tx pgx.Tx, owner int, purpose string, revision int32) error {
	scope := Scope{"device", purpose}
	if purpose == "journal" {
		scope.Source = "doctorine"
	} else if purpose != "pressure" && aggregateLimits[purpose] == nil && !healthPurpose(purpose) {
		return ErrDenied
	}
	if revision < 1 {
		return ErrDenied
	}
	current, err := consentRevision(ctx, tx, owner, scope)
	if err != nil {
		return err
	}
	if current != revision {
		return ErrDenied
	}
	return nil
}

func (h handler) enroll(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AccountID int              `json:"account_id"`
		Scopes    map[string]int32 `json:"scopes"`
	}
	ctx := r.Context()
	owner := auth.OwnerID(ctx)
	if !decodeUpload(w, r, 8192, &req) || req.AccountID != owner || len(req.Scopes) == 0 || mixedHealthScopes(req.Scopes) {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid client grant")
		return
	}
	raw, _, err := auth.GenerateSessionToken()
	if err != nil {
		respond(w, nil, err)
		return
	}
	c := client{AccountID: owner, Scopes: req.Scopes, Token: devicePrefix + raw}
	err = pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		if err := lockOwner(ctx, tx, owner); err != nil {
			return err
		}
		for purpose, revision := range req.Scopes {
			if err := checkPurpose(ctx, tx, owner, purpose, revision); err != nil {
				return err
			}
		}
		return tx.QueryRow(ctx, `INSERT INTO sync_clients(owner_id,token_hash,scopes)
 VALUES($1,$2,$3) RETURNING id,created_at,expires_at`, owner, auth.HashSessionToken(c.Token), c.Scopes).Scan(&c.ID, &c.CreatedAt, &c.ExpiresAt)
	})
	respond(w, c, err)
}

func (h handler) revoke(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AccountID int `json:"account_id"`
		ID        int `json:"id"`
	}
	owner := auth.OwnerID(r.Context())
	if !decodeUpload(w, r, 8192, &req) || req.AccountID != owner || req.ID < 1 || req.ID > 2147483647 {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid client")
		return
	}
	var id int
	err := h.pool.QueryRow(r.Context(), `UPDATE sync_clients SET revoked_at=coalesce(revoked_at,clock_timestamp())
 WHERE owner_id=$1 AND id=$2 RETURNING id`, owner, req.ID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrDenied
	}
	respond(w, id, err)
}
