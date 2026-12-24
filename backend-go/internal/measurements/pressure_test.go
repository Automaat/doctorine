package measurements

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
)

func cuff(group string, sys, dia float64) []Sample {
	s := Sample{
		SampleID: group + "-sys", Revision: 1, Metric: "blood_pressure", Definition: "systolic",
		Unit: "mmHg", Value: sys, ObservedAt: instant("2026-03-01T22:58:00Z"),
		Timezone: "Europe/Warsaw", GroupID: group, SessionID: "night", Quality: "measured",
	}
	d := s
	d.SampleID, d.Definition, d.Value = group+"-dia", "diastolic", dia
	return []Sample{s, d}
}

func TestPressureRejectsInvalidComponents(t *testing.T) {
	for name, invalidate := range map[string]func(*Sample){
		"pressure unit": func(s *Sample) { s.Unit = "kPa" },
		"pulse unit":    func(s *Sample) { s.Definition = "pulse" },
		"group":         func(s *Sample) { s.GroupID = "" },
		"session":       func(s *Sample) { s.SessionID = " " },
		"value":         func(s *Sample) { s.Value = 0 },
		"definition":    func(s *Sample) { s.Definition = "unknown" },
		"room":          func(s *Sample) { s.RoomID = "a" },
		"quality":       func(s *Sample) { s.Quality = "unrecognized" },
		"manual":        func(s *Sample) { s.Quality = "manual" },
	} {
		s := cuff("one", 123, 81)[0]
		invalidate(&s)
		if _, err := s.localDay(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestPressureRequiresCommonIdentity(t *testing.T) {
	for name, change := range map[string]func(*Reading){
		"group":    func(r *Reading) { r.GroupID = "other" },
		"source":   func(r *Reading) { r.SourceID = "other" },
		"profile":  func(r *Reading) { r.Profile = "other" },
		"session":  func(r *Reading) { r.SessionID = "other" },
		"time":     func(r *Reading) { r.ObservedAt = instant("2026-03-01T22:59:00Z") },
		"timezone": func(r *Reading) { r.Timezone = "UTC" },
		"unit":     func(r *Reading) { r.Unit = "bpm" },
		"average":  func(r *Reading) { r.Quality = "device_average" },
	} {
		pair := cuff("one", 123, 81)
		source := Source{"monitor", "a", 1}
		a := Reading{Source: source, Sample: pair[0], Day: "2026-03-01"}
		b := Reading{Source: source, Sample: pair[1], Day: "2026-03-01"}
		change(&b)
		if h := pressureHistory([]Reading{a, b}, 1); len(h.Readings) != 0 || h.Summary.MeanSystolic != nil {
			t.Errorf("%s: %+v", name, h)
		}
	}
	pair := cuff("one", 123, 81)
	a, b := Reading{Sample: pair[0]}, Reading{Sample: pair[1]}
	if h := pressureHistory([]Reading{a, b, a}, 1); len(h.Readings) != 0 {
		t.Fatal("ambiguous pair")
	}
}

func TestPressureSelectionAfterPairing(t *testing.T) {
	var rows []Reading
	add := func(src Source, parts []Sample) {
		for _, part := range parts {
			rows = append(rows, Reading{Source: src, Sample: part, Day: "2026-03-01"})
		}
	}
	split := cuff("same", 168, 90)
	add(Source{"preferred", "profile", 1}, split[:1])
	add(Source{"preferred", "other", 1}, split[1:])
	add(Source{"different", "profile", 1}, split[1:])
	source := Source{"monitor", "profile", 2}
	first := cuff("same", 123, 81)
	pulse := first[0]
	pulse.SampleID, pulse.Definition, pulse.Unit, pulse.Value = "pulse", "pulse", "bpm", 67
	add(source, append(first, pulse))
	add(source, cuff("second", 124, 82))
	avg := cuff("avg", 155, 92)
	avg[0].Quality, avg[1].Quality = "device_average", "device_average"
	add(source, avg)
	h := pressureHistory(rows, 4)
	if len(h.Readings) != 3 || !h.Readings[0].DeviceAverage || h.Readings[0].Included ||
		h.Readings[1].Pulse == nil || *h.Readings[1].Pulse != 67 || h.Summary.Count != 2 ||
		*h.Summary.MeanSystolic != 123.5 || *h.Summary.MeanDiastolic != 81.5 || h.Summary.Days != 1 || h.Summary.PeriodDays != 4 {
		t.Fatalf("grouped history %+v", h)
	}
	manual := cuff("same", 118, 76)
	manual[0].Quality, manual[1].Quality = "manual", "manual"
	add(Source{"manual", "", 0}, manual)
	h = pressureHistory(rows, 4)
	if h.Summary.Count != 1 || *h.Summary.MeanSystolic != 118 || len(h.Sessions) != 2 || h.Sessions[1].Count != 2 {
		t.Fatalf("manual precedence %+v", h)
	}
}

func TestHealthKitDeviceAveragePrecedence(t *testing.T) {
	withings := Source{"withings", "personal", 10}
	phone := Source{"healthkit", "personal", 40}
	for _, delay := range []time.Duration{0, time.Minute} {
		var rows []Reading
		for _, part := range cuff("average", 125, 80) {
			part.Quality = "device_average"
			rows = append(rows, Reading{Source: withings, Sample: part, Day: "2026-03-01"})
		}
		copyParts := cuff("phone", 125, 80)
		pulse := copyParts[0]
		pulse.SampleID, pulse.Definition, pulse.Unit, pulse.Value = "pulse", "pulse", "bpm", 65
		for _, part := range append(copyParts, pulse) {
			at := part.ObservedAt.Add(delay)
			part.ObservedAt = &at
			part.SessionID = ""
			rows = append(rows, Reading{Source: phone, Sample: part, Day: "2026-03-01"})
		}
		h := pressureHistory(rows, 1)
		if len(h.Readings) != 2 || (delay == 0 && h.Summary.Count != 0) || (delay != 0 && h.Summary.Count != 1) {
			t.Fatalf("wrong individual count at %v: %+v", delay, h)
		}
		daily := selectDailyPressure(rows)
		if len(daily) != 2 || daily[0].Source != withings || daily[1].Source != withings {
			t.Fatalf("average displaced or borrowed pulse at %v: %+v", delay, daily)
		}
	}
}

func TestPressurePrecedenceAndSessions(t *testing.T) {
	s, owner, other := setup(t)
	ctx := t.Context()
	from := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 0, 1)
	add := func(user int, src Source, samples []Sample) {
		t.Helper()
		if err := s.Import(ctx, user, src, samples, nil); err != nil {
			t.Fatal(err)
		}
	}
	parts := cuff("one", 172, 94)
	add(owner, Source{"a", "p", 1}, parts[:1])
	add(owner, Source{"a", "q", 1}, parts[1:])
	add(owner, Source{"b", "p", 1}, parts[1:])
	add(other, Source{"a", "p", 1}, parts[1:])
	read := func() PressureHistory {
		t.Helper()
		h, err := s.Pressure(ctx, owner, from, to)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	if h := read(); len(h.Readings) != 0 || h.Summary.Count != 0 {
		t.Fatalf("split pair %+v", h)
	}
	avg := cuff("aggregate", 150, 90)
	avg[0].Quality, avg[1].Quality = "device_average", "device_average"
	add(owner, Source{"a", "p", 1}, avg)
	if h := read(); len(h.Readings) != 1 || !h.Readings[0].DeviceAverage || h.Summary.Count != 0 || len(h.Sessions) != 0 {
		t.Fatalf("aggregate alone %+v", h)
	}
	src := Source{"c", "p", 2}
	add(owner, src, cuff("one", 120, 80))
	add(owner, src, cuff("two", 124, 82))
	add(owner, src, avg)
	night := cuff("three", 126, 86)
	for i := range night {
		night[i].ObservedAt = instant("2026-03-01T23:01:00Z")
	}
	add(owner, src, night)
	add(owner, Source{"d", "p", 2}, cuff("one", 166, 92))
	h := read()
	if len(h.Readings) != 6 || len(h.Sessions) != 2 || h.Summary.Count != 3 || h.Summary.Days != 2 || h.Summary.PeriodDays != 2 ||
		*h.Summary.MeanSystolic != 123.3 || *h.Summary.MeanDiastolic != 82.7 || h.Sessions[0].Count != 3 || h.Sessions[0].Days != 2 ||
		h.Readings[0].GroupID != "three" || h.Sessions[1].Count != 1 {
		t.Fatalf("summary %+v", h)
	}
	for _, p := range h.Readings {
		if p.Included != (p.SourceID == "c" && !p.DeviceAverage) {
			t.Errorf("wrong precedence %+v", p)
		}
	}
	update := cuff("two", 130, 82)[0]
	update.Revision++
	add(owner, src, []Sample{update})
	if got := read().Summary; got.Count != 3 || *got.MeanSystolic != 125.3 {
		t.Fatalf("revision %+v", got)
	}
}

func TestManualPressureHTTP(t *testing.T) {
	s, owner, other := setup(t)
	r := chi.NewRouter()
	r.Get("/", s.ReadPressure)
	r.Post("/", s.WritePressure)
	r.Patch("/{id}", s.WritePressure)
	r.Delete("/{id}", s.WritePressure)
	call := func(user int, method, path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer synthetic")
		w := httptest.NewRecorder()
		auth.Authenticate(testAuth{user})(r).ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	read := func(user int) PressureHistory {
		t.Helper()
		var h PressureHistory
		if err := json.Unmarshal([]byte(call(user, "GET", "/?from=2026-03-01&to=2026-03-02", "", 200)), &h); err != nil {
			t.Fatal(err)
		}
		return h
	}
	body := `{"observed_at":"2026-03-01T22:58:00Z","timezone":"Europe/Warsaw","session_id":"night","systolic":120,"diastolic":80,"unit":"mmHg","pulse":72}`
	for _, bad := range []string{
		strings.Replace(body, "mmHg", "kPa", 1), strings.Replace(body, "Europe/Warsaw", "Local", 1),
		strings.Replace(body, `"systolic":120,`, "", 1), strings.Replace(body, `"diastolic":80,`, "", 1),
		strings.Replace(body, `"pulse":72`, `"pulse":-1`, 1),
	} {
		call(owner, "POST", "/", bad, 422)
	}
	call(owner, "POST", "/", strings.Replace(body, `"pulse":72`, `"owner_id":5`, 1), 400)
	var created struct {
		ID string `json:"group_id"`
	}
	if err := json.Unmarshal([]byte(call(owner, "POST", "/", body, 201)), &created); err != nil {
		t.Fatal(err)
	}
	path := "/" + created.ID
	call(owner, "POST", "/", body, 201)
	call(other, "PATCH", path, body, 404)
	call(other, "DELETE", path, "", 404)
	if len(read(other).Readings) != 0 {
		t.Fatal("foreign history")
	}
	if h := read(owner); len(h.Readings) != 2 || h.Summary.Count != 2 || *h.Readings[0].Pulse != 72 || h.Readings[0].GroupID == h.Readings[1].GroupID {
		t.Fatalf("duplicates %+v", h)
	}
	edited := `{"observed_at":"2026-03-01T23:02:00Z","timezone":"Europe/Warsaw","session_id":"night","systolic":128,"diastolic":84,"unit":"mmHg"}`
	call(owner, "PATCH", path, edited, 204)
	h := read(owner)
	if len(h.Readings) != 2 || h.Readings[0].Pulse != nil || h.Readings[0].GroupID != created.ID || h.Readings[0].Day != "2026-03-02" ||
		len(h.Sessions) != 1 || h.Sessions[0].Days != 2 || *h.Sessions[0].MeanSystolic != 124 || *h.Sessions[0].MeanDiastolic != 82 {
		t.Fatalf("correction %+v", h)
	}
	call(owner, "DELETE", path, "", 204)
	call(owner, "DELETE", path, "", 404)
	if h := read(owner); len(h.Readings) != 1 || h.Summary.Days != 1 || *h.Summary.MeanSystolic != 120 {
		t.Fatalf("delete %+v", h)
	}
}
