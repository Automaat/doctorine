package garmin

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/measurements"
	"github.com/Automaat/doctorine/backend-go/internal/weights"
)

func TestScaleComponents(t *testing.T) {
	for _, tc := range []struct {
		name, fields string
		want         map[string]float64
	}{
		{"missing", `"bodyFat":null,"muscleMass":null,"boneMass":null`, nil},
		{
			"zero", `"bodyFat":0,"bodyWater":0,"muscleMass":0,"boneMass":0`,
			map[string]float64{"body_fat": 0, "body_water": 0, "fat_mass": 0, "fat_free_mass": 80},
		},
		{"invalid", `"bodyFat":-1,"bodyWater":101,"muscleMass":-1,"boneMass":80001`, nil},
		{"overflow", `"bodyFat":1e400,"muscleMass":1e400,"boneMass":1e400,"bmi":1e400`, nil},
		{"malformed", `"bodyFat":"20","muscleMass":"32000","boneMass":{},"bmi":24`, map[string]float64{"bmi": 24}},
		{"ambiguous kg", `"muscleMass":32,"boneMass":3`, nil},
		{"fractional", `"muscleMass":31000.5,"boneMass":3.1`, nil},
		{"conflicting units", `"muscleMass":31500,"muscleMassUnit":"kg","boneMass":3000,"boneMassUnit":"lb"`, nil},
		{"too heavy", `"muscleMass":80000,"boneMass":3100,"boneMassUnit":"g"`, map[string]float64{"bone_mass": 3.1}},
		{"impossible pair", `"muscleMass":78000,"boneMass":3100`, nil},
		{
			"partial", `"muscleMass":31500,"muscleMassUnit":null,"boneMass":null,"bodyFat":101`,
			map[string]float64{"skeletal_muscle_mass": 31.5},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprintf(w, `[{"calendarDate":"2026-03-29","timestampGMT":1774764000000,"weight":80,%s}]`, tc.fields)
			}))
			c.cfg.scopes = map[string]bool{"weight": true}
			b := newBatch(c.cfg, time.UnixMilli(1774764000000), 1, nil)
			if err := c.collect(t.Context(), b); err != nil || b.skipped != 0 {
				t.Fatal(err, b.summary())
			}
			got := map[string]float64{}
			for _, s := range b.samples {
				got[s.Metric] = s.Value
			}
			if got["weight"] != 80 {
				t.Fatal("lost legacy weight", got)
			}
			delete(got, "weight")
			if !maps.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			for _, metric := range []string{"skeletal_muscle_mass", "bone_mass", "fat_mass", "fat_free_mass"} {
				state := "missing"
				if _, ok := tc.want[metric]; ok {
					state = "ok"
				}
				if b.states[metric] != state {
					t.Fatal(metric, b.states)
				}
			}
		})
	}
}

func TestScaleAssignment(t *testing.T) {
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `[
			{"calendarDate":"2026-03-29","timestampGMT":1774764000000,"weight":80000,"bodyFat":25,"unassigned":true},
			{"calendarDate":"2026-03-29","timestampGMT":1774764001000,"weight":80000,"boneMass":3100,"isAssigned":false},
			{"calendarDate":"2026-03-29","timestampGMT":1774764002000,"weight":80000,"muscleMass":32000,"isGuest":true},
			{"calendarDate":"2026-03-29","timestampGMT":1774764003000,"weight":80000,"bodyFat":25,"userProfileId":88},
			{"calendarDate":"2026-03-29","timestampGMT":1774764004000,"weight":80000,"bodyFat":25},
			{"calendarDate":"2026-03-29","timestampGMT":1774764004000,"weight":79000,"boneMass":3100},
			{"calendarDate":"2026-03-29","timestampGMT":1774764005000,"weight":80000,"boneMass":3100,"userProfileId":null},
			{"calendarDate":"2026-03-29","timestampGMT":1774764006000,"weight":80000,"bodyFat":25,"userProfilePk":77,"userProfileId":88},
			{"calendarDate":"2026-03-29","timestampGMT":1774764007000,"weight":80000,"unassigned":null},
			{"calendarDate":"2026-03-29","timestampGMT":1774764008000,"weight":80000,"isUnassigned":0},
			{"calendarDate":"2026-03-29","timestampGMT":1774764009000,"weight":80000,"unassigned":"true"},
			{"calendarDate":"2026-03-29","timestampGMT":1774764010000,"weight":22420,"unassigned":false,"muscleMass":20020,"boneMass":2400}
		]`)
	}))
	c.cfg.scopes = map[string]bool{"weight": true}
	b := newBatch(c.cfg, time.UnixMilli(1774764000000), 1, nil)
	if err := c.collect(t.Context(), b); err != nil || b.skipped != 11 || len(b.samples) != 1 ||
		b.samples[0].Metric != "weight" || b.samples[0].Value != 22.42 {
		t.Fatal(err, b.summary())
	}
}

