package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/testorders"
)

const (
	reviewStart  = `{"revision":0,"action":"start","effective_on":"2000-01-01","plan":{"anchor":"2000-01-01","purpose":"private reason","a":{"servings":"1"}},"result_ids":[1]}`
	createReview = `{"revision":1,"zone":"UTC","requirements":[["private_key"],["second","alternative"]],"due_on":"2099-01-01","request_key":"retry"}`
	reviewPath   = "/supplements/1/reviews"
	changePath   = "/supplements/1/revisions"
)

type reviewClient struct {
	t       *testing.T
	pool    *pgxpool.Pool
	logs    bytes.Buffer
	handler http.Handler
}

func newReviewClient(t *testing.T) *reviewClient {
	t.Helper()
	c := &reviewClient{t: t, pool: accountDB(t)}
	dir := t.TempDir()
	seedAccounts(t, c.pool, dir)
	c.handler, _ = New(Config{UploadDir: dir}, slog.New(slog.NewJSONHandler(&c.logs, nil)), Deps{Pool: c.pool})
	c.call("alice", "POST", changePath, reviewStart, 201)
	return c
}

func (c *reviewClient) call(who, method, path, body string, want int) []byte {
	c.t.Helper()
	r := httptest.NewRequestWithContext(c.t.Context(), method, "/api"+path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+who)
	r.Header.Set("X-Request-Id", "private_key")
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c.handler.ServeHTTP(w, r)
	if w.Code != want {
		c.t.Fatalf("%s %s: got %d want %d %s", method, path, w.Code, want, w.Body.String())
	}
	return w.Body.Bytes()
}

func (c *reviewClient) order(method, path, body string) testorders.Order {
	c.t.Helper()
	status := 200
	if method == "POST" {
		status = 201
	}
	var o testorders.Order
	if err := json.Unmarshal(c.call("alice", method, path, body, status), &o); err != nil {
		c.t.Fatal(err)
	}
	return o
}

func (c *reviewClient) active() []testorders.Order {
	c.t.Helper()
	var list []testorders.Order
	if err := json.Unmarshal(c.call("alice", "GET", "/test-orders?status=requested", "", 200), &list); err != nil {
		c.t.Fatal(err)
	}
	var reviews []testorders.Order
	for _, o := range list {
		if o.SupplementID != nil {
			reviews = append(reviews, o)
		}
	}
	return reviews
}

func TestSupplementReviewEvidence(t *testing.T) {
	c := newReviewClient(t)
	ctx := t.Context()
	o := c.order("POST", reviewPath, createReview)
	path := fmt.Sprintf("/supplements/reviews/%d", o.ID)
	if o.SupplementDigest || o.SupplementID == nil || *o.SupplementID != 1 || o.SupplementRevision == nil || *o.SupplementRevision != 1 {
		t.Fatal("wrong schedule or automatic consent", o)
	}
	if _, err := c.pool.Exec(ctx, `
 INSERT INTO examinations(owner_id,title,exam_date)
 SELECT 1,'synthetic',(now() AT TIME ZONE 'utc')::date + offset_days
 FROM unnest(ARRAY[-1,0,0,0,0,1]) AS offset_days;
 INSERT INTO examination_results(owner_id,examination_id,test_key,name,value_text)
 VALUES (1,3,'private_key','old','1'),(1,3,'second','old','1'),
 (1,4,'private_key','empty','   '),(1,5,'other','unrelated','1'),
 (1,6,'private_key','part','1'),(1,7,'alternative','rest','2'),
 (1,8,'second','future','1');
 UPDATE examinations SET exam_date=(now() AT TIME ZONE 'utc')::date WHERE id=1;
 INSERT INTO examination_results(owner_id,examination_id,test_key,name,value_numeric)
 VALUES(1,1,'private_key','preexisting',1),(1,1,'second','preexisting',1)`); err != nil {
		t.Fatal(err)
	}
	active := c.active()
	if len(active) != 1 || len(active[0].Candidates) != 2 {
		t.Fatal(active)
	}
	c.call("alice", "PATCH", path, `{"revision":1,"status":"completed"}`, 422)
	for _, ids := range []string{"1", "2", "3", "4,7", "5,6,7", "6", "6,8", "6,6,7"} {
		c.call("alice", "PATCH", path, `{"revision":1,"status":"completed","evidence_ids":[`+ids+`]}`, 422)
	}
	done := c.order("PATCH", path, `{"revision":1,"status":"completed","evidence_ids":[6,7]}`)
	if len(done.EvidenceIDs) != 2 || len(c.active()) != 0 {
		t.Fatal(done)
	}
	if _, err := c.pool.Exec(ctx, "DELETE FROM examinations WHERE id IN (1,7)"); err != nil {
		t.Fatal(err)
	}
	active = c.active()
	if len(active) != 1 || len(active[0].EvidenceIDs) != 0 || len(active[0].Candidates) != 1 {
		t.Fatal(active)
	}
	var history []struct {
		Status    string `json:"status"`
		Available []int  `json:"available_evidence_ids"`
	}
	if err := json.Unmarshal(c.call("alice", "GET", "/test-orders/history", "", 200), &history); err != nil || len(history) < 2 || history[1].Status != "completed" || len(history[1].Available) != 1 || history[1].Available[0] != 6 {
		t.Fatal("stale link in history", history, err)
	}
	data := c.call("alice", "GET", "/supplements", "", 200)
	if bytes.Contains(data, []byte(`"result_ids":[1]`)) || !bytes.Contains(data, []byte(`"servings":"1"`)) {
		t.Fatal(string(data))
	}
}

