package measurements

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

// GarminContext keeps clock evidence separate from sample identity and daily aggregation.
type GarminContext struct {
	SourceID        string    `json:"source_id"`
	Profile         string    `json:"profile"`
	GroupID         string    `json:"group_id"`
	Revision        int64     `json:"revision"`
	Day             string    `json:"day"`
	Kind            string    `json:"kind"`
	Category        *string   `json:"category"`
	StartedAt       time.Time `json:"started_at"`
	EndedAt         time.Time `json:"ended_at"`
	StartOffset     *int      `json:"start_offset_minutes"`
	EndOffset       *int      `json:"end_offset_minutes"`
	StartProvenance string    `json:"start_provenance"`
	EndProvenance   string    `json:"end_provenance"`
}

func (s *Store) ReadGarminContext(w http.ResponseWriter, r *http.Request) {
	read(w, r, s.ListGarminContext)
}

func (s *Store) ListGarminContext(ctx context.Context, owner int, from, to time.Time) ([]GarminContext, error) {
	rows, err := s.pool.Query(ctx, `
        SELECT source_id,profile,group_id,revision,to_char(day,'YYYY-MM-DD'),kind,category,
               started_at,ended_at,start_offset_minutes,end_offset_minutes,start_provenance,end_provenance
        FROM garmin_context WHERE owner_id=$1 AND day BETWEEN $2 AND $3
        ORDER BY day,started_at,profile,group_id`, owner, from, to)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (GarminContext, error) {
		var c GarminContext
		err := row.Scan(&c.SourceID, &c.Profile, &c.GroupID, &c.Revision, &c.Day, &c.Kind, &c.Category,
			&c.StartedAt, &c.EndedAt, &c.StartOffset, &c.EndOffset, &c.StartProvenance, &c.EndProvenance)
		c.StartedAt, c.EndedAt = c.StartedAt.UTC(), c.EndedAt.UTC()
		return c, err
	})
}
