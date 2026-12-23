package garmin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

func synthetic(t *testing.T) config {
	t.Helper()
	env := syntheticEnvironment()
	cfg, err := load(func(key string) string { return env[key] }, false)
	if err != nil {
		t.Fatal(err)
	}
	env["DOCTORINE_MODE"] = "commercial"
	if _, err := load(func(key string) string { return env[key] }, false); !errors.Is(err, errConfig) {
		t.Fatal("commercial API enabled")
	}
	return cfg
}

func syntheticEnvironment() map[string]string {
	return map[string]string{
		"DOCTORINE_GARMIN_SCOPES":         "daily,sleep,hrv,activities,weight",
		"DOCTORINE_MODE":                  "personal",
		"DOCTORINE_GARMIN_OWNER_ID":       "1",
		"DOCTORINE_GARMIN_PROFILE_ID":     "77",
		"DOCTORINE_GARMIN_DISPLAY_NAME":   "synthetic",
		"DOCTORINE_GARMIN_TIMEZONE":       "Europe/Warsaw",
		"DOCTORINE_GARMIN_API_KEY":        "fake-key",
		"DOCTORINE_GARMIN_KEY_EXPIRES_AT": time.Now().Add(48 * time.Hour).Format(time.RFC3339),
	}
}

func TestContextFlag(t *testing.T) {
	env := syntheticEnvironment()
	for _, flag := range []string{"", "false", "true", "invalid"} {
		env["DOCTORINE_GARMIN_CONTEXT_ENABLED"] = flag
		got, err := load(func(key string) string { return env[key] }, false)
		if (flag == "invalid") != errors.Is(err, errConfig) || got.contextEnabled != (flag == "true") {
			t.Fatalf("context flag %q: enabled=%t, err=%v", flag, got.contextEnabled, err)
		}
	}
}

type localTransport struct{ dest *url.URL }

func (tr localTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme+"://"+r.URL.Host != origin {
		return nil, errors.New("unexpected origin")
	}
	req := r.Clone(r.Context())
	req.URL.Scheme = tr.dest.Scheme
	req.URL.Host = tr.dest.Host
	req.Host = tr.dest.Host
	return http.DefaultTransport.RoundTrip(req)
}

func fakeClient(t *testing.T, handler http.HandlerFunc) *client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	dest, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	c := newClient(synthetic(t))
	c.http.Transport = localTransport{dest: dest}
	return c
}

func authenticated(t *testing.T, handle http.HandlerFunc) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == tokenPath {
			if r.Method != http.MethodPost || r.Header.Get("Authorization") != "ApiKey fake-key" {
				t.Error("wrong token request")
			}
			fmt.Fprint(w, "fake-token\n")
			return
		}
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer fake-token" {
			t.Error("wrong resource request")
		}
		if r.URL.Path == profilePath {
			fmt.Fprint(w, `{"displayName":"synthetic","timeZone":"Europe/Warsaw"}`)
			return
		}
		handle(w, r)
	}
}