func TestSupplementReviewControl(t *testing.T) {
	c := newReviewClient(t)
	token := auth.PersonalTokenPrefix + "alice"
	c.call("bravo", "POST", reviewPath, createReview, 404)
	c.call(token, "POST", reviewPath, createReview, 403)
	c.call("alice", "POST", reviewPath, strings.Replace(createReview, "UTC", "bad/zone", 1), 422)
	c.call("alice", "POST", reviewPath, strings.Replace(createReview, `"revision":1`, `"revision":2`, 1), 409)
	o := c.order("POST", reviewPath, createReview)
	if retry := c.order("POST", reviewPath, createReview); retry.ID != o.ID {
		t.Fatal("duplicate review")
	}
	c.call("alice", "POST", reviewPath, strings.Replace(createReview, "retry", "new", 1), 409)
	c.call("alice", "POST", reviewPath, strings.Replace(createReview, "2099", "2098", 1), 409)
	path := fmt.Sprintf("/supplements/reviews/%d", o.ID)
	const edit = `{"revision":1,"plan":{"requirements":[["private_key"]],"due_on":"2098-01-01"},"digest":true}`
	c.call(token, "PATCH", path, edit, 403)
	c.call("bravo", "PATCH", path, edit, 404)
	c.call("alice", "PATCH", fmt.Sprintf("/test-orders/%d", o.ID), `{"revision":1,"status":"completed"}`, 409)
	c.call("alice", "DELETE", fmt.Sprintf("/test-orders/%d", o.ID), "", 409)
	changed := c.order("PATCH", path, edit)
	if !changed.SupplementDigest || changed.Revision != 2 || *changed.DueOn != "2098-01-01" {
		t.Fatal(changed)
	}
	c.call("alice", "PATCH", path, edit, 409)
	snoozed := c.order("PATCH", path, `{"revision":2,"defer_until":"2099-03-01"}`)
	if *snoozed.DueOn != "2099-03-01" || snoozed.DateSource != "Deferred" {
		t.Fatal(snoozed)
	}
	c.order("PATCH", path, `{"revision":3,"status":"canceled"}`)
	if len(c.active()) != 0 || c.order("POST", reviewPath, createReview).Status != "canceled" {
		t.Fatal("replayed canceled review")
	}
	if bytes.Contains(c.call("bravo", "GET", "/test-orders/history", "", 200), []byte("private_key")) {
		t.Fatal("cross-account review")
	}
	checkArchive(t, c.call("alice", "GET", "/account/export", "", 200), "alice", "bravo")
	c.call("alice", "DELETE", "/account", `{"id":1,"confirm":"DELETE alice"}`, 204)
	var count int
	if err := c.pool.QueryRow(t.Context(), "SELECT count(*) FROM test_orders WHERE supplement_id IS NOT NULL").Scan(&count); err != nil || count != 0 {
		t.Fatal("review survived deletion", err)
	}
	for _, value := range []string{"private_key", "private reason", "/supplements/1/", "retry", "alice"} {
		if strings.Contains(c.logs.String(), value) {
			t.Fatal("sensitive log", value)
		}
	}
}

func TestSupplementReviewSchedule(t *testing.T) {
	c := newReviewClient(t)
	c.order("POST", reviewPath, createReview)
	c.call("alice", "POST", changePath, `{"action":"stop","revision":1,"effective_on":"2099-12-01"}`, 201)
	if got := c.active(); len(got) != 1 || got[0].Revision != 2 {
		t.Fatal(got)
	}
	c.call("alice", "POST", changePath, `{"action":"stop","correction":true,"revision":2,"effective_on":"2000-01-02"}`, 201)
	if len(c.active()) != 0 {
		t.Fatal("stale review after correction")
	}
	c.call("alice", "POST", reviewPath, strings.Replace(createReview, "retry", "next", 1), 409)
}

