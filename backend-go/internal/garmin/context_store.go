package garmin

import (
	"context"
	"errors"
	"reflect"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/journal"
	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

func (b *batch) changedContexts(ctx context.Context, tx pgx.Tx) ([]measurements.GarminContext, error) {
	if len(b.contexts) == 0 {
		return nil, nil
	}
	// Check after the fetch so revocation during a request takes effect before storage.
	err := journal.RequireConsent(ctx, tx, b.cfg.owner, "garmin-personal", "context")
	if errors.Is(err, journal.ErrDenied) {
		b.contexts = nil
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// A clock rollback after midnight can put an accepted instant on the
	// previous date. Match the padded lookup used for measurement replay.
	rows, err := measurements.NewTxStore(tx).ListGarminContext(ctx, b.cfg.owner, dayStart(b.from, -2), dayStart(b.to, 2))
	if err != nil {
		return nil, err
	}
	existing := make(map[string]measurements.GarminContext, len(rows))
	for _, row := range rows {
		if row.Profile == b.cfg.source.Profile {
			row.Revision = 0
			existing[row.GroupID] = row
		}
	}
	var changed []measurements.GarminContext
	for _, row := range b.contexts {
		if old, ok := existing[row.GroupID]; !ok || !reflect.DeepEqual(old, row) {
			changed = append(changed, row)
		}
	}
	b.contextChanges = len(changed)
	return changed, nil
}

// The caller holds the same connection lock and revision as the sample import.
func (b *batch) saveContexts(ctx context.Context, tx pgx.Tx, revision int64, changes []measurements.GarminContext) error {
	if len(changes) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	src := b.cfg.source
	// A confirmed sleep window can precede the first usable metric.
	batch.Queue(`INSERT INTO measurement_sources (owner_id,source_id,profile,priority)
        VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, b.cfg.owner, src.SourceID, src.Profile, src.Priority)
	for _, c := range changes {
		batch.Queue(`
            INSERT INTO garmin_context AS old
            (owner_id,source_id,profile,group_id,revision,day,kind,category,started_at,ended_at,
             start_offset_minutes,end_offset_minutes,start_provenance,end_provenance)
            VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
            ON CONFLICT (owner_id,source_id,profile,group_id) DO UPDATE SET
                revision=excluded.revision, day=excluded.day, category=excluded.category,
                started_at=excluded.started_at, ended_at=excluded.ended_at,
                start_offset_minutes=excluded.start_offset_minutes, end_offset_minutes=excluded.end_offset_minutes,
                start_provenance=excluded.start_provenance, end_provenance=excluded.end_provenance
            WHERE old.revision < excluded.revision`, b.cfg.owner, src.SourceID, src.Profile, c.GroupID, revision,
			c.Day, c.Kind, c.Category, c.StartedAt, c.EndedAt, c.StartOffset, c.EndOffset, c.StartProvenance, c.EndProvenance)
	}
	return tx.SendBatch(ctx, batch).Close()
}
