package journal

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
)

var (
	errUnauthorized = errors.New("invalid sync client")
	eventID         = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")
)

type batch struct {
	AccountID  int         `json:"account_id"`
	Cursor     *int64      `json:"cursor"`
	Entries    []Entry     `json:"entries,omitempty"`
	Aggregates []aggregate `json:"aggregates,omitempty"`
	Pressures  []Pressure  `json:"pressures,omitempty"`
}

func (b batch) valid() bool {
	count := len(b.Entries) + len(b.Aggregates) + len(b.Pressures)
	if b.AccountID < 1 || b.AccountID > 2147483647 || b.Cursor == nil || *b.Cursor < 0 || count < 1 || count > 100 {
		return false
	}
	seen := make(map[string]bool)
	for i := range b.Entries {
		e := &b.Entries[i]
		if seen[e.ClientID] || !e.validDevice() {
			return false
		}
		seen[e.ClientID] = true
	}
	for _, a := range b.Aggregates {
		key := a.Family + "/" + a.Day
		if seen[key] || !a.valid() {
			return false
		}
		seen[key] = true
	}
	for _, p := range b.Pressures {
		key := p.MonitorID + "/" + p.ReadingID
		if seen[key] || !p.Valid() {
			return false
		}
		seen[key] = true
	}
	return true
}

func (e *Entry) validDevice() bool {
	_, sensitive := e.Scores["libido"]
	return e.Source == "device" && eventID.MatchString(e.ClientID) && e.Activity == "" && e.Timezone == "" && !sensitive && e.validEntry()
}

// RegisterDeviceSync accepts only upload credentials on the device endpoints.
func RegisterDeviceSync(r chi.Router, pool *pgxpool.Pool) {
	h := handler{pool: pool}
	r.Post("/api/sync/v1", h.upload)
	r.Post("/api/sync/healthkit/v1", h.uploadHealthKit)
}

func (h handler) upload(w http.ResponseWriter, r *http.Request) {
	header := r.Header.Values("Authorization")
	if len(header) != 1 || !strings.HasPrefix(header[0], "Bearer "+devicePrefix) || r.Header.Get("Cookie") != "" {
		httputil.WriteDetailError(w, http.StatusUnauthorized, "Invalid client")
		return
	}
	var b batch
	if !decodeUpload(w, r, 64<<10, &b) || !b.valid() {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid sync batch")
		return
	}
	ctx := r.Context()
	hash := auth.HashSessionToken(strings.TrimPrefix(header[0], "Bearer "))
	err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error { return b.apply(ctx, tx, hash) })
	if errors.Is(err, errUnauthorized) || errors.Is(err, pgx.ErrNoRows) {
		httputil.WriteDetailError(w, http.StatusUnauthorized, "Invalid client")
		return
	}
	respond(w, map[string]int64{"cursor": *b.Cursor + 1}, err)
}

func decodeUpload(w http.ResponseWriter, r *http.Request, limit int64, target any) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || r.URL.RawQuery != "" || r.Header.Get("Content-Encoding") != "" {
		return false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil || !httputil.ValidUploadJSON(raw) {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(target) == nil
}

func (b batch) apply(ctx context.Context, tx pgx.Tx, hash string) error {
	var device int
	err := tx.QueryRow(ctx, `SELECT id FROM sync_clients WHERE token_hash=$1 AND owner_id=$2
 AND revoked_at IS NULL AND expires_at>clock_timestamp()`, hash, b.AccountID).Scan(&device)
	if err != nil {
		return err
	}
	if err := lockOwner(ctx, tx, b.AccountID); err != nil {
		return err
	}
	// Re-check under the client lock after any concurrent owner operation finishes.
	var scopes map[string]int32
	var cursor int64
	var last []byte
	err = tx.QueryRow(ctx, `SELECT scopes,cursor,last_batch FROM sync_clients WHERE id=$1 AND owner_id=$2
 AND revoked_at IS NULL AND expires_at>clock_timestamp() FOR UPDATE`, device, b.AccountID).Scan(&scopes, &cursor, &last)
	if err != nil {
		return err
	}
	if err := b.authorize(ctx, tx, scopes); err != nil {
		return err
	}
	payload, err := json.Marshal(b)
	if err != nil {
		return err
	}
	digest := sha256.Sum256(payload)
	retry := *b.Cursor == cursor-1 && bytes.Equal(last, digest[:])
	if *b.Cursor != cursor && !retry {
		return ErrConflict
	}
	// Recheck every revision on replay. A session correction supersedes the last receipt.
	for _, e := range b.Entries {
		if err := appendEntry(ctx, tx, b.AccountID, device, e, telegramOrigin{}); err != nil {
			return err
		}
	}
	for _, a := range b.Aggregates {
		if err := appendAggregate(ctx, tx, b.AccountID, device, a); err != nil {
			return err
		}
	}
	for _, p := range b.Pressures {
		if err := appendPressure(ctx, tx, b.AccountID, device, p); err != nil {
			return err
		}
	}
	if retry {
		return nil
	}
	result, err := tx.Exec(ctx, `UPDATE sync_clients SET cursor=cursor+1,last_batch=$2,last_sync=clock_timestamp()
 WHERE id=$1 AND expires_at>clock_timestamp()`, device, digest[:])
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return errUnauthorized
	}
	return nil
}

func (b batch) authorize(ctx context.Context, tx pgx.Tx, scopes map[string]int32) error {
	required := make(map[string]bool)
	if len(b.Entries) > 0 {
		required["journal"] = true
	}
	if len(b.Pressures) > 0 {
		required["pressure"] = true
	}
	for _, a := range b.Aggregates {
		required[a.Family] = true
	}
	for purpose := range required {
		if err := checkPurpose(ctx, tx, b.AccountID, purpose, scopes[purpose]); err != nil {
			return err
		}
	}
	return nil
}
