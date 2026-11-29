package consoleweb

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func testFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":    &fstest.MapFile{Data: []byte("<!doctype html><title>console</title>")},
		"assets/app.js": &fstest.MapFile{Data: []byte("console.log('ok')")},
	}
}

func TestServesIndexAndAssets(t *testing.T) {
	h := HandlerFor(testFS())

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "console") {
		t.Fatalf("GET / = %d %q", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "console.log") {
		t.Fatalf("GET /assets/app.js = %d %q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("静态资源缓存头 = %q", rec.Header().Get("Cache-Control"))
	}
}

func TestFallsBackToSPA(t *testing.T) {
	h := HandlerFor(testFS())

	for _, p := range []string{"/t/demo/members", "/login"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "console") {
			t.Fatalf("GET %s = %d %q", p, rec.Code, rec.Body.String())
		}
	}
}

func TestDoesNotServeDataPlane(t *testing.T) {
	h := HandlerFor(testFS())

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/messages", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("POST /v1/messages = %d, want 404", rec.Code)
	}
}

func TestRejectsNonGET(t *testing.T) {
	h := HandlerFor(testFS())

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("POST / = %d, want 404", rec.Code)
	}
}

func TestNotBuiltPlaceholder(t *testing.T) {
	h := HandlerFor(fstest.MapFS{})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("未构建时 = %d, want 503", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "控制台尚未构建") {
		t.Fatalf("提示页 = %q", rec.Body.String())
	}
}
