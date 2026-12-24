package journal

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
)

const maxDaySeconds = 25 * 60 * 60

// All fields are bounded nonnegative integers. Missing observations stay absent.
var aggregateLimits = map[string]map[string]int{
	"calendar": {"busy_seconds": maxDaySeconds, "meetings": 10000, "leave": 1, "workday": 1},
	"work": {
		"start_second": maxDaySeconds - 1, "finish_second": maxDaySeconds, "active_seconds": maxDaySeconds,
		"longest_seconds": maxDaySeconds, "breaks": 10000, "switches": 100000,
		"coding_seconds": maxDaySeconds, "evening_seconds": maxDaySeconds,
		"editing_seconds": maxDaySeconds, "hobby_seconds": maxDaySeconds,
	},
	"reading":     {"reading_seconds": maxDaySeconds, "sessions": 10000},
	"photography": {"captures": 100000, "imports": 100000, "edits": 100000, "observed_seconds": maxDaySeconds, "inferred_seconds": maxDaySeconds},
	"music":       {"listening_seconds": maxDaySeconds, "plays": 10000, "skips": 10000},
	"nutrition":   {"energy_kcal": 50000, "protein_mg": 2000000, "iron_ug": 1000000, "calcium_mg": 50000, "vitamin_d_ug": 10000},
	"movies":      {"movies": 10000, "watching_seconds": maxDaySeconds},
}

type aggregate struct {
	Family    string          `json:"family"`
	Day       string          `json:"day"`
	Revision  int32           `json:"revision"`
	Withdrawn bool            `json:"withdrawn,omitempty"`
	Offset    *int            `json:"offset_minutes,omitempty"`
	Coverage  string          `json:"coverage,omitempty"`
	Values    map[string]*int `json:"values,omitempty"`
}

func (a aggregate) valid() bool {
	limits, ok := aggregateLimits[a.Family]
	if !ok || !validDay(a.Day) || a.Revision < 1 {
		return false
	}
	if a.Withdrawn {
		return a.Offset == nil && a.Coverage == "" && a.Values == nil
	}
	if a.Offset == nil || *a.Offset < -840 || *a.Offset > 840 || len(a.Values) == 0 ||
		(a.Coverage != "complete" && a.Coverage != "partial") {
		return false
	}
	for key, n := range a.Values {
		limit, ok := limits[key]
		if !ok || n == nil || *n < 0 || *n > limit {
			return false
		}
	}
	if a.Family == "work" {
		start, finish := a.Values["start_second"], a.Values["finish_second"]
		if (start == nil) != (finish == nil) || (start != nil && finish != nil && *finish <= *start) {
			return false
		}
		if active := a.Values["active_seconds"]; active != nil {
			if start != nil && finish != nil && *active > *finish-*start {
				return false
			}
			for _, key := range []string{"longest_seconds", "coding_seconds", "evening_seconds", "editing_seconds", "hobby_seconds"} {
				if n := a.Values[key]; n != nil && *n > *active {
					return false
				}
			}
		}
	}
	return true
}

func validDay(day string) bool {
	_, err := time.Parse(time.DateOnly, day)
	return err == nil && day >= "0001-01-01"
}

func appendAggregate(ctx context.Context, tx pgx.Tx, owner, device int, a aggregate) error {
	var latest aggregate
	var writer int
	var ownerEdit bool
	err := tx.QueryRow(ctx, `SELECT payload,sync_client_id,owner_edit FROM sync_aggregates
 WHERE owner_id=$1 AND family=$2 AND local_day=$3::text::date ORDER BY revision DESC LIMIT 1`,
		owner, a.Family, a.Day).Scan(&latest, &writer, &ownerEdit)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	byOwner := device == 0
	if latest.Revision > 0 {
		if !canRevise(device, writer, ownerEdit, a.Revision, latest.Revision) {
			return ErrConflict
		}
		device = writer
	} else if byOwner {
		return ErrConflict
	}
	if reflect.DeepEqual(a, latest) {
		return nil
	}
	if a.Revision != latest.Revision+1 || latest.Withdrawn || (a.Withdrawn && latest.Revision == 0) {
		return ErrConflict
	}
	_, err = tx.Exec(ctx, `INSERT INTO sync_aggregates(owner_id,family,local_day,revision,payload,sync_client_id,owner_edit)
 VALUES($1,$2,$3::text::date,$4,$5,$6,$7)`, owner, a.Family, a.Day, a.Revision, a, device, byOwner)
	return err
}

func (h handler) correctAggregate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AccountID int       `json:"account_id"`
		Aggregate aggregate `json:"aggregate"`
	}
	ctx := r.Context()
	owner := auth.OwnerID(ctx)
	if !decodeUpload(w, r, 8192, &req) || req.AccountID != owner || !req.Aggregate.valid() {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid correction")
		return
	}
	a := req.Aggregate
	err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		if err := lockOwner(ctx, tx, owner); err != nil {
			return err
		}
		if !a.Withdrawn {
			if err := RequireConsent(ctx, tx, owner, "device", a.Family); err != nil {
				return err
			}
		}
		return appendAggregate(ctx, tx, owner, 0, a)
	})
	respond(w, a, err)
}

// A stale page may restrict its read to the expected account, never select another owner.
func aggregateQuery(w http.ResponseWriter, r *http.Request) url.Values {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid aggregate query")
		return nil
	}
	if ids, present := q["account_id"]; present {
		id, err := strconv.Atoi(q.Get("account_id"))
		if len(ids) != 1 || err != nil || id < 1 || strconv.Itoa(id) != ids[0] {
			httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid account")
			return nil
		}
		if id != auth.OwnerID(r.Context()) {
			httputil.WriteDetailError(w, http.StatusConflict, "Account changed")
			return nil
		}
	}
	return q
}

func (h handler) aggregates(w http.ResponseWriter, r *http.Request) {
	q := aggregateQuery(w, r)
	if q == nil {
		return
	}
	family, from, to := q.Get("family"), q.Get("from"), q.Get("to")
	if aggregateLimits[family] == nil || !validDay(from) || !validDay(to) || from > to {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid aggregate range")
		return
	}
	rows, err := h.pool.Query(r.Context(), `SELECT DISTINCT ON (local_day) payload FROM sync_aggregates
 WHERE owner_id=$1 AND family=$2 AND local_day BETWEEN $3::text::date AND $4::text::date
 ORDER BY local_day DESC,revision DESC`, auth.OwnerID(r.Context()), family, from, to)
	if err != nil {
		respond(w, nil, err)
		return
	}
	result, err := pgx.CollectRows(rows, pgx.RowTo[json.RawMessage])
	respond(w, result, err)
}
