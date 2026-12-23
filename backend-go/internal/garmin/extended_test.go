package garmin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

func TestExtendedFields(t *testing.T) {
	var calls atomic.Int32
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch r.URL.Path {
		case "/usersummary-service/usersummary/daily":
			fmt.Fprint(w, `{"calendarDate":"2024-01-03","userProfileId":77,"totalSteps":90,"averageStressLevel":30,
    "stressDuration":90,"restStressDuration":90000,"maxStressLevel":"100","bodyBatteryChargedValue":0,
    "bodyBatteryDrainedValue":null}`)
		case "/activitylist-service/activities/search/activities":
			fmt.Fprint(w, `[{"activityId":1,"ownerId":77,"duration":600,"startTimeGMT":"2024-01-03 12:00:00",
    "movingDuration":480,"elapsedDuration":720,"aerobicTrainingEffect":3.5,"anaerobicTrainingEffect":0},
    {"activityId":2,"ownerId":77,"duration":600,"startTimeGMT":"2024-01-03 13:00:00",
    "movingDuration":601,"elapsedDuration":590,"aerobicTrainingEffect":-1,"anaerobicTrainingEffect":"5"},
    {"activityId":3,"ownerId":88,"duration":600,"startTimeGMT":"2024-01-03 12:00:00","movingDuration":50}]`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
		}
	}))
	env := syntheticEnvironment()
	env["DOCTORINE_GARMIN_SCOPES"] = "daily,activities"
	for _, flag := range []string{"", "false", "true", "invalid"} {
		env["DOCTORINE_GARMIN_EXTENDED_ENABLED"] = flag
		cfg, err := load(func(key string) string { return env[key] }, false)
		if flag == "invalid" {
			if !errors.Is(err, errConfig) {
				t.Fatal(err)
			}
			continue
		}
		if err != nil || cfg.extendedEnabled != (flag == "true") || cfg.contextEnabled {
			t.Fatal(flag, err)
		}
		c.cfg = cfg
		b := newBatch(cfg, time.Date(2024, 1, 3, 12, 0, 0, 0, time.UTC), 1, nil)
		if err := c.collect(t.Context(), b); err != nil {
			t.Fatal(err)
		}
		if calls.Swap(0) != 2 || len(b.samples) != 4 || b.skipped != 1 || len(b.contexts) != 0 {
			t.Fatal(b.summary())
		}
		if flag != "true" {
			if len(b.extended) != 0 || b.states["stress_max"] != "" {
				t.Fatal(b.summary())
			}
			continue
		}
		b.addExtended()
		got := map[string]float64{}
		for _, s := range b.samples[4:] {
			got[s.Metric+" "+s.Unit] = s.Value
		}
		want := map[string]float64{
			"stress_time min": 1.5, "body_battery_charged points": 0,
			"training_moving min": 8, "training_elapsed min": 12, "training_aerobic_effect score": 3.5, "training_anaerobic_effect score": 0,
		}
		if len(b.samples) != 10 || !maps.Equal(got, want) || b.states["stress_max"] != "missing" ||
			b.states["stress_rest"] != "missing" || b.states["body_battery_drained"] != "missing" {
			t.Fatal(got, b.summary())
		}
	}
}

