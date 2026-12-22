package reminders

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/db"
	"github.com/Automaat/doctorine/backend-go/internal/supplements"
)

func database(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DOCTORINE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set DOCTORINE_TEST_DATABASE_URL to run reminder integration tests")
	}
	ctx := t.Context()
	admin, err := db.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	// Other packages share the test URL and reset users and orders.
	name := fmt.Sprintf("reminders_test_%d", time.Now().UnixNano())
	execSQL(t, admin, "CREATE DATABASE "+name)
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE "+name); err != nil {
			t.Error(err)
		}
	})
	cfg := admin.Config()
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	execSQL(t, pool, `
  INSERT INTO users (username,password_hash,is_admin) VALUES ('synthetic','test',true);
  INSERT INTO test_orders(owner_id,test_keys,requested_on,due_on,status) VALUES
  (1,'{private}','2026-03-01','2026-03-30','requested'),
  (1,'{private}','2026-03-01','2026-03-23','requested'),
  (1,'{private}','2026-03-01','2026-04-06','requested'),
  (1,'{private}','2026-03-01','2026-03-29','requested'),
  (1,'{private}','2026-03-01','2026-03-01','requested'),
  (1,'{private}','2026-03-01',NULL,'requested'),
  (1,'{private}','2026-03-01','2026-03-30','completed'),
  (1,'{private}','2026-03-01','2026-03-30','canceled'),
  (1,'{private}','2026-04-01','2026-04-06','requested');`)
	return pool
}

func execSQL(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), sql); err != nil {
		t.Fatal(err)
	}
}

func monday() time.Time { return time.Date(2026, 3, 30, 7, 0, 0, 0, time.UTC) }
func sunday() time.Time { return monday().AddDate(0, 0, -1) }

func optIn(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	execSQL(t, pool, `INSERT INTO telegram_preferences(user_id,chat_id) VALUES(1,4242)`)
}

func checkState(t *testing.T, pool *pgxpool.Pool, want string) {
	t.Helper()
	var state string
	err := pool.QueryRow(t.Context(), `SELECT state FROM telegram_deliveries WHERE cycles IS NULL`).Scan(&state)
	if err != nil || state != want {
		t.Fatalf("state=%s, want %s: %v", state, want, err)
	}
}

func TestConcurrentRestart(t *testing.T) {
	pool := database(t)
	api := fakeAPI{wantCount: 3}
	bot := api.bot(t)
	ctx := t.Context()
	if err := bot.tick(ctx, pool, monday); err != nil || api.checks.Load() != 0 {
		t.Fatal("disabled by default", err)
	}
	optIn(t, pool)
	execSQL(t, pool, `INSERT INTO telegram_deliveries(user_id,local_day,state,cycles)
  VALUES (1,'2026-03-30','pending','[[1,1]]')`)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if err := bot.tick(ctx, pool, monday); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	checkState(t, pool, "sent")
	if err := api.bot(t).tick(ctx, pool, monday); err != nil || api.sends.Load() != 1 {
		t.Fatalf("sent %d: %v", api.sends.Load(), err)
	}
}

func reviewDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := database(t)
	execSQL(t, pool, `
 UPDATE test_orders SET status='canceled';
 INSERT INTO supplements(owner_id,name,value_text,frequency) VALUES(1,'private name','1','daily');
 INSERT INTO supplement_revisions(owner_id,supplement_id,revision,effective_on,action,plan)
 VALUES(1,1,1,'2000-01-01','start','{"purpose":"private reason","a":{"servings":"1"}}');
 INSERT INTO test_orders(owner_id,supplement_id,supplement_revision,supplement_zone,
 test_keys,reason,requested_on,due_on)
 VALUES(1,1,1,'UTC','{private_key}','private name','2026-03-01','2026-03-30');`)
	return pool
}

