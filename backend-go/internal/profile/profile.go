// Package profile stores only the signed-in user's explicit habit preferences.
package profile

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
)

// Preferences uses empty strings and nil lists for unknown answers.
// A non-nil empty list explicitly means none.
type Preferences struct {
	Diet       string   `json:"diet"`
	Alcohol    string   `json:"alcohol"`
	Activity   string   `json:"activity"`
	Mobility   string   `json:"mobility"`
	Exclusions []string `json:"exclusions"`
	Goals      []string `json:"goals"`
	Devices    []string `json:"devices"`
}

func validList(values []string, allowed ...string) bool {
	for i, value := range values {
		if !slices.Contains(allowed, value) || slices.Contains(values[:i], value) {
			return false
		}
	}
	return true
}

func (p Preferences) valid() bool {
	return slices.Contains([]string{"", "unrestricted", "vegetarian", "vegan", "pescatarian"}, p.Diet) &&
		slices.Contains([]string{"", "abstinent", "limit", "no_preference"}, p.Alcohol) &&
		slices.Contains([]string{"", "sedentary", "light", "moderate", "intense"}, p.Activity) &&
		slices.Contains([]string{"", "unrestricted", "low_impact", "seated"}, p.Mobility) &&
		validList(p.Exclusions, "meat", "fish", "dairy", "eggs", "gluten", "nuts", "caffeine") &&
		validList(p.Goals, "walking", "strength", "endurance", "mobility", "recovery") &&
		validList(p.Devices, "step_counter", "heart_rate", "sleep_tracker", "co2_monitor", "weights", "bike")
}

func (p Preferences) empty() bool {
	return p.Diet == "" && p.Alcohol == "" && p.Activity == "" && p.Mobility == "" &&
		p.Exclusions == nil && p.Goals == nil && p.Devices == nil
}

// Load returns the zero value for a missing profile. Propagate read errors so
// a storage failure cannot silently disable explicitly requested exclusions.
func Load(ctx context.Context, pool *pgxpool.Pool) (Preferences, error) {
	owner := auth.OwnerID(ctx)
	if owner <= 0 {
		return Preferences{}, errors.New("profile requires an account")
	}
	var p Preferences
	err := pool.QueryRow(ctx, "SELECT preferences FROM health_profiles WHERE owner_id=$1", owner).Scan(&p)
	if errors.Is(err, pgx.ErrNoRows) {
		return Preferences{}, nil
	}
	return p, err
}

type Handler struct {
	Pool *pgxpool.Pool
}

type settings struct {
	ID      int          `json:"id"`
	Profile *Preferences `json:"profile"`
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := auth.OwnerID(ctx)
	if id <= 0 {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var err error
	var p Preferences
	switch r.Method {
	case http.MethodGet:
		p, err = Load(ctx, h.Pool)
	case http.MethodPost:
		var req settings
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		media, _, parseErr := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if parseErr != nil || media != "application/json" || httputil.DecodeJSON(r, &req) != nil ||
			req.ID != id || req.Profile == nil || !req.Profile.valid() {
			httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid profile or account")
			return
		}
		p = *req.Profile
		if p.empty() {
			_, err = h.Pool.Exec(ctx, "DELETE FROM health_profiles WHERE owner_id=$1", id)
		} else {
			_, err = h.Pool.Exec(ctx, `INSERT INTO health_profiles(owner_id, preferences) VALUES ($1,$2)
				ON CONFLICT (owner_id) DO UPDATE SET preferences=excluded.preferences`, id, p)
		}
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if err != nil {
		httputil.WriteDetailError(w, http.StatusInternalServerError, "Profile unavailable")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, settings{ID: id, Profile: &p})
}
