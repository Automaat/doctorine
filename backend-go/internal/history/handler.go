package history

import (
	"context"
	"net/http"
	"regexp"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
)

type Handler struct {
	Pool *pgxpool.Pool
}

type query struct {
	Question string `json:"question"`
	TestKey  string `json:"test_key"`
}

type answer struct {
	Message string   `json:"message"`
	Keys    []string `json:"keys,omitempty"`
	Results []result `json:"results,omitempty"`
	Events  []event  `json:"events,omitempty"`
}

var validKey = regexp.MustCompile(`^[a-z0-9_]{1,120}$`)

func (q query) supported() bool {
	switch q.Question {
	case "tests", "events":
		return q.TestKey == ""
	case "latest", "trend":
		return validKey.MatchString(q.TestKey)
	default:
		return false
	}
}

// ServeHTTP accepts fixed history questions. No imported field is an instruction.
func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	user, ok := auth.UserFrom(r.Context())
	if !ok || user == nil {
		httputil.WriteDetailError(w, http.StatusUnauthorized, "Not authenticated")
		return
	}

	var q query
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	if httputil.DecodeJSON(r, &q) != nil || !q.supported() || r.URL.RawQuery != "" {
		httputil.WriteDetailError(w, http.StatusBadRequest,
			"Only saved history questions are supported. I cannot diagnose, recommend treatment or doses, or make emergency decisions.")
		return
	}

	ctx := r.Context()
	var a answer

	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, h.Pool, opts, func(tx pgx.Tx) error {
		if q.Question == "events" {
			return a.recentEvents(ctx, tx, user.ID)
		}
		if q.Question == "tests" {
			return a.testKeys(ctx, tx)
		}
		return a.resultHistory(ctx, tx, q)
	})
	if err != nil {
		httputil.WriteDetailError(w, http.StatusInternalServerError, "Cannot load history")
	} else {
		httputil.WriteJSON(w, http.StatusOK, a)
	}
}

type event struct {
	ID          int     `json:"id"`
	Revision    int     `json:"revision"`
	Name        string  `json:"name"`
	Kind        string  `json:"kind"`
	EffectiveOn *string `json:"effective_on"`
	RecordedOn  string  `json:"recorded_on"`
}

func (a *answer) recentEvents(ctx context.Context, tx pgx.Tx, userID int) error {
	rows, err := tx.Query(ctx, `
		SELECT id, revision, name, kind, to_char(effective_on, 'YYYY-MM-DD'),
			to_char(recorded_at AT TIME ZONE 'UTC', 'YYYY-MM-DD')
		FROM (
			SELECT DISTINCT ON (id) id, revision, name, kind, effective_on, recorded_at
			FROM treatment_events WHERE user_id = $1 ORDER BY id, revision DESC
		) current_events
		ORDER BY recorded_at DESC, id DESC LIMIT 10`, userID)
	if err != nil {
		return err
	}
	a.Events, err = pgx.CollectRows(rows, pgx.RowToStructByPos[event])
	a.Message = "Up to 10 treatment events, most recently recorded or corrected first."
	if len(a.Events) == 0 {
		a.Message = "No treatment events recorded."
	}
	return err
}

func (a *answer) testKeys(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT r.test_key FROM examination_results r
		WHERE r.owner_id=$1 AND `+confirmedResult+` ORDER BY r.test_key`, auth.OwnerID(ctx))
	if err != nil {
		return err
	}
	a.Keys, err = pgx.CollectRows(rows, pgx.RowTo[string])
	if len(a.Keys) == 0 {
		a.Message = "No confirmed results recorded."
	}
	return err
}