func TestPersonalReplay(t *testing.T) {
	var edit atomic.Bool
	var days atomic.Int32
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/usersummary-service/usersummary/daily":
			days.Add(1)
			if q.Get("calendarDate") != "2026-03-29" {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			fmt.Fprint(w, `{"calendarDate":"2026-03-29","userProfileId":77,"totalSteps":0,"averageStressLevel":-1,"bodyBatteryAtWakeTime":90,"restingHeartRate":56}`)
		case "/weight-service/weight/all/2026-02-28/2026-03-29":
			weight := 73
			if edit.Load() {
				weight = 74
			}
			fmt.Fprintf(w, `[{"calendarDate":"2026-03-29","timestampGMT":1774764000000,"weight":%d,"bodyFat":19},
    {"calendarDate":"2026-03-29","timestampGMT":1774764001000,"weight":72},
    {"calendarDate":"2026-03-29","timestampGMT":1774764002000,"guest":true,"weight":70000},
    {"calendarDate":"2026-03-29","timestampGMT":1774764003000,"userProfilePk":88,"weight":70000},
    {"calendarDate":"2026-03-29","timestampGMT":1774764004000,"weight":61000},
    {"calendarDate":"2026-03-29","timestampGMT":1774764004000,"weight":64}]`, weight)
		case "/sleep-service/sleep/dailySleepSummariesByDate":
			if q.Get("startDate") != "2026-02-28" || q.Get("endDate") != "2026-03-29" {
				t.Error("sleep date window")
			}
			fmt.Fprint(w, `[{"id":85,"userProfilePK":77,"sleepTimeSeconds":25200,"sleepStartTimestampGMT":"2026-03-28T22:00:00Z","sleepEndTimestampGMT":1774764000000}]`)
		case "/hrv-service/hrv/daily/2026-02-28/2026-03-29":
			fmt.Fprint(w, `{"userProfilePk":77,"hrvSummaries":[{"calendarDate":"2026-03-29","lastNightAvg":42}]}`)
		case "/activitylist-service/activities/search/activities":
			fmt.Fprint(w, `[{"activityId":51,"ownerId":77,"duration":1860,"startTimeGMT":"2026-03-29 05:00:00","endTimeGMT":"2026-03-29 05:35:00"},
    {"activityId":52,"ownerId":78,"duration":300,"beginTimestamp":1774764000000},
    {"activityId":53,"ownerId":77,"duration":300,"beginTimestamp":1774764000000},
    {"activityId":53,"ownerId":77,"duration":420,"beginTimestamp":1774764000000}]`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	now := time.Date(2026, 3, 29, 12, 0, 0, 0, time.UTC)
	collect := func(previous []measurements.Reading) *batch {
		b := newBatch(c.cfg, now, 30, previous)
		if err := c.collect(t.Context(), b); err != nil {
			t.Fatal(err)
		}
		return b
	}
	first := collect(nil)
	if days.Load() != 30 || first.skipped != 7 || first.states["stress"] != "missing" || first.states["body_water"] != "missing" {
		t.Fatal(first.summary())
	}
	var previous []measurements.Reading
	values := map[string][]float64{}
	for _, s := range first.changes(1) {
		previous = append(previous, measurements.Reading{Source: c.cfg.source, Sample: s})
		values[s.Metric] = append(values[s.Metric], s.Value)
		if s.Metric == "sleep" && (s.ObservedAt.In(c.cfg.zone).Day() != 28 || s.EndedAt.In(c.cfg.zone).Day() != 29) {
			t.Fatal(s)
		}
	}
	want := map[string][]float64{
		"weight": {73, 72}, "session": {31}, "steps": {0}, "sleep": {420},
		"body_fat": {19}, "hrv": {42}, "resting_heart_rate": {56}, "body_battery": {90},
		"fat_mass": {13.87}, "fat_free_mass": {59.13},
	}
	if !maps.EqualFunc(values, want, func(got, expected []float64) bool {
		return slices.EqualFunc(got, expected, func(x, y float64) bool { return math.Abs(x-y) < 1e-10 })
	}) {
		t.Fatal(values)
	}
	if got := collect(previous).changes(2); len(got) != 0 {
		t.Fatal("replay", got)
	}
	edit.Store(true)
	changes := collect(previous).changes(3)
	if len(changes) != 3 || changes[0].Revision != 3 || changes[0].Value != 74 ||
		changes[1].Metric != "fat_mass" || changes[2].Metric != "fat_free_mass" {
		t.Fatal(changes)
	}
}

func TestPreviewAndMissingFields(t *testing.T) {
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/hrv-service/") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/sleep-service/") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	var buf bytes.Buffer
	if err := c.preview(t.Context(), nil, json.NewEncoder(&buf)); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{
		`"steps":"missing"`, `"distance":"missing"`, `"hrv":"denied"`, `"sleep":"unsupported"`,
		`"sleep_score":"unsupported"`, `"sleep_stress":"unsupported"`, `"key_expiring":true`, `"counts":{}`,
	} {
		if !strings.Contains(buf.String(), part) {
			t.Fatal(buf.String())
		}
	}
	if strings.Contains(buf.String(), "fake-") || strings.Contains(buf.String(), "synthetic") {
		t.Fatal("sensitive preview")
	}
	c.cfg.name = "other"
	if err := c.preview(t.Context(), nil, json.NewEncoder(&buf)); !errors.Is(err, errProfile) {
		t.Fatal(err)
	}
}

func TestAccessRenewalAndLimits(t *testing.T) {
	var tokens atomic.Int32
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == tokenPath {
			tokens.Add(1)
			fmt.Fprint(w, "fake-token")
			return
		}
		switch tokens.Load() {
		case 1:
			w.WriteHeader(http.StatusUnauthorized)
		case 2:
			w.Header().Set("Retry-After", "3600")
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	})
	now := time.Now()
	if err := c.verify(t.Context()); !errors.Is(err, errLimited) || tokens.Load() != 2 || c.retryAt.Before(now.Add(time.Hour)) {
		t.Fatal(err)
	}
	c.renewAt = now
	if err := c.verify(t.Context()); !errors.Is(err, errAccess) || tokens.Load() != 4 {
		t.Fatal(err)
	}
	c.cfg.expires = now
	if err := c.verify(t.Context()); !errors.Is(err, errAccess) || tokens.Load() != 4 {
		t.Fatal(err)
	}
}

