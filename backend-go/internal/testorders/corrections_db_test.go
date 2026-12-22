package testorders

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
)

func TestMatchingDuringEvidenceDeletion(t *testing.T) {
	for _, tc := range []struct {
		name string
		keys []string
	}{
		{"reopened order makes match ambiguous", []string{"x"}},
		{"shared evidence with reversed successor IDs", []string{"x", "y"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, pool := testStore(t)
			defer pool.Close()
			ctx, cancel := context.WithTimeout(auth.WithUser(t.Context(), &auth.User{ID: 900001}), 10*time.Second)
			defer cancel()
			start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
			create := func(key string, months int) int {
				t.Helper()
				o, err := store.Create(ctx, CreateParams{TestKeys: []string{key}, CadenceMonths: months, StartsOn: &start})
				if err != nil {
					t.Fatal(err)
				}
				return o.ID
			}
			var ids []int
			for _, key := range tc.keys {
				ids = append(ids, create(key, 1))
			}
			prior := insertResult(t, pool, "2024-02-01", tc.keys...)
			for _, id := range slices.Backward(ids) {
				if _, err := store.Update(ctx, id, UpdateParams{Status: new(StatusCompleted), EvidenceIDs: []int{prior}}); err != nil {
					t.Fatal(err)
				}
			}
			create("x", 0)
			incoming := insertResult(t, pool, "2024-03-01", tc.keys...)

			hold, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer hold.Rollback(ctx)
			// Pause the delete after the trigger has locked the first successor.
			if _, err := hold.Exec(ctx, `LOCK TABLE test_order_history IN SHARE MODE`); err != nil {
				t.Fatal(err)
			}
			deletion, err := pool.Acquire(ctx)
			if err != nil {
				t.Fatal(err)
			}
			pid := deletion.Conn().PgConn().PID()
			deleted := make(chan error, 1)
			go func() {
				defer deletion.Release()
				_, err := deletion.Exec(ctx, `DELETE FROM examinations WHERE id=$1`, prior)
				deleted <- err
			}()
			waitForBlocker(t, ctx, pool, hold.Conn().PgConn().PID())
			type result struct {
				count int
				err   error
			}
			matched := make(chan result, 1)
			go func() {
				n, err := store.CompleteMatching(ctx, incoming, tc.keys)
				matched <- result{n, err}
			}()
			waitForBlocker(t, ctx, pool, pid)
			if err := hold.Rollback(ctx); err != nil {
				t.Fatal(err)
			}
			if err := <-deleted; err != nil {
				t.Fatal(err)
			}
			got := <-matched
			if got.err != nil || got.count != 0 {
				t.Fatalf("expected manual selection, completed %d: %v", got.count, got.err)
			}
			pending, err := store.List(ctx, StatusRequested)
			if err != nil || len(pending) != len(ids)+1 {
				t.Fatalf("open orders: %d, error: %v", len(pending), err)
			}
			for _, order := range pending {
				if order.PreviousID != nil || len(order.Candidates) != 1 || order.Candidates[0].ID != incoming {
					t.Fatalf("unexpected active order or evidence: %+v", order)
				}
			}
		})
	}
}

func waitForBlocker(t *testing.T, ctx context.Context, pool *pgxpool.Pool, pid uint32) {
	t.Helper()
	for {
		var waiting bool
		err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_stat_activity
            WHERE datname=current_database() AND $1::int=ANY(pg_blocking_pids(pid)))`, pid).Scan(&waiting)
		if err != nil {
			t.Fatalf("wait for blocker %d: %v", pid, err)
		}
		if waiting {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Reproduce the ordering where completion holds the successor while the
// predecessor's evidence disappears. Wait for the actual row lock, not a timer.
func TestDeletionDuringSuccessorCompletion(t *testing.T) {
	store, pool := testStore(t)
	defer pool.Close()
	ctx, cancel := context.WithTimeout(auth.WithUser(t.Context(), &auth.User{ID: 900001}), 10*time.Second)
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
	ctx := auth.WithUser(t.Context(), &auth.User{ID: 900001})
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
	apply("009_follow_up_cycles.sql")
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
