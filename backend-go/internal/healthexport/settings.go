package healthexport

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

const (
	sourceID    = "health-auto-export"
	profile     = "personal"
	tokenPrefix = "dhae_"
)

type handler struct{ pool *pgxpool.Pool }

type selection struct {
	Metrics  []string `json:"metrics"`
	Timezone string   `json:"timezone"`
}

type settings struct {
	selection
	Active    bool       `json:"active"`
	ExpiresAt *time.Time `json:"expires_at"`
	LastSync  *time.Time `json:"last_sync"`
	Token     string     `json:"token,omitempty"`
}

// Register keeps phone credentials out of the application's authentication paths.
func Register(r chi.Router, pool *pgxpool.Pool, store auth.Authenticator) {
	h := handler{pool}
	r.Route("/api/health-export", func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "no-store")
				next.ServeHTTP(w, r)
			})
		})
		r.Post("/daily", h.receive(true))
		r.Post("/individual", h.receive(false))
		r.Group(func(r chi.Router) {
			r.Use(auth.Authenticate(store), auth.RequireSession)
			r.Get("/settings", h.manage)
			r.Post("/settings", h.manage)
			r.Delete("/settings", h.manage)
			r.Delete("/token", h.revoke)
			r.Post("/repair", h.repair)
		})
	})
}

func (s selection) valid() bool {
	if len(s.Metrics) == 0 || len(s.Metrics) > len(supported) || s.Timezone == "" || s.Timezone == "Local" ||
		len(s.Timezone) > 100 || strings.ContainsAny(s.Timezone, "\\\x00") {
		return false
	}
	if _, err := time.LoadLocation(s.Timezone); err != nil {
		return false
	}
	for i, m := range s.Metrics {
		if _, ok := supported[m]; !ok || slices.Contains(s.Metrics[:i], m) {
			return false
		}
	}
	return true
}

func (h handler) manage(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFrom(r.Context())
	if !ok || user == nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	ctx := r.Context()
	var s settings
	switch r.Method {
	case http.MethodGet:
		err := h.pool.QueryRow(ctx, `SELECT metrics,timezone,expires_at,last_sync,
    token_hash IS NOT NULL AND expires_at>now() FROM health_export_connections WHERE owner_id=$1`, user.ID).
			Scan(&s.Metrics, &s.Timezone, &s.ExpiresAt, &s.LastSync, &s.Active)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			serverError(w)
			return
		}
	case http.MethodPost:
		raw := readBody(w, r, 4096)
		if raw == nil {
			return
		}
		if !httputil.ValidUploadJSON(raw) || decode(raw, &s.selection) != nil || !s.valid() {
			httputil.WriteDetailError(w, http.StatusBadRequest, "Select supported metrics and an IANA timezone")
			return
		}
		if err := h.issue(ctx, user.ID, &s); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				httputil.WriteDetailError(w, http.StatusConflict, "Delete this source before changing its timezone")
				return
			}
			serverError(w)
			return
		}
	case http.MethodDelete:
		if err := h.remove(ctx, user.ID); err != nil {
			serverError(w)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, s)
}

func (h handler) issue(ctx context.Context, owner int, s *settings) error {
	raw, _, err := auth.GenerateSessionToken()
	if err != nil {
		return err
	}
	s.Active = true
	s.Token = tokenPrefix + raw
	return h.pool.QueryRow(ctx, `
 INSERT INTO health_export_connections AS c (owner_id,token_hash,expires_at,metrics,timezone)
 VALUES ($1,$2,now()+interval '90 days',$3,$4)
 ON CONFLICT (owner_id) DO UPDATE SET token_hash=excluded.token_hash,
   expires_at=excluded.expires_at, metrics=excluded.metrics WHERE c.timezone=excluded.timezone
 RETURNING expires_at,last_sync`, owner, auth.HashSessionToken(s.Token), s.Metrics, s.Timezone).Scan(&s.ExpiresAt, &s.LastSync)
}

func (h handler) revoke(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFrom(r.Context())
	if !ok || user == nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if _, err := h.pool.Exec(r.Context(), `UPDATE health_export_connections SET token_hash=NULL WHERE owner_id=$1`, user.ID); err != nil {
		serverError(w)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handler) remove(ctx context.Context, owner int) error {
	return pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		// DELETE waits for active imports. Queued retries must recheck the token.
		tag, err := tx.Exec(ctx, "DELETE FROM health_export_connections WHERE owner_id=$1", owner)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return measurements.NewTxStore(tx).DeleteSource(ctx, owner, sourceID, profile)
	})
}

func serverError(w http.ResponseWriter) {
	httputil.WriteDetailError(w, http.StatusInternalServerError, "Cannot update Health Auto Export")
}
