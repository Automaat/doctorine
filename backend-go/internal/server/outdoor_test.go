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
	"strconv"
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
	empty      atomic.Bool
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
	value := strconv.Itoa(int(n))
	if f.empty.Load() {
		value = "null"
	}
	data := fmt.Sprintf(`{"utc_offset_seconds":0,"latitude":0,"longitude":0,
 "hourly_units":{"cloud_cover":"%%","pm2_5":"μg/m³"},"hourly":{"time":[%d],"cloud_cover":[%s],"pm2_5":[%s]}}`, start.Add(time.Hour).Unix(), value, value)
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
	now := time.Date(2026, 1, 10, 1, 0, 0, 0, time.UTC)
	var h http.Handler
	setup := func(raw string) journal.Outdoors {
		t.Helper()
		o, err := journal.LoadOutdoors(raw, fake)
		o.Clock = func() time.Time { return now }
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
	day := now.AddDate(0, 0, -1).Format(time.DateOnly)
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
		if err := json.Unmarshal([]byte(state()), &d); err != nil || len(d.Areas) == 0 || d.Areas[0].Token == "" {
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
		now = now.Add(6 * time.Hour)
	}

	call(auth.PersonalTokenPrefix+"alice", "GET", read, "", 403)
	call("bravo", "GET", read, "", 400)
	call("bravo", "POST", path, req("start", 1, 0, 0), 400)
	post(req("refresh", 1, 0, 0), 403)
	change(true, 1)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SELECT FROM source_consents WHERE owner_id=1 AND source='open_meteo' FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	post(req("refresh", 1, 0, 0), 409)
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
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
	if strings.Contains(state(), `"area":"cell-a"`) || !strings.Contains(state(), `"retired":true`) {
		t.Fatal("removed area active")
	}
	o = setup(outdoorCell)
	token = getToken()
	post(req("start", 3, 8, 2), 200)
	post(req("withdraw", 0, 9, 2), 200)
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
	fake.empty.Store(true)
	tick()
	if fake.calls.Load() != 4 || !strings.Contains(state(), `"no_coverage":true`) || strings.Contains(state(), "pm2_5") {
		t.Fatal("empty response recorded as observation")
	}
	now = now.Add(6*time.Hour - time.Second)
	fake.empty.Store(false)
	tick()
	if fake.calls.Load() != 4 {
		t.Fatal("automatic cooldown")
	}
	now = now.Add(time.Second)
	tick()
	tick()
	recoveredAt := now
	checkAir := func(schedule string, retired, empty bool) {
		t.Helper()
		var response struct {
			States []struct {
				Area     string          `json:"area"`
				Code     string          `json:"area_code"`
				Retired  bool            `json:"retired"`
				Missing  bool            `json:"no_coverage"`
				Fetched  time.Time       `json:"fetched_at"`
				Revision int             `json:"day_revision"`
				Summary  json.RawMessage `json:"summary"`
			} `json:"states"`
		}
		if err := json.Unmarshal([]byte(state()), &response); err != nil || len(response.States) != 2 {
			t.Fatal(err)
		}
		air := response.States[1]
		if air.Area != schedule || air.Code != "cell-a" || air.Retired != retired || air.Missing != empty ||
			!air.Fetched.Equal(recoveredAt) || air.Revision != 1 ||
			!bytes.Contains(air.Summary, []byte(`"name":"pm2_5","unit":"μg/m³","value":5,"samples":1,"quality":"partial"`)) {
			t.Fatal("recovered reading changed", air)
		}
	}
	if fake.calls.Load() != 5 {
		t.Fatal("failed automatic retry", fake.calls.Load())
	}
	checkAir("cell-a", false, false)
	t.Log("Automatic retry: 13:00 UTC empty, 18:59:59 UTC no further request, 19:00 UTC recovered one partial reading")
	change(false, 4)
	change(true, 5)
	if strings.Contains(state(), `"purpose":"weather","area":"cell-a"`) {
		t.Fatal("resumed after revocation")
	}
	checkExport := func(retired bool) {
		t.Helper()
		data := call("alice", "GET", "account/export", "", 200)
		z, err := zip.NewReader(strings.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		f, err := z.Open("outdoor_days.jsonl")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		dec := json.NewDecoder(f)
		for dec.More() {
			var row struct {
				Purpose string          `json:"purpose"`
				Code    string          `json:"area_code"`
				Retired bool            `json:"retired"`
				Fetched time.Time       `json:"fetched_at"`
				Payload json.RawMessage `json:"payload"`
			}
			if err := dec.Decode(&row); err != nil {
				t.Fatal(err)
			}
			if row.Purpose != "air" {
				continue
			}
			if row.Code != "cell-a" || row.Retired != retired || !row.Fetched.Equal(recoveredAt) || !bytes.Contains(row.Payload, []byte("pm2_5")) {
				t.Fatal("lost original provenance", row)
			}
			return
		}
		t.Fatal("missing exported air summary")
	}
	airRequest := func(action string, rev int) string {
		return strings.Replace(req(action, 1, rev, 1), "weather", "air", 1)
	}
	fake.empty.Store(true)
	expire()
	post(airRequest("refresh", 1), 200)
	checkAir("cell-a", false, true)
	t.Log("Empty correction kept the original 19:00 UTC reading, timestamp and revision")
	twoCells := strings.NewReplacer("cell-a", "cell-b", `"latitude":0`, `"latitude":1`).Replace(outdoorCell)
	twoCells = strings.TrimSuffix(twoCells, "]") + "," + strings.TrimPrefix(outdoorCell, "[")
	setup(twoCells)
	token = getToken()
	post(airRequest("start", 1), 200)
	checkAir("cell-b", false, true)
	expire()
	post(airRequest("refresh", 2), 200)
	checkAir("cell-b", false, true)
	checkExport(false)
	setup(strings.Replace(outdoorCell, `"longitude":0`, `"longitude":1`, 1))
	token = getToken()
	checkAir("", true, true)
	post(airRequest("start", 3), 200)
	expire()
	post(airRequest("refresh", 4), 200)
	checkAir("cell-a", true, true)
	checkExport(true)
	t.Log("API and export preserved the original area across an area change and an ID redefinition")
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
