package treatments

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
)

type Handler struct {
	store  *Store
	logger *slog.Logger
}

func NewHandler(store *Store, logger *slog.Logger) *Handler {
	return &Handler{store: store, logger: logger}
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFrom(r.Context())
	if !ok {
		httputil.WriteDetailError(w, http.StatusUnauthorized, "Not authenticated")
		return
	}
	filter, ok := parseFilter(r.URL.RawQuery)
	if !ok {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "Invalid event selection or date range")
		return
	}
	events, err := h.store.List(r.Context(), user.ID, filter)
	if err != nil {
		h.internalError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, events)
}

func parseFilter(raw string) (Filter, bool) {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return Filter{}, false
	}
	var filter Filter
	for key, items := range values {
		switch key {
		case "id":
			for _, item := range items {
				id, ok := positiveID(item)
				if !ok {
					return Filter{}, false
				}
				filter.IDs = append(filter.IDs, id)
			}
		case "from", "to":
			if len(items) != 1 || !validDate(items[0]) {
				return Filter{}, false
			}
			if key == "from" {
				filter.From = &items[0]
			} else {
				filter.To = &items[0]
			}
		default:
			return Filter{}, false
		}
	}
	return filter, filter.From == nil || filter.To == nil || *filter.From <= *filter.To
}

func positiveID(value string) (int32, bool) {
	id, err := strconv.ParseInt(value, 10, 32)
	return int32(id), err == nil && id > 0
}

func validDate(value string) bool {
	date, err := time.Parse(time.DateOnly, value)
	return err == nil && date.Year() > 0
}

func (h *Handler) Revisions(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFrom(r.Context())
	if !ok {
		httputil.WriteDetailError(w, http.StatusUnauthorized, "Not authenticated")
		return
	}
	id, ok := positiveID(chi.URLParam(r, "id"))
	if !ok {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "Invalid event ID")
		return
	}
	events, err := h.store.Revisions(r.Context(), user.ID, id)
	if err != nil {
		h.internalError(w, err)
		return
	}
	if len(events) == 0 {
		httputil.WriteDetailError(w, http.StatusNotFound, "Event not found")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, events)
}

func (d *Details) validate() string {
	d.Name = strings.TrimSpace(d.Name)
	d.Instructions = strings.TrimSpace(d.Instructions)
	switch {
	case d.Name == "" || utf8.RuneCountInString(d.Name) > 200 || strings.ContainsRune(d.Name, 0):
		return "Enter a treatment name of up to 200 characters"
	case d.Kind != "start" && d.Kind != "change" && d.Kind != "stop":
		return "Event kind must be start, change or stop"
	case d.EffectiveOn != nil && !validDate(*d.EffectiveOn):
		return "Use a valid YYYY-MM-DD date or null for an unknown date"
	case d.Instructions == "" || utf8.RuneCountInString(d.Instructions) > 4000 || strings.ContainsRune(d.Instructions, 0):
		return "Enter recorded instructions of up to 4000 characters"
	case d.DocumentID != nil && *d.DocumentID <= 0:
		return "Invalid document ID"
	}
	return ""
}

// A missing field must not clear a value in the next revision.
type nullableField[T any] struct {
	present bool
	value   *T
}

func (f *nullableField[T]) UnmarshalJSON(data []byte) error {
	f.present = true
	return json.Unmarshal(data, &f.value)
}

type eventRequest struct {
	Name         string                `json:"name"`
	Kind         string                `json:"kind"`
	EffectiveOn  nullableField[string] `json:"effective_on"`
	Instructions string                `json:"instructions"`
	DocumentID   nullableField[int32]  `json:"document_id"`
}

func (req eventRequest) details() (Details, string) {
	if !req.EffectiveOn.present {
		return Details{}, "Include effective_on or set it to null for an unknown date"
	}
	d := Details{
		Name: req.Name, Kind: req.Kind, EffectiveOn: req.EffectiveOn.value,
		Instructions: req.Instructions, DocumentID: req.DocumentID.value,
	}
	detail := d.validate()
	return d, detail
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFrom(r.Context())
	if !ok {
		httputil.WriteDetailError(w, http.StatusUnauthorized, "Not authenticated")
		return
	}
	var req eventRequest
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	d, detail := req.details()
	if detail != "" {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, detail)
		return
	}
	event, err := h.store.Create(r.Context(), user.ID, d)
	h.writeResult(w, event, err)
}

func (h *Handler) Correct(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFrom(r.Context())
	if !ok {
		httputil.WriteDetailError(w, http.StatusUnauthorized, "Not authenticated")
		return
	}
	id, ok := positiveID(chi.URLParam(r, "id"))
	if !ok {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "Invalid event ID")
		return
	}
	var req struct {
		eventRequest
		Revision int32 `json:"revision"`
	}
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if req.Revision <= 0 {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "Current revision is required")
		return
	}
	if !req.DocumentID.present {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "Include document_id or set it to null for no document")
		return
	}
	d, detail := req.details()
	if detail != "" {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, detail)
		return
	}
	event, err := h.store.Correct(r.Context(), user.ID, id, req.Revision, d)
	h.writeResult(w, event, err)
}

func (h *Handler) writeResult(w http.ResponseWriter, event Event, err error) {
	dbErr, isDBError := errors.AsType[*pgconn.PgError](err)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		httputil.WriteDetailError(w, http.StatusConflict, "Event changed or unavailable. Reload before correcting it.")
	case isDBError && dbErr.ConstraintName == "treatment_events_user_id_document_id_fkey":
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "Document not found")
	case err != nil:
		h.internalError(w, err)
	default:
		httputil.WriteJSON(w, http.StatusCreated, event)
	}
}

func (h *Handler) internalError(w http.ResponseWriter, err error) {
	if dbErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		h.logger.Error("treatment event query failed", "sqlstate", dbErr.Code)
	} else {
		h.logger.Error("treatment event query failed")
	}
	httputil.WriteDetailError(w, http.StatusInternalServerError, "Internal Server Error")
}