func TestScopedActivityPagination(t *testing.T) {
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if r.URL.Path != "/activitylist-service/activities/search/activities" || query.Get("limit") != "50" {
			t.Error("unexpected request", r.URL)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch query.Get("start") {
		case "0":
			fmt.Fprint(w, "["+strings.Repeat("{},", 49)+"{}]")
		case "50":
			fmt.Fprint(w, `[{"activityId":51,"ownerId":77,"duration":600,"beginTimestamp":1774764000000}]`)
		default:
			t.Error("unexpected offset")
		}
	}))
	c.cfg.scopes = map[string]bool{"activities": true}
	b := newBatch(c.cfg, time.Date(2026, 3, 29, 12, 0, 0, 0, time.UTC), 7, nil)
	if err := c.collect(t.Context(), b); err != nil || b.skipped != 50 || len(b.samples) != 1 || b.states["session"] != "ok" || len(b.states) != 1 {
		t.Fatal(b.summary(), err)
	}
}

func TestConflictingProfileStopsUnattributedWeights(t *testing.T) {
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/usersummary-service/") {
			t.Error("requested data after conflict")
		}
		fmt.Fprint(w, `{"userProfileId":78,"totalSteps":20}`)
	}))
	b := newBatch(c.cfg, time.Now(), 7, nil)
	if err := c.collect(t.Context(), b); !errors.Is(err, errProfile) || len(b.samples) != 0 {
		t.Fatal("foreign profile accepted", err)
	}
}

func TestNumberWeightTimestamp(t *testing.T) {
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"calendarDate":"2026-03-29","timestampGMT":1774764000000.0,"weight":70},
			{"calendarDate":"2026-03-29","timestampGMT":1.774764001E12,"weight":71},
			{"calendarDate":"2026-03-29","timestampGMT":1774764002000.5,"weight":72000},
			{"calendarDate":"2026-03-28","timestampGMT":1774764003000,"weight":72000}]`)
	}))
	c.cfg.scopes = map[string]bool{"weight": true}
	b := newBatch(c.cfg, time.Date(2026, 3, 29, 12, 0, 0, 0, time.UTC), 7, nil)
	if err := c.collect(t.Context(), b); err != nil || len(b.samples) != 2 || b.skipped != 2 {
		t.Fatal(b.summary(), err)
	}
	for i, s := range b.samples {
		if s.ObservedAt == nil || s.ObservedAt.UnixMilli() != 1774764000000+int64(i)*1000 {
			t.Fatal("timestamp changed")
		}
	}
}

func TestWeightAmbiguousReplacement(t *testing.T) {
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"calendarDate":"2026-03-29","timestampGMT":1774764001000,"weight":72500}]`)
	}))
	c.cfg.scopes = map[string]bool{"weight": true}
	at := time.UnixMilli(1774764000000)
	b := newBatch(c.cfg, at, 7, []measurements.Reading{{
		Source: c.cfg.source,
		Sample: measurements.Sample{SampleID: "old-weight", GroupID: "old", Metric: "weight", ObservedAt: &at, Value: 72.5},
	}})
	if err := c.collect(t.Context(), b); err != nil || len(b.samples) != 0 || b.skipped != 1 {
		t.Fatal(b.summary(), err)
	}
}

func TestWeightUnits(t *testing.T) {
	for _, tc := range []struct {
		fields string
		want   float64
	}{
		{"72500", 72.5},
		{"72500.0", 72.5},
		{"72500." + strings.Repeat("0", 58), 72.5},
		{"72500." + strings.Repeat("0", 59), 0},
		{"72500.2", 72.5002},
		{"7.25002e4", 72.5002},
		{"72.5002", 72.5002},
		{"10", 10},
		{"250", 250},
		{"10000", 10},
		{"250000", 250},
		{`72500,"weightUnit":"g"`, 72.5},
		{`72.5,"unit":"kg"`, 72.5},
		{`72500.0,"unit":null`, 72.5},
		{`72500.0,"weightUnit":null`, 72.5},
		{`72,"unit":null`, 72},
		{`72,"weightUnit":null`, 72},
		{`72,"unit":null,"weightUnit":"g"`, 0},
		{`72,"unit":""`, 0},
		{"0", 0},
		{"-72500", 0},
		{"9.99", 0},
		{"250.01", 0},
		{"999", 0},
		{"1000", 0},
		{"9999.99", 0},
		{"250000.01", 0},
		{"250.000000000000001", 0},
		{"1e400", 0},
		{"null", 0},
		{`"72500"`, 0},
		{`72,"unit":"lb"`, 0},
		{`72,"weightUnit":"g"`, 0},
		{`72500,"weightUnit":"g","unit":"kg"`, 0},
	} {
		t.Run(tc.fields, func(t *testing.T) {
			var row weighIn
			if err := json.Unmarshal([]byte(`{"weight":`+tc.fields+`}`), &row); err != nil {
				t.Fatal(err)
			}
			if kg, ok := row.kilograms(); kg != tc.want || ok != (tc.want > 0) {
				t.Fatalf("got %v, accepted %t, want %v kg", kg, ok, tc.want)
			}
		})
	}
}
