package withings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/db"
	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

func setup(t *testing.T, server http.HandlerFunc) (Handler, int, int) {
	t.Helper()
	dsn := os.Getenv("DOCTORINE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable DOCTORINE_TEST_DATABASE_URL")
	}
	ctx := t.Context()
	pool, err := db.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	user := func() int {
		var id int
		err := pool.QueryRow(ctx, `INSERT INTO users (username,password_hash) VALUES ($1,'synthetic') RETURNING id`, fmt.Sprintf("withings-%d", time.Now().UnixNano())).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := pool.Exec(context.Background(), "DELETE FROM users WHERE id=$1", id); err != nil {
				t.Error(err)
			}
		})
		return id
	}
	return Handler{Pool: pool, Config: config(t, server)}, user(), user()
}

func connect(t *testing.T, h Handler, owner int) {
	t.Helper()
	raw, err := h.start(t.Context(), owner)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.connect(t.Context(), owner, u.Query().Get("state"), "fake-code"); err != nil {
		t.Fatal(err)
	}
}

func TestStateBoundToSessionOwner(t *testing.T) {
	var calls atomic.Int32
	h, owner, other := setup(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/v2/oauth2" || r.URL.RawQuery != "" || r.FormValue("client_secret") != "test-secret" ||
			r.FormValue("grant_type") != "authorization_code" || r.FormValue("code") != "fake-code" || r.FormValue("redirect_uri") != "https://app.example/api/withings/callback" {
			t.Error("wrong token request")
		}
		fmt.Fprint(w, tokenResponse)
	})
	ctx := t.Context()
	store := auth.NewStore(h.Pool)
	router := chi.NewRouter()
	router.Use(auth.Authenticate(store))
	h.Register(router)
	for token, id := range map[string]int{"owner": owner, "other": other} {
		if err := store.CreateSession(ctx, id, auth.HashSessionToken(token+strconv.Itoa(id)), time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	request := func(method, path, session string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(ctx, method, path, http.NoBody)
		r.AddCookie(&http.Cookie{Name: auth.CookieName, Value: session})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	session := "owner" + strconv.Itoa(owner)
	pat := auth.PersonalTokenPrefix + session
	if _, err := store.CreatePersonalToken(ctx, owner, auth.HashSessionToken(pat), "synthetic", auth.ScopeFull, nil); err != nil {
		t.Fatal(err)
	}
	if w := request("POST", "/api/withings/connect", pat); w.Code != http.StatusForbidden {
		t.Fatal("personal token allowed to start consent")
	}
	start := request("POST", "/api/withings/connect", session)
	var result struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(start.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(result.URL)
	if err != nil || u.Host != "account.withings.com" || u.Path != "/oauth2_user/authorize2" || u.Query().Get("scope") != "user.metrics" || u.Query().Get("state") == "" || strings.Contains(result.URL, "test-secret") {
		t.Fatal("invalid authorization URL")
	}
	path := callbackPath + "?code=fake-code&state=" + u.Query().Get("state")
	if w := request("GET", path, "other"+strconv.Itoa(other)); w.Header().Get("Location") != "/settings?withings=failed" || calls.Load() != 0 {
		t.Fatal("state transferred across users")
	}
	if w := request("GET", path, session); w.Code != 303 || w.Header().Get("Location") != "/settings?withings=connected" {
		t.Fatal("connection failed")
	}
	if w := request("GET", path, session); w.Header().Get("Location") != "/settings?withings=failed" || calls.Load() != 1 {
		t.Fatal("callback replay")
	}
	if w := request("GET", "/api/withings", session); strings.Contains(w.Body.String(), "fake-") || !strings.Contains(w.Body.String(), `"connected":true`) {
		t.Fatal("unexpected settings")
	}
	second, err := h.start(ctx, other)
	if err != nil {
		t.Fatal(err)
	}
	uri, err := url.Parse(second)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.connect(ctx, other, uri.Query().Get("state"), "fake-code"); err == nil {
		t.Fatal("profile linked twice")
	}
	if err := h.connect(ctx, other, uri.Query().Get("state"), "fake-code"); err == nil || calls.Load() != 2 {
		t.Fatal("failed exchange state reused")
	}
}

func TestExpiredAndCancelledConsent(t *testing.T) {
	h, owner, _ := setup(t, func(http.ResponseWriter, *http.Request) {
		t.Error("exchanged a stale state")
	})
	ctx := t.Context()
	for _, action := range []string{"expire", "cancel", "disconnect"} {
		raw, err := h.start(ctx, owner)
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		state := u.Query().Get("state")
		switch action {
		case "expire":
			if _, err := h.Pool.Exec(ctx, "UPDATE withings_connections SET state_until=now() WHERE owner_id=$1", owner); err != nil {
				t.Fatal(err)
			}
		case "cancel":
			if err := h.connect(ctx, owner, state, ""); !errors.Is(err, errDenied) {
				t.Fatal("did not consume cancellation")
			}
		case "disconnect":
			if _, err := h.disconnect(ctx, owner); err != nil {
				t.Fatal(err)
			}
		}
		if err := h.connect(ctx, owner, state, "fake-code"); err == nil {
			t.Fatal("reused consent after", action)
		}
	}
}

func TestCorrectionKeepsComponentIdentity(t *testing.T) {
	var calls atomic.Int32
	h, owner, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("grant_type") == "authorization_code" {
			fmt.Fprint(w, tokenResponse)
			return
		}
		body := pageTwo
		if calls.Add(1) == 2 {
			body = strings.NewReplacer("1704067205", "1704067311", "1704067310", "1704067312", "1234", "1250").Replace(body)
		}
		fmt.Fprint(w, body)
	})
	connect(t, h, owner)
	ctx := t.Context()
	for range 2 {
		if err := h.sync(ctx, owner); err != nil {
			t.Fatal(err)
		}
	}
	day := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	history, err := measurements.NewStore(h.Pool).Pressure(ctx, owner, day, day)
	if err != nil || len(history.Readings) != 1 || history.Readings[0].Systolic != 125 {
		t.Fatal("correction did not replace the original pair", err)
	}
}

func TestIncrementalRefreshAndReplay(t *testing.T) {
	var pages, refreshes atomic.Int32
	h, owner, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("action") == "requesttoken" {
			if r.FormValue("grant_type") == "authorization_code" {
				fmt.Fprint(w, tokenResponse)
				return
			}
			if r.FormValue("refresh_token") != "fake-refresh" {
				t.Error("wrong refresh token")
			}
			refreshes.Add(1)
			fmt.Fprint(w, strings.ReplaceAll(tokenResponse, "fake-", "new-"))
			return
		}
		if r.URL.Path != "/measure" || r.FormValue("action") != "getmeas" || r.FormValue("category") != "1" || r.FormValue("meastypes") != "10,9" {
			t.Error("unexpected request")
		}
		if r.Header.Get("Authorization") == "Bearer fake-access" {
			fmt.Fprint(w, `{"status":401}`)
			return
		}
		if r.Header.Get("Authorization") != "Bearer new-access" {
			t.Error("missing rotated access token")
		}
		call := pages.Add(1)
		cursor := "0"
		if call >= 5 {
			cursor = "1704067299"
		}
		if r.FormValue("lastupdate") != cursor {
			t.Errorf("cursor on page %d", call)
		}
		if call%2 == 1 {
			fmt.Fprint(w, pageOne)
			return
		}
		if r.FormValue("offset") != "42" {
			t.Error("ignored offset")
		}
		if call == 2 {
			w.Header().Set("Retry-After", "180")
			fmt.Fprint(w, `{"status":601}`)
			return
		}
		fmt.Fprint(w, pageTwo)
	})
	connect(t, h, owner)
	ctx := t.Context()
	for range 2 {
		if _, ok := errors.AsType[*rateLimitError](h.sync(ctx, owner)); !ok {
			t.Fatal("expected throttling")
		}
	}
	s, err := h.status(ctx, owner)
	if err != nil || s.LastUpdate != 0 || s.RetryAt == nil || pages.Load() != 2 {
		t.Fatalf("rate limit: %+v %v", s, err)
	}
	var raw []byte
	if err := h.Pool.QueryRow(ctx, "UPDATE withings_connections SET retry_at=NULL WHERE owner_id=$1 RETURNING credentials", owner).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	token, err := h.Config.open(owner, h.Config.profile(42), raw)
	if err != nil || token.Refresh != "new-refresh" {
		t.Fatal("lost refresh token")
	}
	day := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	store := measurements.NewStore(h.Pool)
	if rows, err := store.List(ctx, owner, day, day); err != nil || len(rows) != 0 {
		t.Fatal("partial page committed")
	}
	for range 2 {
		if err := h.sync(ctx, owner); err != nil {
			t.Fatal(err)
		}
	}
	s, err = h.status(ctx, owner)
	if err != nil || s.LastUpdate != 1704067300 || s.Incomplete != 1 || refreshes.Load() != 1 || pages.Load() != 6 {
		t.Fatalf("replay: %+v %v", s, err)
	}
	history, err := store.Pressure(ctx, owner, day, day)
	if err != nil || len(history.Readings) != 1 || history.Readings[0].Systolic != 123.4 || history.Readings[0].Diastolic != 80 {
		t.Fatalf("pressure: %+v %v", history, err)
	}
	health, err := store.Health(ctx, owner)
	if err != nil || len(health) != 1 || health[0].State != "missing" {
		t.Fatal("incomplete group not reported")
	}
}

