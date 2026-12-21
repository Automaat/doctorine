package db

import (
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/tern/v2/migrate"
)

func TestUpgradeManualWeights(t *testing.T) {
	dsn := os.Getenv("DOCTORINE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable DOCTORINE_TEST_DATABASE_URL")
	}
	for _, users := range []int{0, 1, 2} {
		t.Run(fmt.Sprintf("%d users", users), func(t *testing.T) {
			ctx := t.Context()
			cfg, err := pgx.ParseConfig(dsn)
			if err != nil {
				t.Fatal(err)
			}
			// Tern resets session settings after each migration.
			schema := fmt.Sprintf("upgrade_%d", time.Now().UnixNano())
			cfg.RuntimeParams["search_path"] = schema
			conn, err := pgx.ConnectConfig(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close(ctx)
			if _, err := conn.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if _, err := conn.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
					t.Error(err)
				}
			}()
			m, err := migrate.NewMigrator(ctx, conn, schema+".schema_version")
			if err != nil {
				t.Fatal(err)
			}
			files, err := fs.Sub(migrationFiles, "migrations")
			if err != nil {
				t.Fatal(err)
			}
			if err := m.LoadMigrations(files); err != nil {
				t.Fatal(err)
			}
			var previous int32
			for _, migration := range m.Migrations {
				if strings.HasSuffix(migration.Name, "_measurements.sql") {
					previous = migration.Sequence - 1
					break
				}
			}
			if previous == 0 {
				t.Fatal("missing measurements migration")
			}
			if err := m.MigrateTo(ctx, previous); err != nil {
				t.Fatal(err)
			}
			if _, err := conn.Exec(ctx, `INSERT INTO users (username,password_hash)
				SELECT 'synthetic-' || n,'fake' FROM generate_series(1,$1::integer) n`, users); err != nil {
				t.Fatal(err)
			}
			if _, err := conn.Exec(ctx, `INSERT INTO weight_entries (measured_on,weight_kg,notes)
				VALUES ('2026-03-29',70,'synthetic note')`); err != nil {
				t.Fatal(err)
			}
			if err := m.MigrateTo(ctx, previous+1); err != nil {
				t.Fatal(err)
			}
			var preserved bool
			err = conn.QueryRow(ctx, `SELECT count(*)=1 AND bool_and(weight_kg=70 AND notes='synthetic note'
				AND measured_on='2026-03-29' AND owner_id IS NOT DISTINCT FROM
				(SELECT min(id) FROM users HAVING count(*)=1)) FROM weight_entries`).Scan(&preserved)
			if err != nil || !preserved {
				t.Fatalf("preservation=%v err=%v", preserved, err)
			}
		})
	}
}
