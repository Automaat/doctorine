package garmin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

func watchClient(t *testing.T, score *atomic.Int32) *client {
	t.Helper()
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/usersummary-service/usersummary/daily":
			if q.Get("calendarDate") == "2023-03-26" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			fmt.Fprintf(w, `{"calendarDate":%q,"userProfileId":77,"moderateIntensityMinutes":12,"vigorousIntensityMinutes":7,
				"sedentarySeconds":17910,"totalDistanceMeters":6543,"activeKilocalories":432.5,
				"bodyBatteryHighestValue":100,"bodyBatteryLowestValue":5,"totalKilocalories":2060}`, q.Get("calendarDate"))
		case "/sleep-service/sleep/dailySleepSummariesByDate":
			from, errFrom := time.Parse(time.DateOnly, q.Get("startDate"))
			to, errTo := time.Parse(time.DateOnly, q.Get("endDate"))
			if errFrom != nil || errTo != nil || to.Before(from) || to.Sub(from) > 30*24*time.Hour {
				t.Error("invalid sleep window")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			var rows []string
			for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
				end := day.Add(5 * time.Hour)
				rows = append(rows, fmt.Sprintf(`{"id":%d,"userProfilePK":77,"sleepStartTimestampGMT":%d,"sleepEndTimestampGMT":%q,
					"sleepWindowConfirmed":true,"sleepTimeSeconds":25200,"napTimeSeconds":600,"awakeSleepSeconds":1350,"awakeCount":2,
					"avgHeartRate":56.25,"averageRespirationValue":14.75,"avgSleepStress":22.5,
					"sleepScores":{"overall":{"value":%d},"duration":{"value":95}}}`,
					day.Unix(), end.Add(-8*time.Hour).UnixMilli(), end.Format(time.RFC3339), score.Load()))
			}
			fmt.Fprintf(w, "[%s]", strings.Join(rows, ","))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	c.cfg.scopes = map[string]bool{"daily": true, "sleep": true}
	return c
}

func TestWatchMetrics(t *testing.T) {
	var score atomic.Int32
	score.Store(84)
	c := watchClient(t, &score)
	day := time.Date(2026, 3, 29, 0, 0, 0, 0, time.UTC)
	b := newBatch(c.cfg, day, 1, nil)
	if err := c.collect(t.Context(), b); err != nil {
		t.Fatal(err)
	}
	want := map[string]struct {
		definition, unit string
		value            float64
	}{
		"sleep":              {"total", "min", 420},
		"sleep_score":        {"garmin_overall", "score", 84},
		"sleep_awake":        {"awake_duration", "min", 22.5},
		"sleep_awakenings":   {"awake_count", "count", 2},
		"sleep_heart_rate":   {"average", "bpm", 56.25},
		"sleep_respiration":  {"average", "brpm", 14.75},
		"sleep_stress":       {"garmin_average", "score", 22.5},
		"moderate_intensity": {"daily_total", "min", 12},
		"vigorous_intensity": {"daily_total", "min", 7},
		"distance":           {"daily_total", "m", 6543},
		"sedentary_time":     {"daily_total", "min", 298.5},
		"active_energy":      {"daily_total", "kcal", 432.5},
		"body_battery_high":  {"garmin_daily_max", "score", 100},
		"body_battery_low":   {"garmin_daily_min", "score", 5},
	}
	for _, s := range b.samples {
		expected, ok := want[s.Metric]
		if !ok || s.Definition != expected.definition || s.Unit != expected.unit || s.Value != expected.value ||
			s.Quality != "reported" || s.Timezone != "Europe/Warsaw" || b.states[s.Metric] != "ok" {
			t.Fatal(s)
		}
		delete(want, s.Metric)
		if strings.HasPrefix(s.Metric, "sleep") {
			if s.GroupID != recordID("sleep", day.Unix()) || !s.ObservedAt.Equal(day.Add(-3*time.Hour)) ||
				s.EndedAt == nil || !s.EndedAt.Equal(day.Add(5*time.Hour)) {
				t.Fatal(s)
			}
		} else if s.GroupID != opaque("daily", "2026-03-29") || !s.ObservedAt.Equal(day.Add(-time.Hour)) || s.EndedAt != nil {
			t.Fatal(s)
		}
	}
	if len(want) != 0 {
		t.Fatal("missing", want)
	}
}

