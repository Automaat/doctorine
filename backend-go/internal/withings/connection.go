package withings

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

const sourceID = "withings"

type Handler struct {
	Pool   *pgxpool.Pool
	Config *Config
}

type status struct {
	Available  bool       `json:"available"`
	Connected  bool       `json:"connected"`
	Denied     bool       `json:"denied"`
	Incomplete int        `json:"incomplete"`
	RetryAt    *time.Time `json:"retry_at"`
	LastUpdate int64      `json:"last_update"`
	More       bool       `json:"more"`
}

func (h Handler) status(ctx context.Context, owner int) (status, error) {
	s := status{Available: h.Config != nil}
	err := h.Pool.QueryRow(ctx, `
		SELECT profile IS NOT NULL, denied, incomplete, retry_at, last_update, next_offset > 0
		FROM withings_connections WHERE owner_id=$1`, owner).Scan(&s.Connected, &s.Denied, &s.Incomplete, &s.RetryAt, &s.LastUpdate, &s.More)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return s, err
}

func (h Handler) start(ctx context.Context, owner int) (string, error) {
	state := rand.Text()
	hash := sha256.Sum256([]byte(state))
	tag, err := h.Pool.Exec(ctx, `
		INSERT INTO withings_connections (owner_id, state_hash, state_until)
		VALUES ($1, $2, now()+interval '10 minutes')
		ON CONFLICT (owner_id) DO UPDATE SET state_hash=excluded.state_hash, state_until=excluded.state_until
		WHERE withings_connections.profile IS NULL`, owner, hash[:])
	if err != nil || tag.RowsAffected() != 1 {
		return "", errRequest
	}
	params := url.Values{
		"response_type": {"code"}, "client_id": {h.Config.id}, "scope": {"user.metrics"},
		"redirect_uri": {h.Config.redirect}, "state": {state},
	}
	return "https://account.withings.com/oauth2_user/authorize2?" + params.Encode(), nil
}

