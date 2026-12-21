package visit

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
	"github.com/Automaat/doctorine/backend-go/internal/measurements"
	"github.com/Automaat/doctorine/backend-go/internal/testorders"
	"github.com/Automaat/doctorine/backend-go/internal/treatments"
)

type Handler struct {
	Pool *pgxpool.Pool
}

type period struct {
	from, to time.Time
	pressure bool
}

func parsePeriod(raw string) (period, bool) {
	q, err := url.ParseQuery(raw)
	if err != nil {
		return period{}, false
	}
	for key, values := range q {
		if len(values) != 1 || (key != "from" && key != "to" && key != "pressure") {
			return period{}, false
		}
	}
	from, e1 := time.Parse(time.DateOnly, q.Get("from"))
	to, e2 := time.Parse(time.DateOnly, q.Get("to"))
	pressure := q.Get("pressure") == "true"
	if e1 != nil || e2 != nil || from.Year() < 1 || to.Before(from) ||
		(q.Has("pressure") && !pressure && q.Get("pressure") != "false") ||
		(pressure && to.After(from.AddDate(0, 0, 30))) {
		return period{}, false
	}
	return period{from, to, pressure}, true
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	ctx := r.Context()
	user, ok := auth.UserFrom(ctx)
	if !ok || user == nil {
		httputil.WriteDetailError(w, http.StatusUnauthorized, "Not authenticated")
		return
	}
	p, ok := parsePeriod(r.URL.RawQuery)
	if !ok {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "Select valid dates. Pressure summaries cover up to 31 days.")
		return
	}
	var data summary
	var sole bool
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, h.Pool, opts, func(tx pgx.Tx) error {
		var orders []testorders.Order
		var err error
		orders, sole, err = testorders.ReviewPlan(ctx, tx, user.ID)
		if err != nil || !sole {
			return err
		}
		data, err = load(ctx, tx, user.ID, p, orders)
		return err
	})
	if err != nil {
		httputil.WriteDetailError(w, http.StatusInternalServerError, "Cannot load visit data")
		return
	}
	if !sole {
		httputil.WriteDetailError(w, http.StatusForbidden, "Visit summaries require a single-user installation with an administrator.")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, data)
}

type followUp struct {
	ID           int        `json:"id"`
	Revision     int        `json:"revision"`
	Requirements [][]string `json:"requirements"`
	Reason       *string    `json:"reason"`
	DueOn        *string    `json:"due_on"`
}

type summary struct {
	Results  []map[string]any              `json:"results"`
	Events   []treatments.Event            `json:"events"`
	Orders   []followUp                    `json:"orders"`
	Pressure *measurements.PressureSummary `json:"pressure"`
}

func load(ctx context.Context, tx pgx.Tx, owner int, p period, orders []testorders.Order) (summary, error) {
	// Keep each result's original range, independent of later definition edits.
	rows, err := tx.Query(ctx, `
 SELECT r.id,r.examination_id,to_char(e.exam_date,'YYYY-MM-DD') AS exam_date,
        r.test_key,r.name,r.value_text,r.value_numeric,r.value_prefix,r.unit,
        r.reference_min,r.reference_max,r.source_reference,r.source_document_id,
        r.source_page,left(r.source_sha256,10) AS source_hash
 FROM examination_results r JOIN examinations e ON e.id=r.examination_id
 WHERE e.exam_date BETWEEN $1 AND $2
   AND (r.value_numeric IS NOT NULL OR NULLIF(btrim(r.value_text),'') IS NOT NULL)
 ORDER BY e.exam_date DESC,e.id DESC,r.display_order,r.id`, p.from, p.to)
	if err != nil {
		return summary{}, err
	}
	results, err := pgx.CollectRows(rows, pgx.RowToMap)
	if err != nil {
		return summary{}, err
	}
	from, to := p.from.Format(time.DateOnly), p.to.Format(time.DateOnly)
	events, err := treatments.NewStore(tx).List(ctx, owner, treatments.Filter{From: &from, To: &to})
	if err != nil {
		return summary{}, err
	}
	data := summary{Results: results, Events: events, Orders: make([]followUp, 0, len(orders))}
	for _, o := range orders {
		data.Orders = append(data.Orders, followUp{o.ID, o.Revision, o.Requirements, o.Reason, o.DueOn})
	}
	if p.pressure {
		history, err := measurements.NewTxStore(tx).Pressure(ctx, owner, p.from, p.to)
		if err != nil {
			return summary{}, err
		}
		data.Pressure = &history.Summary
	}
	return data, nil
}