func TestSupplementReviewConcurrentCreateAndMatch(t *testing.T) {
	c := newReviewClient(t)
	ctx := auth.WithUser(t.Context(), &auth.User{ID: 1})
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			r := httptest.NewRequestWithContext(ctx, "POST", "/api"+reviewPath, strings.NewReader(createReview))
			r.Header.Set("Authorization", "Bearer alice")
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			c.handler.ServeHTTP(w, r)
			if w.Code != 201 {
				t.Error(w.Code, w.Body.String())
			}
		})
	}
	wg.Wait()
	var count int
	if err := c.pool.QueryRow(ctx, "SELECT count(*) FROM test_orders WHERE supplement_id=1").Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	if _, err := c.pool.Exec(ctx, `
 INSERT INTO examinations(owner_id,title,exam_date) VALUES(1,'synthetic',(now() AT TIME ZONE 'utc')::date);
 INSERT INTO examination_results(owner_id,examination_id,test_key,name,value_numeric)
 VALUES(1,3,'private_key','one',1),(1,3,'second','two',1)`); err != nil {
		t.Fatal(err)
	}
	store := testorders.NewStore(c.pool)
	for _, overlap := range []bool{false, true} {
		if overlap {
			if _, err := store.Create(ctx, testorders.CreateParams{TestKeys: []string{"second"}}); err != nil {
				t.Fatal(err)
			}
		}
		if matched, err := store.CompleteMatching(ctx, 3, []string{"second"}); err != nil || matched != 0 {
			t.Fatal("unexpected automatic completion", matched, err)
		}
	}
	if got := c.active(); len(got) != 1 || len(got[0].Candidates) != 1 {
		t.Fatal(got)
	}
}

func TestSupplementReviewCorrection(t *testing.T) {
	c := newReviewClient(t)
	body := strings.Replace(createReview, `"zone"`, `"digest":true,"zone"`, 1)
	first := c.order("POST", reviewPath, body)
	if _, err := c.pool.Exec(t.Context(), `
 INSERT INTO examinations(owner_id,title,exam_date) VALUES(1,'synthetic',(now() AT TIME ZONE 'utc')::date);
 INSERT INTO examination_results(owner_id,examination_id,test_key,name,value_numeric)
 VALUES(1,3,'private_key','one',1),(1,3,'second','two',1)`); err != nil {
		t.Fatal(err)
	}
	correction := strings.NewReplacer(`"revision":0`, `"revision":1,"correction":true`, "private reason", "corrected purpose").Replace(reviewStart)
	c.call("alice", "POST", changePath, correction, 201)
	list := c.active()
	if len(list) != 1 || list[0].ID != first.ID || list[0].Revision != 2 || *list[0].SupplementRevision != 2 ||
		!list[0].SupplementDigest || list[0].RequestedOn != first.RequestedOn || len(list[0].Candidates) != 1 {
		t.Fatal("correction lost review", list)
	}
	if retry := c.order("POST", reviewPath, body); retry.ID != first.ID || retry.Revision != 2 {
		t.Fatal("replay", retry)
	}
	path := fmt.Sprintf("/supplements/reviews/%d", first.ID)
	c.call("alice", "PATCH", path, `{"revision":1,"status":"completed","evidence_ids":[3]}`, 409)
	c.call("alice", "PATCH", path, `{"revision":2,"status":"completed","evidence_ids":[3]}`, 200)
	c.call("alice", "POST", changePath, strings.Replace(correction, `"revision":1`, `"revision":2`, 1), 201)
	if len(c.active()) != 0 {
		t.Fatal("correction reopened a valid completion")
	}
	c.call("alice", "DELETE", "/examinations/3", "", 204)
	reopened := c.active()
	if len(reopened) != 1 || reopened[0].ID != first.ID || *reopened[0].SupplementRevision != 3 || !reopened[0].SupplementDigest || len(reopened[0].EvidenceIDs) != 0 {
		t.Fatal("review hidden after correction and deletion", reopened)
	}
	c.call("alice", "PATCH", path, fmt.Sprintf(`{"revision":%d,"defer_until":"2099-01-02"}`, reopened[0].Revision), 200)
}

