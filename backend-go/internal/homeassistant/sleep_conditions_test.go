package homeassistant

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/journal"
)

func TestLifeSleepConditions(t *testing.T) {
	f := setupContext(t, "http://localhost")
	ctx := t.Context()
	f.grantContext(t, "temperature", true)
	start := time.Date(2026, 1, 7, 23, 45, 0, 0, time.UTC)
	nights := []journal.SleepWindow{
		{Day: "2026-01-08", Start: start, End: start.Add(30 * time.Minute)},
		{Day: "2026-01-09", Start: start.Add(24 * time.Hour), End: start.Add(24*time.Hour + 45*time.Minute)},
	}
	_, err := f.pool.Exec(ctx, `WITH s AS (
 INSERT INTO home_context_sync(owner_id,purpose,mapping_id) VALUES($1,'temperature','synthetic') RETURNING series_id)
 INSERT INTO home_context_points(owner_id,purpose,series_id,observed_at,local_day,value)
 SELECT $1,'temperature',series_id,$2::timestamptz+elapsed,($2::timestamptz+elapsed)::date,v
 FROM s CROSS JOIN (VALUES(interval '0 minutes',20),('15 minutes',22),('30 minutes',30),
 ('24 hours',18),('24 hours 15 minutes',17),('24 hours 45 minutes',20)) AS readings(elapsed,v)`, f.owner, start)
	if err != nil {
		t.Fatal(err)
	}
	read := func() []journal.SleepCondition {
		t.Helper()
		var rows []journal.SleepCondition
		err := pgx.BeginTxFunc(ctx, f.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			var err error
			rows, err = SleepConditions(ctx, tx, f.owner, nights, []string{"temperature", "humidity"})
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	if rows := read(); len(rows) != 2 || rows[0].Day != "2026-01-08" || rows[0].Average != 21 || rows[0].Partial || !rows[1].Partial {
		t.Fatal(rows)
	}
	_, err = f.pool.Exec(ctx, `WITH s AS (
 INSERT INTO home_context_sync(owner_id,purpose,mapping_id) VALUES($1,'temperature','other') RETURNING series_id)
 INSERT INTO home_context_points(owner_id,purpose,series_id,observed_at,local_day,value)
 SELECT $1,'temperature',series_id,$2,'2026-01-08',9 FROM s`, f.owner, start)
	if err != nil {
		t.Fatal(err)
	}
	if rows := read(); len(rows) != 2 || !rows[0].Partial {
		t.Fatal(rows)
	}
	f.grantContext(t, "temperature", false)
	if rows := read(); len(rows) != 0 {
		t.Fatal(rows)
	}
}