func TestScaleHistoryWithManualWeight(t *testing.T) {
	c, pool := enabledHistory(t, func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `[{"calendarDate":"2026-03-29","timestampGMT":1774764000000,"weight":80000,
			"bodyFat":25,"muscleMass":31500,"boneMass":3250,"bodyWater":50,"bmi":22.4}]`)
	})
	day := time.Date(2026, 3, 29, 0, 0, 0, 0, time.UTC)
	if _, err := weights.NewStore(pool).Create(t.Context(), c.cfg.owner, weights.CreateParams{MeasuredOn: day, WeightKg: 75}); err != nil {
		t.Fatal(err)
	}
	const args = "--scope weight --from 2026-03-29 --to 2026-03-29"
	if out := runHistory(t, c, pool, args, nil); !strings.Contains(out, `"changes":8`) {
		t.Fatal(out)
	}
	checkHistoryRows(t, pool, 0, 0)
	runHistory(t, c, pool, args+" --apply", nil)
	if out := runHistory(t, c, pool, args, nil); !strings.Contains(out, `"changes":0`) {
		t.Fatal(out)
	}
	checkHistoryRows(t, pool, 8, 1)
	rows, err := measurements.NewStore(pool).Daily(t.Context(), c.cfg.owner, day, day)
	if err != nil || len(rows) != 8 {
		t.Fatal(rows, err)
	}
	values := map[string]float64{}
	for _, row := range rows {
		values[row.Metric] = row.Value
	}
	if values["weight"] != 75 || values["fat_mass"] != 20 || values["fat_free_mass"] != 60 ||
		values["skeletal_muscle_mass"] != 31.5 || values["bone_mass"] != 3.25 {
		t.Fatal(values)
	}
}

func TestScaleCompositionAPI(t *testing.T) {
	ctx := t.Context()
	at := time.Now().In(synthetic(t).zone).AddDate(0, 0, -1).Truncate(time.Millisecond)
	var corrected atomic.Bool
	c := fakeClient(t, authenticated(t, func(w http.ResponseWriter, _ *http.Request) {
		fat, bone := 20, 3000
		if corrected.Load() {
			fat, bone = 25, 3250
		}
		fmt.Fprintf(w, `[{"calendarDate":%q,"timestampGMT":%d,"userProfileId":77,"assigned":true,
			"weight":80000,"bodyFat":%d,"boneMass":%d,"muscleMass":31500}]`,
			at.Format(time.DateOnly), at.UnixMilli(), fat, bone)
	}))
	c.cfg.scopes = map[string]bool{"weight": true}
	pool := database(t, c)
	owner := c.cfg.owner
	if _, err := weights.NewStore(pool).Create(ctx, owner, weights.CreateParams{MeasuredOn: at, WeightKg: 75}); err != nil {
		t.Fatal(err)
	}
	first, err := c.sync(ctx, pool, true)
	if err != nil || first.failure != nil || first.batch == nil {
		t.Fatal(first, err)
	}
	changes := first.batch.changes(1)
	if len(changes) != 6 {
		t.Fatal(changes)
	}
	index := slices.IndexFunc(changes, func(s measurements.Sample) bool { return s.Metric == "weight" })
	if index < 0 {
		t.Fatal("missing initial weight")
	}
	copyOfWeight := changes[index]
	group := copyOfWeight.GroupID
	secondary := measurements.Source{SourceID: "scale", Profile: "secondary", Priority: 20}
	copyOfWeight.Value = 90
	if err := measurements.NewStore(pool).Import(ctx, owner, secondary, []measurements.Sample{copyOfWeight}, nil); err != nil {
		t.Fatal(err)
	}
	corrected.Store(true)
	for range 2 {
		due(t, pool, c)
		result, err := c.sync(ctx, pool, false)
		if err != nil || result.failure != nil || result.batch == nil {
			t.Fatal(result, err)
		}
	}
	checkScaleAPI(t, pool, c, at, group)
}

