package measurements

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
)

type database interface {
	Begin(context.Context) (pgx.Tx, error)
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type Store struct {
	pool database
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// NewTxStore keeps adapter lifecycle locks and measurement writes in one transaction.
func NewTxStore(tx pgx.Tx) *Store {
	return &Store{pool: tx}
}

// Import commits one profile's readings and health reports together. Adapters
// pass the authenticated owner separately from untrusted provider data.
func (s *Store) Import(ctx context.Context, owner int, src Source, samples []Sample, reports []Report) error {
	if owner <= 0 || !validID(src.SourceID) || src.SourceID == "manual" || !validID(src.Profile) ||
		src.Priority <= 0 || len(samples)+len(reports) == 0 {
		return ErrInvalid
	}
	batch := &pgx.Batch{}
	// Serialize imports for one profile before touching samples. Retries can
	// arrive in a different order and would otherwise lock rows in reverse.
	batch.Queue(`
		INSERT INTO measurement_sources (owner_id, source_id, profile, priority)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (owner_id, source_id, profile) DO UPDATE SET priority = excluded.priority`,
		owner, src.SourceID, src.Profile, src.Priority)
	for _, sample := range samples {
		day, err := sample.localDay()
		if err != nil {
			return err
		}
		batch.Queue(insertSample, owner, src.SourceID, src.Profile, sample.SampleID, sample.Revision,
			sample.Metric, sample.Definition, sample.Unit, sample.Value, sample.ObservedAt, sample.EndedAt,
			sample.Timezone, day, sample.Quality, sample.RoomID, sample.GroupID, sample.SessionID,
			sample.HealthKitClientID).Exec(checkRevision)
	}
	now := time.Now()
	for _, report := range reports {
		if !validID(report.Metric) || report.CheckedAt.IsZero() || report.CheckedAt.After(now) {
			return ErrInvalid
		}
		switch report.State {
		case "ok", "missing", "unsupported", "denied", "failed":
		default:
			return ErrInvalid
		}
		batch.Queue(upsertHealth, owner, src.SourceID, src.Profile, report.Metric, report.State, report.CheckedAt)
	}
	// A batch callback can reject an otherwise successful SQL statement.
	// Keep an explicit transaction so that rejection rolls back earlier rows too.
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return tx.SendBatch(ctx, batch).Close()
	})
}

func checkRevision(tag pgconn.CommandTag) error {
	if tag.RowsAffected() == 0 {
		return ErrConflict
	}
	return nil
}

const insertSample = `
	INSERT INTO measurement_samples AS old (
		owner_id, source_id, profile, sample_id, revision, metric, definition, unit, value,
		observed_at, ended_at, timezone, local_day, quality, room_id, group_id, session_id, healthkit_client_id
	) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)
	ON CONFLICT (owner_id, source_id, profile, sample_id, revision)
	DO UPDATE SET revision = old.revision
	WHERE old IS NOT DISTINCT FROM excluded`

const upsertHealth = `
	INSERT INTO measurement_health AS h (owner_id, source_id, profile, metric, state, checked_at, last_success)
	VALUES ($1,$2,$3,$4,$5,$6, CASE WHEN $5 = 'ok' THEN $6::timestamptz END)
	ON CONFLICT (owner_id, source_id, profile, metric) DO UPDATE SET
		state = CASE WHEN excluded.checked_at > h.checked_at THEN excluded.state ELSE h.state END,
		checked_at = greatest(h.checked_at, excluded.checked_at),
		last_success = greatest(h.last_success, excluded.last_success)`

// DeleteSource removes stored data. The adapter must stop retries and wait
// for in-flight imports first, since a subsequent import recreates the source.
func (s *Store) DeleteSource(ctx context.Context, owner int, sourceID, profile string) error {
	_, err := s.pool.Exec(ctx, `
		DELETE FROM measurement_sources WHERE owner_id=$1 AND source_id=$2 AND profile=$3`,
		owner, sourceID, profile)
	return err
}

