package testorders

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/healthstatus"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
)

var testKeyPattern = regexp.MustCompile(`^[a-z0-9_]+$`)

const maxTestKeys = 100

func Register(r chi.Router, store *Store, logger *slog.Logger) {
	h := NewHandler(store, logger)
	r.Post("/api/test-orders", h.Create)
	r.Get("/api/test-orders", h.List)
	r.Get("/api/weekly/plan", store.WeeklyPlan)
	r.Get("/api/test-orders/history", h.History)
	r.Patch("/api/test-orders/{id}", h.Update)
	r.Delete("/api/test-orders/{id}", h.Delete)
	r.Method(http.MethodPost, "/api/supplements/{id}/reviews", auth.RequireSession(http.HandlerFunc(store.CreateReview)))
	r.Method(http.MethodPatch, "/api/supplements/reviews/{id}", auth.RequireSession(http.HandlerFunc(h.UpdateReview)))
}

// Repository persists test orders.
type Repository interface {
	History(ctx context.Context) ([]json.RawMessage, error)
	Create(ctx context.Context, params CreateParams) (Order, error)
	List(ctx context.Context, status string) ([]Order, error)
	Update(ctx context.Context, id int, params UpdateParams) (Order, error)
	Cancel(ctx context.Context, id int) error
}

type Handler struct {
	store  Repository
	logger *slog.Logger
}

func NewHandler(store Repository, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{store: store, logger: logger}
}

type createRequest struct {
	StartsOn      *string    `json:"starts_on"`
	Requirements  [][]string `json:"requirements"`
	CadenceMonths int        `json:"cadence_months"`
	ManualOnly    bool       `json:"manual_only"`
	Preparation   string     `json:"preparation"`
	RequestKey    *string    `json:"request_key"`
	Source        string     `json:"source"`
	TestKeys      []string   `json:"test_keys"`
	Reason        *string    `json:"reason"`
	DueOn         *string    `json:"due_on"`
	Notes         *string    `json:"notes"`
}

