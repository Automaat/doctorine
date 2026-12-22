package server

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSupplementHistoryIsolation(t *testing.T) {
	pool := accountDB(t)
	dir := t.TempDir()
	seedAccounts(t, pool, dir)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `INSERT INTO examination_results(owner_id,examination_id,test_key,name,value_text)
 VALUES(1,1,'empty','Empty','  ')`)
	if err != nil {
		t.Fatal(err)
	}
	handler, _ := New(Config{UploadDir: dir}, nil, Deps{Pool: pool})
	call := func(who, method, path, body string, want int) string {
		t.Helper()
		r := httptest.NewRequestWithContext(ctx, method, "/api/"+path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+who)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	const start = `{"action":"start","effective_on":"2026-03-28","plan":{"anchor":"2026-03-28","purpose":"alice plan","a":{"servings":"2"},"b":{"servings":"0"},"components":[{"name":"EPA","amount":"0.2","unit":"g"}]},"result_ids":[1]}`
	const path = "supplements/1/revisions"
	call("alice", "POST", "account/profile", `{"id":1,"profile":{"diet":"vegan"}}`, 200)
	call("bravo", "POST", "account/profile", `{"id":2,"profile":{"devices":["bike"]}}`, 200)
	first := `{"revision":0,` + start[1:]
	ev := call("alice", "GET", "supplements/evidence", "", 200)
	if strings.Contains(ev, "bravo") || strings.Contains(ev, "Empty") || !strings.Contains(ev, "alice") {
		t.Fatal(ev)
	}
	call("bravo", "POST", path, first, 404)
	for _, ids := range []string{"[1,2]", "[3]", "[999]"} {
		change := strings.Replace(start, "[1]", ids, 1)
		call("alice", "POST", path, `{"revision":0,`+change[1:], 422)
		call("alice", "POST", "supplements", `{"name":"rollback","start":`+change+"}", 422)
	}
	call("alice", "POST", path, first, 201)
	call("alice", "POST", path, first, 409)
	if _, err := pool.Exec(ctx, "UPDATE supplement_evidence SET result_id=2 WHERE owner_id=1"); err == nil {
		t.Fatal("cross-account evidence")
	}
	correction := strings.NewReplacer(`"revision":0`, `"revision":1`, "start", "change", "0.2", "0.3").Replace(first)
	call("alice", "POST", path, correction, 201)
	call("alice", "POST", path, `{"action":"pause","revision":2,"effective_on":"2026-03-27"}`, 409)
	call("alice", "POST", path, `{"action":"pause","revision":2,"effective_on":"2026-03-29"}`, 201)
	call("alice", "POST", path, `{"action":"stop","revision":3,"effective_on":"2026-03-30"}`, 201)
	got := call("alice", "GET", "supplements", "", 200)
	for _, fragment := range []string{`"amount":"0.2"`, `"amount":"0.3"`, `"frequency":"daily"`, `"result_ids":[1]`, `"revision":4`} {
		if !strings.Contains(got, fragment) {
			t.Fatal(got)
		}
	}
	if strings.Contains(got, "rollback") {
		t.Fatal("partially created product")
	}
	preview := "supplements/preview?from=2026-03-28"
	if got := call("alice", "GET", preview, "", 200); !strings.Contains(got, `"amount":"600"`) || strings.Count(got, `"supplement_id"`) != 1 {
		t.Fatal(got)
	}
	call("alice", "GET", "supplements/preview?from=2026-02-29", "", 422)
	created := call("bravo", "POST", "supplements", `{"name":"bravo pack","start":`+strings.NewReplacer("alice", "bravo", "[1]", "[2]").Replace(start)+"}", 201)
	if !strings.Contains(created, `"result_ids":[2]`) {
		t.Fatal(created)
	}
	for _, p := range []string{"supplements", preview} {
		if strings.Contains(call("bravo", "GET", p, "", 200), "alice") {
			t.Fatal(p)
		}
	}
	archive := []byte(call("alice", "GET", "account/export", "", 200))
	checkArchive(t, archive, "alice", "bravo")
	checkProfileExport(t, string(archive), "vegan", "bike")
	z, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	for name, lines := range map[string]int{"supplement_revisions.jsonl": 4, "supplement_evidence.jsonl": 2} {
		f, err := z.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(f)
		f.Close()
		if err != nil || bytes.Count(data, []byte(`"owner_id":1`)) != lines || bytes.Contains(data, []byte(`"owner_id":2`)) {
			t.Fatal(name, err)
		}
	}
	call("bravo", "DELETE", "examinations/2", "", 204)
	if got := call("bravo", "GET", "supplements", "", 200); strings.Contains(got, `"result_ids":[2]`) || !strings.Contains(got, "bravo plan") {
		t.Fatal(got)
	}
	call("alice", "DELETE", "account", `{"id":1,"confirm":"DELETE alice"}`, 204)
	var ok bool
	err = pool.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM supplement_evidence)
		AND (SELECT count(*)=1 AND min(owner_id)=2 FROM supplement_revisions)
		AND (SELECT count(*)=1 AND min(owner_id)=2 FROM health_profiles)`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("incorrect erasure", err)
	}
	remaining := call("bravo", "GET", "account/export", "", 200)
	checkArchive(t, []byte(remaining), "bravo", "alice")
	checkProfileExport(t, remaining, "bike", "vegan")
}
