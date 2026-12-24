package server

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/Automaat/doctorine/backend-go/internal/journal"
)

func TestSavedPresenceTimeline(t *testing.T) {
	f := newSyncFixture(t)
	f.consent(t)
	_, err := f.pool.Exec(t.Context(), `
 INSERT INTO home_assistant(owner_id,config_id,timezone,initial_room,connected) VALUES(1,'fixture','UTC','fixture',true);
 INSERT INTO home_context_sync(owner_id,purpose,mapping_id) VALUES(1,'presence','fixture-one'),(1,'presence','fixture-two');
 INSERT INTO home_context_points(owner_id,purpose,series_id,observed_at,local_day,presence)
 SELECT 1,'presence',series_id,'2026-03-01 01:00Z'::timestamptz+i*interval '5 min','2026-03-01',
 CASE WHEN i=1 AND mapping_id='fixture-one' THEN 'home' ELSE 'away' END
 FROM home_context_sync CROSS JOIN unnest(ARRAY[0,1,2,10]) i`)
	if err != nil {
		t.Fatal(err)
	}
	read := func(user string) []journal.Signal {
		t.Helper()
		raw := f.call(t, user, "GET", "journal/timeline?from=2026-03-01&to=2026-03-01", "", 200)
		var timeline journal.Timeline
		if json.Unmarshal([]byte(raw), &timeline) != nil || len(timeline.Days) != 1 || len(timeline.Periods) != 0 || len(timeline.Days[0].Labels) != 0 || strings.Contains(raw, "fixture") {
			t.Fatal("unexpected context")
		}
		return timeline.Days[0].Signals
	}
	if len(read("alice")) != 0 {
		t.Fatal("without consent")
	}
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"home-assistant","purpose":"presence","granted":true,"revision":1}`, 200)
	signals := read("alice")
	if len(signals) != 2 || signals[0].Source == signals[1].Source || len(read("bravo")) != 0 {
		t.Fatal("series or owner mixed")
	}
	mixed := false
	for _, signal := range signals {
		if signal.Label != "presence" || signal.Presence == nil || signal.Presence.Gap != 85800 {
			t.Fatal(signal)
		}
		mixed = mixed || signal.Presence.Home == 300 && signal.Presence.Away == 300
	}
	if !mixed {
		t.Fatal("missing mixed coverage")
	}
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"home-assistant","purpose":"presence","granted":false,"revision":2}`, 200)
	if len(read("alice")) != 0 {
		t.Fatal("revocation")
	}
}

func TestOptionalHistoryIsolation(t *testing.T) {
	f := newSyncFixture(t)
	var stale, body string
	const scopes = `"scopes":{"calendar":1,"reading":1,"movies":1,"music":1,"nutrition":1,"photography":1}`
	for i, who := range []string{"alice", "bravo"} {
		id := i + 1
		enroll := fmt.Sprintf(`{"account_id":%d,%s}`, id, scopes)
		f.call(t, who, "POST", "sync/clients", enroll, 403)
		for _, purpose := range []string{"calendar", "reading", "movies", "music", "nutrition", "photography"} {
			f.call(t, who, "POST", "consents", fmt.Sprintf(`{"account_id":%d,"source":"device","purpose":"%s","granted":true,"revision":1}`, id, purpose), 200)
		}
		var client struct {
			Token string `json:"token"`
		}
		if json.Unmarshal([]byte(f.call(t, who, "POST", "sync/clients", enroll, 200)), &client) != nil || client.Token == "" {
			t.Fatal("client")
		}
		var totals []string
		for _, row := range [][2]string{{"calendar", `"busy_seconds":100%d`}, {"reading", `"reading_seconds":200%d`}, {"nutrition", `"energy_kcal":150%d`}, {"music", `"listening_seconds":300%d`}, {"photography", `"observed_seconds":400%d,"inferred_seconds":20`}, {"movies", `"movies":2,"watching_seconds":45`}} {
			values := strings.Replace(row[1], "%d", strconv.Itoa(id), 1)
			totals = append(totals, fmt.Sprintf(`{"family":"%s","day":"2026-01-02","offset_minutes":60,"revision":1,"coverage":"partial","values":{%s}}`, row[0], values))
		}
		batch := fmt.Sprintf(`{"account_id":%d,"cursor":0,"aggregates":[%s]}`, id, strings.Join(totals, ","))
		f.call(t, client.Token, "POST", "sync/v1", batch, 200)
		f.call(t, client.Token, "POST", "sync/v1", batch, 200)
		if i == 0 {
			stale, body = client.Token, batch
		}
	}
	for i, who := range []string{"alice", "bravo"} {
		raw := f.call(t, who, "GET", "account/export", "", 200)
		archive, err := zip.NewReader(strings.NewReader(raw), int64(len(raw)))
		if err != nil {
			t.Fatal(err)
		}
		file, err := archive.Open("sync_aggregates.jsonl")
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(file)
		file.Close()
		if err != nil || len(strings.Split(strings.TrimSpace(string(data)), "\n")) != 6 {
			t.Fatal("export or replay", err)
		}
		compact := strings.ReplaceAll(string(data), " ", "")
		for _, key := range []string{`"reading_seconds":200`, `"busy_seconds":100`, `"energy_kcal":150`, `"listening_seconds":300`, `"observed_seconds":400`} {
			if !strings.Contains(compact, key+strconv.Itoa(i+1)) || strings.Contains(compact, key+strconv.Itoa(2-i)) {
				t.Fatal("mixed export", key)
			}
		}
	}
	f.call(t, "alice", "GET", daily+"&account_id=01", "", 400)
	f.call(t, "bravo", "GET", daily+"&account_id=1", "", 409)
	f.call(t, "alice", "POST", "consents", `{"account_id":1,"source":"device","purpose":"reading","revision":2,"granted":false}`, 200)
	f.call(t, stale, "POST", "sync/v1", body, 403)
	f.call(t, "alice", "DELETE", "account", `{"id":1,"confirm":"DELETE alice"}`, 204)
	f.call(t, stale, "POST", "sync/v1", body, 401)
	for _, table := range []string{"sync_clients", "sync_aggregates", "source_consents", "garmin_context", "health_export_connections", "measurement_sources"} {
		var deleted, kept int
		if err := f.pool.QueryRow(t.Context(), "SELECT count(*) FILTER(WHERE owner_id=1), count(*) FILTER(WHERE owner_id=2) FROM "+table).Scan(&deleted, &kept); err != nil || deleted != 0 || kept == 0 {
			t.Fatal(table, err, deleted, kept)
		}
	}
}