func TestExtendedPartialCoverage(t *testing.T) {
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("calendarDate") {
		case "2024-01-02":
			fmt.Fprint(w, `{"calendarDate":"2024-01-02","userProfileId":77,"stressDuration":3600}`)
		case "2024-01-03":
			w.WriteHeader(http.StatusNotImplemented)
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	c.cfg.scopes = map[string]bool{"daily": true, "activities": true}
	c.cfg.extendedEnabled = true
	b := newBatch(c.cfg, time.Date(2024, 1, 3, 12, 0, 0, 0, time.UTC), 2, nil)
	if err := c.collect(t.Context(), b); err != nil {
		t.Fatal(err)
	}
	b.addExtended()
	if b.states["stress_time"] != "unsupported" || b.states["training_elapsed"] != "denied" || len(b.samples) != 0 {
		t.Fatal(b.summary())
	}
}

func setExtended(t *testing.T, pool *pgxpool.Pool, owner int, enabled bool) {
	t.Helper()
	_, err := pool.Exec(t.Context(), `INSERT INTO source_consents(owner_id,source,purpose,granted,revision)
 VALUES($1,'garmin-personal','extended',$2,1) ON CONFLICT(owner_id,source,purpose)
 DO UPDATE SET granted=excluded.granted,revision=source_consents.revision+1`, owner, enabled)
	if err != nil {
		t.Fatal(err)
	}
}

func TestExtendedWorkoutReplay(t *testing.T) {
	ctx := t.Context()
	var correction atomic.Int32
	c, pool := enabledHistory(t, func(w http.ResponseWriter, r *http.Request) {
		if correction.Load() == 2 {
			fmt.Fprint(w, `[{"activityId":1,"ownerId":77,"duration":630,"startTimeGMT":"2024-01-03 12:00:00"}]`)
			return
		}
		fmt.Fprintf(w, `[{"activityId":1,"ownerId":77,"duration":600,"startTimeGMT":"2024-01-03 12:00:00",
   "activityName":"discard","activityType":{"typeKey":"running"},"movingDuration":%d,"aerobicTrainingEffect":2.5},
   {"activityId":2,"ownerId":77,"duration":600,"startTimeGMT":"2024-01-03 12:00:00",
    "activityType":{"typeKey":"cycling"},"movingDuration":0,"anaerobicTrainingEffect":1}]`, 480+60*correction.Load())
	})
	c.cfg.scopes = map[string]bool{"activities": true}
	c.cfg.extendedEnabled = true
	c.cfg.contextEnabled = true
	setContextConsent(t, pool, c.cfg.owner, true)
	const flags = "--scope watch --from 2024-01-03 --to 2024-01-03"
	if out := runHistory(t, c, pool, flags+" --apply", nil); strings.Contains(out, "training_moving") {
		t.Fatal(out)
	}
	checkHistoryRows(t, pool, 2, 1)
	setExtended(t, pool, c.cfg.owner, true)
	if out := runHistory(t, c, pool, flags, nil); !strings.Contains(out, `"changes":4`) || strings.Contains(out, "discard") {
		t.Fatal(out)
	}
	checkHistoryRows(t, pool, 2, 1)
	apply := func(want int) {
		t.Helper()
		if out := runHistory(t, c, pool, flags+" --apply", nil); !strings.Contains(out, fmt.Sprintf(`"changes":%d`, want)) {
			t.Fatal(out)
		}
	}
	apply(4)
	apply(0)
	correction.Store(1)
	apply(1)
	apply(0)
	checkHistoryRows(t, pool, 7, 3)
	day := time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC)
	store := measurements.NewStore(pool)
	rows, err := store.Daily(ctx, c.cfg.owner, day, day)
	if err != nil || len(rows) != 6 {
		t.Fatal(rows, err)
	}
	moving := map[string]float64{}
	categories := map[string]string{}
	for _, r := range rows {
		if r.Priority != 10 || r.Profile != c.cfg.source.Profile {
			t.Fatal(r)
		}
		if r.Metric == "training_moving" {
			moving[r.GroupID] = r.Value
		}
		if r.ActivityCategory != nil {
			if r.Metric != "session" {
				t.Fatal(r)
			}
			categories[r.GroupID] = *r.ActivityCategory
		}
	}
	if !maps.Equal(categories, map[string]string{recordID("activity", 1): "running", recordID("activity", 2): "cycling"}) {
		t.Fatal(categories)
	}
	if !maps.Equal(moving, map[string]float64{recordID("activity", 1): 9, recordID("activity", 2): 0}) {
		t.Fatal(moving)
	}
	correction.Store(2)
	c.cfg.contextEnabled = false
	apply(3)
	apply(0)
	rows, err = store.List(ctx, c.cfg.owner, day, day)
	if err != nil || len(rows) != 4 {
		t.Fatal(rows, err)
	}
	for _, r := range rows {
		if r.GroupID == recordID("activity", 1) && (r.Metric != "session" || r.ActivityCategory != nil) {
			t.Fatal(r)
		}
	}
}