func TestPartialWatchMetrics(t *testing.T) {
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/usersummary-service/usersummary/daily" {
			fmt.Fprint(w, `{"calendarDate":"2026-03-29","userProfileId":77,"moderateIntensityMinutes":0,"vigorousIntensityMinutes":null,
				"totalDistanceMeters":0,"activeKilocalories":0,"sedentarySeconds":82801,"bodyBatteryHighestValue":15,"bodyBatteryLowestValue":70}`)
			return
		}
		fmt.Fprint(w, `[
			{"id":1,"userProfilePK":77,"sleepStartTimestampGMT":"2026-03-28T15:00:00Z","sleepEndTimestampGMT":"2026-03-28T23:00:00Z",
			 "sleepTimeSeconds":null,"awakeSleepSeconds":0,"awakeCount":0,"avgSleepStress":0,"avgHeartRate":"unknown","averageRespirationValue":null,
			 "sleepScores":{"overall":{"value":0}}},
			{"id":2,"userProfilePK":78,"sleepStartTimestampGMT":"2026-03-28T22:00:00Z","sleepEndTimestampGMT":"2026-03-29T04:00:00Z","awakeCount":4},
			{"id":3,"userProfilePK":77,"sleepStartTimestampGMT":"2026-03-29T16:00:00Z","sleepEndTimestampGMT":"2026-03-29T22:00:00Z","awakeCount":4},
			{"id":4,"userProfilePK":77,"sleepStartTimestampGMT":"2026-03-29T01:00:00Z","sleepEndTimestampGMT":"2026-03-29T01:00:00.0000001Z","awakeCount":4},
			{"id":5,"userProfilePK":77,"sleepStartTimestampGMT":"2026-03-28T22:00:00Z","sleepEndTimestampGMT":"2026-03-29T04:00:00Z","awakeCount":4,"sleepWindowConfirmed":false}
		]`)
	}))
	c.cfg.scopes = map[string]bool{"daily": true, "sleep": true}
	b := newBatch(c.cfg, time.Date(2026, 3, 29, 0, 0, 0, 0, time.UTC), 1, nil)
	if err := c.collect(t.Context(), b); err != nil {
		t.Fatal(err)
	}
	if b.skipped != 4 || len(b.samples) != 7 {
		t.Fatal(b.summary())
	}
	for _, s := range b.samples {
		if s.Value != 0 {
			t.Fatal(s)
		}
	}
	for _, metric := range []string{"moderate_intensity", "distance", "active_energy", "sleep_score", "sleep_awake", "sleep_awakenings", "sleep_stress"} {
		if b.states[metric] != "ok" {
			t.Fatal(metric, b.summary())
		}
	}
	for _, metric := range []string{"vigorous_intensity", "sedentary_time", "body_battery_high", "body_battery_low", "sleep", "sleep_heart_rate", "sleep_respiration"} {
		if b.states[metric] != "missing" {
			t.Fatal(metric, b.summary())
		}
	}
}

