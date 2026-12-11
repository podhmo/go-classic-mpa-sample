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
	if err := os.WriteFile(filepath.Join(root, "secret.txt"), []byte("inside root"), 0o644); err != nil {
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
	handler.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/build/assets/../secret.txt", nil))
	if resp.Code != http.StatusNotFound {
		t.Fatalf("nested traversal status = %d, want 404", resp.Code)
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

func TestBuildAssetsReloadChangedFilesAndServeHeadAndRanges(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(root, "mutable-test.js")
	if err := os.WriteFile(name, []byte("console.log('before');\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	handler := buildHandler(root)

	readIdentity := func() (string, string) {
		req := httptest.NewRequest(http.MethodGet, "/build/mutable-test.js", nil)
		req.Header.Set("Accept-Encoding", "identity")
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, req)
		if resp.Code != http.StatusOK {
			t.Fatalf("identity status = %d, want 200", resp.Code)
		}
		return resp.Body.String(), resp.Header().Get("ETag")
	}
	before, beforeETag := readIdentity()
	if !strings.Contains(before, "before") {
		t.Fatalf("initial body = %q", before)
	}

	info, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	updated := "console.log('after!');\n"
	if err := os.WriteFile(name, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(name, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	after, afterETag := readIdentity()
	if !strings.Contains(after, "after") {
		t.Fatalf("reloaded body = %q", after)
	}
	if afterETag == beforeETag {
		t.Fatal("ETag did not change after rebuild")
	}

	req := httptest.NewRequest(http.MethodHead, "/build/mutable-test.js", nil)
	req.Header.Set("Accept-Encoding", "identity")
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("HEAD status = %d, want 200", resp.Code)
	}
	if resp.Body.Len() != 0 {
		t.Fatalf("HEAD body length = %d, want empty", resp.Body.Len())
	}
	if got := resp.Header().Get("Content-Length"); got == "" {
		t.Fatal("HEAD Content-Length is empty")
	}

	req = httptest.NewRequest(http.MethodGet, "/build/mutable-test.js", nil)
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("Range", "bytes=0-9")
	resp = httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusPartialContent {
		t.Fatalf("range status = %d, want 206", resp.Code)
	}
	if resp.Body.Len() != 10 {
		t.Fatalf("range body length = %d, want 10", resp.Body.Len())
	}
	if got := resp.Header().Get("Content-Range"); !strings.HasPrefix(got, "bytes 0-9/") {
		t.Fatalf("Content-Range = %q", got)
	}
}

func TestBuildAssetsCacheImmutableArtifacts(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(root, "assets", "immutable-test.js")
	if err := os.WriteFile(name, []byte("console.log('immutable');\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	handler := buildHandler(root)

	request := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/build/assets/immutable-test.js", nil)
		req.Header.Set("Accept-Encoding", "identity")
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, req)
		return resp
	}
	if resp := request(); resp.Code != http.StatusOK {
		t.Fatalf("initial status = %d, want 200", resp.Code)
	}
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	resp := request()
	if resp.Code != http.StatusOK {
		t.Fatalf("cached immutable status = %d, want 200", resp.Code)
	}
	if !strings.Contains(resp.Body.String(), "immutable") {
		t.Fatalf("cached immutable body = %q", resp.Body.String())
	}
}

func TestBuildAssetsRejectSymlinkEscapeAndIrregularFiles(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(filepath.Dir(root), "outside.js")
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "assets", "escape.js")); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(root, "assets", "inside.js")
	if err := os.WriteFile(inside, []byte("inside"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("inside.js", filepath.Join(root, "assets", "linked.js")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "assets", "directory.js"), 0o755); err != nil {
		t.Fatal(err)
	}
	handler := buildHandler(root)

	for _, path := range []string{"/build/assets/escape.js", "/build/assets/directory.js"} {
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, path, nil))
		if resp.Code != http.StatusNotFound {
			t.Fatalf("%s status = %d, want 404", path, resp.Code)
		}
	}

	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/build/assets/linked.js", nil))
	if resp.Code != http.StatusOK {
		t.Fatalf("inside symlink status = %d, want 200", resp.Code)
	}
	if resp.Body.String() != "inside" {
		t.Fatalf("inside symlink body = %q", resp.Body.String())
	}
}

func TestBuildAssetsDoNotUseGzipWhenItGrowsTinyFiles(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "assets", "tiny.js"), []byte("0"), 0o644); err != nil {
		t.Fatal(err)
	}
	handler := buildHandler(root)

	req := httptest.NewRequest(http.MethodGet, "/build/assets/tiny.js", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.Code)
	}
	if got := resp.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("tiny asset Content-Encoding = %q, want identity because gzip grows it", got)
	}
	if resp.Body.String() != "0" {
		t.Fatalf("tiny asset body = %q", resp.Body.String())
	}
}

func TestBuildAssetsPinSymlinkedReleaseUntilRestart(t *testing.T) {
	base := t.TempDir()
	release1 := filepath.Join(base, "release-1")
	release2 := filepath.Join(base, "release-2")
	for _, release := range []string{release1, release2} {
		if err := os.Mkdir(release, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(release1, "manifest.json"), []byte(`{"release":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(release2, "manifest.json"), []byte(`{"release":2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	current := filepath.Join(base, "current")
	if err := os.Symlink(release1, current); err != nil {
		t.Fatal(err)
	}

	readManifest := func(handler http.Handler) string {
		req := httptest.NewRequest(http.MethodGet, "/build/manifest.json", nil)
		req.Header.Set("Accept-Encoding", "identity")
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, req)
		if resp.Code != http.StatusOK {
			t.Fatalf("manifest status = %d, want 200", resp.Code)
		}
		return resp.Body.String()
	}

	handler := buildHandler(current)
	if body := readManifest(handler); !strings.Contains(body, `"release":1`) {
		t.Fatalf("initial manifest = %q", body)
	}

	next := filepath.Join(base, "current-next")
	if err := os.Symlink(release2, next); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, current); err != nil {
		t.Fatal(err)
	}
	if body := readManifest(handler); !strings.Contains(body, `"release":1`) {
		t.Fatalf("long-lived handler manifest after symlink swap = %q, want pinned release 1", body)
	}
	if body := readManifest(buildHandler(current)); !strings.Contains(body, `"release":2`) {
		t.Fatalf("restarted handler manifest after symlink swap = %q, want release 2", body)
	}
}