func TestScaleCorrectionWithoutFat(t *testing.T) {
	var row atomic.Value
	c, pool := enabledHistory(t, func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `[{"calendarDate":"2026-03-29","timestampGMT":1774764000000,%s}]`, row.Load())
	})
	const args = "--scope weight --from 2026-03-29 --to 2026-03-29"
	apply := func(fields string, count, revision int) {
		t.Helper()
		row.Store(fields)
		runHistory(t, c, pool, args+" --apply", nil)
		checkHistoryRows(t, pool, count, revision)
		if out := runHistory(t, c, pool, args, nil); !strings.Contains(out, `"changes":0`) {
			t.Fatal(out)
		}
	}
	ctx := auth.WithUser(t.Context(), &auth.User{ID: c.cfg.owner})
	store := measurements.NewStore(pool)
	checkViews := func(want map[string]float64) {
		t.Helper()
		for _, handler := range []http.HandlerFunc{store.Read, store.ReadDaily} {
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/?from=2026-03-29&to=2026-03-29", http.NoBody)
			rec := httptest.NewRecorder()
			handler(rec, req)
			var rows []measurements.Reading
			if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil || rec.Code != http.StatusOK {
				t.Fatal(err, rec.Code)
			}
			got := map[string]float64{}
			for _, r := range rows {
				got[r.Metric] = r.Value
			}
			if len(rows) != len(want) || !maps.Equal(got, want) {
				t.Fatalf("got %v, want %v", rows, want)
			}
		}
	}
	apply(`"weight":80000,"bodyFat":25`, 4, 1)
	checkViews(map[string]float64{"weight": 80, "body_fat": 25, "fat_mass": 20, "fat_free_mass": 60})
	apply(`"weight":70000,"bodyFat":null`, 7, 2)
	checkViews(map[string]float64{"weight": 70, "body_fat": 25})
	apply(`"weight":70000,"bodyFat":null`, 7, 2)
	apply(`"weight":70000,"bodyFat":101`, 7, 2)
	apply(`"weight":70000,"bodyFat":25,"muscleMass":31500,"boneMass":3000`, 11, 3)
	checkViews(map[string]float64{
		"weight": 70, "body_fat": 25, "fat_mass": 17.5, "fat_free_mass": 52.5, "skeletal_muscle_mass": 31.5, "bone_mass": 3,
	})
	apply(`"weight":31000,"bodyFat":101,"muscleMass":31500`, 15, 4)
	checkViews(map[string]float64{"weight": 31, "body_fat": 25, "bone_mass": 3})
	apply(`"weight":31000,"muscleMass":28000`, 17, 5)
	checkViews(map[string]float64{"weight": 31, "body_fat": 25, "skeletal_muscle_mass": 28})
	var retained int
	err := pool.QueryRow(ctx, `SELECT count(*) FROM measurement_samples WHERE owner_id=$1
		AND revision=1 AND quality='derived' AND ((metric='fat_mass' AND value=20)
		OR (metric='fat_free_mass' AND value=60))`, c.cfg.owner).Scan(&retained)
	if err != nil || retained != 2 {
		t.Fatal(retained, err)
	}
}

func checkScaleAPI(t *testing.T, pool *pgxpool.Pool, c *client, at time.Time, group string) {
	t.Helper()
	ctx := t.Context()
	other := &client{}
	database(t, other)
	sessions := auth.NewStore(pool)
	for token, owner := range map[string]int{"synthetic-owner": c.cfg.owner, "synthetic-other": other.cfg.owner} {
		if err := sessions.CreateSession(ctx, owner, auth.HashSessionToken(token), time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	store := measurements.NewStore(pool)
	day := at.Format(time.DateOnly)
	read := func(handler http.HandlerFunc, token string) []measurements.Reading {
		t.Helper()
		path := fmt.Sprintf("/api/measurements?from=%s&to=%s&owner_id=%d", day, day, c.cfg.owner)
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, path, http.NoBody)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		auth.Authenticate(sessions)(handler).ServeHTTP(rec, req)
		var rows []measurements.Reading
		if err := json.Unmarshal(rec.Body.Bytes(), &rows); rec.Code != http.StatusOK || err != nil {
			t.Fatal(rec.Code, rec.Body, err)
		}
		return rows
	}
	for _, handler := range []http.HandlerFunc{store.Read, store.ReadDaily} {
		if rows := read(handler, "synthetic-other"); len(rows) != 0 {
			t.Fatal("owner leak", rows)
		}
	}
	raw := read(store.Read, "synthetic-owner")
	if len(raw) != 8 {
		t.Fatal(raw)
	}
	want := map[string]float64{"weight": 80, "body_fat": 25, "skeletal_muscle_mass": 31.5, "bone_mass": 3.25, "fat_mass": 20, "fat_free_mass": 60}
	for _, row := range raw {
		if row.Source != c.cfg.source {
			continue
		}
		revision := int64(2)
		if row.Metric == "weight" || row.Metric == "skeletal_muscle_mass" {
			revision = 1
		}
		if row.Value != want[row.Metric] || row.Revision != revision || row.GroupID != group || !row.ObservedAt.Equal(at) {
			t.Fatal(row)
		}
		delete(want, row.Metric)
	}
	if len(want) != 0 {
		t.Fatal("missing", want)
	}
	daily := read(store.ReadDaily, "synthetic-owner")
	if len(daily) != 6 {
		t.Fatal(daily)
	}
	for _, row := range daily {
		if row.Metric == "weight" {
			if row.Value != 75 || row.SourceID != "manual" {
				t.Fatal(row)
			}
			continue
		}
		if row.Source != c.cfg.source || row.GroupID != group || !row.ObservedAt.Equal(at) {
			t.Fatal(row)
		}
		switch row.Metric {
		case "fat_mass", "fat_free_mass":
			if row.Quality != "derived" || row.Definition != "from_weight_and_body_fat" || row.Unit != "kg" {
				t.Fatal(row)
			}
		case "skeletal_muscle_mass", "bone_mass":
			if row.Quality != "reported" || row.Definition != "garmin_index" || row.Unit != "kg" {
				t.Fatal(row)
			}
		}
	}
}