func TestWatchYearReplay(t *testing.T) {
	var score atomic.Int32
	score.Store(84)
	c := watchClient(t, &score)
	pool := historyDatabase(t, c)
	ctx := t.Context()
	store := measurements.NewStore(pool)
	c.cfg.scopes["weight"] = true
	const year = "--scope watch --from 2023-01-01 --to 2023-12-31"
	const count = 365*14 - 7 // One missing daily summary still has sleep readings.
	if out := runHistory(t, c, pool, year, nil); strings.Count(out, "\n") != 12 || !strings.Contains(out, `"sleep_score":31`) {
		t.Fatal(out)
	}
	checkHistoryRows(t, pool, 0, 0)
	runHistory(t, c, pool, year+" --apply", nil)
	checkHistoryRows(t, pool, count, 12)
	if out := runHistory(t, c, pool, year+" --apply", nil); strings.Count(out, `"changes":0`) != 12 {
		t.Fatal(out)
	}
	runHistory(t, c, pool, "--scope watch --from 2023-10-23 --to 2023-10-29 --apply", nil)
	checkHistoryRows(t, pool, count, 12)
	gap := time.Date(2023, 3, 26, 0, 0, 0, 0, time.UTC)
	night, err := store.Daily(ctx, c.cfg.owner, gap, gap)
	if err != nil || len(night) != 7 {
		t.Fatal(err, night)
	}
	for _, s := range night {
		if !strings.HasPrefix(s.Metric, "sleep") || s.Day != "2023-03-26" {
			t.Fatal(s)
		}
	}
	day := time.Date(2023, 10, 29, 0, 0, 0, 0, time.UTC)
	rows, err := store.List(ctx, c.cfg.owner, day, day)
	if err != nil || len(rows) != 14 {
		t.Fatal(err, len(rows))
	}
	other := c.cfg.source
	other.Profile = "secondary"
	other.Priority = 20
	var secondary []measurements.Sample
	var scoreID string
	for _, r := range rows {
		if r.Metric == "sleep_score" {
			scoreID = r.SampleID
		}
		secondary = append(secondary, r.Sample)
	}
	if err := store.Import(ctx, c.cfg.owner, other, secondary, nil); err != nil {
		t.Fatal(err)
	}
	score.Store(85)
	const correction = "--scope watch --from 2023-10-29 --to 2023-10-29 --apply"
	if out := runHistory(t, c, pool, correction, nil); !strings.Contains(out, `"changes":1`) {
		t.Fatal(out)
	}
	runHistory(t, c, pool, correction, nil)
	checkHistoryRows(t, pool, count+len(secondary)+1, 13)

	read := func(owner int) []measurements.Reading {
		t.Helper()
		req := httptest.NewRequestWithContext(auth.WithUser(ctx, &auth.User{ID: owner}), http.MethodGet,
			"/api/measurements/daily?from=2023-10-29&to=2023-10-29&metrics=sleep_score,active_energy", http.NoBody)
		rec := httptest.NewRecorder()
		store.ReadDaily(rec, req)
		var result []measurements.Reading
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &result) != nil {
			t.Fatal(rec.Code, rec.Body.String())
		}
		return result
	}
	selected := read(c.cfg.owner)
	if len(selected) != 2 || selected[0].Metric != "active_energy" || selected[0].Value != 432.5 ||
		selected[1].Metric != "sleep_score" || selected[1].Value != 85 || selected[1].SampleID != scoreID || selected[1].Revision != 13 {
		t.Fatal(selected)
	}
	for _, s := range selected {
		if s.Source != c.cfg.source || s.Day != "2023-10-29" {
			t.Fatal(s)
		}
	}
	if got := read(c.cfg.owner + 1); len(got) != 0 {
		t.Fatal("leaked owner data", got)
	}
}

func TestWatchActivityWithoutWellness(t *testing.T) {
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		date := r.URL.Query().Get("calendarDate")
		fmt.Fprintf(w, `{"calendarDate":%q,"userProfileId":77,"includesWellnessData":false,"includesActivityData":%t,
			"totalDistanceMeters":30000,"activeKilocalories":700,"moderateIntensityMinutes":20,"vigorousIntensityMinutes":40,
			"totalSteps":1,"averageStressLevel":30,"sedentarySeconds":60,"bodyBatteryHighestValue":90}`, date, date == "2024-05-10")
	}))
	c.cfg.scopes = map[string]bool{"daily": true}
	b := newBatch(c.cfg, time.Date(2024, 5, 11, 0, 0, 0, 0, time.UTC), 2, nil)
	if err := c.collect(t.Context(), b); err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{"distance": 30000, "active_energy": 700, "moderate_intensity": 20, "vigorous_intensity": 40}
	for _, s := range b.samples {
		if s.Value != want[s.Metric] || !s.ObservedAt.Equal(b.from) {
			t.Fatal(s)
		}
		delete(want, s.Metric)
	}
	if b.skipped != 1 || len(want) != 0 {
		t.Fatal(b.summary())
	}
}

