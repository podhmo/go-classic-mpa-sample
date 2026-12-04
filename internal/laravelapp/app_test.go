package laravelapp

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/auth"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
)

func newExperimentServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.SeedMasterData(t.Context()); err != nil {
		t.Fatalf("SeedMasterData: %v", err)
	}

	app, err := New(st, legacyweb.New(st))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Errorf("app.Close: %v", err)
		}
	})

	return httptest.NewServer(app), st
}

func experimentClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New: %v", err)
	}
	return &http.Client{
		Jar: jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func csrfToken(t *testing.T, body string) string {
	t.Helper()
	token := regexp.MustCompile(`name="_token" value="([^"]+)"`).FindStringSubmatch(body)
	if len(token) != 2 {
		t.Fatalf("no CSRF token in form")
	}
	return token[1]
}

func readBody(t *testing.T, res *http.Response) string {
	t.Helper()
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	return string(body)
}

func TestWorkspaceSliceUsesLaravelRoutesAndLegacyFallback(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/workspaces/new")
	if err != nil {
		t.Fatalf("GET new: %v", err)
	}
	form := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET new status = %d, want 200", res.StatusCode)
	}
	if got := res.Header.Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("X-Frame-Options = %q, want DENY", got)
	}
	token := csrfToken(t, form)

	res, err = client.PostForm(srv.URL+"/workspaces", url.Values{
		"_token":      {token},
		"slug":        {"laraveltest"},
		"name":        {"Laravel Test"},
		"description": {"created through the Laravel slice"},
	})
	if err != nil {
		t.Fatalf("POST workspaces: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("POST workspaces status = %d, want 303", res.StatusCode)
	}
	if got := res.Header.Get("Location"); got != "/w/laraveltest/issues" {
		t.Errorf("Location = %q, want /w/laraveltest/issues", got)
	}
	if _, err := st.WorkspaceRefBySlug(t.Context(), "laraveltest"); err != nil {
		t.Fatalf("created workspace lookup: %v", err)
	}

	res, err = client.Get(srv.URL + "/workspaces")
	if err != nil {
		t.Fatalf("GET index: %v", err)
	}
	index := readBody(t, res)
	if !strings.Contains(index, "Laravel Test") {
		t.Errorf("workspace index does not contain created workspace")
	}

	res, err = client.Get(srv.URL + "/w/default/issues")
	if err != nil {
		t.Fatalf("GET legacy issues: %v", err)
	}
	legacy := readBody(t, res)
	if res.StatusCode != http.StatusOK || !strings.Contains(legacy, "Issues") {
		t.Fatalf("legacy fallback status/body = %d/%.80q", res.StatusCode, legacy)
	}
	for _, cookie := range res.Cookies() {
		if cookie.Name == "zatudan_laravel_session" {
			t.Errorf("legacy fallback response carries a Laravel session cookie")
		}
	}

	res, err = client.PostForm(srv.URL+"/w/default/issues", url.Values{
		"title": {"legacy fallback post"},
		"body":  {"body"},
	})
	if err != nil {
		t.Fatalf("POST legacy issue: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("legacy fallback POST status = %d, want 303", res.StatusCode)
	}
}

func TestWorkspaceStoreRejectsMissingCSRFToken(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()

	res, err := experimentClient(t).PostForm(srv.URL+"/workspaces", url.Values{"slug": {"csrfless"}})
	if err != nil {
		t.Fatalf("POST workspaces: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != 419 {
		t.Fatalf("status = %d, want 419", res.StatusCode)
	}
}

func TestWorkspaceLayoutShowsLegacySessionUser(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	hash, err := auth.HashPassword("password")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	userID, err := st.CreateUser(t.Context(), "alice", hash)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	token, err := st.CreateSession(t.Context(), userID, 30*24*time.Hour)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/workspaces", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.AddCookie(&http.Cookie{Name: "session", Value: token})
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET workspaces: %v", err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, "@alice") {
		t.Errorf("workspace layout does not show the legacy session user")
	}
	if !strings.Contains(body, `action="/logout"`) {
		t.Errorf("workspace layout does not link the legacy logout action")
	}
}

func TestWorkspaceStoreValidationRedirectsBackWithErrorsAndOldInput(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/workspaces/new")
	if err != nil {
		t.Fatalf("GET new: %v", err)
	}
	form := readBody(t, res)
	token := csrfToken(t, form)

	res, err = client.PostForm(srv.URL+"/workspaces", url.Values{
		"_token": {token},
		"slug":   {"default"},
		"name":   {"Duplicate"},
	})
	if err != nil {
		t.Fatalf("POST duplicate workspace: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("duplicate status = %d, want 302", res.StatusCode)
	}

	res, err = client.Get(res.Header.Get("Location"))
	if err != nil {
		t.Fatalf("GET redirect-back form: %v", err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, "The slug has already been taken.") {
		t.Errorf("redirect-back form does not include the slug error")
	}
	if !strings.Contains(body, `value="default"`) {
		t.Errorf("redirect-back form does not include old slug input")
	}
}

func TestWorkspaceDestroyRejectsLastWorkspace(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/w/default/delete")
	if err != nil {
		t.Fatalf("GET delete: %v", err)
	}
	form := readBody(t, res)
	token := csrfToken(t, form)

	res, err = client.PostForm(srv.URL+"/w/default/delete", url.Values{"_token": {token}})
	if err != nil {
		t.Fatalf("POST delete: %v", err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("delete status = %d, want 422", res.StatusCode)
	}
	if !strings.Contains(body, "The last remaining workspace cannot be deleted.") {
		t.Errorf("delete form does not include the last-workspace error")
	}
}
