package journal

import (
	"errors"
	"mime"
	"net/http"
	"reflect"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
)

type handler struct {
	pool    *pgxpool.Pool
	adapter AggregateAdapter
}

func Register(r chi.Router, pool *pgxpool.Pool, bot *Telegram, comparisons ...ComparisonAdapter) {
	RegisterWithSignals(r, pool, bot, nil, comparisons...)
}

// RegisterWithSignals adds optional, owner-scoped daily evidence to the journal timeline.
func RegisterWithSignals(r chi.Router, pool *pgxpool.Pool, bot *Telegram, adapter AggregateAdapter, comparisons ...ComparisonAdapter) {
	h := handler{pool: pool, adapter: adapter}
	h.registerClients(r)
	registerComparisons(r, pool, bot, comparisons...)
	r.Method(http.MethodGet, "/api/journal/timeline", auth.RequireSession(http.HandlerFunc(h.timeline)))
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		r.Method(method, "/api/consents", auth.RequireSession(http.HandlerFunc(h.consent)))
		r.Method(method, "/api/journal", auth.RequireSession(http.HandlerFunc(h.entries)))
		r.Method(method, "/api/journal/telegram", auth.RequireSession(telegramHandler{pool, bot}))
	}
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	content, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	return err == nil && content == "application/json" && r.URL.RawQuery == "" && httputil.DecodeJSON(r, target) == nil
}

func respond(w http.ResponseWriter, value any, err error) {
	switch {
	case err == nil:
		httputil.WriteJSON(w, http.StatusOK, value)
	case errors.Is(err, ErrConflict):
		httputil.WriteDetailError(w, http.StatusConflict, "Revision conflict. Refresh history.")
	case errors.Is(err, ErrDenied):
		httputil.WriteDetailError(w, http.StatusForbidden, "Consent required")
	default:
		httputil.WriteDetailError(w, http.StatusInternalServerError, "Journal unavailable")
	}
}

func (h handler) consent(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	ctx := r.Context()
	owner := auth.OwnerID(ctx)
	if r.Method == http.MethodGet && r.URL.RawQuery == "" {
		result, err := consents(ctx, h.pool, owner)
		respond(w, result, err)
		return
	}
	var req struct {
		AccountID int `json:"account_id"`
		Scope
		History  string `json:"history,omitempty"`
		Granted  *bool  `json:"granted"`
		Revision int32  `json:"revision"`
	}
	if !decode(w, r, &req) || req.AccountID != owner || req.Granted == nil || req.Revision < 1 || !slices.Contains(catalog, req.Scope) {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid consent")
		return
	}
	reporting := req.Scope == (Scope{"telegram", "reporting"}) && *req.Granted
	if reporting && req.History != "all" && req.History != "new" || !reporting && req.History != "" {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid reporting history")
		return
	}
	c := Consent{Scope: req.Scope, Granted: *req.Granted, Revision: req.Revision, History: req.History}
	respond(w, c, change(ctx, h.pool, owner, c))
}

func (h handler) entries(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	ctx := r.Context()
	owner := auth.OwnerID(ctx)
	if r.Method == http.MethodGet {
		q := r.URL.Query()
		from, to, history := q.Get("from"), q.Get("to"), q.Get("history")
		_, startErr := time.Parse(time.DateOnly, from)
		_, endErr := time.Parse(time.DateOnly, to)
		if startErr != nil || endErr != nil || from > to || from < "0001-01-01" ||
			(history != "" && history != "true" && history != "false") {
			httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid journal dates")
			return
		}
		result, err := list(ctx, h.pool, owner, from, to, history == "true")
		respond(w, result, err)
		return
	}
	var req struct {
		AccountID int   `json:"account_id"`
		Entry     Entry `json:"entry"`
	}
	if !decode(w, r, &req) || req.AccountID != owner || !req.Entry.validManual() {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid journal entry")
		return
	}
	respond(w, req.Entry, save(ctx, h.pool, owner, req.Entry))
}

func (e *Entry) validManual() bool {
	if e.Source == "device" {
		return e.Revision > 1 && e.validDevice()
	}
	return (e.Source == "doctorine" || (e.Source == "telegram" && e.Withdrawn)) && e.validEntry()
}

func (e *Entry) validEntry() bool {
	if !clientID.MatchString(e.ClientID) || e.Revision < 1 || (e.Kind == "context" && e.Source != "doctorine") {
		return false
	}
	if e.Withdrawn {
		return reflect.DeepEqual(e.Observation, Observation{})
	}
	if len(e.Scores) == 0 {
		e.Scores = nil
	}
	return e.validate()
}
