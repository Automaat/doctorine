package documents

import (
	"context"
	"errors"
	"os"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Cleanup retries committed removals. Only startup passes owner zero.
func Cleanup(ctx context.Context, pool *pgxpool.Pool, dir string, owner int) error {
	rows, err := pool.Query(ctx, `SELECT storage_name FROM pending_file_deletions
        WHERE owner_id=$1 OR $1=0`, owner)
	if err != nil {
		return err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	var failures error
	for _, name := range names {
		if err := removeUpload(dir, name); err != nil && !errors.Is(err, os.ErrNotExist) {
			failures = errors.Join(failures, err)
			continue
		}
		if _, err := pool.Exec(ctx, "DELETE FROM pending_file_deletions WHERE storage_name=$1", name); err != nil {
			return err
		}
	}
	return failures
}
