package server

import (
	"archive/zip"
	"bytes"
	"io"
	"log/slog"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/profile"
)

func TestProfileBoundaries(t *testing.T) {
	pool := accountDB(t)
	dir := t.TempDir()
	seedAccounts(t, pool, dir)
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	handler, _ := New(Config{UploadDir: dir}, logger, Deps{Pool: pool})
	call := func(who, method, path, body string, status int) string {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), method, "/api/account"+path, strings.NewReader(body))
		if who != "" {
			req.Header.Set("Authorization", "Bearer "+who)
		}
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != status || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatalf("%s %s: %d", method, path, w.Code)
		}
		return w.Body.String()
	}
	check := func(id int, want profile.Preferences) {
		t.Helper()
		ctx := auth.WithUser(t.Context(), &auth.User{ID: id})
		if got, err := profile.Load(ctx, pool); err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("profile for %d: %+v, %v", id, got, err)
		}
	}
	for _, method := range []string{"GET", "POST"} {
		call("", method, "/profile", "", 401)
		call(auth.PersonalTokenPrefix+"alice", method, "/profile", "", 403)
	}
	if _, err := profile.Load(t.Context(), pool); err == nil {
		t.Fatal("loaded profile without identity")
	}
	check(1, profile.Preferences{})
	call("alice", "POST", "/profile", `{"id":1,"profile":{"devices":[]}}`, 200)
	check(1, profile.Preferences{Devices: []string{}})
	alice := `{"id":1,"profile":{"diet":"vegan","alcohol":"abstinent","activity":"light","mobility":"seated","exclusions":["caffeine","fish"],"goals":["recovery"],"devices":["co2_monitor"]}}`
	bravo := `{"id":2,"profile":{"alcohol":"limit","devices":["bike"]}}`
	call("alice", "POST", "/profile", bravo, 400)
	check(2, profile.Preferences{})
	call("bravo", "POST", "/profile", bravo, 200)
	saved := call("alice", "POST", "/profile", alice, 200)
	for _, bad := range []string{`null`, `{"id":1}`, `{"id":1,"profile":null}`, `{"id":1,"profile":{"owner_id":2}}`, alice + "{}"} {
		call("alice", "POST", "/profile", bad, 400)
	}
	check(1, profile.Preferences{
		Diet: "vegan", Alcohol: "abstinent", Activity: "light", Mobility: "seated",
		Exclusions: []string{"caffeine", "fish"}, Goals: []string{"recovery"}, Devices: []string{"co2_monitor"},
	})
	if got := call("alice", "GET", "/profile?owner_id=2", "", 200); got != saved {
		t.Fatal("profile read differs from save")
	}
	checkProfileExport(t, call("alice", "GET", "/export", "", 200), "abstinent", "bike")
	checkProfileExport(t, call("bravo", "GET", "/export", "", 200), "bike", "abstinent")
	call("alice", "POST", "/profile", `{"id":1,"profile":{}}`, 200)
	check(1, profile.Preferences{})
	var intact bool
	err := pool.QueryRow(t.Context(), `SELECT NOT EXISTS(SELECT FROM health_profiles WHERE owner_id=1)
		AND (SELECT count(*)=2 FROM treatment_events) AND (SELECT count(*)=2 FROM illnesses)
		AND (SELECT count(*)=2 FROM examination_results)`).Scan(&intact)
	if err != nil || !intact {
		t.Fatal("clearing profile affected medical records or retained profile", err)
	}
	call("alice", "POST", "/profile", alice, 200)
	call("alice", "DELETE", "", `{"id":1,"confirm":"DELETE alice"}`, 204)
	call("alice", "GET", "/profile", "", 401)
	check(1, profile.Preferences{})
	check(2, profile.Preferences{Alcohol: "limit", Devices: []string{"bike"}})
	if strings.Contains(logs.String(), "abstinent") || strings.Contains(logs.String(), "co2_monitor") {
		t.Fatal("profile in request logs")
	}
}

func checkProfileExport(t *testing.T, data, want, other string) {
	t.Helper()
	z, err := zip.NewReader(strings.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open("health_profiles.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	line, err := io.ReadAll(f)
	if err != nil || !strings.Contains(string(line), want) || strings.Contains(string(line), other) || bytes.Count(line, []byte("\n")) != 1 {
		t.Fatal("incomplete or unscoped profile export", err)
	}
}
