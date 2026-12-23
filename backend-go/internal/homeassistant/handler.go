package homeassistant

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
	"github.com/Automaat/doctorine/backend-go/internal/journal"
	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

type handler struct {
	pool   *pgxpool.Pool
	config *Config
}

type status struct {
	Available bool                 `json:"available"`
	Saved     bool                 `json:"saved"`
	Connected bool                 `json:"connected"`
	Rooms     []string             `json:"rooms"`
	Room      string               `json:"room_id"`
	Today     string               `json:"today"`
	Timezone  string               `json:"timezone"`
	Health    *measurements.Report `json:"health"`
	Context   bool                 `json:"context,omitempty"`
}

var (
	errSelection    = errors.New("invalid room or wake date")
	errDisconnected = errors.New("connection unavailable")
)

func Register(r chi.Router, pool *pgxpool.Pool, c *Config) {
	if c == nil {
		c = &Config{}
	}
	h := handler{pool, c}
	r.Get("/api/home-assistant/nights", h.serve(h.nights))
	r = r.With(auth.RequireSession)
	r.Get("/api/home-assistant", h.serve(h.status))
	r.Post("/api/home-assistant/connect", h.serve(h.connect))
	r.Patch("/api/home-assistant/room", h.serve(h.room))
	r.Post("/api/home-assistant/sync", h.serve(h.sync))
	r.Post("/api/home-assistant/disconnect", h.serve(h.disconnect))
	r.Delete("/api/home-assistant", h.serve(h.remove))
	r.Get("/api/home-assistant/context", h.serve(h.contextDay))
	r.Post("/api/home-assistant/context/sync", h.serve(h.contextAction(false)))
	r.Post("/api/home-assistant/context/schedule", h.serve(h.contextAction(true)))
}

type action func(*http.Request, pgx.Tx, int) (any, error)

func lockBusy(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "55P03"
}

func (h handler) serve(fn action) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		user, ok := auth.UserFrom(r.Context())
		if !ok || user == nil {
			httputil.WriteDetailError(w, http.StatusUnauthorized, "Not authenticated")
			return
		}
		var result any
		opts := pgx.TxOptions{}
		if r.Method == http.MethodGet {
			opts = pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
		}
		err := pgx.BeginTxFunc(r.Context(), h.pool, opts, func(tx pgx.Tx) error {
			var err error
			result, err = fn(r, tx, user.ID)
			return err
		})
		switch {
		case errors.Is(err, errContextRequest):
			httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid context request")
		case errors.Is(err, journal.ErrDenied):
			httputil.WriteDetailError(w, http.StatusForbidden, "Consent required")
		case errors.Is(err, errSelection):
			httputil.WriteDetailError(w, http.StatusBadRequest, "Check the room and dates (1 to 31 days)")
		case errors.Is(err, errDisconnected), errors.Is(err, pgx.ErrNoRows), lockBusy(err):
			httputil.WriteDetailError(w, http.StatusConflict, "Connection unavailable or busy")
		case err != nil:
			httputil.WriteDetailError(w, http.StatusInternalServerError, "Cannot access room history")
		case result == nil:
			w.WriteHeader(http.StatusNoContent)
		default:
			httputil.WriteJSON(w, http.StatusOK, result)
		}
	}
}

func (h handler) status(r *http.Request, tx pgx.Tx, owner int) (any, error) {
	ctx := r.Context()
	s := status{Available: owner == h.config.owner, Rooms: []string{}}
	var id string
	err := tx.QueryRow(ctx, `SELECT config_id, connected, timezone, initial_room FROM home_assistant
  WHERE owner_id=$1`, owner).Scan(&id, &s.Connected, &s.Timezone, &s.Room)
	if err == nil {
		s.Saved = true
		s.Available = s.Available && id == h.config.id
		s.Connected = s.Connected && s.Available
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if s.Available {
		s.Rooms = slices.Sorted(maps.Keys(h.config.rooms))
		s.Timezone = h.config.zone.String()
	}
	if s.Timezone == "" {
		return s, nil
	}
	loc, err := time.LoadLocation(s.Timezone)
	if err != nil {
		return nil, err
	}
	s.Today = time.Now().In(loc).Format(time.DateOnly)
	if !s.Saved {
		return s, nil
	}
	s.Context = s.Available && len(h.config.entities) > 0
	if !s.Context {
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM home_context_sync WHERE owner_id=$1)", owner).Scan(&s.Context); err != nil {
			return nil, err
		}
	}
	err = tx.QueryRow(ctx, `SELECT room_id FROM home_assistant_rooms WHERE owner_id=$1 AND effective_on<=$2
  ORDER BY effective_on DESC LIMIT 1`, owner, s.Today).Scan(&s.Room)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	health, err := measurements.NewTxStore(tx).Health(ctx, owner)
	s.Health = syncHealth(health)
	return s, err
}

func syncHealth(health []measurements.Health) *measurements.Report {
	for _, item := range health {
		if item.SourceID == sourceID && item.Profile == profile && item.Metric == "co2" {
			return &item.Report
		}
	}
	return nil
}