func (s *Store) Health(ctx context.Context, owner int) ([]Health, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT source_id, profile, priority, metric, state, checked_at, last_success,
			greatest(0, floor(extract(epoch FROM now() - last_success)))::bigint
		FROM measurement_health JOIN measurement_sources USING (owner_id, source_id, profile)
		WHERE owner_id=$1 AND (source_id <> 'healthkit' OR $2)
		ORDER BY source_id, profile, metric`, owner, auth.IsSession(ctx))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Health, error) {
		var h Health
		var lag int64
		err := row.Scan(&h.SourceID, &h.Profile, &h.Priority, &h.Metric, &h.State, &h.CheckedAt, &h.LastSuccess, &lag)
		if h.LastSuccess != nil {
			h.LagSeconds = &lag
		}
		return h, err
	})
}

// List returns current revisions by local day, inclusive. Apply the date
// predicate only to candidates so a correction can move across midnight.
func (s *Store) List(ctx context.Context, owner int, from, to time.Time) ([]Reading, error) {
	return s.list(ctx, owner, from, to, nil)
}

// TimelineReadings returns current observations before local clock alignment and source selection.
func (s *Store) TimelineReadings(ctx context.Context, owner int, from, to time.Time) ([]Reading, error) {
	return s.list(ctx, owner, from, to, []string{"sleep", "hrv", "session", "steps", "activity"})
}

func (s *Store) list(ctx context.Context, owner int, from, to time.Time, metrics []string) ([]Reading, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT source_id, profile, priority, sample_id, revision, metric, definition, unit, value,
			observed_at, ended_at, timezone, quality, room_id, group_id, session_id, local_day,
			CASE WHEN m.metric='session' AND m.source_id='garmin-personal' THEN (
				SELECT c.category FROM garmin_context c
				WHERE (c.owner_id,c.source_id,c.profile,c.group_id)=(m.owner_id,m.source_id,m.profile,m.group_id)
					AND c.kind='activity' AND c.day=m.local_day AND c.started_at=m.observed_at AND c.ended_at=m.ended_at
			) END AS activity_category
		FROM measurement_samples m JOIN measurement_sources USING (owner_id, source_id, profile)
		WHERE owner_id=$1 AND local_day BETWEEN $2 AND $3 AND m.quality <> 'retracted'
			AND (m.source_id <> 'healthkit' OR ($5 AND m.profile='personal' AND EXISTS (
				SELECT FROM healthkit_streams hs
				JOIN sync_clients cl ON (cl.owner_id,cl.id)=(hs.owner_id,hs.sync_client_id)
				JOIN source_consents c ON c.owner_id=hs.owner_id AND c.source='device'
					AND c.purpose='healthkit_' || hs.metric
				WHERE (hs.owner_id,hs.sync_client_id,hs.metric)=(m.owner_id,m.healthkit_client_id,m.metric)
					AND cl.revoked_at IS NULL AND c.granted AND c.revision=hs.consent_revision
					AND cl.scopes->>c.purpose=hs.consent_revision::text
			)))
			AND ($4::text[] IS NULL OR metric = ANY($4)) AND NOT EXISTS (
			SELECT FROM measurement_samples newer
			WHERE (newer.owner_id, newer.source_id, newer.profile, newer.sample_id) =
				(m.owner_id, m.source_id, m.profile, m.sample_id)
			AND newer.revision > m.revision
		)
		UNION ALL
		SELECT 'manual', '', 0, id::text, 1, 'weight', 'body_mass', 'kg', weight_kg,
			NULL::timestamptz AS observed_at, NULL::timestamptz AS ended_at, '', 'manual', '', '', '', measured_on, NULL
		FROM weight_entries WHERE owner_id=$1 AND measured_on BETWEEN $2 AND $3
			AND ($4 IS NULL OR 'weight' = ANY($4))
		UNION ALL
		SELECT 'manual', '', 0, 'bp:' || id || ':' || part.definition, 1, 'blood_pressure',
			part.definition, part.unit, part.value, observed_at, NULL, timezone, 'manual', '', id::text, session_id, local_day, NULL
		FROM blood_pressure_entries
		CROSS JOIN LATERAL (VALUES
			('systolic', 'mmHg', systolic), ('diastolic', 'mmHg', diastolic), ('pulse', 'bpm', pulse)
		) AS part(definition, unit, value)
		WHERE owner_id=$1 AND local_day BETWEEN $2 AND $3 AND part.value IS NOT NULL
			AND ($4 IS NULL OR 'blood_pressure' = ANY($4))
		UNION ALL
		SELECT 'fhir-monitor', monitor_id::text, 30, reading_id || ':' || part.definition,
			revision, 'blood_pressure', part.definition, part.unit, part.value, obs.observed_at::timestamptz, NULL,
			CASE WHEN right(obs.observed_at,1)='Z' THEN 'UTC' ELSE right(obs.observed_at,6) END,
			'measured', '', reading_id, '', local_day, NULL
		FROM sync_pressures p
		CROSS JOIN LATERAL jsonb_to_record(p.payload) AS obs(
			observed_at text, systolic_mmhg float8, diastolic_mmhg float8, pulse_bpm float8)
		CROSS JOIN LATERAL (VALUES
			('systolic', 'mmHg', obs.systolic_mmhg), ('diastolic', 'mmHg', obs.diastolic_mmhg),
			('pulse', 'bpm', obs.pulse_bpm)
		) AS part(definition, unit, value)
		WHERE $5 AND owner_id=$1 AND local_day BETWEEN $2 AND $3 AND part.value IS NOT NULL
			AND ($4 IS NULL OR 'blood_pressure' = ANY($4)) AND NOT EXISTS (
				SELECT FROM sync_pressures newer
				WHERE (newer.owner_id, newer.monitor_id, newer.reading_id) =
					(p.owner_id, p.monitor_id, p.reading_id) AND newer.revision > p.revision
			)
		ORDER BY local_day, metric, definition, unit, room_id, priority, source_id, profile,
			observed_at DESC, sample_id`, owner, from, to, metrics, auth.IsSession(ctx))
	if err != nil {
		return nil, fmt.Errorf("list measurements: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Reading, error) {
		var r Reading
		var day time.Time
		err := row.Scan(&r.SourceID, &r.Profile, &r.Priority, &r.SampleID, &r.Revision,
			&r.Metric, &r.Definition, &r.Unit, &r.Value, &r.ObservedAt, &r.EndedAt,
			&r.Timezone, &r.Quality, &r.RoomID, &r.GroupID, &r.SessionID, &day, &r.ActivityCategory)
		r.Day = day.Format(time.DateOnly)
		return r, err
	})
}
