package server

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/documents"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
)

type Account struct {
	pool    *pgxpool.Pool
	uploads string
	secure  bool
}

// Delete requires the identity displayed when the user confirmed erasure.
func (a Account) Delete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, ok := auth.UserFrom(ctx)
	if !ok || user == nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var req struct {
		Confirm string `json:"confirm"`
		ID      int    `json:"id"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" || httputil.DecodeJSON(r, &req) != nil ||
		req.ID != user.ID || req.Confirm != "DELETE "+user.Username || r.URL.RawQuery != "" {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Confirm the signed-in account")
		return
	}
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		// Follow matching's lock order. Recurring completions need a key-share
		// lock on the user when they insert the next cycle.
		if _, err := tx.Exec(ctx, "SELECT id FROM examinations WHERE owner_id=$1 ORDER BY exam_date,id FOR UPDATE", user.ID); err != nil {
			return err
		}
		// Keep new products out of the gap between the product scan and erasure.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock('supplements'::regclass::int,$1)", user.ID); err != nil {
			return err
		}
		// Review creation and schedule edits lock the product before orders and user FKs.
		if _, err := tx.Exec(ctx, "SELECT id FROM supplements WHERE owner_id=$1 ORDER BY id FOR UPDATE", user.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock('test_orders'::regclass::bigint)"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT id FROM test_orders WHERE owner_id=$1 ORDER BY id FOR UPDATE", user.ID); err != nil {
			return err
		}
		var admin bool
		if err := tx.QueryRow(ctx, "SELECT is_admin FROM users WHERE id=$1 AND username=$2 FOR UPDATE", user.ID, user.Username).Scan(&admin); err != nil {
			return err
		}
		if admin {
			if _, err := tx.Exec(ctx, "INSERT INTO admin_bootstrap_disabled VALUES(true) ON CONFLICT DO NOTHING"); err != nil {
				return err
			}
		}
		// Remove cycles before examination invalidation can create audit revisions.
		if _, err := tx.Exec(ctx, "DELETE FROM test_orders WHERE owner_id=$1", user.ID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DELETE FROM users WHERE id=$1", user.ID)
		return err
	})
	if err != nil {
		httputil.WriteDetailError(w, http.StatusConflict, "Account could not be deleted")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: auth.CookieName, Path: "/", MaxAge: -1, Secure: a.secure, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	if err := documents.Cleanup(ctx, a.pool, a.uploads, user.ID); err != nil {
		httputil.WriteDetailError(w, http.StatusAccepted, "Account removed. File cleanup pending.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Export streams one snapshot without retaining an archive on the server.
func (a Account) Export(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	owner := auth.OwnerID(ctx)
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead}
	started := false
	err := pgx.BeginTxFunc(ctx, a.pool, opts, func(tx pgx.Tx) error {
		var id int
		if err := tx.QueryRow(ctx, "SELECT id FROM users WHERE id=$1 FOR SHARE", owner).Scan(&id); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT id,storage_name,size_bytes FROM documents WHERE owner_id=$1 FOR SHARE", owner)
		if err != nil {
			return err
		}
		files, err := pgx.CollectRows(rows, pgx.RowToStructByPos[exportFile])
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="doctorine.zip"`)
		started = true
		archive := zip.NewWriter(w)
		if err := exportRecords(ctx, tx, archive, owner); err != nil {
			return err
		}
		for _, file := range files {
			if err := file.write(archive, a.uploads); err != nil {
				return err
			}
		}
		return archive.Close()
	})
	if err != nil {
		if started {
			panic(http.ErrAbortHandler)
		}
		httputil.WriteDetailError(w, http.StatusConflict, "Export unavailable")
	}
}

type exportFile struct {
	ID   int
	Name string
	Size int64
}

func (f exportFile) write(archive *zip.Writer, dir string) error {
	src, err := os.OpenInRoot(dir, f.Name)
	if err != nil {
		return err
	}
	defer src.Close()
	out, err := archive.Create("files/" + strconv.Itoa(f.ID))
	if err != nil {
		return err
	}
	n, err := io.Copy(out, src)
	if err != nil {
		return err
	}
	if n != f.Size {
		return errors.New("incomplete document")
	}
	return nil
}

// Stream JSON Lines so measurement history need not fit in memory. Credentials
// and provider state are never serialized.
func exportRecords(ctx context.Context, tx pgx.Tx, archive *zip.Writer, owner int) error {
	sets := map[string]string{
		"account":                   "SELECT id,username,display_name,is_admin,created_at,updated_at FROM users WHERE id=$1",
		"documents":                 "SELECT id,title,document_type,issued_at,original_filename,content_type,size_bytes,sha256_hex,notes,illness_id,examination_id,created_at FROM documents WHERE owner_id=$1",
		"test_order_history":        "SELECT h.* FROM test_order_history h JOIN test_orders o ON o.id=h.order_id WHERE o.owner_id=$1",
		"access_grants":             "SELECT id,name,scope,expires_at,last_used_at,revoked_at,created_at FROM personal_access_tokens WHERE user_id=$1",
		"sync_clients":              "SELECT id,scopes,created_at,expires_at,last_sync,revoked_at,cursor FROM sync_clients WHERE owner_id=$1",
		"healthkit_streams":         "SELECT sync_client_id,metric,consent_revision,cursor,last_sync FROM healthkit_streams WHERE owner_id=$1",
		"health_export_connections": "SELECT expires_at,metrics,timezone,last_sync FROM health_export_connections WHERE owner_id=$1",
		"withings_connections":      "SELECT profile,last_update,incomplete,denied FROM withings_connections WHERE owner_id=$1",
		"garmin_personal":           "SELECT profile,enabled,backfill,next_sync,revision FROM garmin_personal WHERE owner_id=$1",
		"journal_telegram":          "SELECT status,schedule FROM journal_telegram WHERE owner_id=$1",
		"home_context_sync":         "SELECT purpose,series_id,daily_revision,state,checked_at FROM home_context_sync WHERE owner_id=$1",
	}
	for _, table := range []string{
		"health_profiles", "illnesses", "supplements", "supplement_revisions", "supplement_evidence",
		"examinations", "examination_results", "result_definitions", "test_orders", "weight_entries",
		"measurement_sources", "measurement_samples", "measurement_health", "blood_pressure_entries",
		"home_assistant", "home_assistant_rooms", "garmin_context",
		"home_context_points",
		"journal_entries", "source_consents", "sync_aggregates", "sync_pressures",
		"outdoor_days",
	} {
		sets[table] = "SELECT * FROM " + table + " WHERE owner_id=$1"
	}
	sets["outdoor_settings"] = "SELECT purpose,area_id,revision FROM outdoor_settings WHERE owner_id=$1"
	for _, table := range []string{"treatment_events", "habit_experiments", "telegram_preferences", "telegram_deliveries"} {
		sets[table] = "SELECT * FROM " + table + " WHERE user_id=$1"
	}
	for name, query := range sets {
		out, err := archive.Create(name + ".jsonl")
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT row_to_json(entry) FROM ("+query+") entry", owner)
		if err != nil {
			return err
		}
		var line []byte
		_, err = pgx.ForEachRow(rows, []any{&line}, func() error {
			_, err := out.Write(append(line, '\n'))
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}
