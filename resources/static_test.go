package resources

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildAssetsUseGzipAndETag(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	source := strings.Repeat("console.log('inertia build asset');\n", 80)
	if err := os.WriteFile(filepath.Join(root, "assets", "app-test.js"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	handler := buildHandler(root)

	request := func() *http.Request {
		return httptest.NewRequest(http.MethodGet, "/build/assets/app-test.js", nil)
	}
	req := request()
	req.Header.Set("Accept-Encoding", "br, gzip;q=0.8")
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.Code)
	}
	if got := resp.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	if got := resp.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("Cache-Control = %q, want immutable", got)
	}
	if got := resp.Header().Get("Vary"); !strings.Contains(got, "Accept-Encoding") {
		t.Fatalf("Vary = %q, want Accept-Encoding", got)
	}
	gzipETag := resp.Header().Get("ETag")
	if gzipETag == "" {
		t.Fatal("gzip ETag is empty")
	}
	if resp.Body.Len() >= len(source) {
		t.Fatalf("gzip body length = %d, want less than identity length %d", resp.Body.Len(), len(source))
	}
	zr, err := gzip.NewReader(resp.Body)
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	body, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("read gzip body: %v", err)
	}
	if string(body) != source {
		t.Fatal("decompressed build asset body changed")
	}

	req = request()
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("If-None-Match", gzipETag)
	resp = httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusNotModified {
		t.Fatalf("conditional status = %d, want 304", resp.Code)
	}
	if resp.Body.Len() != 0 {
		t.Fatalf("304 body length = %d, want empty", resp.Body.Len())
	}

	req = request()
	req.Header.Set("Accept-Encoding", "identity")
	resp = httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("identity status = %d, want 200", resp.Code)
	}
	if got := resp.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("identity Content-Encoding = %q, want empty", got)
	}
	identityETag := resp.Header().Get("ETag")
	if identityETag == "" || identityETag == gzipETag {
		t.Fatalf("identity ETag = %q, want a tag distinct from gzip %q", identityETag, gzipETag)
	}
	if resp.Body.String() != source {
		t.Fatal("identity body changed")
	}

	req = request()
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("If-None-Match", gzipETag)
	resp = httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("cross-encoding conditional status = %d, want 200", resp.Code)
	}
}

func TestBuildHandlerDoesNotEscapeRootOrMakeManifestImmutable(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(filepath.Dir(root), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "manifest.json"), []byte(`{"app":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	handler := buildHandler(root)

	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/build/../secret.txt", nil))
	if resp.Code != http.StatusNotFound {
		t.Fatalf("traversal status = %d, want 404", resp.Code)
	}

	resp = httptest.NewRecorder()
	handler.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/build/manifest.json", nil))
	if resp.Code != http.StatusOK {
		t.Fatalf("manifest status = %d, want 200", resp.Code)
	}
	if got := resp.Header().Get("Cache-Control"); got != "" {
		t.Fatalf("manifest Cache-Control = %q, want empty", got)
	}
}