func TestDisconnectDrainsSync(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var revoked atomic.Bool
	h, owner, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.FormValue("action") {
		case "requesttoken":
			fmt.Fprint(w, tokenResponse)
		case "getmeas":
			close(entered)
			<-release
			fmt.Fprint(w, pageTwo)
		case "getnonce":
			if r.URL.Path != "/v2/signature" || r.FormValue("signature") == "" {
				t.Error("invalid nonce request")
			}
			fmt.Fprint(w, `{"status":0,"body":{"nonce":"one-time"}}`)
		case "revoke":
			if r.URL.Path != "/v2/oauth2" || r.FormValue("userid") != "42" || r.FormValue("nonce") != "one-time" || r.FormValue("signature") == "" {
				t.Error("invalid revoke")
			}
			revoked.Store(true)
			fmt.Fprint(w, `{"status":0}`)
		}
	})
	connect(t, h, owner)
	ctx := t.Context()
	synced := make(chan error, 1)
	go func() { synced <- h.sync(ctx, owner) }()
	select {
	case <-entered:
	case err := <-synced:
		t.Fatalf("sync failed: %v", err)
	case <-time.After(4 * time.Second):
		close(release)
		t.Fatal("sync did not start")
	}
	removed := make(chan error, 1)
	go func() { _, err := h.disconnect(ctx, owner); removed <- err }()
	select {
	case <-removed:
		close(release)
		t.Fatal("removed before import returned")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if err := <-synced; err != nil {
		t.Fatal(err)
	}
	if err := <-removed; err != nil || !revoked.Load() {
		t.Fatal("revoke failed", err)
	}
	if err := h.sync(ctx, owner); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("retry after disconnect")
	}
	if reports, err := measurements.NewStore(h.Pool).Health(ctx, owner); err != nil || len(reports) != 0 {
		t.Fatal("source resurrected")
	}
}

func TestRevokedAccessStopsRetry(t *testing.T) {
	var calls atomic.Int32
	h, owner, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.FormValue("grant_type") == "authorization_code" {
			fmt.Fprint(w, strings.Replace(tokenResponse, "10800", "1", 1))
			return
		}
		fmt.Fprint(w, `{"status":401,"error":"invalid_grant"}`)
	})
	connect(t, h, owner)
	for range 2 {
		if err := h.sync(t.Context(), owner); !errors.Is(err, errDenied) {
			t.Fatal(err)
		}
	}
	if calls.Load() != 2 {
		t.Fatal("retried revoked token")
	}
	h.Config = nil
	if revoked, err := h.disconnect(t.Context(), owner); err != nil || revoked {
		t.Fatal("failed local-only removal")
	}
	if s, err := h.status(t.Context(), owner); err != nil || s.Connected {
		t.Fatal("credentials retained")
	}
}
