package server

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/journal"
)

const (
	airGrant = `{"account_id":1,"source":"open_meteo","purpose":"air","granted":true,"revision":1}`
	airPath  = "journal/outdoors"
	airRead  = airPath + "?day=2026-01-09&account_id=1"
)

type airProvider struct {
	calls   atomic.Int32
	stalled chan struct{}
}

func (p *airProvider) RoundTrip(r *http.Request) (*http.Response, error) {
	n := p.calls.Add(1)
	if p.stalled != nil {
		if n == 1 {
			close(p.stalled)
		}
		<-r.Context().Done()
		return nil, r.Context().Err()
	}
	pm10 := "null"
	if n == 1 {
		pm10 = "15"
	}
	body := fmt.Sprintf(`{"utc_offset_seconds":0,"hourly_units":{"pm2_5":"μg/m³","pm10":"μg/m³"},
 "hourly":{"time":[%d],"pm2_5":[%d],"pm10":[%s]}}`, time.Date(2026, 1, 9, 1, 0, 0, 0, time.UTC).Unix(), n, pm10)
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func newAirFixture(t *testing.T, provider *airProvider, now *time.Time) (*syncFixture, string) {
	t.Helper()
	f := newSyncFixture(t)
	o, err := journal.LoadOutdoors(outdoorCell, provider)
	if err != nil {
		t.Fatal(err)
	}
	o.Clock = func() time.Time { return *now }
	if err := o.Reconcile(t.Context(), f.pool); err != nil {
		t.Fatal(err)
	}
	f.h, _ = New(Config{UploadDir: f.dir, Outdoors: o}, slog.New(slog.DiscardHandler), Deps{Pool: f.pool})
	f.call(t, "alice", "POST", "consents", airGrant, 200)
	var day struct {
		Areas []struct {
			Token string `json:"token"`
		} `json:"areas"`
	}
	if err := json.Unmarshal([]byte(f.call(t, "alice", "GET", airRead, "", 200)), &day); err != nil || len(day.Areas) != 1 {
		t.Fatal("area selection", err)
	}
	return f, day.Areas[0].Token
}

func airRequestBody(selection string, revision int, confirmation string) string {
	action := "refresh"
	if confirmation != "" {
		action = "confirm"
	}
	return fmt.Sprintf(`{"account_id":1,"purpose":"air","day":"2026-01-09","grant_revision":1,"settings_revision":0,
 "selection":%q,"day_revision":%d,"action":%q,"confirmation":%q}`, selection, revision, action, confirmation)
}

type airSummary struct {
	Readings []struct {
		Name  string   `json:"name"`
		Value *float64 `json:"value"`
	} `json:"readings"`
}

func checkAirSnapshot(t *testing.T, f *syncFixture, revision int, at time.Time, pm25 float64, wantPM10 bool) {
	t.Helper()
	var day struct {
		States []struct {
			Revision int        `json:"day_revision"`
			Fetched  time.Time  `json:"fetched_at"`
			Summary  airSummary `json:"summary"`
		} `json:"states"`
	}
	if err := json.Unmarshal([]byte(f.call(t, "alice", "GET", airRead, "", 200)), &day); err != nil || len(day.States) != 2 {
		t.Fatal("read", err)
	}
	data := f.request(t.Context(), "alice", "GET", "account/export", "")
	z, err := zip.NewReader(strings.NewReader(data.Body.String()), int64(data.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	file, err := z.Open("outdoor_days.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var row struct {
		Revision int        `json:"revision"`
		Fetched  time.Time  `json:"fetched_at"`
		Payload  airSummary `json:"payload"`
	}
	if err := json.NewDecoder(file).Decode(&row); err != nil {
		t.Fatal(err)
	}
	state := day.States[1]
	if state.Revision != revision || row.Revision != revision || !state.Fetched.Equal(at) || !row.Fetched.Equal(at) {
		t.Fatal("provenance changed")
	}
	for _, s := range []airSummary{state.Summary, row.Payload} {
		values := map[string]float64{}
		for _, r := range s.Readings {
			if r.Value != nil {
				values[r.Name] = *r.Value
			}
		}
		pm10, ok := values["pm10"]
		if values["pm2_5"] != pm25 || ok != wantPM10 || (ok && pm10 != 15) {
			t.Fatal(values)
		}
	}
}

func TestConfirmAirReplacement(t *testing.T) {
	start := time.Date(2026, 1, 10, 1, 0, 0, 0, time.UTC)
	now := start
	p := &airProvider{}
	f, selection := newAirFixture(t, p, &now)
	f.call(t, "alice", "POST", airPath, airRequestBody(selection, 0, ""), 200)
	offer := func() string {
		t.Helper()
		now = now.Add(6 * time.Hour)
		var result struct {
			Replacement struct {
				Token string   `json:"token"`
				Lost  []string `json:"lost"`
			} `json:"replacement"`
		}
		raw := f.call(t, "alice", "POST", airPath, airRequestBody(selection, 1, ""), 200)
		if err := json.Unmarshal([]byte(raw), &result); err != nil || result.Replacement.Token == "" || !slices.Equal(result.Replacement.Lost, []string{"pm10"}) {
			t.Fatal("missing replacement offer", err)
		}
		return airRequestBody(selection, 1, result.Replacement.Token)
	}
	stale := offer()
	checkAirSnapshot(t, f, 1, start, 1, true)
	current := offer()
	f.call(t, "alice", "POST", airPath, stale, 409)
	checkAirSnapshot(t, f, 1, start, 1, true)
	f.call(t, "alice", "POST", airPath, current, 200)
	f.call(t, "alice", "POST", airPath, current, 409)
	checkAirSnapshot(t, f, 2, now, 3, false)
	if p.calls.Load() != 3 {
		t.Fatal("confirmation fetched again")
	}
}

func TestRevokeStalledAirRefresh(t *testing.T) {
	now := time.Date(2026, 1, 10, 1, 0, 0, 0, time.UTC)
	p := &airProvider{stalled: make(chan struct{})}
	f, selection := newAirFixture(t, p, &now)
	refresh := airRequestBody(selection, 0, "")
	post := func(path, body string) <-chan int {
		done := make(chan int, 1)
		go func() { done <- f.request(t.Context(), "alice", "POST", path, body).Code }()
		return done
	}
	result := post(airPath, refresh)
	select {
	case <-p.stalled:
	case <-time.After(5 * time.Second):
		t.Fatal("refresh did not start")
	}
	start := time.Now()
	revoke := post("consents", `{"account_id":1,"source":"open_meteo","purpose":"air","granted":false,"revision":2}`)
	replay := post("consents", airGrant)
	other := post("consents", `{"account_id":1,"source":"doctorine","purpose":"journal","granted":true,"revision":1}`)
	if <-replay != 200 || <-other != 200 || time.Since(start) >= 2*time.Second {
		t.Error("grant replay or unrelated consent waited for provider")
	}
	if <-revoke != 200 || time.Since(start) > 5*time.Second {
		t.Error("revocation exceeded provider timeout plus transaction margin")
	}
	if <-result != 502 {
		t.Fatal("expected provider timeout")
	}
	f.call(t, "alice", "POST", airPath, refresh, 403)
	if p.calls.Load() != 1 || strings.Contains(f.call(t, "alice", "GET", airRead, "", 200), "pm2_5") {
		t.Fatal("collection after revocation")
	}
}
