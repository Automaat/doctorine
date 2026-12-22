package examinations

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/db"
)

func TestRejectUnverifiedReport(t *testing.T) {
	for _, row := range []reviewedResult{
		{Page: 1}, {Confirmed: true, Page: 0}, {Confirmed: true, Page: 101},
	} {
		row.TestKey = "crp"
		row.Name = "CRP"
		row.Value = "1"
		_, detail := validateReport(3, reportRequest{ExamDate: "2026-03-04", SHA256: strings.Repeat("a", 64), Results: []reviewedResult{row}})
		if detail == "" {
			t.Fatalf("invalid confirmation accepted: %#v", row)
		}
	}
}

func TestReportBounds(t *testing.T) {
	for _, tt := range []struct{ value, reference, want string }{
		{"≤ 2,5", "1,0 – 2,0", ""},
		{"< 1", "1 - 2", "L"},
		{"1", "<1", "H"},
		{"≥ 2", "1-2", ""},
		{"2", "> 2", "L"},
		{"2,9", "<= 2,5", "H"},
	} {
		row := reviewedResult{Page: 1, Confirmed: true, Name: "Test", TestKey: "test", Value: tt.value, Reference: tt.reference}
		params, detail := validateReport(1, reportRequest{ExamDate: "2026-03-04", SHA256: strings.Repeat("a", 64), Results: []reviewedResult{row}})
		if detail != "" {
			t.Fatal(detail)
		}
		flag := reportFlag(params.Results[0])
		if (flag == nil && tt.want != "") || (flag != nil && *flag != tt.want) {
			t.Errorf("unexpected flag for %q against %q", tt.value, tt.reference)
		}
	}
}

func TestRepeatedReport(t *testing.T) {
	dsn := os.Getenv("DOCTORINE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	ctx := auth.WithUser(t.Context(), &auth.User{ID: 900001})
	pool, err := db.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE pending_file_deletions, documents, examinations, result_definitions RESTART IDENTITY CASCADE;
 INSERT INTO users (id,username,password_hash) VALUES (900001,'fixture-900001','test') ON CONFLICT (id) DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	hash := strings.Repeat("a", 64)
	if _, err := pool.Exec(ctx, `INSERT INTO documents (owner_id,title,original_filename,storage_name,content_type,size_bytes,sha256_hex)
 SELECT 900001, 'Synthetic','report.pdf',n::text,'application/pdf',400,$1 FROM generate_series(1,2) n`, hash); err != nil {
		t.Fatal(err)
	}
	spy := &spyNotifier{}
	store := NewStore(pool)
	router := chi.NewRouter()
	router.Post("/api/documents/{id}/confirm", NewHandler(store, nil, spy).ConfirmReport)
	date := "2026-03-04"
	post := func(id int, rows string, want int) {
		t.Helper()
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("/api/documents/%d/confirm", id), strings.NewReader(
			`{"exam_date":"`+date+`","sha256_hex":"`+hash+`","results":[`+rows+`]}`))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("status %d, want %d: %s", rec.Code, want, rec.Body.String())
		}
	}
	row := `{"confirmed":true,"page":2,"name":"CRP","test_key":"crp","value":"<0,2","unit":"mg/l","reference":"<5"}`
	post(1, strings.Replace(row, "true", "false", 1), http.StatusUnprocessableEntity)
	post(3, row, http.StatusUnprocessableEntity)
	if items, err := store.List(ctx); err != nil || len(items) != 0 || spy.calls != 0 {
		t.Fatalf("pending report leaked: %v", err)
	}
	post(1, row, http.StatusCreated)
	post(2, strings.Replace(row, "crp", "other", 1)+","+row, http.StatusConflict)
	items, err := store.List(ctx)
	if err != nil || len(items) != 1 || len(items[0].Results) != 1 || spy.calls != 1 {
		t.Fatalf("non-atomic confirmation: %v", err)
	}
	result := items[0].Results[0]
	if result.SourceDocumentID == nil || *result.SourceDocumentID != 1 || result.SourcePage == nil || *result.SourcePage != 2 ||
		result.ValuePrefix == nil || *result.ValuePrefix != "<" || result.ValueNumeric == nil || *result.ValueNumeric != 0.2 ||
		result.SourceReference == nil || *result.SourceReference != "<5" || result.ReferenceMax == nil || *result.ReferenceMax != 5 {
		t.Fatal("missing source or qualifier")
	}
	if _, err := pool.Exec(ctx, "DELETE FROM documents WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	post(2, row, http.StatusConflict)
	saved, err := store.Get(ctx, items[0].ID)
	if err != nil || len(saved.Results) != 1 || saved.Results[0].SourceDocumentID != nil || saved.Results[0].SourceSHA256 == nil || *saved.Results[0].SourceSHA256 != hash {
		t.Fatal("lost provenance after deletion")
	}
	date = "2026-06-04"
	post(2, row, http.StatusCreated)
	post(2, row, http.StatusConflict)
	if spy.calls != 2 || spy.event.ExamDate != date {
		t.Fatal("expected exactly one notification per distinct date")
	}
}
