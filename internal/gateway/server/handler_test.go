package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGatewayDoesNotExposeManagementAPI(t *testing.T) {
	h := NewHandler()
	for _, path := range []string{"/api/v1/tenants", "/agent/v1/sync"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, rec.Code)
		}
	}
}

func TestGatewayHealthz(t *testing.T) {
	rec := httptest.NewRecorder()
	NewHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz = %d", rec.Code)
	}
}
