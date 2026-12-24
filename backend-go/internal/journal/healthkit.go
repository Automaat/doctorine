package journal

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

type healthRequest struct {
	Account  int            `json:"account_id"`
	Client   int            `json:"client_id"`
	Revision int32          `json:"consent_revision"`
	Metric   string         `json:"metric"`
	Cursor   *int64         `json:"cursor,omitempty"`
	BatchID  string         `json:"batch_id,omitempty"`
	Changes  []healthChange `json:"changes,omitempty"`
}

type healthReceipt struct {
	Cursor  int64  `json:"cursor"`
	BatchID string `json:"batch_id,omitempty"`
}

func (b healthRequest) valid(now time.Time) bool {
	if b.Account < 1 || b.Account > 2147483647 || b.Client < 1 || b.Client > 2147483647 || b.Revision < 1 || healthMetrics[b.Metric].unit == "" {
		return false
	}
	if b.Cursor == nil {
		return b.BatchID == "" && b.Changes == nil
	}
	if *b.Cursor < 0 || !eventID.MatchString(b.BatchID) || len(b.Changes) == 0 || len(b.Changes) > 100 {
		return false
	}
	seen := make(map[string]bool)
	for _, change := range b.Changes {
		if seen[change.ID] || !change.valid(b.Metric, now) {
			return false
		}
		seen[change.ID] = true
	}
	return true
}

func healthPurpose(purpose string) bool {
	metric, ok := strings.CutPrefix(purpose, "healthkit_")
	return ok && healthMetrics[metric].unit != ""
}

func mixedHealthScopes(scopes map[string]int32) bool {
	var health, other bool
	for purpose := range scopes {
		if healthPurpose(purpose) {
			health = true
		} else {
			other = true
		}
	}
	return health && other
}

func (h handler) uploadHealthKit(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	header := r.Header.Values("Authorization")
	if len(header) != 1 || !strings.HasPrefix(header[0], "Bearer "+devicePrefix) || len(r.Header.Values("Cookie")) != 0 {
		httputil.WriteDetailError(w, http.StatusUnauthorized, "Invalid client")
		return
	}
	var b healthRequest
	if !decodeUpload(w, r, 64<<10, &b) || !b.valid(time.Now()) {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid HealthKit batch")
		return
	}
	ctx := r.Context()
	hash := auth.HashSessionToken(strings.TrimPrefix(header[0], "Bearer "))
	var receipt healthReceipt
	err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		var err error
		receipt, err = b.apply(ctx, tx, hash)
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows), errors.Is(err, errUnauthorized):
		httputil.WriteDetailError(w, http.StatusUnauthorized, "Invalid client")
	case errors.Is(err, measurements.ErrInvalid):
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid measurement")
	default:
		respond(w, receipt, err)
	}
}

func (b healthRequest) authorize(ctx context.Context, tx pgx.Tx, hash string) error {
	var owner int
	err := tx.QueryRow(ctx, `SELECT owner_id FROM sync_clients
 WHERE id=$1 AND token_hash=$2 AND owner_id=$3 AND revoked_at IS NULL AND expires_at>clock_timestamp()`,
		b.Client, hash, b.Account).Scan(&owner)
	if err != nil {
		return err
	}
	if err := lockOwner(ctx, tx, owner); err != nil {
		return err
	}
	var scopes map[string]int32
	err = tx.QueryRow(ctx, `SELECT scopes FROM sync_clients WHERE owner_id=$1 AND id=$2
 AND token_hash=$3 AND revoked_at IS NULL AND expires_at>clock_timestamp() FOR UPDATE`,
		owner, b.Client, hash).Scan(&scopes)
	if err != nil {
		return err
	}
	purpose := "healthkit_" + b.Metric
	if scopes[purpose] != b.Revision || mixedHealthScopes(scopes) {
		return ErrDenied
	}
	return checkPurpose(ctx, tx, owner, purpose, b.Revision)
}

func (b healthRequest) apply(ctx context.Context, tx pgx.Tx, hash string) (healthReceipt, error) {
	var last healthReceipt
	if err := b.authorize(ctx, tx, hash); err != nil {
		return last, err
	}
	var client int
	var digest []byte
	// One active writer per metric. A newly approved writer starts at zero
	// only after the previous writer loses its grant.
	err := tx.QueryRow(ctx, `SELECT s.sync_client_id,s.cursor,s.batch_id::text,s.last_batch
 FROM healthkit_streams s JOIN sync_clients c ON (c.owner_id,c.id)=(s.owner_id,s.sync_client_id)
 WHERE s.owner_id=$1 AND s.metric=$2 AND s.consent_revision=$3
 AND c.revoked_at IS NULL AND c.expires_at>clock_timestamp()`,
		b.Account, b.Metric, b.Revision).Scan(&client, &last.Cursor, &last.BatchID, &digest)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return last, err
	}
	if client != 0 && client != b.Client {
		return last, ErrConflict
	}
	// A permission and receipt probe contains no measurements. It lets a
	// restarted device discard a stale unsent batch after source changes.
	if b.Cursor == nil {
		return last, nil
	}
	data, err := json.Marshal(b)
	if err != nil {
		return last, err
	}
	sum := sha256.Sum256(data)
	if *b.Cursor == last.Cursor-1 && bytes.Equal(digest, sum[:]) {
		return last, nil
	}
	if *b.Cursor != last.Cursor || b.BatchID == last.BatchID {
		return last, ErrConflict
	}
	if err := b.importChanges(ctx, tx); err != nil {
		return last, err
	}
	next := healthReceipt{Cursor: last.Cursor + 1, BatchID: b.BatchID}
	_, err = tx.Exec(ctx, `INSERT INTO healthkit_streams
 (owner_id,metric,sync_client_id,consent_revision,cursor,batch_id,last_batch)
 VALUES($1,$2,$3,$4,$5,$6,$7)
 ON CONFLICT(owner_id,sync_client_id,metric) DO UPDATE SET
 cursor=excluded.cursor,batch_id=excluded.batch_id,
 last_batch=excluded.last_batch,last_sync=clock_timestamp()`, b.Account, b.Metric, b.Client, b.Revision, next.Cursor, next.BatchID, sum[:])
	if err != nil {
		return last, err
	}
	tag, err := tx.Exec(ctx, `UPDATE sync_clients SET last_sync=clock_timestamp()
 WHERE owner_id=$1 AND id=$2 AND expires_at>clock_timestamp()`, b.Account, b.Client)
	if err == nil && tag.RowsAffected() != 1 {
		return last, errUnauthorized
	}
	return next, err
}
