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

func TestExplicitLegacyOwner(t *testing.T) {
	dsn := os.Getenv("DOCTORINE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	ctx := t.Context()
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("ownership_%d", time.Now().UnixNano())
	cfg.RuntimeParams["search_path"] = schema
	cfg.RuntimeParams["doctorine.legacy_owner_id"] = "10"
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	exec := func(sql string) {
		t.Helper()
		if _, err := conn.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE SCHEMA " + schema)
	defer exec("DROP SCHEMA " + schema + " CASCADE")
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
	if err := m.MigrateTo(ctx, 18); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO users(id,username,password_hash,is_admin) VALUES(10,'first','synthetic',true),(20,'second','synthetic',false);
 INSERT INTO test_orders(test_keys) VALUES('{marker}');
 INSERT INTO weight_entries(measured_on,weight_kg) VALUES('2026-02-01',72);
 INSERT INTO examinations(title,exam_date) VALUES ('synthetic','2026-02-01');
 INSERT INTO documents(title,original_filename,storage_name,content_type,size_bytes,sha256_hex,examination_id)
 VALUES('synthetic','test.pdf','test','application/pdf',10,repeat('b',64),1)`)
	if err := m.MigrateTo(ctx, 19); err == nil {
		t.Fatal("assigned ambiguous data")
	}
	exec("DELETE FROM users WHERE id=20")
	migration := m.Migrations[18].UpSQL
	for _, owner := range []string{"", "20", "10"} {
		exec("BEGIN")
		if _, err := conn.Exec(ctx, "SELECT set_config('doctorine.legacy_owner_id',$1,true)", owner); err != nil {
			t.Fatal(err)
		}
		_, err := conn.Exec(ctx, migration)
		exec("ROLLBACK")
		if (err == nil) != (owner == "10") {
			t.Fatalf("owner %q: %v", owner, err)
		}
	}
	if err := m.MigrateTo(ctx, 19); err != nil {
		t.Fatal(err)
	}
	var ok bool
	err = conn.QueryRow(ctx, `SELECT (SELECT owner_id=10 AND revision=1 FROM test_orders)
 AND (SELECT count(*)=1 FROM test_order_history)
 AND (SELECT owner_id=10 AND weight_kg=72 FROM weight_entries)
 AND (SELECT owner_id=10 AND examination_id=1 AND storage_name='test' FROM documents)`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("migration lost legacy data", err)
	}
	exec(`INSERT INTO supplements(owner_id,name,value_text,frequency,notes)
 VALUES(10,'Synthetic','one scoop','every other morning','keep note')`)
	if err := m.MigrateTo(ctx, 22); err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO users(id,username,password_hash,is_admin) VALUES(20,'second','synthetic',false)")
	if err := m.MigrateTo(ctx, 23); err != nil {
		t.Fatal(err)
	}
	err = conn.QueryRow(ctx, `SELECT (SELECT count(*)=2 FROM users)
 AND NOT EXISTS (SELECT FROM source_consents) AND NOT EXISTS (SELECT FROM journal_entries)`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("journal upgrade changed accounts or opted them in", err)
	}
	exec(`INSERT INTO measurement_sources(owner_id,source_id,profile,priority)
 VALUES(10,'garmin-personal','synthetic',10)`)
	if err := m.MigrateTo(ctx, 24); err != nil {
		t.Fatal(err)
	}
	err = conn.QueryRow(ctx, `SELECT (SELECT count(*)=2 FROM users)
 AND NOT EXISTS (SELECT FROM source_consents) AND NOT EXISTS (SELECT FROM garmin_context)
 AND EXISTS (SELECT FROM measurement_sources WHERE owner_id=10 AND profile='synthetic')`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("Garmin upgrade changed existing sources or opted them in", err)
	}
	if err := m.MigrateTo(ctx, 25); err != nil {
		t.Fatal(err)
	}
	err = conn.QueryRow(ctx, `SELECT NOT EXISTS (SELECT FROM journal_telegram)
 AND NOT EXISTS (SELECT FROM source_consents) AND NOT EXISTS (SELECT FROM journal_entries)
 AND EXISTS (SELECT FROM measurement_sources WHERE owner_id=10 AND profile='synthetic')`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("Telegram upgrade changed existing sources or opted them in", err)
	}
	checkHomeContextMigration(t, conn, m)
	checkDeviceMigration(t, conn, m)
	checkInterviewMigration(t, conn, m)
	if err := m.MigrateTo(ctx, 24); err != nil {
		t.Fatal(err)
	}
	err = conn.QueryRow(ctx, `SELECT to_regclass('journal_telegram') IS NULL
 AND NOT EXISTS (SELECT FROM garmin_context) AND NOT EXISTS (SELECT FROM source_consents)`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("Telegram downgrade lost Garmin context or journal schema", err)
	}
	if err := m.MigrateTo(ctx, 23); err != nil {
		t.Fatal(err)
	}
	err = conn.QueryRow(ctx, `SELECT to_regclass('garmin_context') IS NULL
 AND NOT EXISTS (SELECT FROM source_consents)
 AND EXISTS (SELECT FROM measurement_sources WHERE owner_id=10 AND profile='synthetic')`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("Garmin downgrade lost sources or journal schema", err)
	}
	if err := m.MigrateTo(ctx, 22); err != nil {
		t.Fatal(err)
	}
	if err := m.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	err = conn.QueryRow(ctx, `SELECT owner_id=10 AND value_text='one scoop'
 AND frequency='every other morning' AND notes='keep note'
 AND NOT EXISTS (SELECT FROM supplement_revisions) FROM supplements`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("upgrade changed unstructured supplement", err)
	}
}

func checkHomeContextMigration(t *testing.T, conn *pgx.Conn, m *migrate.Migrator) {
	t.Helper()
	ctx := t.Context()
	if _, err := conn.Exec(ctx, `INSERT INTO home_assistant(owner_id,config_id,timezone,initial_room,connected)
 VALUES(10,'synthetic','UTC','main',true)`); err != nil {
		t.Fatal(err)
	}
	if err := m.MigrateTo(ctx, 26); err != nil {
		t.Fatal(err)
	}
	var ok bool
	err := conn.QueryRow(ctx, `SELECT NOT EXISTS (SELECT FROM home_context_points)
 AND NOT EXISTS (SELECT FROM home_context_sync) AND NOT EXISTS (SELECT FROM source_consents)
 AND EXISTS (SELECT FROM home_assistant WHERE owner_id=10 AND connected AND initial_room='main')`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("context migration activated collection or changed room settings", err)
	}
	if err := m.MigrateTo(ctx, 25); err != nil {
		t.Fatal(err)
	}
	err = conn.QueryRow(ctx, `SELECT to_regclass('home_context_points') IS NULL
 AND to_regclass('home_context_sync') IS NULL AND NOT EXISTS (SELECT FROM journal_telegram)
 AND NOT EXISTS (SELECT FROM garmin_context) AND NOT EXISTS (SELECT FROM source_consents)
 AND EXISTS (SELECT FROM home_assistant WHERE owner_id=10 AND connected)`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("context downgrade changed existing sources", err)
	}
}

func checkDeviceMigration(t *testing.T, conn *pgx.Conn, m *migrate.Migrator) {
	t.Helper()
	ctx := t.Context()
	if err := m.MigrateTo(ctx, 27); err != nil {
		t.Fatal(err)
	}
	if err := m.MigrateTo(ctx, 28); err != nil {
		t.Fatal(err)
	}
	var ok bool
	err := conn.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM sync_clients)
 AND NOT EXISTS(SELECT FROM sync_aggregates) AND NOT EXISTS(SELECT FROM source_consents)`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("device upgrade created a grant or observations", err)
	}
	if err := m.MigrateTo(ctx, 27); err != nil {
		t.Fatal(err)
	}
	err = conn.QueryRow(ctx, `SELECT to_regclass('sync_clients') IS NULL AND to_regclass('sync_aggregates') IS NULL
 AND NOT EXISTS(SELECT FROM outdoor_days) AND NOT EXISTS(SELECT FROM journal_entries)`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("device downgrade changed journal or outdoor tables", err)
	}
}

func checkInterviewMigration(t *testing.T, conn *pgx.Conn, m *migrate.Migrator) {
	t.Helper()
	ctx := t.Context()
	var version int32
	for _, migration := range m.Migrations {
		if strings.HasSuffix(migration.Name, "_journal_interviews.sql") {
			version = migration.Sequence
		}
	}
	if version == 0 {
		t.Fatal("missing interview migration")
	}
	if err := m.MigrateTo(ctx, version-1); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `INSERT INTO journal_telegram
 (owner_id,binding,status,prompt,message_id,expires_at,rated,next_update,retry_at,next_send)
 VALUES(10,'synthetic','paired','energy',42,now()+interval '1 minute',false,8,now()+interval '1 hour',now())`); err != nil {
		t.Fatal(err)
	}
	if err := m.MigrateTo(ctx, version); err != nil {
		t.Fatal(err)
	}
	var ok bool
	if err := conn.QueryRow(ctx, `SELECT status='paired' AND schedule='{}' AND progress='{}'
 AND schedule_revision=0 AND prompt='energy' AND next_update=8 AND retry_at>now()
 FROM journal_telegram WHERE owner_id=10`).Scan(&ok); err != nil || !ok {
		t.Fatal("upgrade changed existing menu or opted owner in", err)
	}
	checkPressureMigration(t, conn, m, version)
	checkTelegramReportingMigration(t, conn, m)
	if err := m.MigrateTo(ctx, version-1); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(ctx, `SELECT status='paired' AND prompt='' AND message_id=0
 AND next_update=8 AND retry_at>now() FROM journal_telegram WHERE owner_id=10`).Scan(&ok); err != nil || !ok {
		t.Fatal("unsafe legacy menu or lost backoff", err)
	}
	if _, err := conn.Exec(ctx, "DELETE FROM journal_telegram WHERE owner_id=10"); err != nil {
		t.Fatal(err)
	}
	if err := m.MigrateTo(ctx, 25); err != nil {
		t.Fatal(err)
	}
}