func TestExtendedConsentDuringSync(t *testing.T) {
	ctx := t.Context()
	var revoke atomic.Bool
	var limited atomic.Bool
	var withdraw func()
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		if limited.Load() {
			w.Header().Set("Retry-After", "600")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		if revoke.Swap(false) {
			withdraw()
		}
		fmt.Fprintf(w, `{"calendarDate":%q,"userProfileId":77,"totalSteps":1,"maxStressLevel":0,
   "restStressDuration":1800,"bodyBatteryDrainedValue":10}`, r.URL.Query().Get("calendarDate"))
	}))
	c.cfg.scopes = map[string]bool{"daily": true}
	c.cfg.extendedEnabled = true
	pool := database(t, c)
	other := newClient(synthetic(t))
	otherPool := database(t, other)
	setExtended(t, otherPool, other.cfg.owner, true)
	setContextConsent(t, pool, c.cfg.owner, true)
	preview := func(want bool) {
		t.Helper()
		var buf bytes.Buffer
		if err := c.preview(ctx, pool, json.NewEncoder(&buf)); err != nil || strings.Contains(buf.String(), `"stress_max":30`) != want ||
			(!want && strings.Contains(buf.String(), "stress_max")) {
			t.Fatal(buf.String(), err)
		}
	}
	preview(false)
	setExtended(t, pool, c.cfg.owner, true)
	preview(true)
	setExtended(t, pool, c.cfg.owner, false)
	preview(false)
	setExtended(t, pool, c.cfg.owner, true)
	withdraw = func() {
		if _, err := pool.Exec(ctx, `UPDATE source_consents SET granted=false,revision=revision+1 WHERE owner_id=$1 AND purpose='extended'`, c.cfg.owner); err != nil {
			t.Error(err)
		}
	}
	revoke.Store(true)
	result, err := c.sync(ctx, pool, true)
	if err != nil || result.failure != nil || result.batch.states["stress_max"] != "" {
		t.Fatal(result, err)
	}
	checkHistoryRows(t, pool, 30, 1)
	store := measurements.NewStore(pool)
	health, err := store.Health(ctx, c.cfg.owner)
	if err != nil || len(health) != 11 {
		t.Fatal(health, err)
	}
	setExtended(t, pool, c.cfg.owner, true)
	due(t, pool, c)
	result, err = c.sync(ctx, pool, false)
	if err != nil || result.failure != nil || result.batch.states["stress_max"] != "ok" || result.batch.states["stress_time"] != "missing" {
		t.Fatal(result, err)
	}
	checkHistoryRows(t, pool, 51, 2)
	limited.Store(true)
	due(t, pool, c)
	result, err = c.sync(ctx, pool, false)
	if err != nil || !errors.Is(result.failure, errLimited) || time.Until(result.next) < 9*time.Minute {
		t.Fatal(result, err)
	}
	checkHistoryRows(t, pool, 51, 2)
	if err := disconnect(ctx, pool, c.cfg, true); err != nil {
		t.Fatal(err)
	}
	health, err = store.Health(ctx, c.cfg.owner)
	if err != nil || len(health) != 0 {
		t.Fatal(health, err)
	}
}

