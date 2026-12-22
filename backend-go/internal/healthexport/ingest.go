package healthexport

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

type access struct {
	hash        string
	repairOwner int
}

func (h handler) receive(daily bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") || len(r.Header.Values("Authorization")) != 1 ||
			!strings.HasPrefix(token, tokenPrefix) || len(token) != len(tokenPrefix)+43 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		grouping := strings.ToLower(r.Header.Get("Automation-Aggregation"))
		byDay := grouping == "days" || grouping == "day" || grouping == "daily"
		if daily && grouping != "" && !byDay || !daily && byDay {
			httputil.WriteDetailError(w, http.StatusUnprocessableEntity, errMode.Error())
			return
		}
		h.ingest(w, r, access{hash: auth.HashSessionToken(token)}, daily)
	}
}

func (h handler) repair(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFrom(r.Context())
	if !ok || user == nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	h.ingest(w, r, access{repairOwner: user.ID}, true)
}

func (h handler) ingest(w http.ResponseWriter, r *http.Request, a access, daily bool) {
	body := readBody(w, r, maxBytes)
	if body == nil {
		return
	}
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		owner, sel, err := a.lock(ctx, tx)
		if err != nil {
			return err
		}
		loc, err := time.LoadLocation(sel.Timezone)
		if err != nil {
			return err
		}
		now := time.Now()
		p := parser{loc: loc, now: now, daily: daily}
		samples, reports, err := p.parse(body, sel.Metrics)
		if err != nil {
			return err
		}
		if daily && len(samples) > 0 {
			if err := dailyRevisions(ctx, tx, owner, samples, a.repairOwner != 0); err != nil {
				return err
			}
		}
		src := measurements.Source{SourceID: sourceID, Profile: profile, Priority: 20}
		if err := measurements.NewTxStore(tx).Import(ctx, owner, src, samples, reports); err != nil {
			return err
		}
		if len(samples) == 0 || a.repairOwner != 0 {
			return nil
		}
		_, err = tx.Exec(ctx, "UPDATE health_export_connections SET last_sync=$1 WHERE owner_id=$2", now, owner)
		return err
	})
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, pgx.ErrNoRows):
		w.WriteHeader(http.StatusUnauthorized)
	case errors.Is(err, errScope):
		httputil.WriteDetailError(w, http.StatusForbidden, errScope.Error())
	case errors.Is(err, errMode):
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, errMode.Error())
	case errors.Is(err, errShape), errors.Is(err, measurements.ErrInvalid):
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, errShape.Error())
	case errors.Is(err, measurements.ErrConflict):
		httputil.WriteDetailError(w, http.StatusConflict, "Daily total changed. Review and repair in Settings.")
	default:
		serverError(w)
	}
}

func (a access) lock(ctx context.Context, tx pgx.Tx) (int, selection, error) {
	var owner int
	var sel selection
	var row pgx.Row
	if a.repairOwner != 0 {
		row = tx.QueryRow(ctx, `SELECT owner_id,metrics,timezone FROM health_export_connections WHERE owner_id=$1 FOR UPDATE`, a.repairOwner)
	} else {
		// A queued request can expire while an earlier import holds the lock.
		row = tx.QueryRow(ctx, `WITH locked AS MATERIALIZED (
			SELECT owner_id, metrics, timezone, expires_at FROM health_export_connections
			WHERE token_hash=$1 FOR UPDATE
		) SELECT owner_id, metrics, timezone FROM locked WHERE expires_at>clock_timestamp()`, a.hash)
	}
	err := row.Scan(&owner, &sel.Metrics, &sel.Timezone)
	return owner, sel, err
}

// A phone retry must match the current revision, including after a repair.
// Only a session can advance a completed day's revision.
func dailyRevisions(ctx context.Context, tx pgx.Tx, owner int, samples []measurements.Sample, repair bool) error {
	ids := make([]string, len(samples))
	for i, s := range samples {
		ids[i] = s.SampleID
	}
	rows, err := tx.Query(ctx, `SELECT sample_id,max(revision) FROM measurement_samples
   WHERE owner_id=$1 AND source_id=$2 AND profile=$3 AND sample_id=ANY($4) GROUP BY sample_id`,
		owner, sourceID, profile, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	revisions := make(map[string]int64)
	for rows.Next() {
		var id string
		var revision int64
		if err := rows.Scan(&id, &revision); err != nil {
			return err
		}
		revisions[id] = revision
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i, s := range samples {
		if rev := revisions[s.SampleID]; rev > 0 {
			if repair {
				rev++
			}
			samples[i].Revision = rev
		}
	}
	return nil
}