func TestSupplementReviewCorrectedStart(t *testing.T) {
	c := newReviewClient(t)
	first := c.order("POST", reviewPath, createReview)
	if _, err := c.pool.Exec(t.Context(), `
 UPDATE test_orders SET requested_on='2000-01-01',created_at='2000-01-01' WHERE supplement_id=1;
 INSERT INTO examinations(owner_id,title,exam_date) VALUES(1,'synthetic','2000-01-02');
 INSERT INTO examination_results(owner_id,examination_id,test_key,name,value_numeric)
 VALUES(1,3,'private_key','one',1),(1,3,'second','two',1)`); err != nil {
		t.Fatal(err)
	}
	if got := c.active(); len(got) != 1 || len(got[0].Candidates) != 1 {
		t.Fatal(got)
	}
	c.call("alice", "PATCH", fmt.Sprintf("/supplements/reviews/%d", first.ID), `{"revision":2,"status":"completed","evidence_ids":[3]}`, 200)
	correction := strings.NewReplacer(`"revision":0`, `"revision":1,"correction":true`, "2000-01-01", "2000-01-03").Replace(reviewStart)
	c.call("alice", "POST", changePath, correction, 201)
	if got := c.active(); len(got) != 1 || len(got[0].Candidates) != 0 || got[0].RequestedOn != "2000-01-03" || got[0].CompletedOn != nil || got[0].ExaminationID != nil || len(got[0].EvidenceIDs) != 0 {
		t.Fatal(got)
	}
	future := strings.NewReplacer(`"revision":1`, `"revision":2`, "2000-01-03", "2099-01-01").Replace(correction)
	c.call("alice", "POST", changePath, future, 201)
	if got := c.active(); len(got) != 0 {
		t.Fatal("future correction kept obsolete review", got)
	}
}