func TestExtendedDurationCorrection(t *testing.T) {
	ctx := t.Context()
	var corrected atomic.Bool
	c, pool := enabledHistory(t, func(w http.ResponseWriter, _ *http.Request) {
		if !corrected.Load() {
			fmt.Fprint(w, `[
				{"activityId":1,"ownerId":77,"startTimeGMT":"2024-01-03 12:00:00","endTimeGMT":"2024-01-03 12:35:00",
				 "duration":1800,"movingDuration":1750,"elapsedDuration":2100,"aerobicTrainingEffect":3},
				{"activityId":2,"ownerId":77,"startTimeGMT":"2024-01-03 13:00:00","endTimeGMT":"2024-01-03 13:35:00",
				 "duration":1200,"movingDuration":1100,"elapsedDuration":1300,"anaerobicTrainingEffect":0}]`)
			return
		}
		fmt.Fprint(w, `[
			{"activityId":1,"ownerId":77,"startTimeGMT":"2024-01-03 12:00:00","endTimeGMT":"2024-01-03 12:35:00","duration":1200},
			{"activityId":2,"ownerId":77,"startTimeGMT":"2024-01-03 13:00:00","endTimeGMT":"2024-01-03 13:35:00","duration":1800,"elapsedDuration":1300}]`)
	})
	c.cfg.scopes = map[string]bool{"activities": true}
	c.cfg.extendedEnabled = true
	setExtended(t, pool, c.cfg.owner, true)
	const flags = "--scope watch --from 2024-01-03 --to 2024-01-03"
	runHistory(t, c, pool, flags+" --apply", nil)
	corrected.Store(true)
	for _, step := range []struct {
		args, changes string
	}{{flags, `"changes":4`}, {flags + " --apply", `"changes":4`}, {flags + " --apply", `"changes":0`}} {
		if out := runHistory(t, c, pool, step.args, nil); !strings.Contains(out, step.changes) {
			t.Fatal(out)
		}
	}
	day := time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC)
	rows, err := measurements.NewStore(pool).Daily(ctx, c.cfg.owner, day, day)
	if err != nil {
		t.Fatal(err)
	}
	first, second := recordID("activity", 1), recordID("activity", 2)
	want := map[string]float64{
		first + "-session": 20, first + "-training_elapsed": 35, first + "-training_aerobic_effect": 3,
		second + "-session": 30, second + "-training_moving": 1100.0 / 60, second + "-training_anaerobic_effect": 0,
	}
	got := map[string]float64{}
	for _, row := range rows {
		got[row.SampleID] = row.Value
	}
	if !maps.Equal(got, want) {
		t.Fatal(got)
	}
}

func TestExtendedHealthAfterOptOut(t *testing.T) {
	ctx := t.Context()
	var denied atomic.Bool
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, r *http.Request) {
		if denied.Load() {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		fmt.Fprintf(w, `{"calendarDate":%q,"userProfileId":77,"totalSteps":1,"maxStressLevel":30}`, r.URL.Query().Get("calendarDate"))
	}))
	c.cfg.scopes = map[string]bool{"daily": true}
	pool := database(t, c)
	store := measurements.NewStore(pool)
	for i, step := range []struct {
		flag, grant, denied bool
		want                string
	}{
		{true, false, false, ""},
		{true, true, false, "ok"},
		{true, false, false, ""},
		{true, true, false, "ok"},
		{false, true, false, ""},
		{true, true, false, "ok"},
		{true, true, true, "denied"},
	} {
		if i > 0 {
			due(t, pool, c)
			setExtended(t, pool, c.cfg.owner, step.grant)
			if _, err := pool.Exec(ctx, `UPDATE measurement_health SET last_success=now()-interval '2 days' WHERE owner_id=$1 AND metric='stress_max'`, c.cfg.owner); err != nil {
				t.Fatal(err)
			}
		}
		c.cfg.extendedEnabled = step.flag
		denied.Store(step.denied)
		res, err := c.sync(ctx, pool, i == 0)
		if err != nil || res.failure != nil {
			t.Fatal(res, err)
		}
		rows, err := store.Health(ctx, c.cfg.owner)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for _, row := range rows {
			got[row.Metric] = row.State
			if row.Metric == "stress_max" && row.State == "denied" && (row.LagSeconds == nil || *row.LagSeconds < 86400) {
				t.Fatal(row)
			}
		}
		if got["stress_max"] != step.want || (!step.denied && got["steps"] != "ok") {
			t.Fatalf("step %d: %v", i, got)
		}
		if i >= 1 {
			checkHistoryRows(t, pool, 37, i+1)
		}
	}
}