func checkPressureMigration(t *testing.T, conn *pgx.Conn, m *migrate.Migrator, interviews int32) {
	t.Helper()
	ctx := t.Context()
	if _, err := conn.Exec(ctx, `UPDATE journal_telegram SET schedule_revision=2 WHERE owner_id=10;
 INSERT INTO source_consents(owner_id,source,purpose,granted,revision) VALUES(10,'device','calendar',true,1);
 INSERT INTO sync_clients(owner_id,token_hash,scopes,cursor) VALUES(10,'synthetic','{"calendar":1}',3)`); err != nil {
		t.Fatal(err)
	}
	for _, version := range []int32{interviews + 1, interviews} {
		if err := m.MigrateTo(ctx, version); err != nil {
			t.Fatal(err)
		}
		var ok bool
		err := conn.QueryRow(ctx, `SELECT
 (SELECT schedule_revision=2 AND prompt='energy' FROM journal_telegram WHERE owner_id=10)
 AND (SELECT cursor=3 AND scopes='{"calendar":1}' FROM sync_clients WHERE owner_id=10)
 AND (SELECT granted AND revision=1 FROM source_consents WHERE owner_id=10 AND source='device' AND purpose='calendar')
 AND NOT EXISTS(SELECT FROM source_consents WHERE purpose='pressure')
 AND (to_regclass('sync_pressures') IS NOT NULL)=$1`, version > interviews).Scan(&ok)
		if err != nil || !ok {
			t.Fatal("pressure migration changed existing state or did not match version", version, err)
		}
		if version > interviews {
			if err := conn.QueryRow(ctx, "SELECT NOT EXISTS(SELECT FROM sync_pressures)").Scan(&ok); err != nil || !ok {
				t.Fatal("upgrade created pressure history", err)
			}
		}
	}
	if _, err := conn.Exec(ctx, `DELETE FROM sync_clients WHERE owner_id=10;
 DELETE FROM source_consents WHERE owner_id=10 AND source='device' AND purpose='calendar'`); err != nil {
		t.Fatal(err)
	}
}

