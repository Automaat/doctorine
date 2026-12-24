package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
)

func TestHealthWithoutDB(t *testing.T) {
	handler, _ := New(Config{}, nil, Deps{})
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/health", http.NoBody)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestOIDCLoginProxyOrigin(t *testing.T) {
	protection := oidcLoginProtection(&auth.OIDCConfig{
		RedirectURL: "https://app.example.test/api/auth/oidc/callback",
	})
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://backend-go:8000/api/auth/oidc/login", http.NoBody)
	req.Header.Set("Origin", "https://app.example.test")
	if err := protection.Check(req); err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", "https://other.example.test")
	if protection.Check(req) == nil {
		t.Fatal("accepted a different origin")
	}
}
