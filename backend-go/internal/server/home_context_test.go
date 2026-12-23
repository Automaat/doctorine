package server

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHomeContextAccount(t *testing.T) {
	pool := accountDB(t)
	dir := t.TempDir()
	seedAccounts(t, pool, dir)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
 INSERT INTO home_assistant(owner_id,config_id,timezone,initial_room,connected) SELECT id,'synthetic','UTC','main',true FROM users;
 INSERT INTO home_context_sync(owner_id,purpose,state,mapping_id) SELECT id,'presence','ok','private-mapping' FROM users;
 INSERT INTO home_context_points(owner_id,purpose,series_id,observed_at,local_day,presence)
 SELECT owner_id,purpose,series_id,now(),CURRENT_DATE,CASE WHEN owner_id=1 THEN 'home' ELSE 'away' END FROM home_context_sync`)
	if err != nil {
		t.Fatal(err)
	}
	h, _ := New(Config{UploadDir: dir}, nil, Deps{Pool: pool})
	call := func(method, path, body string, want int) []byte {
		t.Helper()
		r := httptest.NewRequestWithContext(ctx, method, "/api/"+path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer alice")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatal(method, path, w.Code)
		}
		return w.Body.Bytes()
	}
	call("POST", "consents", `{"account_id":1,"source":"home-assistant","purpose":"presence","granted":true,"revision":1}`, 200)
	data := call("GET", "account/export", "", 200)
	checkArchive(t, data, "alice", "bravo")
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"home_context_sync.jsonl": "presence", "home_context_points.jsonl": `"presence":"home"`} {
		f, err := z.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(f)
		f.Close()
		if err != nil || !strings.Contains(string(b), want) || strings.Contains(string(b), "away") {
			t.Fatal("unscoped or missing archive", name)
		}
	}
	call("DELETE", "account", `{"id":1,"confirm":"DELETE alice"}`, 204)
	var clean bool
	err = pool.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM home_context_sync WHERE owner_id=1)
 AND NOT EXISTS(SELECT FROM home_context_points WHERE owner_id=1)
 AND EXISTS(SELECT FROM home_context_points WHERE owner_id=2 AND presence='away')`).Scan(&clean)
	if err != nil || !clean {
		t.Fatal("incorrect erasure", err)
	}
}