func TestWatchSleepWindowGuards(t *testing.T) {
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, _ *http.Request) {
		var rows []string
		for i, field := range []string{
			`"sleepWindowConfirmationType":"unconfirmed"`, `"sleepWindowConfirmationType":"off_wrist"`,
			`"sleepWindowConfirmationType":7`, `"sleepWindowConfirmed":"true"`, `"sleepTimeSeconds":0`,
			`"sleepWindowConfirmationType":null`,
		} {
			rows = append(rows, fmt.Sprintf(`{"id":%d,"userProfilePK":77,"sleepStartTimestampGMT":"2024-05-09T22:00:00Z",
				"sleepEndTimestampGMT":"2024-05-10T05:00:00Z","awakeCount":%d,%s}`, i+1, i, field))
		}
		fmt.Fprintf(w, "[%s]", strings.Join(rows, ","))
	}))
	c.cfg.scopes = map[string]bool{"sleep": true}
	b := newBatch(c.cfg, time.Date(2024, 5, 10, 0, 0, 0, 0, time.UTC), 1, nil)
	if err := c.collect(t.Context(), b); err != nil || b.skipped != 5 || len(b.samples) != 1 || b.samples[0].Value != 5 {
		t.Fatal(err, b.summary())
	}
}

func TestWatchWindowCorrection(t *testing.T) {
	var state atomic.Int32
	c, pool := enabledHistory(t, func(w http.ResponseWriter, _ *http.Request) {
		hour, optional := 22, `"awakeSleepSeconds":5400,"sleepScores":{"overall":{"value":84}}`
		switch state.Load() {
		case 1:
			optional = `"awakeSleepSeconds":null,"sleepScores":null`
		case 2:
			hour, optional = 21, `"awakeSleepSeconds":null,"sleepScores":null`
		case 3:
			hour, optional = 21, `"awakeSleepSeconds":900,"sleepScores":{"overall":{"value":80}}`
		}
		fmt.Fprintf(w, `[{"id":1,"userProfilePK":77,"sleepStartTimestampGMT":"2024-05-10T16:00:00Z",
			"sleepEndTimestampGMT":"2024-05-10T%d:30:00Z","sleepTimeSeconds":18000,"awakeCount":1,%s}]`, hour, optional)
	})
	c.cfg.scopes = map[string]bool{"sleep": true}
	const apply = "--scope watch --from 2024-05-10 --to 2024-05-11 --apply"
	store := measurements.NewStore(pool)
	check := func(day string, want int) {
		t.Helper()
		for _, handler := range []http.HandlerFunc{store.Read, store.ReadDaily} {
			req := httptest.NewRequestWithContext(auth.WithUser(t.Context(), &auth.User{ID: c.cfg.owner}), http.MethodGet,
				"/?from=2024-05-10&to=2024-05-11", http.NoBody)
			rec := httptest.NewRecorder()
			handler(rec, req)
			var rows []measurements.Reading
			if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &rows) != nil || len(rows) != want {
				t.Fatal(rec.Code, rec.Body.String())
			}
			for _, row := range rows {
				if row.Day != day || row.GroupID != recordID("sleep", 1) || (want == 2 && row.Metric != "sleep" && row.Metric != "sleep_awakenings") {
					t.Fatal(row)
				}
			}
		}
	}
	runHistory(t, c, pool, apply, nil)
	state.Store(1)
	runHistory(t, c, pool, apply, nil)
	check("2024-05-11", 4)
	checkHistoryRows(t, pool, 4, 1)
	state.Store(2)
	runHistory(t, c, pool, apply, nil)
	check("2024-05-10", 2)
	runHistory(t, c, pool, apply, nil)
	checkHistoryRows(t, pool, 8, 2)
	state.Store(3)
	runHistory(t, c, pool, apply, nil)
	check("2024-05-10", 4)
	checkHistoryRows(t, pool, 10, 3)
}

