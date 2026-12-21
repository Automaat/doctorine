package measurements

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
)

type pressureInput struct {
	ObservedAt time.Time `json:"observed_at"`
	Timezone   string    `json:"timezone"`
	SessionID  string    `json:"session_id"`
	Systolic   float64   `json:"systolic"`
	Diastolic  float64   `json:"diastolic"`
	Pulse      *float64  `json:"pulse"`
	Unit       string    `json:"unit"`
}

func (p pressureInput) localDay() (string, error) {
	if p.Unit != "mmHg" || !validPressureValue(p.Systolic) || !validPressureValue(p.Diastolic) ||
		(p.Pulse != nil && !validPressureValue(*p.Pulse)) || p.ObservedAt.IsZero() ||
		!validID(p.Timezone) || p.Timezone == "Local" || (p.SessionID != "" && !validID(p.SessionID)) {
		return "", ErrInvalid
	}
	loc, err := time.LoadLocation(p.Timezone)
	if err != nil {
		return "", ErrInvalid
	}
	return p.ObservedAt.In(loc).Format(time.DateOnly), nil
}

func (s *Store) ReadPressure(w http.ResponseWriter, r *http.Request) {
	read(w, r, s.Pressure)
}

func (s *Store) WritePressure(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFrom(r.Context())
	if !ok || user == nil {
		httputil.WriteDetailError(w, http.StatusUnauthorized, "Not authenticated")
		return
	}
	var id int64
	if r.Method != http.MethodPost {
		var err error
		id, err = strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
		if err != nil || id < 1 {
			httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid reading ID")
			return
		}
	}
	var err error
	if r.Method == http.MethodDelete {
		err = s.pool.QueryRow(r.Context(), `DELETE FROM blood_pressure_entries WHERE owner_id=$1 AND id=$2 RETURNING id`, user.ID, id).Scan(&id)
	} else {
		var p pressureInput
		if decodeErr := httputil.DecodeJSON(r, &p); decodeErr != nil {
			httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid JSON body")
			return
		}
		id, err = s.savePressure(r.Context(), user.ID, id, p)
	}
	switch {
	case errors.Is(err, ErrInvalid):
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "Provide both pressures in mmHg, a time and timezone, and a valid optional pulse and session")
	case errors.Is(err, pgx.ErrNoRows):
		httputil.WriteDetailError(w, http.StatusNotFound, "Reading not found")
	case err != nil:
		httputil.WriteDetailError(w, http.StatusInternalServerError, "Internal Server Error")
	case r.Method == http.MethodPost:
		httputil.WriteJSON(w, http.StatusCreated, map[string]string{"group_id": strconv.FormatInt(id, 10)})
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Store) savePressure(ctx context.Context, owner int, id int64, p pressureInput) (int64, error) {
	day, err := p.localDay()
	if err != nil {
		return 0, err
	}
	args := []any{owner, p.ObservedAt, p.Timezone, day, p.SessionID, p.Systolic, p.Diastolic, p.Pulse}
	query := `INSERT INTO blood_pressure_entries
		(owner_id, observed_at, timezone, local_day, session_id, systolic, diastolic, pulse)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`
	if id != 0 {
		query = `UPDATE blood_pressure_entries SET observed_at=$2, timezone=$3, local_day=$4, session_id=$5,
			systolic=$6, diastolic=$7, pulse=$8 WHERE owner_id=$1 AND id=$9 RETURNING id`
		args = append(args, id)
	}
	err = s.pool.QueryRow(ctx, query, args...).Scan(&id)
	return id, err
}
