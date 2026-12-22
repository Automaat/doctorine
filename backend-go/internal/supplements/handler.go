package supplements

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/healthstatus"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
	"github.com/Automaat/doctorine/backend-go/internal/treatments"
)

type Handler struct {
	store  *Store
	logger *slog.Logger
}

func NewHandler(store *Store, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{store: store, logger: logger}
}

type createRequest struct {
	Name      string  `json:"name"`
	Value     string  `json:"value"`
	Frequency string  `json:"frequency"`
	Notes     *string `json:"notes"`
	Start     *Change `json:"start"`
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.List(r.Context())
	if err != nil {
		h.logger.Error("list supplements", "err", err)
		httputil.WriteDetailError(w, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, items)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	params, detail := validateCreate(req)
	if detail != "" {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, detail)
		return
	}
	item, err := h.store.Create(r.Context(), params)
	if err != nil {
		writeError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, item)
}

func validateCreate(req createRequest) (CreateParams, string) {
	name := healthstatus.CleanString(req.Name)
	if name == "" {
		return CreateParams{}, "Name is required"
	}
	if len(name) > 200 {
		return CreateParams{}, "Name must be 200 characters or fewer"
	}
	value := healthstatus.CleanString(req.Value)
	if value == "" && req.Start == nil {
		return CreateParams{}, "Value is required"
	}
	if len(value) > 120 {
		return CreateParams{}, "Value must be 120 characters or fewer"
	}
	frequency := healthstatus.CleanString(req.Frequency)
	if frequency == "" && req.Start == nil {
		return CreateParams{}, "Frequency is required"
	}
	if len(frequency) > 120 {
		return CreateParams{}, "Frequency must be 120 characters or fewer"
	}
	if req.Start != nil {
		if req.Start.Action != "start" || req.Start.Correction {
			return CreateParams{}, "First action must be start"
		}
		if detail := req.Start.validate(); detail != "" {
			return CreateParams{}, detail
		}
	}
	return CreateParams{
		Start:     req.Start,
		Name:      name,
		Value:     value,
		Frequency: frequency,
		Notes:     cleanOptional(req.Notes),
	}, ""
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		httputil.WriteDetailError(w, http.StatusNotFound, "Supplement not found")
	case errors.Is(err, errEvidence):
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "Confirmed result unavailable")
	case errors.Is(err, errConflict):
		httputil.WriteDetailError(w, http.StatusConflict, "Check the latest revision and effective date, then refresh and try again.")
	default:
		httputil.WriteDetailError(w, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (h *Handler) Revise(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 32)
	if err != nil || id <= 0 {
		writeError(w, pgx.ErrNoRows)
		return
	}
	var req struct {
		Change
		Revision *int `json:"revision"`
	}
	if httputil.DecodeJSON(r, &req) != nil || req.Revision == nil {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Send the current revision")
		return
	}
	if detail := req.validate(); detail != "" {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, detail)
		return
	}
	item, err := h.store.Revise(r.Context(), int(id), *req.Revision, req.Change)
	if err != nil {
		writeError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) Evidence(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.Evidence(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, items)
}

func (h *Handler) Preview(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	if !validDate(from) || from > "9999-12-25" {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "Enter a local start date")
		return
	}
	items, err := h.store.List(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	events, err := treatments.NewStore(h.store.pool).List(r.Context(), auth.OwnerID(r.Context()), treatments.Filter{})
	if err != nil {
		writeError(w, err)
		return
	}
	date, _ := time.Parse(time.DateOnly, from)
	days := make([]Day, 7)
	for i := range days {
		local := date.AddDate(0, 0, i)
		days[i] = PreviewDay(items, local)
		days[i].Levothyroxine = tabletTimes(events, local)
	}
	httputil.WriteJSON(w, http.StatusOK, days)
}

func cleanOptional(value *string) *string {
	if value == nil {
		return nil
	}
	return healthstatus.NilIfEmpty(*value)
}
