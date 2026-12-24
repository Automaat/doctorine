package journal

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
)

func TestAggregateReadAccountPrecondition(t *testing.T) {
	const path = "/api/sync/aggregates?family=movies&from=1970-01-01&to=1970-01-01"
	ctx := auth.WithUser(t.Context(), &auth.User{ID: 1})
	for suffix, status := range map[string]int{
		"": 200, "&account_id=1": 200, "&account_id=2": 409,
		"&account_id=": 400, "&account_id=-1": 400, "&account_id=01": 400,
		"&account_id=1&account_id=2": 400, "&account_id=%ZZ": 400,
	} {
		req := httptest.NewRequestWithContext(ctx, "GET", path+suffix, nil)
		w := httptest.NewRecorder()
		query := aggregateQuery(w, req)
		if w.Code != status || (query != nil) != (status == 200) {
			t.Errorf("%s: status %d, want %d", suffix, w.Code, status)
		}
		if status == 200 && (query.Get("family") != "movies" || auth.OwnerID(ctx) != 1) {
			t.Error("account guard changed the selected family or owner")
		}
	}
}

func TestSyncAggregateSchemas(t *testing.T) {
	for family, measures := range map[string]string{
		"calendar":    `"meetings":0,"busy_seconds":90000,"workday":1,"leave":0`,
		"work":        `"start_second":0,"finish_second":90000,"active_seconds":21600,"longest_seconds":1800,"breaks":3,"switches":24,"coding_seconds":18000,"editing_seconds":120,"hobby_seconds":1800,"evening_seconds":0`,
		"reading":     `"reading_seconds":1200,"sessions":1`,
		"photography": `"captures":2,"imports":0,"edits":1,"inferred_seconds":180`,
		"music":       `"listening_seconds":0,"plays":0,"skips":1`,
		"nutrition":   `"energy_kcal":2200,"protein_mg":80000,"iron_ug":10000,"calcium_mg":900,"vitamin_d_ug":12`,
		"movies":      `"movies":1`,
	} {
		body := `{"account_id":1,"cursor":0,"aggregates":[{"family":"` + family + `","day":"2026-01-02","offset_minutes":-300,"revision":1,"coverage":"partial","values":{` + measures + `}}]}`
		if !validBatch(t, body) {
			t.Errorf("valid %s totals rejected", family)
		}
	}
}

func validBatch(t *testing.T, body string) bool {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), "POST", "/api/sync/v1", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	var b batch
	return decodeUpload(httptest.NewRecorder(), r, 64<<10, &b) && b.valid()
}

func TestSyncRejectsInvalidBatches(t *testing.T) {
	const row = `{"family":"work","day":"2026-01-02","offset_minutes":0,"revision":1,"coverage":"complete","values":{"active_seconds":20}}`
	const start = `{"account_id":1,"cursor":0,"aggregates":[`
	const body = start + row + `]}`
	if !validBatch(t, body) {
		t.Fatal("invalid baseline")
	}
	for _, pair := range [][2]string{
		{`"cursor":0,`, ""},
		{`"cursor":0`, `"cursor":-1`},
		{`"cursor":0`, `"cursor":0,"Cursor":1`},
		{"2026-01-02", "2026-02-31"},
		{"work", "unknown"},
		{"complete", "unavailable"},
		{"minutes\":0", "minutes\":841"},
		{"active_seconds", "title"},
		{"active_seconds", "busy_seconds"},
		{`"active_seconds":20`, `"active_seconds":null`},
		{`"active_seconds":20`, `"active_seconds":-1`},
		{`"active_seconds":20`, `"active_seconds":90001`},
		{`"active_seconds":20`, `"active_seconds":1.2`},
		{`"active_seconds":20`, `"start_second":1`},
		{`"active_seconds":20`, `"start_second":30,"finish_second":10`},
		{`"active_seconds":20`, `"start_second":30,"finish_second":31,"active_seconds":20`},
		{`"active_seconds":20`, `"active_seconds":20,"coding_seconds":21`},
		{`"active_seconds":20`, ""},
		{`"values"`, `"withdrawn":true,"values"`},
		{`"values"`, `"extra":{},"values"`},
	} {
		if validBatch(t, strings.Replace(body, pair[0], pair[1], 1)) {
			t.Errorf("accepted invalid replacement %q", pair[1])
		}
	}
	if validBatch(t, body+strings.Repeat(" ", 64<<10)) || validBatch(t, body+"{}") || validBatch(t, start+row+","+row+"]}") || validBatch(t, start+"]}") {
		t.Fatal("batch size or trailing payload accepted")
	}
	var b batch
	zero := int64(0)
	b.AccountID, b.Cursor = 1, &zero
	for day := range 101 {
		b.Aggregates = append(b.Aggregates, aggregate{
			Family: "work", Day: time.Date(2026, 1, 1+day, 0, 0, 0, 0, time.UTC).Format(time.DateOnly),
			Revision: 1, Offset: new(int), Coverage: "complete", Values: map[string]*int{"active_seconds": new(int)},
		})
	}
	if b.valid() {
		t.Fatal("101 records accepted")
	}
	b.Aggregates = b.Aggregates[:100]
	if !b.valid() {
		t.Fatal("100 records rejected")
	}
}

func TestSyncJournalFields(t *testing.T) {
	const body = `{"account_id":1,"cursor":0,"entries":[{"source":"device","client_id":"01234567-89ab-4cde-8012-3456789abcde","revision":1,"kind":"hobby","observed_at":"2026-01-02T10:00:00Z"}]}`
	if !validBatch(t, body) {
		t.Fatal("structured journal event rejected")
	}
	for _, change := range [][2]string{
		{"device", "doctorine"},
		{"01234567", "provider"},
		{`"kind":"hobby"`, `"kind":"hobby","activity":"text"`},
		{`"kind":"hobby"`, `"kind":"check_in","scores":{"libido":1}`},
		{`"kind":"hobby"`, `"kind":"check_in","scores":{"energy":6}`},
	} {
		if validBatch(t, strings.Replace(body, change[0], change[1], 1)) {
			t.Fatal("invalid device event accepted")
		}
	}
}
