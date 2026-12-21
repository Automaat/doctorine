package reminders

import (
	"context"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
)

type preferences struct {
	MuteDates   bool   `json:"mute_dates"`
	MuteRecap   bool   `json:"mute_recap"`
	SnoozeUntil string `json:"snooze_until"`
}

type settings struct {
	preferences
	Available  bool   `json:"available"`
	Enabled    bool   `json:"enabled"`
	Registered bool   `json:"registered"`
	Timezone   string `json:"timezone"`
}

type Handler struct {
	Pool *pgxpool.Pool
	Bot  *Telegram
}

func (h Handler) read(ctx context.Context, user int) (settings, error) {
	var s settings
	var sole bool
	var chat int64
	err := h.Pool.QueryRow(ctx, `
  SELECT `+soleOwner+`, p.user_id IS NOT NULL, coalesce(p.chat_id,0),
   coalesce(p.mute_dates,false),coalesce(p.mute_recap,false),coalesce(to_char(p.snooze_until,'YYYY-MM-DD'),'')
  FROM users u LEFT JOIN telegram_preferences p ON p.user_id=u.id WHERE u.id=$1`, user).
		Scan(&sole, &s.Registered, &chat, &s.MuteDates, &s.MuteRecap, &s.SnoozeUntil)
	if sole && h.Bot != nil {
		s.Available = true
		s.Enabled = chat == h.Bot.chat
		s.Timezone = h.Bot.zone.String()
	}
	return s, err
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	user, ok := auth.UserFrom(ctx)
	if !ok || user == nil {
		httputil.WriteDetailError(w, http.StatusUnauthorized, "Sign in to manage reminders")
		return
	}
	if r.Method == http.MethodGet {
		s, err := h.read(ctx, user.ID)
		if err != nil {
			httputil.WriteDetailError(w, http.StatusInternalServerError, "Cannot read reminders")
			return
		}
		httputil.WriteJSON(w, http.StatusOK, s)
		return
	}
	if r.Method == http.MethodDelete {
		if err := h.revoke(ctx, user.ID); err != nil {
			httputil.WriteDetailError(w, http.StatusInternalServerError, "Cannot disable reminders")
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var input struct {
		Chat        string  `json:"chat_id"`
		MuteDates   *bool   `json:"mute_dates"`
		MuteRecap   *bool   `json:"mute_recap"`
		SnoozeUntil *string `json:"snooze_until"`
	}
	content, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || content != "application/json" || httputil.DecodeJSON(r, &input) != nil ||
		input.MuteDates == nil || input.MuteRecap == nil || input.SnoozeUntil == nil {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid settings")
		return
	}
	p := preferences{MuteDates: *input.MuteDates, MuteRecap: *input.MuteRecap, SnoozeUntil: *input.SnoozeUntil}
	if _, err = time.Parse(time.DateOnly, p.SnoozeUntil); p.SnoozeUntil != "" && err != nil {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid snooze date")
		return
	}
	if !h.save(ctx, user.ID, input.Chat, p) {
		httputil.WriteDetailError(w, http.StatusConflict, "Cannot confirm private reminder settings")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h Handler) save(ctx context.Context, user int, chat string, p preferences) bool {
	s, err := h.read(ctx, user)
	if err != nil || !s.Available || h.Bot == nil {
		return false
	}
	if chat == "" {
		// A stale preference form must never create consent or switch destinations.
		tag, err := h.Pool.Exec(ctx, `UPDATE telegram_preferences SET mute_dates=$3,mute_recap=$4,snooze_until=NULLIF($5,'')::date
   WHERE user_id=$1 AND chat_id=$2`, user, h.Bot.chat, p.MuteDates, p.MuteRecap, p.SnoozeUntil)
		return err == nil && tag.RowsAffected() == 1
	}
	if chat != strconv.FormatInt(h.Bot.chat, 10) || !h.Bot.verify(ctx) {
		return false
	}
	tag, err := h.Pool.Exec(ctx, `
  INSERT INTO telegram_preferences(user_id,chat_id,mute_dates,mute_recap,snooze_until)
  SELECT u.id,$2,$3,$4,NULLIF($5,'')::date FROM users u WHERE u.id=$1 AND `+soleOwner+`
  ON CONFLICT (user_id) DO NOTHING`, user, h.Bot.chat, p.MuteDates, p.MuteRecap, p.SnoozeUntil)
	return err == nil && tag.RowsAffected() == 1
}

func (h Handler) revoke(ctx context.Context, user int) error {
	return pgx.BeginFunc(ctx, h.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM telegram_preferences WHERE user_id=$1`, user); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE telegram_deliveries SET state='canceled',cycles=NULL,updated_at=now()
    WHERE user_id=$1 AND state='pending'`, user)
		return err
	})
}