func (c *reviewClient) async(ctx context.Context, method, path, body string) <-chan int {
	ch := make(chan int, 1)
	go func() {
		r := httptest.NewRequestWithContext(ctx, method, "/api"+path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer alice")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		c.handler.ServeHTTP(w, r)
		ch <- w.Code
	}()
	return ch
}

func TestSupplementReviewErasureLateProduct(t *testing.T) {
	c := newReviewClient(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	tx, err := c.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock('test_orders'::regclass::bigint)"); err != nil {
		t.Fatal(err)
	}
	erased := c.async(ctx, "DELETE", "/account", `{"id":1,"confirm":"DELETE alice"}`)
	deleter := blockedSession(t, ctx, c.pool, tx.Conn().PgConn().PID())
	created := c.async(ctx, "POST", "/supplements", `{"name":"late","value":"1","frequency":"daily"}`)
	blockedSession(t, ctx, c.pool, deleter)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if a, b := <-erased, <-created; a != 204 || b != 404 {
		t.Fatalf("erasure %d, late insertion %d", a, b)
	}
	var count int
	if err := c.pool.QueryRow(ctx, `SELECT count(*) FROM supplements WHERE owner_id=1`).Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}

func TestSupplementReviewCorrectionDuringExamDeletion(t *testing.T) {
	c := newReviewClient(t)
	o := c.order("POST", reviewPath, createReview)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if _, err := c.pool.Exec(ctx, `
 INSERT INTO examinations(owner_id,title,exam_date) VALUES(1,'synthetic',(now() AT TIME ZONE 'utc')::date);
 INSERT INTO examination_results(owner_id,examination_id,test_key,name,value_numeric)
 VALUES(1,3,'private_key','one',1),(1,3,'second','two',1)`); err != nil {
		t.Fatal(err)
	}
	c.call("alice", "PATCH", fmt.Sprintf("/supplements/reviews/%d", o.ID), `{"revision":1,"status":"completed","evidence_ids":[3]}`, 200)
	tx, err := c.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(ctx, "LOCK TABLE test_order_history IN SHARE MODE"); err != nil {
		t.Fatal(err)
	}
	deleted := c.async(ctx, "DELETE", "/examinations/3", "")
	deleter := blockedSession(t, ctx, c.pool, tx.Conn().PgConn().PID())
	correction := strings.NewReplacer(`"revision":0`, `"revision":1,"correction":true`, "[1]", "[3]").Replace(reviewStart)
	corrected := c.async(ctx, "POST", changePath, correction)
	blockedSession(t, ctx, c.pool, deleter)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if a, b := <-deleted, <-corrected; a != 204 || b != 422 {
		t.Fatalf("delete %d, correction %d", a, b)
	}
	if got := c.active(); len(got) != 1 || got[0].ID != o.ID {
		t.Fatal(got)
	}
}

func TestSupplementReviewErasureDuringWrite(t *testing.T) {
	for _, mode := range []string{"create", "revise"} {
		t.Run(mode, func(t *testing.T) {
			c := newReviewClient(t)
			path, body := reviewPath, createReview
			if mode == "revise" {
				c.order("POST", reviewPath, createReview)
				path, body = changePath, `{"action":"pause","revision":1,"effective_on":"2000-02-01"}`
			}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			tx, err := c.pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(context.Background())
			// Hold the writer after it has locked the product, before it touches orders.
			if _, err := tx.Exec(ctx, "LOCK TABLE supplement_revisions IN ACCESS EXCLUSIVE MODE"); err != nil {
				t.Fatal(err)
			}
			saved := c.async(ctx, "POST", path, body)
			writer := blockedSession(t, ctx, c.pool, tx.Conn().PgConn().PID())
			erased := c.async(ctx, "DELETE", "/account", `{"id":1,"confirm":"DELETE alice"}`)
			blockedSession(t, ctx, c.pool, writer)
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			if a, b := <-saved, <-erased; a != 201 || b != 204 {
				t.Fatalf("write %d, erasure %d", a, b)
			}
			var remaining int
			if err := c.pool.QueryRow(ctx, `SELECT count(*) FROM test_orders WHERE owner_id=1`).Scan(&remaining); err != nil || remaining != 0 {
				t.Fatal(remaining, err)
			}
		})
	}
}

func TestSupplementReviewZoneTransition(t *testing.T) {
	c := newReviewClient(t)
	var east string
	if err := c.pool.QueryRow(t.Context(), `SELECT to_char(now() AT TIME ZONE 'Pacific/Kiritimati','YYYY-MM-DD')`).Scan(&east); err != nil {
		t.Fatal(err)
	}
	first := c.order("POST", reviewPath, strings.Replace(createReview, "UTC", "Pacific/Pago_Pago", 1))
	c.call("alice", "POST", changePath, `{"action":"change","revision":1,"effective_on":"`+east+`","plan":{"anchor":"2000-01-01","a":{"servings":"2"}}}`, 201)
	next := strings.NewReplacer(`"revision":1`, `"revision":2`, "UTC", "Pacific/Kiritimati").Replace(createReview)
	c.call("alice", "POST", reviewPath, next, 409)
	if got := c.active(); len(got) != 1 || got[0].ID != first.ID {
		t.Fatal("conflict retired old review", got)
	}
	latest := c.order("POST", reviewPath, strings.Replace(next, "retry", "new", 1))
	if got := c.active(); len(got) != 1 || got[0].ID != latest.ID || *got[0].SupplementRevision != 2 {
		t.Fatal(got)
	}
	var status string
	if err := c.pool.QueryRow(t.Context(), "SELECT status FROM test_orders WHERE id=$1", first.ID).Scan(&status); err != nil || status != "canceled" {
		t.Fatal(status, err)
	}
}

func TestSupplementReviewLocalChangeAndPause(t *testing.T) {
	c := newReviewClient(t)
	var west, east string
	if err := c.pool.QueryRow(t.Context(), `SELECT to_char(now() AT TIME ZONE 'Pacific/Pago_Pago','YYYY-MM-DD'),
 to_char(now() AT TIME ZONE 'Pacific/Kiritimati','YYYY-MM-DD')`).Scan(&west, &east); err != nil {
		t.Fatal(err)
	}
	c.call("alice", "POST", changePath, `{"action":"change","revision":1,"effective_on":"`+east+`","plan":{"anchor":"2000-01-01","a":{"servings":"2"}}}`, 201)
	request := strings.Replace(createReview, "UTC", "Pacific/Kiritimati", 1)
	c.call("alice", "POST", reviewPath, request, 409)
	first := c.order("POST", reviewPath, strings.Replace(createReview, "UTC", "Pacific/Pago_Pago", 1))
	if first.Today != west || first.RequestedOn != west || len(c.active()) != 1 {
		t.Fatal("future change displaced active plan", first)
	}
	c.call("alice", "POST", changePath, `{"action":"change","correction":true,"revision":2,"effective_on":"`+west+`","plan":{"anchor":"2000-01-01","a":{"servings":"2"}}}`, 201)
	if len(c.active()) != 0 {
		t.Fatal("stale review after schedule change")
	}
	next := strings.NewReplacer(`"revision":1`, `"revision":3`, "retry", "new").Replace(request)
	changed := c.order("POST", reviewPath, next)
	if changed.Today != east || changed.RequestedOn != east || len(c.active()) != 1 {
		t.Fatal("new schedule unavailable", changed)
	}
	c.call("alice", "POST", changePath, `{"action":"pause","revision":3,"effective_on":"`+east+`"}`, 201)
	if len(c.active()) != 0 {
		t.Fatal("paused review still active")
	}
}
