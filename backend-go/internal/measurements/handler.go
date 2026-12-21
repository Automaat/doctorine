package measurements

import (
	"context"
	"net/http"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
)

// Daily selects one profile per comparable series from List's precedence order.
// Step totals and weight use the latest reading. Keep intervals and individual
// observations together, including multiple sessions and paired readings.
func (s *Store) Daily(ctx context.Context, owner int, from, to time.Time) ([]Reading, error) {
	readings, err := s.List(ctx, owner, from, to)
	if err != nil {
		return nil, err
	}
	selected := []Reading{}
	var first Reading
	for _, r := range readings {
		if r.Day != first.Day || r.Metric != first.Metric || r.Definition != first.Definition ||
			r.Unit != first.Unit || r.RoomID != first.RoomID {
			first = r
		} else if r.Source != first.Source || r.Metric == "steps" || r.Metric == "weight" {
			continue
		}
		selected = append(selected, r)
	}
	return selected, nil
}

func (s *Store) Read(w http.ResponseWriter, r *http.Request) {
	s.read(w, r, s.List)
}

func (s *Store) ReadDaily(w http.ResponseWriter, r *http.Request) {
	s.read(w, r, s.Daily)
}

type listFunc func(context.Context, int, time.Time, time.Time) ([]Reading, error)

func (s *Store) read(w http.ResponseWriter, r *http.Request, list listFunc) {
	user, ok := auth.UserFrom(r.Context())
	if !ok || user == nil {
		httputil.WriteDetailError(w, http.StatusUnauthorized, "Not authenticated")
		return
	}
	query := r.URL.Query()
	from, errFrom := time.Parse(time.DateOnly, query.Get("from"))
	to, errTo := time.Parse(time.DateOnly, query.Get("to"))
	if errFrom != nil || errTo != nil || to.Before(from) || to.After(from.AddDate(0, 0, 30)) {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Provide from and to as YYYY-MM-DD covering 1 to 31 days")
		return
	}
	readings, err := list(r.Context(), user.ID, from, to)
	if err != nil {
		httputil.WriteDetailError(w, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, readings)
}

func (s *Store) ReadHealth(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFrom(r.Context())
	if !ok || user == nil {
		httputil.WriteDetailError(w, http.StatusUnauthorized, "Not authenticated")
		return
	}
	health, err := s.Health(r.Context(), user.ID)
	if err != nil {
		httputil.WriteDetailError(w, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, health)
}
