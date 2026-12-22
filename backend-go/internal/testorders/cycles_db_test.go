package testorders

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
)

func insertResult(t *testing.T, pool *pgxpool.Pool, day string, keys ...string) int {
	t.Helper()
	id := insertExam(t.Context(), t, pool, day)
	for _, key := range keys {
		if _, err := pool.Exec(t.Context(), `INSERT INTO examination_results (owner_id,examination_id,test_key,name,value_numeric)
            VALUES (900001,$1,$2,$2,1)`, id, key); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func TestBackfillAndAmbiguity(t *testing.T) {
	store, pool := testStore(t)
	defer pool.Close()
	ctx := auth.WithUser(t.Context(), &auth.User{ID: 900001})
	create := CreateParams{TestKeys: []string{"a", "b", "c"}, Requirements: [][]string{{"a"}, {"b", "c"}}}
	first, err := store.Create(ctx, create)
	if err != nil {
		t.Fatal(err)
	}
	old := insertResult(t, pool, "2000-01-01", "a", "c")
	partial := insertResult(t, pool, first.Today, "a")
	both := insertResult(t, pool, first.Today, "a", "c")
	for _, id := range []int{old, partial} {
		if n, err := store.CompleteMatching(ctx, id, create.TestKeys); n != 0 || err != nil {
			t.Fatalf("invalid evidence matched %d %v", n, err)
		}
	}
	if _, err := store.Create(ctx, create); err != nil {
		t.Fatal(err)
	}
	if n, err := store.CompleteMatching(ctx, both, create.TestKeys); n != 0 || err != nil {
		t.Fatalf("ambiguous %d %v", n, err)
	}
	status := StatusCompleted
	for _, id := range []int{old, partial} {
		if _, err := store.Update(ctx, first.ID, UpdateParams{Status: &status, ExaminationID: &id}); !errors.Is(err, ErrInvalidMatch) {
			t.Fatalf("invalid link %v", err)
		}
	}
	if _, err := store.Update(ctx, first.ID, UpdateParams{Status: &status, ExaminationID: &both}); err != nil {
		t.Fatal(err)
	}
	if n, err := store.CompleteMatching(ctx, both, create.TestKeys); n != 0 || err != nil {
		t.Fatalf("replayed notification %d %v", n, err)
	}
}

func TestCombineCorrectAndRepeat(t *testing.T) {
	store, pool := testStore(t)
	defer pool.Close()
	ctx := auth.WithUser(t.Context(), &auth.User{ID: 900001})
	keys := []string{"a", "b"}
	o, err := store.Create(ctx, CreateParams{TestKeys: keys, CadenceMonths: 12, Preparation: "sample"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE test_orders SET requested_on='2024-01-01' WHERE id=$1`, o.ID); err != nil {
		t.Fatal(err)
	}
	a := insertResult(t, pool, "2024-02-28", "a")
	b := insertResult(t, pool, "2024-02-29", "b")
	for _, id := range []int{a, b} {
		if n, err := store.CompleteMatching(ctx, id, keys); n != 0 || err != nil {
			t.Fatalf("implicit combination %d %v", n, err)
		}
	}
	list, err := store.List(ctx, StatusRequested)
	if err != nil || len(list) != 1 || len(list[0].Candidates) != 2 {
		t.Fatalf("candidates %+v %v", list, err)
	}
	status := StatusCompleted
	params := UpdateParams{Status: &status, EvidenceIDs: []int{b, a}}
	done, err := store.Update(ctx, o.ID, params)
	if err != nil || done.CompletedOn == nil || *done.CompletedOn != "2024-02-29" {
		t.Fatalf("completed %+v %v", done, err)
	}
	if _, err := store.Update(ctx, o.ID, params); !errors.Is(err, ErrConflict) {
		t.Fatalf("replay %v", err)
	}
	list, err = store.List(ctx, StatusRequested)
	if err != nil || len(list) != 1 || list[0].DueOn == nil || *list[0].DueOn != "2025-02-28" || list[0].RequestedOn != "2024-03-01" ||
		len(list[0].Candidates) != 0 || list[0].Preparation != "sample" {
		t.Fatalf("successor %+v %v", list, err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM examinations WHERE id=$1`, a); err != nil {
		t.Fatal(err)
	}
	list, err = store.List(ctx, StatusRequested)
	if err != nil || len(list) != 1 || list[0].ID != o.ID || list[0].CompletedOn != nil || len(list[0].Candidates) != 1 {
		t.Fatalf("correction %+v %v", list, err)
	}
	replacement := insertResult(t, pool, "2024-03-01", "a", "b")
	if n, err := store.CompleteMatching(ctx, replacement, keys); n != 1 || err != nil {
		t.Fatalf("replacement %d %v", n, err)
	}
	list, err = store.List(ctx, StatusRequested)
	if err != nil || len(list) != 1 || list[0].DueOn == nil || *list[0].DueOn != "2025-03-01" {
		t.Fatalf("recalculation %+v %v", list, err)
	}
}

func TestIdempotentScheduling(t *testing.T) {
	store, pool := testStore(t)
	defer pool.Close()
	ctx := auth.WithUser(t.Context(), &auth.User{ID: 900001})
	key := "retry"
	params := CreateParams{RequestKey: &key, TestKeys: []string{"a"}, ManualOnly: true}
	var group sync.WaitGroup
	for range 4 {
		group.Go(func() {
			if _, err := store.Create(ctx, params); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	list, err := store.List(ctx, StatusRequested)
	if err != nil || len(list) != 1 {
		t.Fatalf("duplicate %+v %v", list, err)
	}
	o := list[0]
	params.Preparation = "changed"
	if _, err := store.Create(ctx, params); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflicting retry %v", err)
	}
	exam := insertResult(t, pool, o.Today, "a")
	if n, err := store.CompleteMatching(ctx, exam, params.TestKeys); err != nil || n != 0 {
		t.Fatalf("manual only %d %v", n, err)
	}
	edited, err := store.Update(ctx, o.ID, UpdateParams{Revision: &o.Revision, Plan: &params})
	if err != nil || edited.Preparation != "changed" {
		t.Fatalf("edit %+v %v", edited, err)
	}
	later := time.Now().UTC().AddDate(0, 0, 2)
	if _, err := store.Update(ctx, o.ID, UpdateParams{Revision: &o.Revision, DeferUntil: &later}); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale edit %v", err)
	}
	deferred, err := store.Update(ctx, o.ID, UpdateParams{Revision: &edited.Revision, DeferUntil: &later})
	if err != nil || deferred.DateSource != "Deferred" {
		t.Fatalf("defer %+v %v", deferred, err)
	}
	status := StatusCompleted
	if _, err := store.Update(ctx, o.ID, UpdateParams{Status: &status}); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM test_order_history WHERE order_id=$1`, o.ID).Scan(&count); err != nil || count != 4 {
		t.Fatalf("audit %d %v", count, err)
	}
}
