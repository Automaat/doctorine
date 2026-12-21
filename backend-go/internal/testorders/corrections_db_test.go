package testorders

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// Reproduce the ordering where completion holds the successor while the
// predecessor's evidence disappears. Wait for the actual row lock, not a timer.
func TestDeletionDuringSuccessorCompletion(t *testing.T) {
	store, pool := testStore(t)
	defer pool.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	first, err := store.Create(ctx, CreateParams{TestKeys: []string{"a"}, CadenceMonths: 1, StartsOn: &start})
	if err != nil {
		t.Fatal(err)
	}
	evidence := insertResult(t, pool, "2024-02-01", "a")
	if n, err := store.CompleteMatching(ctx, evidence, first.TestKeys); n != 1 || err != nil {
		t.Fatalf("complete first: %d %v", n, err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	next, err := scanOrder(tx.QueryRow(ctx, `SELECT `+orderColumns+` FROM test_orders WHERE previous_id=$1 FOR UPDATE`, first.ID))
	if err != nil {
		t.Fatal(err)
	}
	deletion, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	pid := deletion.Conn().PgConn().PID()
	done := make(chan error, 1)
	go func() {
		defer deletion.Release()
		_, deleteErr := deletion.Exec(ctx, `DELETE FROM examinations WHERE id=$1`, evidence)
		done <- deleteErr
	}()
	for {
		var waiting bool
		if err := tx.QueryRow(ctx, `SELECT pg_backend_pid()=ANY(pg_blocking_pids($1))`, pid).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("deletion did not wait for successor: %v", err)
		case <-time.After(5 * time.Millisecond):
		}
	}
	if _, err := finishCycle(ctx, tx, next, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	pending, err := store.List(ctx, StatusRequested)
	if err != nil || len(pending) != 1 || pending[0].PreviousID == nil || *pending[0].PreviousID != next.ID {
		t.Fatalf("expected only the newest cycle, got %+v: %v", pending, err)
	}
	if _, err := store.Update(ctx, first.ID, UpdateParams{Status: new(StatusCompleted)}); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale completion: %v", err)
	}
}

func TestMigrationPreservesLinkedCompletion(t *testing.T) {
	_, pool := testStore(t)
	defer pool.Close()
	ctx := t.Context()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	// Keep this upgrade fixture independent of later migrations.
	if _, err := tx.Exec(ctx, `CREATE SCHEMA order_upgrade;
        SET LOCAL search_path TO order_upgrade;
        CREATE TABLE examinations(id integer PRIMARY KEY,exam_date date);
        INSERT INTO examinations VALUES (1,'2024-02-29');`); err != nil {
		t.Fatal(err)
	}
	apply := func(name string) {
		t.Helper()
		sql, err := os.ReadFile("../db/migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		up, _, _ := strings.Cut(string(sql), "---- create above / drop below ----")
		if _, err := tx.Exec(ctx, up); err != nil {
			t.Fatal(err)
		}
	}
	apply("007_test_orders.sql")
	if _, err := tx.Exec(ctx, `INSERT INTO test_orders(test_keys,status,examination_id,requested_on)
        VALUES ('{a}','completed',1,'2024-01-01')`); err != nil {
		t.Fatal(err)
	}
	apply("008_follow_up_cycles.sql")
	var preserved bool
	if err := tx.QueryRow(ctx, `SELECT status='completed' AND completed_on='2024-02-29' AND evidence_ids=ARRAY[1]
        AND EXISTS(SELECT FROM test_order_history WHERE snapshot->>'completed_on'='2024-02-29') FROM test_orders`).Scan(&preserved); err != nil || !preserved {
		t.Fatalf("completion evidence lost: %v", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM examinations WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM test_orders`).Scan(&status); err != nil || status != StatusRequested {
		t.Fatalf("after correction: %s %v", status, err)
	}
}
