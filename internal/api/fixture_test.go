//declscope:shared

package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

const testToken = "test-token-1234"

// newServer boots the API handler over a fresh store and returns the
// server plus the store handle (needed to seed labels/categories that
// have no API endpoint).
func newServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	srv := httptest.NewServer(New(Dependencies{Auth: st, Workspaces: st, Categories: st, PullRequest: st}, testToken, nil, func(ws *store.Workspace) WorkspaceStore { return st.InID(ws.ID) }))
	t.Cleanup(srv.Close)
	return srv, st
}

// do sends an authorized JSON request and returns status + decoded body.
func do(t *testing.T, srv *httptest.Server, method, path, body string) (int, map[string]any) {
	t.Helper()
	var rd *bytes.Reader
	if body != "" {
		rd = bytes.NewReader([]byte(body))
	} else {
		rd = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, srv.URL+path, rd)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if resp.ContentLength != 0 {
		json.NewDecoder(resp.Body).Decode(&out)
	}
	return resp.StatusCode, out
}

// doText sends an authorized request and returns status + response
// headers + raw body — the non-JSON counterpart of do() for the markdown
// endpoints.
func doText(t *testing.T, srv *httptest.Server, method, path, body string) (int, http.Header, string) {
	t.Helper()
	req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+testToken)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, resp.Header, string(raw)
}

// createIssue POSTs an issue and returns its id.
func createIssue(t *testing.T, srv *httptest.Server, body string) int64 {
	t.Helper()
	code, out := do(t, srv, "POST", "/api/v1/w/default/issues", body)
	if code != http.StatusCreated {
		t.Fatalf("POST /api/v1/issues status = %d, want 201 (body %v)", code, out)
	}
	return int64(out["issue"].(map[string]any)["id"].(float64))
}
