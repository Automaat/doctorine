package withings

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

func (h Handler) Register(r chi.Router) {
	session := auth.RequireSession(h)
	r.Method(http.MethodGet, "/api/withings", session)
	r.Method(http.MethodDelete, "/api/withings", session)
	r.Method(http.MethodPost, "/api/withings/connect", session)
	r.Method(http.MethodGet, callbackPath, session)
	r.Method(http.MethodPost, "/api/withings/sync", session)
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	user, ok := auth.UserFrom(r.Context())
	if !ok {
		httputil.WriteDetailError(w, http.StatusUnauthorized, "Sign in required")
		return
	}
	if r.Method == http.MethodGet && r.URL.Path == "/api/withings" {
		s, err := h.status(r.Context(), user.ID)
		if err != nil {
			httputil.WriteDetailError(w, http.StatusInternalServerError, "Cannot read Withings settings")
			return
		}
		httputil.WriteJSON(w, http.StatusOK, s)
		return
	}
	// Finish token rotation or removal even if the browser navigates away.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 50*time.Second)
	defer cancel()
	if r.Method == http.MethodDelete {
		revoked, err := h.disconnect(ctx, user.ID)
		if err != nil {
			httputil.WriteDetailError(w, http.StatusInternalServerError, "Cannot remove Withings")
			return
		}
		httputil.WriteJSON(w, http.StatusOK, map[string]bool{"revoked": revoked})
		return
	}
	if h.Config == nil {
		httputil.WriteDetailError(w, http.StatusServiceUnavailable, "Withings unavailable")
		return
	}
	switch r.URL.Path {
	case callbackPath:
		q := r.URL.Query()
		code := q.Get("code")
		if q.Has("error") {
			code = ""
		}
		dest := "/settings?withings=failed"
		if h.connect(ctx, user.ID, q.Get("state"), code) == nil {
			dest = "/settings?withings=connected"
		}
		http.Redirect(w, r, dest, http.StatusSeeOther)
	case "/api/withings/connect":
		location, err := h.start(ctx, user.ID)
		if err != nil {
			httputil.WriteDetailError(w, http.StatusConflict, "Cannot start Withings connection")
			return
		}
		httputil.WriteJSON(w, http.StatusOK, map[string]string{"url": location})
	case "/api/withings/sync":
		err := h.sync(ctx, user.ID)
		var limit *rateLimitError
		switch {
		case err == nil:
			w.WriteHeader(http.StatusNoContent)
		case errors.Is(err, pgx.ErrNoRows):
			httputil.WriteDetailError(w, http.StatusConflict, "Connect Withings first")
		case errors.Is(err, errDenied):
			httputil.WriteDetailError(w, http.StatusForbidden, "Withings authorization expired")
		case errors.As(err, &limit):
			httputil.WriteDetailError(w, http.StatusTooManyRequests, "Retry Withings later")
		default:
			httputil.WriteDetailError(w, http.StatusBadGateway, "Withings sync failed")
		}
	}
}
