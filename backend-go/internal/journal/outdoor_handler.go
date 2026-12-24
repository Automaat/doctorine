package journal

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
)

type choice struct {
	ID        string `json:"id"`
	Token     string `json:"token"`
	First     string `json:"first"`
	Last      string `json:"last"`
	Supported bool   `json:"supported"`
}

type outdoorDay struct {
	Replacement *replacementOfferError `json:"replacement,omitempty"`
	Areas       []choice               `json:"areas"`
	States      []outdoorState         `json:"states"`
}

func (a area) dates(now time.Time) (string, string) {
	y, m, d := now.In(a.zone).Date()
	local := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return local.AddDate(0, 0, -7).Format(time.DateOnly), local.AddDate(0, 0, -1).Format(time.DateOnly)
}

func (a area) allowed(day string, now time.Time) bool {
	first, last := a.dates(now)
	return day >= first && day <= last
}

func (o Outdoors) read(ctx context.Context, pool *pgxpool.Pool, owner int, day string) (outdoorDay, error) {
	response := outdoorDay{Areas: make([]choice, 0, len(o.areas))}
	now := o.now()
	for _, a := range o.areas {
		first, last := a.dates(now)
		_, _, supported := bounds(day, a.zone)
		response.Areas = append(response.Areas, choice{a.id, a.token, first, last, supported})
	}
	for _, purpose := range []string{"weather", "air"} {
		s, err := outdoorStatus(ctx, pool, owner, purpose, day)
		if err != nil {
			return outdoorDay{}, err
		}
		response.States = append(response.States, s)
	}
	return response, nil
}

func (o Outdoors) Register(r chi.Router, pool *pgxpool.Pool) {
	h := auth.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		ctx := r.Context()
		owner := auth.OwnerID(ctx)
		var req outdoorRequest
		if r.Method == http.MethodGet {
			req.Day = r.URL.Query().Get("day")
			if r.URL.Query().Get("account_id") != strconv.Itoa(owner) {
				outdoorError(w, errRequest)
				return
			}
		} else if !decode(w, r, &req) || req.Account != owner || (req.Purpose != "weather" && req.Purpose != "air") ||
			(req.Action != "refresh" && req.Action != "confirm" && req.Action != "withdraw" && req.Action != "start" && req.Action != "stop") {
			outdoorError(w, errRequest)
			return
		}
		if _, err := time.Parse(time.DateOnly, req.Day); err != nil || req.Day < "0001-01-01" {
			outdoorError(w, errRequest)
			return
		}
		var offer *replacementOfferError
		if r.Method == http.MethodPost {
			if req.Action != "confirm" && req.Confirmation != "" {
				outdoorError(w, errRequest)
				return
			}
			if err := o.apply(ctx, pool, req, false); err != nil && !errors.As(err, &offer) {
				outdoorError(w, err)
				return
			}
		}
		result, err := o.read(ctx, pool, owner, req.Day)
		result.Replacement = offer
		respond(w, result, err)
	}))
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		r.Method(method, "/api/journal/outdoors", h)
	}
}

func outdoorError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errRequest):
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid outdoor request or date outside the last seven complete days")
	case errors.Is(err, errBoundary):
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "This calendar date does not exist in the selected area")
	case errors.Is(err, errProvider):
		httputil.WriteDetailError(w, http.StatusBadGateway, "Source unavailable. Retry after six hours.")
	case errors.Is(err, errCooldown):
		httputil.WriteDetailError(w, http.StatusTooManyRequests, "Wait six hours between attempts for the same day and source.")
	default:
		respond(w, nil, err)
	}
}
