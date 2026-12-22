package experiments

import (
	"crypto/rand"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
	"github.com/Automaat/doctorine/backend-go/internal/profile"
)

type handler struct {
	pool *pgxpool.Pool
}

func Register(r chi.Router, pool *pgxpool.Pool) {
	h := handler{pool}
	r.Get("/api/experiments", h.list)
	// Both the choices and the result of trying a choice reveal private preferences.
	r.With(auth.RequireSession).Get("/api/experiments/presets", h.presets)
	r.With(auth.RequireSession).Post("/api/experiments", h.start)
	r.Post("/api/experiments/{id}", h.update)
}

func owner(w http.ResponseWriter, r *http.Request) (int, bool) {
	u, ok := auth.UserFrom(r.Context())
	if !ok || u == nil {
		httputil.WriteDetailError(w, http.StatusUnauthorized, "Not authenticated")
		return 0, false
	}
	return u.ID, true
}

func failure(w http.ResponseWriter) {
	httputil.WriteDetailError(w, http.StatusInternalServerError, "Cannot access experiments")
}

const columns = `id, version, plan, entries, coalesce(to_char(stopped_on, 'YYYY-MM-DD'), ''), coalesce(decision, '')`

func scan(row pgx.Row) (experiment, error) {
	var x experiment
	err := row.Scan(&x.ID, &x.Version, &x.Plan, &x.Entries, &x.StoppedOn, &x.Decision)
	return x, err
}

func (h handler) list(w http.ResponseWriter, r *http.Request) {
	user, ok := owner(w, r)
	if !ok {
		return
	}
	rows, err := h.pool.Query(r.Context(), `SELECT `+columns+` FROM habit_experiments WHERE user_id = $1 ORDER BY id DESC`, user)
	if err != nil {
		failure(w)
		return
	}
	defer rows.Close()
	reports := []report{}
	now := time.Now()
	for rows.Next() {
		x, err := scan(rows)
		if err != nil {
			failure(w)
			return
		}
		today, err := localDate(now, x.Plan.TimeZone)
		if err != nil {
			failure(w)
			return
		}
		reports = append(reports, x.report(today))
	}
	if rows.Err() != nil {
		failure(w)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, reports)
}

func (h handler) presets(w http.ResponseWriter, r *http.Request) {
	if _, ok := owner(w, r); !ok {
		return
	}
	pref, err := profile.Load(r.Context(), h.pool)
	if err != nil {
		failure(w)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, suggestions(pref))
}

func (h handler) start(w http.ResponseWriter, r *http.Request) {
	user, ok := owner(w, r)
	if !ok {
		return
	}
	var req setup
	if httputil.DecodeJSON(r, &req) != nil || !req.validRating() || req.TimeZone == "" || req.TimeZone == "Local" || len(req.TimeZone) > 100 {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "Select a habit, outcome, threshold and time zone")
		return
	}
	habit, ok := findPreset(req.Habit)
	if !ok {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "Select a listed routine")
		return
	}
	today, err := localDate(time.Now(), req.TimeZone)
	if err != nil {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "Unknown time zone")
		return
	}
	pref, err := profile.Load(r.Context(), h.pool)
	if err != nil {
		failure(w)
		return
	}
	if !habit.matches(pref) {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "This routine does not match your current preferences. Reload to see available routines.")
		return
	}
	var coin [1]byte
	rand.Read(coin[:])
	order := [2]string{"ABBA", "BAAB"}[coin[0]%2]
	p := plan{setup: req, Start: today.Format(time.DateOnly), Order: order}
	x, err := scan(h.pool.QueryRow(r.Context(), `INSERT INTO habit_experiments (user_id, plan) VALUES ($1,$2) RETURNING `+columns, user, p))
	if err != nil {
		failure(w)
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, x.report(today))
}

func (h handler) update(w http.ResponseWriter, r *http.Request) {
	user, ok := owner(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 32)
	var req change
	if err != nil || id <= 0 || httputil.DecodeJSON(r, &req) != nil {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid experiment request")
		return
	}
	if req.Entry != nil {
		req.Entry.Confounder = strings.TrimSpace(req.Entry.Confounder)
	}
	ctx := r.Context()
	x, err := scan(h.pool.QueryRow(ctx, `SELECT `+columns+` FROM habit_experiments WHERE user_id=$1 AND id=$2`, user, id))
	if errors.Is(err, pgx.ErrNoRows) {
		httputil.WriteDetailError(w, http.StatusNotFound, "Experiment not found")
		return
	}
	if err != nil {
		failure(w)
		return
	}
	today, err := localDate(time.Now(), x.Plan.TimeZone)
	if err != nil {
		failure(w)
		return
	}
	if req.Version != x.Version {
		conflict(w)
		return
	}
	if !x.apply(req, x.schedule(today)) {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "Check the day, scores and experiment status")
		return
	}
	// The bounded 28-day diary and final decision share a single optimistic lock.
	saved, err := scan(h.pool.QueryRow(ctx, `
		UPDATE habit_experiments
		SET entries=$3, stopped_on=NULLIF($4,'')::date, decision=NULLIF($5,''), version=version+1
		WHERE user_id=$1 AND id=$2 AND version=$6
		RETURNING `+columns, user, id, x.Entries, x.StoppedOn, x.Decision, req.Version))
	if errors.Is(err, pgx.ErrNoRows) {
		conflict(w)
		return
	}
	if err != nil {
		failure(w)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, saved.report(today))
}

func conflict(w http.ResponseWriter) {
	httputil.WriteDetailError(w, http.StatusConflict, "This experiment changed. Reload before saving.")
}