type updateRequest struct {
	Digest        *bool          `json:"digest"`
	Revision      *int           `json:"revision"`
	Plan          *createRequest `json:"plan"`
	DeferUntil    *string        `json:"defer_until"`
	EvidenceIDs   []int          `json:"evidence_ids"`
	CompletedOn   *string        `json:"completed_on"`
	Status        *string        `json:"status"`
	ExaminationID *int           `json:"examination_id"`
	Notes         *string        `json:"notes"`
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
	order, err := h.store.Create(r.Context(), params)
	if errors.Is(err, ErrConflict) {
		httputil.WriteDetailError(w, http.StatusConflict, "Request key already in use")
		return
	}
	if err != nil {
		h.logger.Error("create test order", "err", err)
		httputil.WriteDetailError(w, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, order)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	status := healthstatus.CleanString(r.URL.Query().Get("status"))
	if status != "" && !validStatus(status) {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid status")
		return
	}
	orders, err := h.store.List(r.Context(), status)
	if err != nil {
		h.logger.Error("list test orders", "err", err)
		httputil.WriteDetailError(w, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, orders)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	h.update(w, r, false)
}

func (h *Handler) UpdateReview(w http.ResponseWriter, r *http.Request) {
	h.update(w, r, true)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request, review bool) {
	id, ok := parseID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var req updateRequest
	if err := httputil.DecodeJSON(r, &req); err != nil || (review && !reviewJSON(r)) {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	params, detail := validateUpdate(req)
	if req.Digest != nil && (!review || req.Plan == nil) {
		detail = "Set reminder consent when editing a review"
	}
	params.review, params.digest = review, req.Digest
	if detail != "" {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, detail)
		return
	}
	order, err := h.store.Update(r.Context(), id, params)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httputil.WriteDetailError(w, http.StatusNotFound, "Test order not found")
			return
		}
		if errors.Is(err, ErrConflict) {
			httputil.WriteDetailError(w, http.StatusConflict, "Order changed. Refresh the plan before retrying.")
			return
		}
		if errors.Is(err, ErrInvalidMatch) {
			httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "Check the cycle dates and required results")
			return
		}
		if errors.Is(err, ErrExaminationNotFound) {
			httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "Examination not found")
			return
		}
		h.logger.Error("update test order failed")
		httputil.WriteDetailError(w, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, order)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	if err := h.store.Cancel(r.Context(), id); err != nil {
		if errors.Is(err, ErrConflict) {
			httputil.WriteDetailError(w, http.StatusConflict, "Order already completed")
			return
		}
		if errors.Is(err, ErrNotFound) {
			httputil.WriteDetailError(w, http.StatusNotFound, "Test order not found")
			return
		}
		h.logger.Error("cancel test order", "err", err)
		httputil.WriteDetailError(w, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func validateCreate(req createRequest) (CreateParams, string) {
	if req.CadenceMonths < 0 || req.CadenceMonths > 1200 || len(req.Preparation) > 4000 {
		return CreateParams{}, "Invalid cadence or preparation"
	}
	if req.RequestKey != nil && (len(*req.RequestKey) > 128 || healthstatus.CleanString(*req.RequestKey) == "") {
		return CreateParams{}, "Invalid request key"
	}
	seen := map[string]bool{}
	for _, group := range req.Requirements {
		if len(req.TestKeys) > 0 || len(group) == 0 {
			return CreateParams{}, "Use non-empty requirements instead of test_keys"
		}
		for _, key := range group {
			if seen[key] || healthstatus.CleanString(key) != key {
				return CreateParams{}, "Use distinct test keys without spaces"
			}
			seen[key] = true
		}
	}
	for _, group := range req.Requirements {
		req.TestKeys = append(req.TestKeys, group...)
	}
	keys, detail := validateTestKeys(req.TestKeys)
	if detail != "" {
		return CreateParams{}, detail
	}
	source := healthstatus.CleanString(req.Source)
	if source == "" {
		source = "coach"
	}
	if len(source) > 40 {
		return CreateParams{}, "Source is too long"
	}
	var startsOn *time.Time
	if req.StartsOn != nil {
		day, err := time.Parse(time.DateOnly, *req.StartsOn)
		if err != nil || day.Year() == 0 || day.After(time.Now().UTC()) {
			return CreateParams{}, "Invalid cycle start"
		}
		startsOn = &day
	}
	var dueOn *time.Time
	if parsed, ok, err := healthstatus.ParseOptionalDate(req.DueOn, "due_on"); err != nil {
		return CreateParams{}, err.Error()
	} else if ok {
		dueOn = &parsed
	}
	return CreateParams{
		StartsOn:      startsOn,
		Source:        source,
		Requirements:  req.Requirements,
		CadenceMonths: req.CadenceMonths,
		Preparation:   healthstatus.CleanString(req.Preparation),
		ManualOnly:    req.ManualOnly,
		RequestKey:    req.RequestKey,
		TestKeys:      keys,
		Reason:        cleanOptional(req.Reason),
		DueOn:         dueOn,
		Notes:         cleanOptional(req.Notes),
	}, ""
}

func validateUpdate(req updateRequest) (UpdateParams, string) {
	params := UpdateParams{Revision: req.Revision, EvidenceIDs: req.EvidenceIDs}
	if req.Plan != nil || req.DeferUntil != nil {
		if req.Revision == nil || (req.Plan != nil && req.DeferUntil != nil) || req.Status != nil ||
			req.ExaminationID != nil || req.Notes != nil || req.CompletedOn != nil || req.EvidenceIDs != nil {
			return UpdateParams{}, "Edit or defer one revision at a time"
		}
		if req.Plan != nil {
			if req.Plan.StartsOn != nil || req.Plan.RequestKey != nil {
				return UpdateParams{}, "Cycle start and request key are fixed"
			}
			plan, detail := validateCreate(*req.Plan)
			params.Plan = &plan
			return params, detail
		}
		date, err := time.Parse(time.DateOnly, *req.DeferUntil)
		if err != nil {
			return UpdateParams{}, "Invalid deferral date"
		}
		params.DeferUntil = &date
		return params, ""
	}
	if req.Status != nil {
		status := healthstatus.CleanString(*req.Status)
		if !validStatus(status) {
			return UpdateParams{}, "Status must be requested, completed, or canceled"
		}
		params.Status = &status
	}
	if req.ExaminationID != nil {
		if *req.ExaminationID <= 0 {
			return UpdateParams{}, "examination_id must be positive"
		}
		params.ExaminationID = req.ExaminationID
	}
	if req.CompletedOn != nil || req.EvidenceIDs != nil {
		if params.Status == nil || *params.Status != StatusCompleted || req.ExaminationID != nil ||
			(req.CompletedOn != nil && req.EvidenceIDs != nil) {
			return UpdateParams{}, "Use one completion method"
		}
		if req.CompletedOn != nil {
			date, err := time.Parse(time.DateOnly, *req.CompletedOn)
			if err != nil {
				return UpdateParams{}, "Invalid completion date"
			}
			params.CompletedOn = &date
		} else if len(req.EvidenceIDs) == 0 || len(req.EvidenceIDs) > maxTestKeys {
			return UpdateParams{}, "Invalid evidence count"
		}
	}
	params.Notes = cleanOptional(req.Notes)
	if params.Status == nil && params.ExaminationID == nil && params.Notes == nil {
		return UpdateParams{}, "No fields to update"
	}
	return params, ""
}

func validateTestKeys(raw []string) ([]string, string) {
	if len(raw) == 0 {
		return nil, "test_keys is required"
	}
	if len(raw) > maxTestKeys {
		return nil, "test_keys cannot exceed 100 entries"
	}
	seen := map[string]bool{}
	keys := make([]string, 0, len(raw))
	for _, item := range raw {
		key := healthstatus.CleanString(item)
		if key == "" {
			return nil, "test_keys must not contain blanks"
		}
		if len(key) > 120 || !testKeyPattern.MatchString(key) {
			return nil, "test_keys must use lowercase letters, numbers, and underscores"
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		keys = append(keys, key)
	}
	return keys, ""
}

func validStatus(status string) bool {
	return status == StatusRequested || status == StatusCompleted || status == StatusCanceled
}

func cleanOptional(value *string) *string {
	if value == nil {
		return nil
	}
	return healthstatus.NilIfEmpty(*value)
}

func parseID(w http.ResponseWriter, raw string) (int, bool) {
	id, err := strconv.Atoi(raw)
	if err != nil || id <= 0 {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid id")
		return 0, false
	}
	return id, true
}

func (h *Handler) History(w http.ResponseWriter, r *http.Request) {
	history, err := h.store.History(r.Context())
	if err != nil {
		h.logger.Error("test order history", "err", err)
		httputil.WriteDetailError(w, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, history)
}