func TestWatchWindowCorrectionWithoutMetrics(t *testing.T) {
	const original = `[{"id":1,"userProfilePK":77,"sleepWindowConfirmed":true,
		"sleepStartTimestampGMT":"2024-05-10T14:00:00Z","sleepEndTimestampGMT":"2024-05-10T22:30:00Z",
		"sleepTimeSeconds":25200,"awakeSleepSeconds":1350,"awakeCount":2,"avgHeartRate":56.25,
		"averageRespirationValue":14.75,"avgSleepStress":22.5,"sleepScores":{"overall":{"value":84}}}]`
	const correction = `[{"id":1,"userProfilePK":77,"sleepStartTimestampGMT":"2024-05-10T13:00:00Z",
		"sleepEndTimestampGMT":"2024-05-10T21:30:00Z","sleepWindowConfirmed":true}]`
	var response atomic.Value
	c, pool := enabledHistory(t, func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, response.Load())
	})
	c.cfg.scopes = map[string]bool{"sleep": true}
	const args = "--scope watch --from 2024-05-09 --to 2024-05-12"
	store := measurements.NewStore(pool)
	check := func(body string, visible, revisions, revision int) {
		t.Helper()
		response.Store(body)
		runHistory(t, c, pool, args+" --apply", nil)
		checkHistoryRows(t, pool, revisions, revision)
		for _, handler := range []http.HandlerFunc{store.Read, store.ReadDaily} {
			req := httptest.NewRequestWithContext(auth.WithUser(t.Context(), &auth.User{ID: c.cfg.owner}), http.MethodGet,
				"/?from=2024-05-09&to=2024-05-12", http.NoBody)
			rec := httptest.NewRecorder()
			handler(rec, req)
			var rows []measurements.Reading
			if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &rows) != nil || len(rows) != visible {
				t.Fatal(rec.Code, rec.Body.String())
			}
		}
	}
	check(original, 7, 7, 1)
	for _, invalid := range []string{"false", "null", `"true"`} {
		check(strings.Replace(correction, "true", invalid, 1), 7, 7, 1)
	}
	check(strings.Replace(correction, "13:00:00Z", "bad", 1), 7, 7, 1)
	check(strings.ReplaceAll(strings.ReplaceAll(correction, "13:00", "14:00"), "21:30", "22:30"), 7, 7, 1)
	response.Store(correction)
	if out := runHistory(t, c, pool, args, nil); !strings.Contains(out, `"changes":7`) {
		t.Fatal(out)
	}
	checkHistoryRows(t, pool, 7, 1)
	check(correction, 0, 14, 2)
	check(correction, 0, 14, 2)
	check(original, 7, 21, 3)
}

func TestWatchInvalidFields(t *testing.T) {
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/usersummary-service/usersummary/daily" {
			fmt.Fprint(w, `{"calendarDate":"2026-10-25","userProfileId":77,"moderateIntensityMinutes":1500,"vigorousIntensityMinutes":2147483647,
				"totalDistanceMeters":-1,"activeKilocalories":"100","sedentarySeconds":90000,"bodyBatteryHighestValue":101,"bodyBatteryLowestValue":4}`)
			return
		}
		fmt.Fprint(w, `[
			{"id":1,"userProfilePK":77,"sleepStartTimestampGMT":"2026-10-24T21:00:00Z","sleepEndTimestampGMT":"2026-10-25T05:00:00Z",
			 "sleepTimeSeconds":25200,"awakeSleepSeconds":3602,"awakeCount":-1,"avgSleepStress":100.5,"avgHeartRate":0,"averageRespirationValue":-1,
			 "sleepScores":{"overall":{"value":101},"quality":{"value":80}}},
			{"id":2,"userProfilePK":77,"sleepStartTimestampGMT":"2026-10-24T21:00:00Z","sleepEndTimestampGMT":"2026-10-25T05:00:00Z","awakeCount":1},
			{"id":2,"userProfilePK":77,"sleepStartTimestampGMT":"2026-10-24T21:00:00Z","sleepEndTimestampGMT":"2026-10-25T05:00:00Z","awakeCount":2},
			{"id":3,"userProfilePK":77,"sleepStartTimestampGMT":"2026-10-24T21:00:00Z","sleepEndTimestampGMT":"2026-10-25T05:00:00Z","sleepTimeSeconds":30000,"awakeCount":1}
		]`)
	}))
	c.cfg.scopes = map[string]bool{"daily": true, "sleep": true}
	b := newBatch(c.cfg, time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC), 1, nil)
	if err := c.collect(t.Context(), b); err != nil {
		t.Fatal(err)
	}
	if b.skipped != 3 || len(b.samples) != 3 {
		t.Fatal(b.summary())
	}
	for _, s := range b.samples {
		switch s.Metric {
		case "sleep":
			if s.Value != 420 {
				t.Fatal(s)
			}
		case "moderate_intensity", "sedentary_time":
			if s.Value != 1500 {
				t.Fatal(s)
			}
		default:
			t.Fatal(s)
		}
	}
}
