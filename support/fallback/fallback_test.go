package fallback

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNotFoundHandlerRendersStyledPage(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/missing?x=1", nil)
	NotFoundHandler(false).ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{`class="error-page card"`, "<h1>Not found</h1>", `href="/issues"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Error("security policy header is missing")
	}
}

func TestNotFoundHandlerPersistsLangChoice(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/missing?lang=ja&x=1", nil)
	NotFoundHandler(false).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "/missing?x=1" {
		t.Fatalf("Location = %q, want cleaned URL", got)
	}
	if !strings.Contains(rec.Header().Get("Set-Cookie"), "lang=ja") {
		t.Fatalf("lang cookie missing: %q", rec.Header().Get("Set-Cookie"))
	}
}
