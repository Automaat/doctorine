package server

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
)

func TestExperimentPreferences(t *testing.T) {
	pool := accountDB(t)
	dir := t.TempDir()
	seedAccounts(t, pool, dir)
	handler, _ := New(Config{UploadDir: dir}, slog.Default(), Deps{Pool: pool})
	call := func(who, method, path, body string, status int) string {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), method, "/api/"+path, strings.NewReader(body))
		if who != "" {
			req.Header.Set("Authorization", "Bearer "+who)
		}
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != status || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatalf("%s %s: got %d, want %d, %s", method, path, w.Code, status, w.Body)
		}
		return w.Body.String()
	}
	const presets = "experiments/presets"
	const walk = `{"habit":"walk","outcome":"energy","threshold":1,"time_zone":"UTC"}`
	call("", "GET", presets, "", 401)
	call(auth.PersonalTokenPrefix+"alice", "GET", presets, "", 403)
	call(auth.PersonalTokenPrefix+"alice", "POST", "experiments", walk, 403)
	before := call("alice", "GET", presets, "", 200)
	if !strings.Contains(before, `"habit":"walk"`) {
		t.Fatal("missing profile prevented walking")
	}
	var plan struct {
		ID    int    `json:"id"`
		Today string `json:"today"`
	}
	if err := json.Unmarshal([]byte(call("alice", "POST", "experiments", walk, 201)), &plan); err != nil {
		t.Fatal(err)
	}
	call("alice", "POST", "account/profile", `{"id":1,"profile":{"mobility":"seated","goals":["walking"],"diet":"vegan","alcohol":"abstinent","devices":[]}}`, 200)
	after := call("alice", "GET", presets+"?owner_id=2", "", 200)
	if strings.Contains(after, `"habit":"walk"`) || strings.Contains(after, "alcohol") || !strings.Contains(after, "ventilation") {
		t.Fatal("did not apply the signed-in user's preferences", after)
	}
	const reason = "Walking is hidden because you chose seated movement."
	if !strings.Contains(after, reason) || !strings.Contains(call("alice", "POST", "experiments", walk, 422), reason) {
		t.Fatal("the catalog and plan rejection must explain the same exclusion")
	}
	if got := call("bravo", "GET", presets+"?owner_id=1", "", 200); got != before {
		t.Fatal("another account changed the catalog")
	}
	for _, habit := range []string{"walk", "cycle", "co2", "yogurt", "alcohol_free", "medication", "supplement"} {
		call("alice", "POST", "experiments?owner_id=2", strings.Replace(walk, "walk", habit, 1), 422)
	}
	call("alice", "POST", "experiments", strings.Replace(walk, "{", `{"profile":{},`, 1), 422)
	call("bravo", "POST", "experiments", walk, 201)
	call("bravo", "POST", "account/profile", `{"id":2,"profile":{"devices":["co2_monitor"]}}`, 200)
	call("bravo", "POST", "experiments", strings.Replace(walk, "walk", "co2", 1), 201)
	path := fmt.Sprintf("experiments/%d", plan.ID)
	entry := fmt.Sprintf(`{"version":1,"date":%q,"entry":{"score":8,"adhered":true}}`, plan.Today)
	call("bravo", "POST", path, entry, 404)
	call("alice", "POST", path, entry, 200)
	history := call("alice", "GET", "experiments", "", 200)
	if strings.Count(history, `"plan":`) != 1 || !strings.Contains(history, `"habit":"walk"`) || !strings.Contains(history, `"score":8`) {
		t.Fatal("lost the original plan or accepted an excluded plan", history)
	}
	if _, err := pool.Exec(t.Context(), "ALTER TABLE health_profiles RENAME TO inaccessible_profiles"); err != nil {
		t.Fatal(err)
	}
	call("alice", "GET", presets, "", 500)
	call("alice", "POST", "experiments", walk, 500)
	if got := call("alice", "GET", "experiments", "", 200); got != history {
		t.Fatal("profile failure changed history")
	}
	call("alice", "POST", path, `{"version":2,"stop":true}`, 200)
}
