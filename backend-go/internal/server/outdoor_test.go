package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/journal"
)

type outdoorFake struct {
	calls      atomic.Int32
	fail       atomic.Bool
	checkLocks func() error
}

func (f *outdoorFake) RoundTrip(r *http.Request) (*http.Response, error) {
	n := f.calls.Add(1)
	if n == 1 && f.checkLocks != nil {
		if err := f.checkLocks(); err != nil {
			return nil, err
		}
	}
	if f.fail.Load() {
		return nil, fmt.Errorf("private provider details: %s", r.URL)
	}
	start, err := time.Parse(time.DateOnly, r.URL.Query().Get("start_date"))
	if err != nil {
		return nil, err
	}
	data := fmt.Sprintf(`{"utc_offset_seconds":0,"latitude":0,"longitude":0,
 "hourly_units":{"cloud_cover":"%%"},"hourly":{"time":[%d],"cloud_cover":[%d]}}`, start.Add(time.Hour).Unix(), n)
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(data))}, nil
}

const outdoorCell = `[{"id":"cell-a","latitude":0,"longitude":0,"timezone":"UTC"}]`

func TestOutdoorJournal(t *testing.T) {
	pool := accountDB(t)
	ctx := t.Context()
	dir := t.TempDir()
	seedAccounts(t, pool, dir)
	fake := &outdoorFake{checkLocks: func() error {
		// Journal edits and Telegram disconnects take this lock.
		if _, err := pool.Exec(ctx, "SELECT id FROM users WHERE id=1 FOR NO KEY UPDATE NOWAIT"); err != nil {
			t.Error("provider request blocked the journal", err)
			return err
		}
		if _, err := pool.Exec(ctx, "SELECT FROM source_consents WHERE owner_id=1 AND source='open_meteo' AND purpose='weather' FOR UPDATE NOWAIT"); err == nil {
			t.Error("provider request did not lock consent")
		}
		return nil
	}}
	var logs bytes.Buffer
	var h http.Handler
	setup := func(raw string) journal.Outdoors {
		t.Helper()
		o, err := journal.LoadOutdoors(raw, fake)
		if err != nil {
			t.Fatal(err)
		}
		if err := o.Reconcile(ctx, pool); err != nil {
			t.Fatal(err)
		}
		h, _ = New(Config{UploadDir: dir, Outdoors: o}, slog.New(slog.NewJSONHandler(&logs, nil)), Deps{Pool: pool})
		return o
	}
	o := setup(outdoorCell)
	day := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
	const path = "journal/outdoors"
	read := path + "?day=" + day + "&account_id=1"
	call := func(who, method, endpoint, body string, wants ...int) string {
		t.Helper()
		r := httptest.NewRequestWithContext(ctx, method, "/api/"+endpoint, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+who)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		for _, want := range wants {
			if w.Code == want && strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
				return w.Body.String()
			}
		}
		t.Fatalf("%s %s got %d want %v", method, endpoint, w.Code, wants)
		return ""
	}
	state := func() string { return call("alice", "GET", read, "", 200) }
	getToken := func() string {
		t.Helper()
		var d struct {
			Areas []struct {
				Token string `json:"token"`
			} `json:"areas"`
		}
		if err := json.Unmarshal([]byte(state()), &d); err != nil || len(d.Areas) != 1 || d.Areas[0].Token == "" {
			t.Fatal(err)
		}
		return d.Areas[0].Token
	}
	token := getToken()
	change := func(grant bool, rev int) {
		call("alice", "POST", "consents", fmt.Sprintf(`{"account_id":1,"source":"open_meteo","purpose":"weather","granted":%t,"revision":%d}`, grant, rev), 200)
	}
	req := func(action string, grant, settings, version int) string {
		return fmt.Sprintf(`{"account_id":1,"purpose":"weather","action":"%s","day":"%s","selection":"%s","grant_revision":%d,"settings_revision":%d,"day_revision":%d}`,
			action, day, token, grant, settings, version)
	}
	post := func(body string, status ...int) {
		t.Helper()
		call("alice", "POST", path, body, status...)
	}
	tick := func() {
		t.Helper()
		if err := o.RefreshDue(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	expire := func() {
		t.Helper()
		if _, err := pool.Exec(ctx, "UPDATE outdoor_days SET attempted_at=now()-interval '7 hours'"); err != nil {
			t.Fatal(err)
		}
	}

	call(auth.PersonalTokenPrefix+"alice", "GET", read, "", 403)
	call("bravo", "GET", read, "", 400)
	call("bravo", "POST", path, req("start", 1, 0, 0), 400)
	post(req("refresh", 1, 0, 0), 403)
	change(true, 1)
	tick()
	post(strings.Replace(req("start", 1, 0, 0), "weather", "air", 1), 403)
	post(strings.Replace(req("start", 1, 0, 0), token, "", 1), 400)
	post(strings.Replace(req("refresh", 1, 0, 0), day, "2000-01-01", 1), 400)
	post(req("start", 1, 0, 0), 200)
	post(req("start", 1, 0, 0), 409)
	if fake.calls.Load() != 0 {
		t.Fatal("implicit disclosure")
	}
	done := make(chan error, 1)
	go func() { done <- o.RefreshDue(ctx, pool) }()
	post(req("refresh", 1, 1, 0), 200, 409)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	tick()
	got := state()
	if fake.calls.Load() != 1 || !strings.Contains(got, `"value":1`) || strings.Contains(got, "latitude") || strings.Contains(got, "signature") {
		t.Fatal("concurrent deduplication or private state")
	}
	other := call("bravo", "GET", strings.Replace(read, "account_id=1", "account_id=2", 1), "", 200)
	if strings.Contains(other, `"area":"cell-a"`) || strings.Contains(other, "cloud_cover") {
		t.Fatal("leaked owner data")
	}
	post(req("refresh", 1, 1, 0), 409)
	post(req("refresh", 1, 1, 1), 429)
	expire()
	fake.fail.Store(true)
	post(req("refresh", 1, 1, 1), 502)
	post(req("refresh", 1, 1, 1), 429)
	if fake.calls.Load() != 2 || !strings.Contains(state(), `"value":1`) {
		t.Fatal("failure lost data or retried")
	}
	fake.fail.Store(false)
	expire()
	post(req("refresh", 1, 1, 1), 200)
	if !strings.Contains(state(), `"value":3`) {
		t.Fatal("correction not saved")
	}
	export := call("alice", "GET", "account/export", "", 200)
	archive, err := zip.NewReader(strings.NewReader(export), int64(len(export)))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"outdoor_days.jsonl": "cloud_cover", "outdoor_settings.jsonl": "cell-a"} {
		file, err := archive.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(file)
		file.Close()
		if err != nil || !bytes.Contains(b, []byte(want)) || bytes.Contains(b, []byte("signature")) || bytes.Contains(b, []byte("latitude")) {
			t.Fatal(name, err)
		}
	}
	change(false, 2)
	post(req("refresh", 1, 2, 2), 403)
	change(true, 3)
	post(req("start", 1, 2, 2), 409)
	if strings.Contains(state(), `"area":"cell-a"`) {
		t.Fatal("regrant resumed collection")
	}
	post(req("start", 3, 2, 2), 200)
	post(req("stop", 0, 3, 2), 200)
	post(req("start", 3, 2, 2), 409)
	post(req("start", 3, 4, 2), 200)
	o = setup(outdoorCell)
	if !strings.Contains(state(), `"area":"cell-a"`) {
		t.Fatal("lost unchanged setting")
	}
	o = setup(strings.Replace(outdoorCell, `"latitude":0`, `"latitude":1`, 1))
	if strings.Contains(state(), `"area":"cell-a"`) {
		t.Fatal("redefined area active")
	}
	post(req("start", 3, 6, 2), 400)
	token = getToken()
	post(req("start", 3, 6, 2), 200)
	o = setup("")
	if strings.Contains(state(), "cell-a") {
		t.Fatal("removed area active")
	}
	o = setup(outdoorCell)
	token = getToken()
	post(req("start", 3, 8, 2), 200)
	post(req("withdraw", 0, 9, 2), 200)
	expire()
	tick()
	if fake.calls.Load() != 3 || strings.Contains(state(), "cloud_cover") || strings.Contains(state(), `"area":"cell-a"`) {
		t.Fatal("withdrawal undone")
	}
	post(req("refresh", 3, 9, 2), 409)
	post(req("start", 3, 10, 3), 200)
	tick()
	if fake.calls.Load() != 3 {
		t.Fatal("scheduled work restored a withdrawn day")
	}
	// A different purpose can retry a failed automatic fetch after six hours.
	call("alice", "POST", "consents", `{"account_id":1,"source":"open_meteo","purpose":"air","granted":true,"revision":1}`, 200)
	post(strings.Replace(req("start", 1, 0, 0), "weather", "air", 1), 200)
	fake.fail.Store(true)
	if o.RefreshDue(ctx, pool) == nil {
		t.Fatal("missing failure")
	}
	tick()
	if fake.calls.Load() != 4 {
		t.Fatal("automatic cooldown")
	}
	expire()
	fake.fail.Store(false)
	tick()
	tick()
	if fake.calls.Load() != 5 || !strings.Contains(state(), "pm2_5") {
		t.Fatal("retry or missing coverage")
	}
	change(false, 4)
	change(true, 5)
	if strings.Contains(state(), `"purpose":"weather","area":"cell-a"`) {
		t.Fatal("resumed after revocation")
	}
	if strings.Contains(logs.String(), "cell-a") || strings.Contains(logs.String(), "latitude") || strings.Contains(logs.String(), token) {
		t.Fatal("private logging")
	}
	call("alice", "DELETE", "account", `{"id":1,"confirm":"DELETE alice"}`, 204)
	var clean bool
	err = pool.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM outdoor_settings WHERE owner_id=1)
 AND NOT EXISTS(SELECT FROM outdoor_days WHERE owner_id=1)`).Scan(&clean)
	if err != nil || !clean {
		t.Fatal("erasure", err)
	}
}