func (h handler) connect(r *http.Request, tx pgx.Tx, owner int) (any, error) {
	var req struct {
		Room string `json:"room_id"`
	}
	c := h.config
	if owner != c.owner {
		return nil, errDisconnected
	}
	if httputil.DecodeJSON(r, &req) != nil || c.rooms[req.Room] == "" {
		return nil, errSelection
	}
	tag, err := tx.Exec(r.Context(), `INSERT INTO home_assistant (owner_id,config_id,timezone,initial_room,connected)
  VALUES ($1,$2,$3,$4,true) ON CONFLICT(owner_id) DO UPDATE SET connected=true
  WHERE home_assistant.config_id=excluded.config_id AND NOT home_assistant.connected`, owner, c.id, c.zone.String(), req.Room)
	if err == nil && tag.RowsAffected() == 0 {
		return nil, errDisconnected
	}
	return nil, err
}

func (h handler) lock(ctx context.Context, tx pgx.Tx, owner int) error {
	if owner != h.config.owner {
		return errDisconnected
	}
	// Sync never queues behind a disconnect. Hold this lock through the import commit.
	var active bool
	return tx.QueryRow(ctx, `SELECT connected FROM home_assistant WHERE owner_id=$1 AND connected AND config_id=$2 FOR UPDATE NOWAIT`, owner, h.config.id).Scan(&active)
}

func (h handler) room(r *http.Request, tx pgx.Tx, owner int) (any, error) {
	if err := h.lock(r.Context(), tx, owner); err != nil {
		return nil, err
	}
	var req struct {
		Room string `json:"room_id"`
		Day  string `json:"day"`
	}
	if httputil.DecodeJSON(r, &req) != nil || h.config.rooms[req.Room] == "" {
		return nil, errSelection
	}
	date, err := time.Parse(time.DateOnly, req.Day)
	if err != nil || date.Year() < 1 {
		return nil, errSelection
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO home_assistant_rooms (owner_id,effective_on,room_id)
  VALUES ($1,$2,$3) ON CONFLICT (owner_id,effective_on) DO UPDATE SET room_id=excluded.room_id`, owner, date, req.Room)
	return nil, err
}

func (h handler) sync(r *http.Request, tx pgx.Tx, owner int) (any, error) {
	ctx := r.Context()
	if err := h.lock(ctx, tx, owner); err != nil {
		return nil, err
	}
	_, err := h.refresh(ctx, tx, time.Now)
	return nil, err
}

// Both paths hold the connected owner's row lock until the import commits.
func (h handler) refresh(ctx context.Context, tx pgx.Tx, clock func() time.Time) (measurements.Report, error) {
	owner := h.config.owner
	now := clock().In(h.config.zone)
	samples, result := h.config.history(ctx, now)
	store := measurements.NewTxStore(tx)
	if len(samples) > 0 {
		y, m, d := now.Date()
		today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
		existing, err := store.List(ctx, owner, today.AddDate(0, 0, -8), today)
		if err != nil {
			return measurements.Report{}, err
		}
		samples = changes(samples, existing)
	}
	source := measurements.Source{SourceID: sourceID, Profile: profile, Priority: 1}
	report := measurements.Report{Metric: "co2", State: result, CheckedAt: clock()}
	return report, store.Import(ctx, owner, source, samples, []measurements.Report{report})
}

func (h handler) disconnect(r *http.Request, tx pgx.Tx, owner int) (any, error) {
	_, err := tx.Exec(r.Context(), "UPDATE home_assistant SET connected=false WHERE owner_id=$1", owner)
	if err == nil {
		_, err = tx.Exec(r.Context(), "UPDATE home_context_sync SET daily_revision=NULL,daily_mapping=NULL WHERE owner_id=$1", owner)
	}
	return nil, err
}

func (h handler) remove(r *http.Request, tx pgx.Tx, owner int) (any, error) {
	ctx := r.Context()
	// DELETE waits for the connection lock, so all in-flight imports have drained.
	tag, err := tx.Exec(ctx, "DELETE FROM home_assistant WHERE owner_id=$1", owner)
	if err != nil || tag.RowsAffected() == 0 {
		return nil, err
	}
	return nil, measurements.NewTxStore(tx).DeleteSource(ctx, owner, sourceID, profile)
}

func (h handler) nights(r *http.Request, tx pgx.Tx, owner int) (any, error) {
	ctx := r.Context()
	query := r.URL.Query()
	from, e1 := time.Parse(time.DateOnly, query.Get("from"))
	to, e2 := time.Parse(time.DateOnly, query.Get("to"))
	if e1 != nil || e2 != nil || from.Year() < 1 || to.Before(from) || to.After(from.AddDate(0, 0, 30)) {
		return nil, errSelection
	}
	var tz, room string
	err := tx.QueryRow(ctx, "SELECT timezone,initial_room FROM home_assistant WHERE owner_id=$1", owner).Scan(&tz, &room)
	if errors.Is(err, pgx.ErrNoRows) {
		return []Night{}, nil
	}
	if err != nil {
		return nil, err
	}
	zone, err := time.LoadLocation(tz)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT to_char(effective_on,'YYYY-MM-DD'), room_id FROM home_assistant_rooms
  WHERE owner_id=$1 AND effective_on<=$2 ORDER BY effective_on`, owner, to)
	if err != nil {
		return nil, err
	}
	changes, err := pgx.CollectRows(rows, pgx.RowToStructByPos[roomChange])
	if err != nil {
		return nil, err
	}
	// Sleep days follow the wearable timezone. Include adjacent room days for offset differences.
	readings, err := measurements.NewTxStore(tx).List(ctx, owner, from.AddDate(0, 0, -3), to.AddDate(0, 0, 2))
	if err != nil {
		return nil, err
	}
	return summarize(from, to, zone, room, changes, readings), nil
}