func (h Handler) connect(ctx context.Context, owner int, state, code string) error {
	hash := sha256.Sum256([]byte(state))
	var result error
	err := pgx.BeginFunc(ctx, h.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE withings_connections SET state_hash=NULL, state_until=NULL
			WHERE owner_id=$1 AND state_hash=$2 AND state_until>clock_timestamp() AND profile IS NULL`, owner, hash[:])
		if err != nil || tag.RowsAffected() != 1 {
			return errRequest
		}
		// Commit consumption even if authorization was declined or token exchange failed.
		result = pgx.BeginFunc(ctx, tx, func(inner pgx.Tx) error {
			if code == "" {
				return errDenied
			}
			token, err := h.Config.token(ctx, code, credentials{})
			if err != nil {
				return err
			}
			encrypted, err := h.Config.seal(owner, token)
			if err != nil {
				return err
			}
			_, err = inner.Exec(ctx, `UPDATE withings_connections SET profile=$2,credentials=$3 WHERE owner_id=$1`,
				owner, h.Config.profile(token.UserID), encrypted)
			return err
		})
		return nil
	})
	return errors.Join(err, result)
}

// A row lock serializes refresh, import and removal across API instances.
// Each retry is a new sync that must acquire the lock and reload credentials.
func (h Handler) disconnect(ctx context.Context, owner int) (bool, error) {
	revoked := true
	err := pgx.BeginFunc(ctx, h.Pool, func(tx pgx.Tx) error {
		var profile string
		var encrypted []byte
		err := tx.QueryRow(ctx, `
			DELETE FROM withings_connections WHERE owner_id=$1
			RETURNING coalesce(profile,''), credentials`, owner).Scan(&profile, &encrypted)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil || profile == "" {
			return err
		}
		if err := measurements.NewTxStore(tx).DeleteSource(ctx, owner, sourceID, profile); err != nil {
			return err
		}
		revoked = false
		if h.Config != nil {
			t, err := h.Config.open(owner, profile, encrypted)
			revoked = err == nil && h.Config.revoke(ctx, t.UserID) == nil
		}
		return nil
	})
	return revoked, err
}

type connection struct {
	owner  int
	source measurements.Source
	cursor
	incomplete int
	token      credentials
}

func (c *Config) load(ctx context.Context, tx pgx.Tx, owner int) (connection, error) {
	conn := connection{owner: owner, source: measurements.Source{SourceID: sourceID, Priority: 10}}
	var encrypted []byte
	var denied bool
	var retry *time.Time
	err := tx.QueryRow(ctx, `
		SELECT profile, credentials, last_update, denied, retry_at, pending_update, next_offset, incomplete
		FROM withings_connections WHERE owner_id=$1 AND profile IS NOT NULL FOR UPDATE`, owner).
		Scan(&conn.source.Profile, &encrypted, &conn.last, &denied, &retry, &conn.pending, &conn.offset, &conn.incomplete)
	if err != nil {
		return connection{}, err
	}
	if denied {
		return connection{}, errDenied
	}
	if retry != nil && retry.After(time.Now()) {
		return connection{}, &rateLimitError{*retry}
	}
	conn.token, err = c.open(owner, conn.source.Profile, encrypted)
	return conn, err
}

func (c *Config) download(ctx context.Context, tx pgx.Tx, conn connection) (batch, error) {
	if conn.token.Expires.After(time.Now().Add(time.Minute)) {
		b, err := c.fetch(ctx, conn.token.Access, conn.cursor)
		if !errors.Is(err, errDenied) {
			return b, err
		}
	}
	token, err := c.token(ctx, "", conn.token)
	if err != nil {
		return batch{}, err
	}
	encrypted, err := c.seal(conn.owner, token)
	if err != nil {
		return batch{}, err
	}
	if _, err := tx.Exec(ctx, "UPDATE withings_connections SET credentials=$2 WHERE owner_id=$1", conn.owner, encrypted); err != nil {
		return batch{}, err
	}
	return c.fetch(ctx, token.Access, conn.cursor)
}

// Keep the first observed zone on replay. Import still rejects conflicting
// values, timestamps and other content for the same sample revision.
func (conn connection) preserveZones(ctx context.Context, tx pgx.Tx, samples []measurements.Sample) error {
	if len(samples) == 0 {
		return nil
	}
	ids := make([]string, len(samples))
	revisions := make([]int64, len(samples))
	for i, s := range samples {
		ids[i], revisions[i] = s.SampleID, s.Revision
	}
	rows, err := tx.Query(ctx, `
		SELECT input.idx, m.timezone FROM unnest($4::text[], $5::bigint[])
			WITH ORDINALITY AS input(sample_id, revision, idx)
		JOIN measurement_samples m USING (sample_id, revision)
		WHERE owner_id=$1 AND source_id=$2 AND profile=$3`,
		conn.owner, conn.source.SourceID, conn.source.Profile, ids, revisions)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var index int
		var zone string
		if err := rows.Scan(&index, &zone); err != nil {
			return err
		}
		samples[index-1].Timezone = zone
	}
	return rows.Err()
}

func (conn connection) save(ctx context.Context, tx pgx.Tx, b batch) error {
	samples, incomplete := b.samples()
	if err := conn.preserveZones(ctx, tx, samples); err != nil {
		return err
	}
	if conn.offset > 0 {
		incomplete += conn.incomplete
	}
	last, pending := b.updated, int64(0)
	if b.offset > 0 {
		last, pending = conn.last, b.updated
	}
	state := "ok"
	if incomplete > 0 || b.offset > 0 || (len(samples) == 0 && conn.last == 0 && conn.offset == 0) {
		state = "missing"
	}
	reports := []measurements.Report{{Metric: metric, State: state, CheckedAt: time.Now()}}
	if err := measurements.NewTxStore(tx).Import(ctx, conn.owner, conn.source, samples, reports); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		UPDATE withings_connections SET last_update=$2, incomplete=$3, retry_at=NULL,
			pending_update=$4, next_offset=$5
		WHERE owner_id=$1`, conn.owner, last, incomplete, pending, b.offset)
	return err
}

func (conn connection) failure(ctx context.Context, tx pgx.Tx, cause error) error {
	state := "failed"
	denied := errors.Is(cause, errDenied)
	if denied {
		state = "denied"
	}
	retry := time.Now().Add(5 * time.Second)
	if limit, ok := errors.AsType[*rateLimitError](cause); ok {
		retry = limit.retry
	}
	if _, err := tx.Exec(ctx, `UPDATE withings_connections SET denied=$2,retry_at=$3 WHERE owner_id=$1`, conn.owner, denied, retry); err != nil {
		return err
	}
	return measurements.NewTxStore(tx).Import(ctx, conn.owner, conn.source, nil, []measurements.Report{{Metric: metric, State: state, CheckedAt: time.Now()}})
}

func (h Handler) sync(ctx context.Context, owner int) error {
	var result error
	err := pgx.BeginFunc(ctx, h.Pool, func(tx pgx.Tx) error {
		conn, err := h.Config.load(ctx, tx, owner)
		if err != nil {
			return err
		}
		download, cancel := context.WithTimeout(ctx, 35*time.Second)
		defer cancel()
		b, err := h.Config.download(download, tx, conn)
		if err == nil {
			err = conn.save(ctx, tx, b)
		}
		if err == nil {
			return nil
		}
		// Keep the rotated refresh token even when a later page or import fails.
		result = err
		return conn.failure(ctx, tx, err)
	})
	return errors.Join(err, result)
}