func checkTelegramReportingMigration(t *testing.T, conn *pgx.Conn, m *migrate.Migrator) {
	t.Helper()
	ctx := t.Context()
	move := func(version int32) {
		t.Helper()
		if err := m.MigrateTo(ctx, version); err != nil {
			t.Fatal(err)
		}
	}
	exec := func(sql string) {
		t.Helper()
		if _, err := conn.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	move(31)
	exec(`UPDATE journal_telegram SET schedule='{"evening":"20:30"}',progress='{"sent":{"evening":"2026-12-27"}}' WHERE owner_id=10`)
	exec(`INSERT INTO source_consents(owner_id,source,purpose,granted,revision) VALUES(10,'telegram','journal',true,1);
 INSERT INTO journal_entries(owner_id,source,client_id,revision,observed_at,local_day,withdrawn,payload)
 VALUES(10,'telegram','legacy',1,now(),current_date,false,'{"scores":{"energy":1}}')`)
	for range 2 {
		move(32)
		var ok bool
		if err := conn.QueryRow(ctx, `SELECT
  (SELECT count(*)=1 FROM source_consents WHERE source='telegram' AND purpose='journal' AND granted)
  AND NOT EXISTS(SELECT FROM source_consents WHERE purpose='reporting')
  AND (SELECT schedule='{"evening":"20:30"}' AND progress='{"sent":{"evening":"2026-12-27"}}'
  FROM journal_telegram WHERE owner_id=10)
  AND (SELECT telegram_context IS NULL AND telegram_received_at IS NULL AND report_revision IS NULL
  AND payload->'scores'->>'energy'='1' FROM journal_entries WHERE client_id='legacy')`).Scan(&ok); err != nil || !ok {
			t.Fatal("upgrade changed history or enabled reporting", err)
		}
		exec(`INSERT INTO source_consents(owner_id,source,purpose,granted,revision,report_history)
  VALUES(10,'telegram','reporting',true,1,'all')`)
		move(31)
	}
	exec(`DELETE FROM source_consents WHERE source='telegram'; DELETE FROM journal_entries WHERE client_id='legacy'`)
}