func TestSupplementReviewDigestAfterCorrectionAndDeletion(t *testing.T) {
	pool := reviewDatabase(t)
	optIn(t, pool)
	execSQL(t, pool, `INSERT INTO examinations(owner_id,title,exam_date) VALUES(1,'synthetic','2026-03-02');
	 UPDATE test_orders SET supplement_digest=true,status='completed',completed_on='2026-03-02',
	 evidence_ids=ARRAY[1],examination_id=1 WHERE supplement_id=1`)
	ctx := auth.WithUser(t.Context(), &auth.User{ID: 1})
	_, err := supplements.NewStore(pool).Revise(ctx, 1, 1, supplements.Change{
		Correction: true, Action: "start", EffectiveOn: "2000-01-01",
		Plan: &supplements.Plan{Anchor: "2000-01-01", Purpose: "corrected", A: &supplements.Dose{Servings: "1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	api := fakeAPI{wantCount: 1}
	bot := api.bot(t)
	if err := bot.tick(ctx, pool, monday); err != nil || api.sends.Load() != 0 {
		t.Fatal("completed review sent", err)
	}
	execSQL(t, pool, "DELETE FROM examinations WHERE id=1")
	if err := bot.tick(ctx, pool, monday); err != nil || api.sends.Load() != 1 {
		t.Fatal("missing reopened review", err)
	}
}

func TestSupplementReviewDigest(t *testing.T) {
	pool := reviewDatabase(t)
	ctx := t.Context()
	api := fakeAPI{wantCount: 1}
	bot := api.bot(t)
	optIn(t, pool)
	if err := bot.tick(ctx, pool, monday); err != nil || api.checks.Load() != 0 {
		t.Fatal("missing review consent", err)
	}
	execSQL(t, pool, `DELETE FROM telegram_preferences; UPDATE test_orders SET supplement_digest=true WHERE supplement_id=1`)
	if err := bot.tick(ctx, pool, monday); err != nil || api.checks.Load() != 0 {
		t.Fatal("missing global consent", err)
	}
	optIn(t, pool)
	execSQL(t, pool, `UPDATE test_orders SET date_source='Deferred',due_on='2026-04-06' WHERE supplement_id=1`)
	if err := bot.tick(ctx, pool, monday); err != nil || api.checks.Load() != 0 {
		t.Fatal("snoozed review", err)
	}
	execSQL(t, pool, `UPDATE test_orders SET due_on='2026-03-30' WHERE supplement_id=1`)
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if err := bot.tick(ctx, pool, monday); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if err := api.bot(t).tick(ctx, pool, monday); err != nil || api.sends.Load() != 1 {
		t.Fatal("duplicate or missing generic digest", err)
	}
	checkState(t, pool, "sent")
}

func TestSupplementReviewFinalCheck(t *testing.T) {
	for name, change := range map[string]string{
		"revoked": `UPDATE test_orders SET supplement_digest=false WHERE supplement_id=1`,
		"stop": `INSERT INTO supplement_revisions(owner_id,supplement_id,revision,effective_on,action)
 VALUES(1,1,2,'2000-01-02','stop')`,
		"deleted": `DELETE FROM supplements WHERE id=1`,
	} {
		t.Run(name, func(t *testing.T) {
			pool := reviewDatabase(t)
			optIn(t, pool)
			execSQL(t, pool, `UPDATE test_orders SET supplement_digest=true WHERE supplement_id=1`)
			api := fakeAPI{verify: func(w http.ResponseWriter) {
				if _, err := pool.Exec(t.Context(), change); err != nil {
					t.Error(err)
				}
				fmt.Fprint(w, private)
			}}
			if err := api.bot(t).tick(t.Context(), pool, monday); err != nil || api.sends.Load() != 0 {
				t.Fatal("stale send", err)
			}
			checkState(t, pool, "canceled")
		})
	}
}

func TestLostResponseIsNotRetried(t *testing.T) {
	pool := database(t)
	optIn(t, pool)
	api := fakeAPI{wantCount: 3, send: func(http.ResponseWriter) { panic(http.ErrAbortHandler) }}
	err := api.bot(t).tick(t.Context(), pool, monday)
	if err == nil || err.Error() != "Telegram delivery uncertain" {
		t.Fatal("expected redacted uncertain outcome")
	}
	checkState(t, pool, "uncertain")
	if err := api.bot(t).tick(t.Context(), pool, monday); err != nil || api.sends.Load() != 1 {
		t.Fatal("retried uncertain send", err)
	}
}

func TestRecheckBeforeDelivery(t *testing.T) {
	for name, change := range map[string]string{
		"completed":       `UPDATE test_orders SET status='completed' WHERE id=1`,
		"revision":        `UPDATE test_orders SET notes='private' WHERE id=1`,
		"rescheduled":     `UPDATE test_orders SET due_on='2026-05-01' WHERE id=1`,
		"snoozed":         `UPDATE telegram_preferences SET snooze_until='2026-03-31'`,
		"muted":           `UPDATE telegram_preferences SET mute_dates=true`,
		"revoked":         `DELETE FROM telegram_preferences`,
		"wrong recipient": `UPDATE telegram_preferences SET chat_id=1234`,
		"ambiguous":       `INSERT INTO users (username,password_hash) VALUES ('second','synthetic')`,
		"quiet hours":     `SELECT 1`,
	} {
		t.Run(name, func(t *testing.T) {
			pool := database(t)
			optIn(t, pool)
			api := fakeAPI{verify: func(w http.ResponseWriter) {
				if _, err := pool.Exec(t.Context(), change); err != nil {
					t.Error(err)
				}
				fmt.Fprint(w, private)
			}}
			now := func() time.Time {
				if name == "quiet hours" && api.checks.Load() > 0 {
					return monday().Add(12 * time.Hour)
				}
				return monday()
			}
			if err := api.bot(t).tick(t.Context(), pool, now); err != nil || api.sends.Load() != 0 {
				t.Fatal("stale send", err)
			}
			checkState(t, pool, "canceled")
		})
	}
}

func TestSundayCategories(t *testing.T) {
	for _, tc := range []struct {
		name, update string
		count        int
	}{
		{"combined", "mute_recap=false", 4},
		{"dates only", "mute_recap=true", 1},
		{"recap only", "mute_dates=true", 4},
		{"muted", "mute_dates=true,mute_recap=true", 0},
		{"snoozed", "snooze_until='2026-03-30'", 0},
		{"resumed", "snooze_until='2026-03-29'", 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := database(t)
			optIn(t, pool)
			execSQL(t, pool, "UPDATE telegram_preferences SET "+tc.update)
			api := fakeAPI{wantCount: tc.count}
			if err := api.bot(t).tick(t.Context(), pool, sunday); err != nil || (api.sends.Load() == 1) != (tc.count > 0) {
				t.Fatal("unexpected recap", err)
			}
		})
	}
}

func TestSessionConsent(t *testing.T) {
	pool := database(t)
	api := fakeAPI{wantCount: 3}
	bot := api.bot(t)
	store := auth.NewStore(pool)
	if err := store.CreateSession(t.Context(), 1, auth.HashSessionToken("synthetic"), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	handler := auth.Authenticate(store)(auth.RequireSession(Handler{Pool: pool, Bot: bot}))
	request := func(method, body string, want int) string {
		t.Helper()
		r := httptest.NewRequestWithContext(t.Context(), method, "/api/reminders", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer synthetic")
		r.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		if rec.Code != want {
			t.Fatalf("got %d want %d", rec.Code, want)
		}
		return rec.Body.String()
	}
	const defaults = `"mute_dates":false,"mute_recap":false,"snooze_until":""}`
	request(http.MethodPost, `{"chat_id":"777",`+defaults, http.StatusConflict)
	if api.checks.Load() != 0 {
		t.Fatal("queried unapproved destination")
	}
	request(http.MethodPost, `{"chat_id":"4242",`+defaults, http.StatusNoContent)
	request(http.MethodPost, `{"mute_dates":true,"mute_recap":false,"snooze_until":"2026-03-31"}`, http.StatusNoContent)
	request(http.MethodPost, `null`, http.StatusBadRequest)
	request(http.MethodPost, `{"mute_dates":false}`, http.StatusBadRequest)
	body := request(http.MethodGet, "", http.StatusOK)
	if strings.Contains(body, "4242") || !strings.Contains(body, `"enabled":true`) || !strings.Contains(body, `"mute_dates":true`) {
		t.Fatal("incorrect or unsafe settings")
	}
	request(http.MethodDelete, "", http.StatusNoContent)
	request(http.MethodPost, `{`+defaults, http.StatusConflict)
	if err := bot.tick(t.Context(), pool, monday); err != nil || api.sends.Load() != 0 {
		t.Fatal("sent after revocation", err)
	}
}
