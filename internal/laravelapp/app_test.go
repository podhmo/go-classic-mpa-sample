package laravelapp_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/bootstrap"
	"github.com/podhmo/go-classic-mpa-sample/internal/auth"
	"github.com/podhmo/go-classic-mpa-sample/internal/events"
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

	legacy := legacyweb.New(st, legacyweb.WithAPIToken("test-token"))
	app, err := bootstrap.New(st, legacy, nil, events.NewHub())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Errorf("app.Close: %v", err)
		}
	})

	return httptest.NewServer(bootstrap.FrontController(app, legacy)), st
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

func assertCSRFMismatch(t *testing.T, res *http.Response) {
	t.Helper()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("CSRF mismatch status = %d, want 403", res.StatusCode)
	}
	if got := res.Header.Get("X-CSRF-Error"); got != "token-mismatch" {
		t.Fatalf("X-CSRF-Error = %q, want token-mismatch", got)
	}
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

	legacyIssueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "legacy moderation", Body: "body"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	legacyCommentID, err := st.CreateComment(t.Context(), legacyIssueID, "legacy comment", 0)
	if err != nil {
		t.Fatal(err)
	}
	res, err = client.Get(srv.URL + fmt.Sprintf("/w/default/issues/%d/comments/%d/edit", legacyIssueID, legacyCommentID))
	if err != nil {
		t.Fatalf("GET legacy comment edit: %v", err)
	}
	commentEdit := readBody(t, res)
	if res.StatusCode != http.StatusOK || !strings.Contains(commentEdit, "<form") || !strings.Contains(commentEdit, `name="_token"`) {
		t.Fatalf("comment edit status/body = %d/%.80q", res.StatusCode, commentEdit)
	}
	var sawLaravelSession bool
	for _, cookie := range res.Cookies() {
		if cookie.Name == "zatudan_laravel_session" {
			sawLaravelSession = true
		}
	}
	if !sawLaravelSession {
		t.Errorf("migrated comment edit response did not establish a Laravel session")
	}

	res, err = client.Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("GET root fallback: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("root fallback status = %d, want 302", res.StatusCode)
	}

	res, err = client.PostForm(srv.URL+fmt.Sprintf("/w/default/issues/%d/comments/%d/hide", legacyIssueID, legacyCommentID), url.Values{
		"reason": {store.HideReasonSpam},
	})
	if err != nil {
		t.Fatalf("POST legacy comment hide: %v", err)
	}
	_ = readBody(t, res)
	assertCSRFMismatch(t, res)
}

func TestWorkspaceStoreRejectsMissingCSRFToken(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()

	res, err := experimentClient(t).PostForm(srv.URL+"/workspaces", url.Values{"slug": {"csrfless"}})
	if err != nil {
		t.Fatalf("POST workspaces: %v", err)
	}
	_ = readBody(t, res)
	assertCSRFMismatch(t, res)
}

func TestShellHomeRedirectsToDefaultThenFirstWorkspace(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusFound {
		t.Fatalf("root status = %d, want 302", res.StatusCode)
	}
	if got := res.Header.Get("Location"); got != "/w/default/issues" {
		t.Fatalf("root Location = %q, want /w/default/issues", got)
	}
	if len(res.Cookies()) != 0 {
		t.Fatalf("root cookies = %+v, want none for a stateless redirect", res.Cookies())
	}

	res, err = client.Get(srv.URL + "/?lang=ja")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/" {
		t.Fatalf("root lang status/location = %d/%q, want 303 /", res.StatusCode, res.Header.Get("Location"))
	}
	if len(res.Cookies()) != 1 || res.Cookies()[0].Name != "lang" || res.Cookies()[0].Value != "ja" {
		t.Fatalf("root lang cookies = %+v, want only lang=ja", res.Cookies())
	}

	if _, err := st.CreateWorkspace(t.Context(), store.WorkspaceInput{Slug: "aaa", Name: "aaa"}); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if err := st.DeleteWorkspace(t.Context(), "default"); err != nil {
		t.Fatalf("DeleteWorkspace: %v", err)
	}
	res, err = client.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if got := res.Header.Get("Location"); got != "/w/aaa/issues" {
		t.Fatalf("fallback root Location = %q, want /w/aaa/issues", got)
	}
}

func TestShellLocaleCookieAndRefererParity(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/locale?lang=ja", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Referer", srv.URL+"/w/default/issues?status=open&q=x")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("locale status = %d, want 303", res.StatusCode)
	}
	if got := res.Header.Get("Location"); got != "/w/default/issues?status=open&q=x" {
		t.Fatalf("locale Location = %q, want referer path+query", got)
	}
	var langCookie *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == "lang" {
			langCookie = c
		}
	}
	if langCookie == nil || langCookie.Value != "ja" || langCookie.Path != "/" {
		t.Fatalf("lang cookie = %+v, want plaintext ja path /", langCookie)
	}
	for _, c := range res.Cookies() {
		if c.Name != "lang" {
			t.Fatalf("locale set extra cookie %+v; endpoint should stay stateless", c)
		}
	}

	req, err = http.NewRequest(http.MethodGet, srv.URL+"/locale?lang=ja", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Referer", "https://evil.example/x")
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if got := res.Header.Get("Location"); got != "/" {
		t.Fatalf("cross-origin locale Location = %q, want /", got)
	}

	req, err = http.NewRequest(http.MethodGet, srv.URL+"/locale?lang=bogus", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept-Language", "ja")
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	langCookie = nil
	for _, c := range res.Cookies() {
		if c.Name == "lang" {
			langCookie = c
		}
	}
	if langCookie == nil || langCookie.Value != "en" {
		t.Fatalf("invalid lang cookie = %+v, want default en", langCookie)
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

func TestLaravelNavMarksCurrentSection(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	for _, tt := range []struct {
		path    string
		current string
		other   string
	}{
		{"/workspaces", `href="/workspaces" aria-current="page"`, `href="/w/default/issues" aria-current="page"`},
		{"/w/default/issues", `href="/w/default/issues" aria-current="page"`, `href="/w/default/labels" aria-current="page"`},
		{"/w/default/labels", `href="/w/default/labels" aria-current="page"`, `href="/workspaces" aria-current="page"`},
	} {
		res, err := client.Get(srv.URL + tt.path)
		if err != nil {
			t.Fatalf("GET %s: %v", tt.path, err)
		}
		body := readBody(t, res)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", tt.path, res.StatusCode)
		}
		if !strings.Contains(body, tt.current) {
			t.Errorf("GET %s does not mark current nav %q", tt.path, tt.current)
		}
		if strings.Contains(body, tt.other) {
			t.Errorf("GET %s also marks unrelated nav %q", tt.path, tt.other)
		}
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
	if !strings.Contains(body, "This slug is already taken.") {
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
	if count := strings.Count(body, "The last remaining workspace cannot be deleted."); count != 1 {
		t.Errorf("last-workspace message count = %d, want 1", count)
	}
}

func TestFallbackDoesNotInheritLaravelCORSOrMethodSpoofing(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	req, err := http.NewRequest(http.MethodOptions, srv.URL+"/api/v1/workspaces", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Access-Control-Request-Method", "POST")
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("OPTIONS API: %v", err)
	}
	_ = readBody(t, res)
	if got := res.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("API fallback inherits Laravel CORS header %q", got)
	}

	res, err = client.PostForm(srv.URL+"/w/default/preview", url.Values{
		"_method": {"DELETE"},
		"body":    {"method override must stay inert"},
	})
	if err != nil {
		t.Fatalf("POST legacy preview with _method: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("legacy POST with _method status = %d, want 200", res.StatusCode)
	}
}

func TestMarkdownPreviewUsesLaravelRouteWithoutSessionCSRF(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	res, err := client.PostForm(srv.URL+"/w/default/preview", url.Values{"body": {"see #12\n\n**bold**"}})
	if err != nil {
		t.Fatalf("POST workspace preview: %v", err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("workspace preview status = %d, want 200; body %.120q", res.StatusCode, body)
	}
	if got := res.Header.Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("preview Content-Type = %q", got)
	}
	for _, want := range []string{`<div class="markdown-body">`, `href="/w/default/issues/12"`, `<strong>bold</strong>`} {
		if !strings.Contains(body, want) {
			t.Errorf("workspace preview missing %q: %.200q", want, body)
		}
	}
	for _, cookie := range res.Cookies() {
		if cookie.Name == "zatudan_laravel_session" {
			t.Errorf("stateless preview response carries a Laravel session cookie")
		}
	}

	res, err = client.PostForm(srv.URL+"/w/default/preview", url.Values{"body": {"    code"}})
	if err != nil {
		t.Fatalf("POST whitespace preview: %v", err)
	}
	body = readBody(t, res)
	if !strings.Contains(body, "<pre><code>code") {
		t.Errorf("preview trimmed markdown-significant leading whitespace: %.200q", body)
	}

	res, err = client.PostForm(srv.URL+"/preview", url.Values{"body": {"see #34"}})
	if err != nil {
		t.Fatalf("POST nav preview: %v", err)
	}
	body = readBody(t, res)
	if res.StatusCode != http.StatusOK || !strings.Contains(body, `href="/w/default/issues/34"`) {
		t.Errorf("nav preview status/body = %d/%.200q", res.StatusCode, body)
	}
}

func TestMarkdownPreviewKeepsCrossOriginProtectionAndBodyLimit(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	post := func(headers map[string]string, body string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/w/default/preview", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("POST preview: %v", err)
		}
		return res
	}

	res := post(map[string]string{"Sec-Fetch-Site": "cross-site"}, "body=x")
	_ = readBody(t, res)
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("cross-site preview status = %d, want 403", res.StatusCode)
	}
	res = post(map[string]string{"Origin": "https://evil.example"}, "body=x")
	_ = readBody(t, res)
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("mismatched-origin preview status = %d, want 403", res.StatusCode)
	}
	res = post(map[string]string{"Sec-Fetch-Site": "same-origin"}, "body=x")
	_ = readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Errorf("same-origin preview status = %d, want 200", res.StatusCode)
	}

	tooLarge := "body=" + strings.Repeat("x", legacyweb.MaxFormBytes)
	res = post(nil, tooLarge)
	_ = readBody(t, res)
	if res.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized preview status = %d, want 413", res.StatusCode)
	}
}

func TestFallbackKeepsLegacyJSONErrorsAndTrailingSlashNotFound(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/workspaces", strings.NewReader("{"))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST malformed JSON: %v", err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("malformed JSON status = %d, want 400", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("malformed JSON Content-Type = %q, want JSON", ct)
	}
	if !strings.Contains(body, "Invalid JSON body.") {
		t.Errorf("malformed JSON body = %.120q, want legacy error contract", body)
	}

	res, err = client.Get(srv.URL + "/w/default/issues/")
	if err != nil {
		t.Fatalf("GET trailing slash legacy page: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusNotFound {
		t.Errorf("trailing slash status = %d, want 404", res.StatusCode)
	}
}

func TestWorkspacesI18NAndAuthLinks(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/workspaces", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept-Language", "ja,en;q=0.8")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	bodyBytes, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	body := string(bodyBytes)
	for _, want := range []string{`<html lang="ja"`, "ワークスペース", "/locale?lang=en", `/static/app.css?v=`} {
		if !strings.Contains(body, want) {
			t.Fatalf("Japanese response missing %q in body:\n%s", want, body)
		}
	}

	res, err = client.Get(srv.URL + "/workspaces?lang=ja")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("lang switch status: got %d want %d", res.StatusCode, http.StatusSeeOther)
	}
	if location := res.Header.Get("Location"); location != "/workspaces" {
		t.Fatalf("lang switch location: got %q want %q", location, "/workspaces")
	}
	var langCookie *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == "lang" {
			langCookie = c
		}
	}
	if langCookie == nil || langCookie.Value != "ja" {
		t.Fatalf("lang cookie not persisted as plaintext legacy cookie: %#v", langCookie)
	}

	res, err = client.Get(srv.URL + "/workspaces/new")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	bodyBytes, err = io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	body = string(bodyBytes)
	for _, want := range []string{`/login?next=%2Fworkspaces%2Fnew`, `/register?next=%2Fworkspaces%2Fnew`} {
		if !strings.Contains(body, want) {
			t.Fatalf("auth link missing %q in body:\n%s", want, body)
		}
	}
}

func TestWorkspaceStoreValidationUsesLegacyLocale(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	serverURL, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	client.Jar.SetCookies(serverURL, []*http.Cookie{{Name: "lang", Value: "ja", Path: "/"}})
	res, err := client.Get(srv.URL + "/workspaces/new")
	if err != nil {
		t.Fatalf("GET new: %v", err)
	}
	form := readBody(t, res)
	token := csrfToken(t, form)

	res, err = client.PostForm(srv.URL+"/workspaces", url.Values{
		"_token": {token},
		"slug":   {"default"},
	})
	if err != nil {
		t.Fatalf("POST duplicate workspace: %v", err)
	}
	_ = readBody(t, res)
	res, err = client.Get(res.Header.Get("Location"))
	if err != nil {
		t.Fatalf("GET redirect-back form: %v", err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, "このスラッグはすでに使われています。") {
		t.Errorf("redirect-back form does not include the Japanese slug error:\n%s", body)
	}
}

func TestWorkspaceListFragmentAndLiveWiring(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/workspaces")
	if err != nil {
		t.Fatal(err)
	}
	full := readBody(t, res)
	for _, want := range []string{`data-live-workspaces`, `/workspaces/events`, `/workspaces/fragments/list`, `live-workspaces.js`, `data-i18n`} {
		if !strings.Contains(full, want) {
			t.Errorf("full workspace page missing %q", want)
		}
	}

	res, err = client.Get(srv.URL + "/workspaces/fragments/list")
	if err != nil {
		t.Fatal(err)
	}
	fragment := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("fragment status = %d, want 200", res.StatusCode)
	}
	if !strings.Contains(fragment, `id="workspace-list"`) || !strings.Contains(fragment, `w/default`) {
		t.Errorf("fragment missing workspace list markup: %.160q", fragment)
	}
	if strings.Contains(fragment, "<!DOCTYPE") || strings.Contains(fragment, "site-header") {
		t.Errorf("fragment should not include the page layout: %.160q", fragment)
	}
}

func TestWorkspaceEventsUsesLaravelEventStream(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SeedMasterData(t.Context()); err != nil {
		t.Fatal(err)
	}
	hub := events.NewHub()
	legacy := legacyweb.New(st)
	app, err := bootstrap.New(st, legacy, nil, hub)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	srv := httptest.NewServer(app)
	defer srv.Close()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/workspaces/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("events status = %d, want 200", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("events content type = %q, want text/event-stream", ct)
	}

	frames := make(chan string, 1)
	go func() {
		buf := make([]byte, 256)
		n, err := res.Body.Read(buf)
		if err != nil {
			frames <- err.Error()
			return
		}
		frames <- string(buf[:n])
	}()
	hub.Publish(events.Change{Topic: events.WorkspacesTopic, Kind: events.KindNew, Target: 99})
	select {
	case frame := <-frames:
		for _, want := range []string{"event: new\n", `data: {"seq":1,"kind":"new","target":99,"parent":0}`, "id: 1\n"} {
			if !strings.Contains(frame, want) {
				t.Fatalf("frame missing %q: %q", want, frame)
			}
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for workspace event")
	}
}

func TestLabelManagementUsesLaravelRoutes(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	labelID, err := st.CreateLabel(t.Context(), 1, store.KindLabelIssue, store.LabelInput{Name: "migration", Color: "#123456"})
	if err != nil {
		t.Fatal(err)
	}
	sharedID, err := st.CreateLabel(t.Context(), 0, store.KindLabelDiscussion, store.LabelInput{Name: "shared-question", Color: "#654321"})
	if err != nil {
		t.Fatal(err)
	}

	res, err := client.Get(srv.URL + "/w/default/labels")
	if err != nil {
		t.Fatal(err)
	}
	list := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("labels status = %d, want 200; body %.200q", res.StatusCode, list)
	}
	for _, want := range []string{"migration", "shared-question", `action="/w/default/labels"`, `data-error="f-label-name-error"`} {
		if !strings.Contains(list, want) {
			t.Errorf("labels page missing %q", want)
		}
	}

	res, err = client.Get(fmt.Sprintf("%s/w/default/labels/%d/edit", srv.URL, labelID))
	if err != nil {
		t.Fatal(err)
	}
	edit := readBody(t, res)
	if res.StatusCode != http.StatusOK || !strings.Contains(edit, `value="migration"`) {
		t.Fatalf("edit status/body = %d/%.200q", res.StatusCode, edit)
	}
	token := csrfToken(t, edit)

	res, err = client.PostForm(fmt.Sprintf("%s/w/default/labels/%d/edit", srv.URL, labelID), url.Values{
		"_token":  {token},
		"name":    {"migration-renamed"},
		"color":   {"#abcdef"},
		"kind":    {store.KindLabelIssue},
		"version": {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("update status = %d, want 303", res.StatusCode)
	}
	updated, err := st.GetLabel(t.Context(), labelID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "migration-renamed" || updated.Color != "#abcdef" {
		t.Fatalf("updated label = %+v", updated)
	}

	res, err = client.PostForm(fmt.Sprintf("%s/w/default/labels/%d/archive", srv.URL, sharedID), url.Values{
		"_token":   {token},
		"archived": {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("archive status = %d, want 303", res.StatusCode)
	}
	archived, err := st.GetLabel(t.Context(), sharedID)
	if err != nil {
		t.Fatal(err)
	}
	if !archived.Archived {
		t.Fatal("shared label was not archived")
	}

	res, err = client.Get(srv.URL + "/w/default/labels/999999/edit")
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("missing label status = %d, want 404", res.StatusCode)
	}
}

func TestLabelCreateValidationAndDuplicateUseRedirectBack(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/w/default/labels")
	if err != nil {
		t.Fatal(err)
	}
	list := readBody(t, res)
	token := csrfToken(t, list)

	res, err = client.PostForm(srv.URL+"/w/default/labels", url.Values{
		"_token": {token},
		"color":  {"not-a-color"},
		"kind":   {store.KindLabelIssue},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("invalid create status = %d, want 302", res.StatusCode)
	}
	res, err = client.Get(res.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, "Name is required.") || !strings.Contains(body, "Color must be a hex color") {
		t.Fatalf("redirect-back validation errors missing: %.300q", body)
	}

	res, err = client.Get(srv.URL + "/w/default/labels")
	if err != nil {
		t.Fatal(err)
	}
	token = csrfToken(t, readBody(t, res))
	res, err = client.PostForm(srv.URL+"/w/default/labels", url.Values{
		"_token": {token},
		"name":   {"duplicate-check"},
		"color":  {"#112233"},
		"kind":   {store.KindLabelDiscussion},
		"scope":  {"shared"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("create status = %d, want 303", res.StatusCode)
	}
	if _, err := st.LabelByName(t.Context(), 1, store.KindLabelDiscussion, "duplicate-check"); err != nil {
		t.Fatalf("created label lookup: %v", err)
	}

	res, err = client.PostForm(srv.URL+"/w/default/labels", url.Values{
		"_token": {token},
		"name":   {"duplicate-check"},
		"color":  {"#112233"},
		"kind":   {store.KindLabelDiscussion},
		"scope":  {"shared"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("duplicate status = %d, want 302", res.StatusCode)
	}
	res, err = client.Get(res.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, res)
	if !strings.Contains(body, "A label with this name already exists in that scope.") {
		t.Fatalf("duplicate error missing: %.300q", body)
	}
}

func registerSessionCookie(t *testing.T, res *http.Response) *http.Cookie {
	t.Helper()
	for _, cookie := range res.Cookies() {
		if cookie.Name == "session" {
			return cookie
		}
	}
	t.Fatalf("response has no legacy session cookie")
	return nil
}

func TestLaravelRegisterFlowIssuesLegacySession(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/register?next=" + url.QueryEscape("/w/default/issues/3"))
	if err != nil {
		t.Fatalf("GET register: %v", err)
	}
	form := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET register status = %d, want 200", res.StatusCode)
	}
	for _, want := range []string{
		`action="/register?next=%2Fw%2Fdefault%2Fissues%2F3"`,
		`name="next" value="/w/default/issues/3"`,
		`autocomplete="new-password"`,
		`autocomplete="username"`,
		`minlength="8"`,
		`maxlength="256"`,
		`href="/login?next=%2Fw%2Fdefault%2Fissues%2F3"`,
	} {
		if !strings.Contains(form, want) {
			t.Errorf("register form missing %q", want)
		}
	}
	token := csrfToken(t, form)

	res, err = client.PostForm(srv.URL+"/register", url.Values{
		"_token":   {token},
		"name":     {"  alice  "},
		"password": {strings.Repeat("ぱ", 256)},
		"next":     {"/w/default/issues/3"},
	})
	if err != nil {
		t.Fatalf("POST register: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("POST register status = %d, want 303", res.StatusCode)
	}
	if got := res.Header.Get("Location"); got != "/w/default/issues/3" {
		t.Errorf("register redirect = %q, want /w/default/issues/3", got)
	}
	user, err := st.UserByName(t.Context(), "alice")
	if err != nil {
		t.Fatalf("UserByName alice: %v", err)
	}
	if user.Name != "alice" {
		t.Errorf("created user name = %q, want trimmed alice", user.Name)
	}
	cookie := registerSessionCookie(t, res)
	if cookie.Value == "" || !cookie.HttpOnly || cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.MaxAge != 0 {
		t.Errorf("session cookie attributes mismatch: %#v", cookie)
	}

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/workspaces", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(cookie)
	res, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET workspaces with register session: %v", err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, "@alice") {
		t.Errorf("registered user is not logged in immediately")
	}

	req, err = http.NewRequest(http.MethodGet, srv.URL+"/register?next="+url.QueryEscape("/workspaces"), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(cookie)
	res, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET register while logged in: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/workspaces" {
		t.Errorf("logged-in GET register = %d %q, want 303 /workspaces", res.StatusCode, res.Header.Get("Location"))
	}
}

func TestLaravelRegisterRejectsUnsafeNext(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/register")
	if err != nil {
		t.Fatalf("GET register: %v", err)
	}
	token := csrfToken(t, readBody(t, res))
	res, err = client.PostForm(srv.URL+"/register", url.Values{
		"_token":   {token},
		"name":     {"mallory"},
		"password": {"ぱ1234567"},
		"next":     {"https://evil.example/"},
	})
	if err != nil {
		t.Fatalf("POST register: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("POST register status = %d, want 303", res.StatusCode)
	}
	if got := res.Header.Get("Location"); got != "/issues" {
		t.Errorf("unsafe next redirect = %q, want /issues", got)
	}
}

func postLaravelRegister(t *testing.T, client *http.Client, rawURL, token string, form url.Values) *http.Response {
	t.Helper()
	form.Set("_token", token)
	res, err := client.PostForm(rawURL, form)
	if err != nil {
		t.Fatalf("POST register: %v", err)
	}
	return res
}

func followRegisterError(t *testing.T, client *http.Client, res *http.Response) string {
	t.Helper()
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("invalid register status = %d, want redirect-back 302", res.StatusCode)
	}
	res, err := client.Get(res.Header.Get("Location"))
	if err != nil {
		t.Fatalf("GET register redirect-back: %v", err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("redirect-back status = %d, want 200", res.StatusCode)
	}
	return body
}

func TestLaravelRegisterValidationContract(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	hash, err := auth.HashPassword("password123")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if _, err := st.CreateUser(t.Context(), "alice", hash); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	res, err := client.Get(srv.URL + "/register?next=" + url.QueryEscape("/w/default/issues"))
	if err != nil {
		t.Fatalf("GET register: %v", err)
	}
	token := csrfToken(t, readBody(t, res))

	for _, tt := range []struct {
		name     string
		form     url.Values
		want     string
		oldName  string
		password string
	}{
		{
			name: "trimmed whitespace name is required",
			form: url.Values{"name": {"   "}, "password": {"password123"}, "next": {"https://evil.example/"}},
			want: "Name is required.",
		},
		{
			name:     "short password",
			form:     url.Values{"name": {"  bob  "}, "password": {strings.Repeat("あ", 7)}, "next": {"https://evil.example/"}},
			want:     "Password must be 8 characters or more.",
			oldName:  "bob",
			password: strings.Repeat("あ", 7),
		},
		{
			name:     "long password",
			form:     url.Values{"name": {"bob"}, "password": {strings.Repeat("ぱ", 257)}, "next": {"/w/default/issues"}},
			want:     "Password must be 256 characters or fewer.",
			password: strings.Repeat("ぱ", 257),
		},
		{
			name:    "long unicode name",
			form:    url.Values{"name": {strings.Repeat("名", 101)}, "password": {"password123"}, "next": {"/w/default/issues"}},
			want:    "Name must be 100 characters or fewer.",
			oldName: strings.Repeat("名", 101),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res := postLaravelRegister(t, client, srv.URL+"/register", token, tt.form)
			body := followRegisterError(t, client, res)
			if !strings.Contains(body, tt.want) {
				t.Errorf("register error missing %q", tt.want)
			}
			if tt.oldName != "" && !strings.Contains(body, `value="`+tt.oldName+`"`) {
				t.Errorf("redirect-back does not preserve normalized old name %q", tt.oldName)
			}
			if tt.password != "" && strings.Contains(body, `value="`+tt.password+`"`) {
				t.Errorf("password was flashed back into the form")
			}
			if !strings.Contains(body, `name="next" value="/issues"`) && !strings.Contains(body, `name="next" value="/w/default/issues"`) {
				t.Errorf("redirect-back does not carry a sanitized next input")
			}
		})
	}

	res = postLaravelRegister(t, client, srv.URL+"/register", token, url.Values{
		"name":     {"ALICE"},
		"password": {"password123"},
		"next":     {"/w/default/issues"},
	})
	body := followRegisterError(t, client, res)
	if !strings.Contains(body, "That name is already taken.") {
		t.Errorf("duplicate register error missing: %.200q", body)
	}
}

func TestLaravelLoginIssuesLegacySession(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	hash, err := auth.HashPassword("password")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if _, err := st.CreateUser(t.Context(), "alice", hash); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	res, err := client.Get(srv.URL + "/login?next=" + url.QueryEscape("/w/default/issues"))
	if err != nil {
		t.Fatalf("GET login: %v", err)
	}
	form := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET login status = %d, want 200", res.StatusCode)
	}
	if !strings.Contains(form, `autocomplete="current-password"`) || !strings.Contains(form, `autocomplete="username"`) {
		t.Errorf("login form does not preserve password-manager autocomplete contract")
	}
	token := csrfToken(t, form)

	res, err = client.PostForm(srv.URL+"/login", url.Values{
		"_token":   {token},
		"name":     {"alice"},
		"password": {"password"},
		"next":     {"/w/default/issues"},
	})
	if err != nil {
		t.Fatalf("POST login: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("POST login status = %d, want 303", res.StatusCode)
	}
	if got := res.Header.Get("Location"); got != "/w/default/issues" {
		t.Errorf("login redirect = %q, want /w/default/issues", got)
	}
	var sessionCookie *http.Cookie
	for _, cookie := range res.Cookies() {
		if cookie.Name == "session" {
			sessionCookie = cookie
		}
	}
	if sessionCookie == nil || sessionCookie.Value == "" || !sessionCookie.HttpOnly || sessionCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("session cookie = %#v, want plaintext legacy session cookie", sessionCookie)
	}

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/workspaces", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(sessionCookie)
	res, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET workspaces with session: %v", err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, "@alice") {
		t.Errorf("Laravel layout does not resolve the newly issued legacy session")
	}
}

func TestLaravelLoginValidationAndFailureUseRedirectBack(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	hash, err := auth.HashPassword("password")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if _, err := st.CreateUser(t.Context(), "alice", hash); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	res, err := client.Get(srv.URL + "/login")
	if err != nil {
		t.Fatalf("GET login: %v", err)
	}
	token := csrfToken(t, readBody(t, res))
	res, err = client.PostForm(srv.URL+"/login", url.Values{
		"_token":   {token},
		"name":     {"alice"},
		"password": {"wrong"},
		"next":     {"https://evil.example/"},
	})
	if err != nil {
		t.Fatalf("POST bad login: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("bad login status = %d, want redirect-back 302", res.StatusCode)
	}

	res, err = client.Get(res.Header.Get("Location"))
	if err != nil {
		t.Fatalf("GET redirect-back login: %v", err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, "Name or password is incorrect.") {
		t.Errorf("redirect-back login does not include credential error")
	}
	if !strings.Contains(body, `value="alice"`) {
		t.Errorf("redirect-back login does not preserve old name input")
	}
	if strings.Contains(body, `value="wrong"`) {
		t.Errorf("password input was flashed back into the form")
	}
	if !strings.Contains(body, `name="next" value="/issues"`) {
		t.Errorf("unsafe next value was not sanitized to /issues")
	}
}

func TestLaravelLogoutDeletesLegacySession(t *testing.T) {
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
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: "session", Value: token})
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET workspaces: %v", err)
	}
	body := readBody(t, res)
	csrf := csrfToken(t, body)

	req, err = http.NewRequest(http.MethodPost, srv.URL+"/logout", strings.NewReader(url.Values{"_token": {csrf}}.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "session", Value: token})
	res, err = client.Do(req)
	if err != nil {
		t.Fatalf("POST logout: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("logout status = %d, want 303", res.StatusCode)
	}
	if _, err := st.SessionUser(t.Context(), token, 30*24*time.Hour); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("SessionUser after logout error = %v, want ErrNotFound", err)
	}
	var expired bool
	for _, cookie := range res.Cookies() {
		if cookie.Name == "session" && cookie.MaxAge < 0 {
			expired = true
		}
	}
	if !expired {
		t.Errorf("logout response does not expire the legacy session cookie")
	}
}

func TestLaravelLogoutKeepsLegacyTokenlessSameOriginContract(t *testing.T) {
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

	post := func(headers map[string]string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/logout", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: "session", Value: token})
		for name, value := range headers {
			req.Header.Set(name, value)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("POST logout: %v", err)
		}
		_ = readBody(t, res)
		return res
	}

	res := post(nil)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("tokenless same-origin logout status = %d, want 303", res.StatusCode)
	}
	if _, err := st.SessionUser(t.Context(), token, 30*24*time.Hour); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("SessionUser after tokenless logout error = %v, want ErrNotFound", err)
	}

	token, err = st.CreateSession(t.Context(), userID, 30*24*time.Hour)
	if err != nil {
		t.Fatalf("CreateSession second: %v", err)
	}
	res = post(map[string]string{"Sec-Fetch-Site": "cross-site"})
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-site logout status = %d, want 403", res.StatusCode)
	}
	if _, err := st.SessionUser(t.Context(), token, 30*24*time.Hour); err != nil {
		t.Fatalf("cross-site logout deleted the session: %v", err)
	}
}

func TestIssueListLaravelFiltersPaginationAndLiveWiring(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	labelID, err := st.CreateLabel(t.Context(), 1, store.KindLabelIssue, store.LabelInput{Name: "migration", Color: "#123456"})
	if err != nil {
		t.Fatal(err)
	}
	var firstID int64
	for i := 0; i < 21; i++ {
		labels := []int64(nil)
		if i == 20 {
			labels = []int64{labelID}
		}
		id, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: fmt.Sprintf("filter-me issue-%02d", i), Body: "body", LabelIDs: labels}, 0)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			firstID = id
		}
	}
	for i := 0; i < 2; i++ {
		id, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: fmt.Sprintf("closed issue-%02d", i)}, 0)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SetIssueStatus(t.Context(), id, store.StatusClosed); err != nil {
			t.Fatal(err)
		}
	}

	res, err := client.Get(srv.URL + "/w/default/issues")
	if err != nil {
		t.Fatalf("GET issues: %v", err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("issues status = %d, want 200", res.StatusCode)
	}
	for _, want := range []string{
		"Showing 1–20 of 21 issues",
		"Page 1 of 2",
		`href="/w/default/issues?page=2"`,
		`href="/w/default/issues?status=closed"`,
		`data-live-issues`,
		`/w/default/issues/events`,
		`/w/default/issues/fragments/list`,
		`live-issues.js`,
		`search-highlight.js`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("issue list missing %q", want)
		}
	}
	if strings.Contains(body, "closed issue-00") {
		t.Errorf("default open list leaks closed issues")
	}
	if got := res.Header.Get("Speculation-Rules"); !strings.HasPrefix(got, `"/static/speculation-rules.json?v=`) {
		t.Errorf("Speculation-Rules = %q, want quoted static rules URL", got)
	}

	res, err = client.Get(srv.URL + "/w/default/issues?status=all&sort=oldest&page=2")
	if err != nil {
		t.Fatalf("GET page 2: %v", err)
	}
	body = readBody(t, res)
	if !strings.Contains(body, "Showing 21–23 of 23 issues") || !strings.Contains(body, "Page 2 of 2") {
		t.Errorf("all/oldest page 2 pagination mismatch:\n%s", body)
	}
	res, err = client.Get(srv.URL + "/w/default/issues?status=all&sort=oldest")
	if err != nil {
		t.Fatalf("GET oldest page 1: %v", err)
	}
	oldestFirst := readBody(t, res)
	if !strings.Contains(oldestFirst, fmt.Sprintf("/w/default/issues/%d", firstID)) {
		t.Errorf("oldest page 1 does not contain the first-created issue")
	}

	res, err = client.Get(srv.URL + fmt.Sprintf("/w/default/issues?status=all&label=%d", labelID))
	if err != nil {
		t.Fatalf("GET label filter: %v", err)
	}
	body = readBody(t, res)
	if !strings.Contains(body, "Showing 1–1 of 1 issues") || !strings.Contains(body, "filter-me issue-20") {
		t.Errorf("label filter mismatch:\n%s", body)
	}

	res, err = client.Get(srv.URL + "/w/default/issues?q=" + url.QueryEscape("is:closed"))
	if err != nil {
		t.Fatalf("GET query status filter: %v", err)
	}
	body = readBody(t, res)
	if !strings.Contains(body, "Showing 1–2 of 2 issues") || !strings.Contains(body, "closed issue-00") {
		t.Errorf("is:closed query filter mismatch:\n%s", body)
	}

	res, err = client.Get(srv.URL + "/w/default/issues?status=open&q=" + url.QueryEscape("is:closed"))
	if err != nil {
		t.Fatalf("GET explicit open tab with query status filter: %v", err)
	}
	body = readBody(t, res)
	if !strings.Contains(body, `data-live-fragment="/w/default/issues/fragments/list?q=is%3Aclosed&amp;status=open"`) {
		t.Errorf("explicit open live fragment URL does not preserve status=open")
	}
	res, err = client.Get(srv.URL + "/w/default/issues/fragments/list?status=open&q=" + url.QueryEscape("is:closed"))
	if err != nil {
		t.Fatalf("GET explicit open/query fragment: %v", err)
	}
	fragment := readBody(t, res)
	if strings.Contains(fragment, "closed issue-00") {
		t.Errorf("explicit open fragment leaks closed issues from is:closed query")
	}

	res, err = client.Get(srv.URL + "/w/default/issues?status=all&page=999")
	if err != nil {
		t.Fatalf("GET clamped page: %v", err)
	}
	body = readBody(t, res)
	if !strings.Contains(body, "Showing 21–23 of 23 issues") || !strings.Contains(body, "Page 2 of 2") {
		t.Errorf("page 999 was not clamped to the last page:\n%s", body)
	}

	res, err = client.Get(srv.URL + "/w/default/issues/fragments/list?status=closed")
	if err != nil {
		t.Fatalf("GET issue fragment: %v", err)
	}
	fragment = readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("fragment status = %d, want 200", res.StatusCode)
	}
	if !strings.Contains(fragment, `id="issue-list"`) || !strings.Contains(fragment, "closed issue-00") {
		t.Errorf("closed fragment mismatch: %.160q", fragment)
	}
	if strings.Contains(fragment, "<!DOCTYPE") || strings.Contains(fragment, "site-header") {
		t.Errorf("fragment should not include the page layout")
	}
}

func TestIssueDeleteUsesLaravelRoutes(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "delete me", Body: "body"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/w/default/issues/%d/delete", issueID)
	res, err := client.Get(srv.URL + path)
	if err != nil {
		t.Fatalf("GET delete confirm: %v", err)
	}
	form := readBody(t, res)
	if res.StatusCode != http.StatusOK || !strings.Contains(form, "Are you sure you want to delete") {
		t.Fatalf("delete confirm status/body = %d/%.160q", res.StatusCode, form)
	}
	token := csrfToken(t, form)

	res, err = client.PostForm(srv.URL+path, url.Values{"_token": {token}})
	if err != nil {
		t.Fatalf("POST delete: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("delete status = %d, want 303", res.StatusCode)
	}
	if got := res.Header.Get("Location"); got != "/w/default/issues" {
		t.Errorf("delete redirect = %q, want /w/default/issues", got)
	}
	if _, err := st.GetIssue(t.Context(), issueID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("GetIssue after delete error = %v, want ErrNotFound", err)
	}

	changes, err := st.ListChanges(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	var listDelete bool
	for _, change := range changes {
		if change.Topic == events.IssuesTopic && change.Kind == events.KindDelete && change.Target == issueID {
			listDelete = true
		}
	}
	if !listDelete {
		t.Errorf("delete did not record an issues-list invalidation hint: %+v", changes)
	}
}

func TestIssueEventsUsesLaravelEventStream(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SeedMasterData(t.Context()); err != nil {
		t.Fatal(err)
	}
	hub := events.NewHub()
	legacy := legacyweb.New(st)
	app, err := bootstrap.New(st, legacy, nil, hub)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	srv := httptest.NewServer(app)
	defer srv.Close()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/w/default/issues/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("events status/content-type = %d/%q", res.StatusCode, res.Header.Get("Content-Type"))
	}

	frames := make(chan string, 1)
	go func() {
		buf := make([]byte, 256)
		n, err := res.Body.Read(buf)
		if err != nil {
			frames <- err.Error()
			return
		}
		frames <- string(buf[:n])
	}()
	hub.Publish(events.Change{Topic: events.IssuesTopic, Kind: events.KindStatus, Target: 42})
	select {
	case frame := <-frames:
		for _, want := range []string{"event: status\n", `data: {"seq":1,"kind":"status","target":42,"parent":0}`, "id: 1\n"} {
			if !strings.Contains(frame, want) {
				t.Fatalf("frame missing %q: %q", want, frame)
			}
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for issue event")
	}
}

func TestDiscussionEventsOutliveServerWriteTimeout(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SeedMasterData(t.Context()); err != nil {
		t.Fatal(err)
	}
	hub := events.NewHub()
	legacy := legacyweb.New(st)
	app, err := bootstrap.New(st, legacy, nil, hub)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	srv := httptest.NewUnstartedServer(bootstrap.FrontController(app, legacy))
	srv.Config.WriteTimeout = 25 * time.Millisecond
	srv.Start()
	defer srv.Close()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/w/default/discussions/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	time.Sleep(3 * srv.Config.WriteTimeout)
	frames := make(chan string, 1)
	go func() {
		buf := make([]byte, 256)
		n, err := res.Body.Read(buf)
		if err != nil {
			frames <- err.Error()
			return
		}
		frames <- string(buf[:n])
	}()
	hub.Publish(events.Change{Topic: events.DiscussionsTopic, Kind: events.KindNew, Target: 100})

	select {
	case frame := <-frames:
		if !strings.Contains(frame, "event: new") {
			t.Fatalf("SSE frame after write timeout = %q, want new event", frame)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for SSE frame after write timeout")
	}
}

func postPartialForm(t *testing.T, client *http.Client, rawURL string, form url.Values) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, rawURL, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Partial", "1")
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST partial %s: %v", rawURL, err)
	}
	return res
}

func TestLabelCreatePartialPostUses422FormFragment(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/w/default/labels")
	if err != nil {
		t.Fatalf("GET labels: %v", err)
	}
	formHTML := readBody(t, res)
	if !strings.Contains(formHTML, `data-partial`) || !strings.Contains(formHTML, `partial-submit.js`) {
		t.Fatalf("label form is not wired for partial submit")
	}
	token := csrfToken(t, formHTML)

	res = postPartialForm(t, client, srv.URL+"/w/default/labels", url.Values{
		"_token": {token},
		"name":   {""},
		"color":  {"#ff0000"},
		"kind":   {"discussion"},
		"scope":  {"shared"},
	})
	body := readBody(t, res)
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid partial status = %d, want 422", res.StatusCode)
	}
	if !strings.HasPrefix(strings.TrimSpace(body), "<form") {
		t.Fatalf("422 partial response must start with the re-rendered form: %.160q", body)
	}
	if strings.Contains(body, "<!DOCTYPE") || strings.Contains(body, "site-header") {
		t.Errorf("422 partial response includes the page layout")
	}
	if !strings.Contains(body, "Name is required.") {
		t.Errorf("422 partial form does not include the validation error: %s", body)
	}
	if !strings.Contains(body, `value="#ff0000"`) || !strings.Contains(body, `value="discussion" selected`) || !strings.Contains(body, `value="shared" selected`) {
		t.Errorf("422 partial form does not preserve old input: %s", body)
	}
}

func TestLabelCreatePartialPostReturnsReplacementContent(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/w/default/labels")
	if err != nil {
		t.Fatalf("GET labels: %v", err)
	}
	token := csrfToken(t, readBody(t, res))
	res = postPartialForm(t, client, srv.URL+"/w/default/labels", url.Values{
		"_token": {token},
		"name":   {"partial-migration"},
		"color":  {"#123456"},
		"kind":   {"issue"},
		"scope":  {"workspace"},
	})
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("successful partial status = %d, want 200", res.StatusCode)
	}
	if !strings.HasPrefix(strings.TrimSpace(body), `<div id="labels-content">`) {
		t.Fatalf("success partial response must replace labels-content: %.160q", body)
	}
	if !strings.Contains(body, "partial-migration") || !strings.Contains(body, `<form method="post"`) {
		t.Errorf("success partial content missing new label or pristine form: %s", body)
	}
	if strings.Contains(body, `value="partial-migration"`) {
		t.Errorf("successful create form should be pristine, not old-input backed")
	}
	if strings.Contains(body, "<!DOCTYPE") || strings.Contains(body, "site-header") {
		t.Errorf("success partial response includes the page layout")
	}

	res = postPartialForm(t, client, srv.URL+"/w/default/labels", url.Values{
		"_token": {token},
		"name":   {"partial-migration"},
		"color":  {"#123456"},
		"kind":   {"issue"},
		"scope":  {"workspace"},
	})
	body = readBody(t, res)
	if res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, "A label with this name already exists in that scope.") {
		t.Fatalf("duplicate partial status/body = %d/%.200q, want 422 duplicate form", res.StatusCode, body)
	}
}

func TestDiscussionListLaravelFiltersPaginationAndLiveWiring(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	categories, err := st.ListDiscussionCategories(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var generalID, qaID int64
	for _, category := range categories {
		switch category.Slug {
		case "general":
			generalID = category.ID
		case "qa":
			qaID = category.ID
		}
	}
	labelID, err := st.CreateLabel(t.Context(), 1, store.KindLabelDiscussion, store.LabelInput{Name: "migration", Color: "#123456"})
	if err != nil {
		t.Fatal(err)
	}
	var firstID int64
	for i := 0; i < 21; i++ {
		labels := []int64(nil)
		if i == 20 {
			labels = []int64{labelID}
		}
		id, err := st.CreateDiscussion(t.Context(), 1, store.DiscussionInput{Title: fmt.Sprintf("filter-me discussion-%02d", i), Body: "body", CategoryID: generalID, LabelIDs: labels}, 0)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			firstID = id
		}
	}
	qaDiscussionID, err := st.CreateDiscussion(t.Context(), 1, store.DiscussionInput{Title: "question in qa", Body: "body", CategoryID: qaID}, 0)
	if err != nil {
		t.Fatal(err)
	}
	threadID, err := st.CreateDiscussionThread(t.Context(), qaDiscussionID, "the answer", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetThreadAnswer(t.Context(), qaDiscussionID, threadID, true); err != nil {
		t.Fatal(err)
	}

	res, err := client.Get(srv.URL + "/w/default/discussions")
	if err != nil {
		t.Fatalf("GET discussions: %v", err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("discussions status = %d, want 200", res.StatusCode)
	}
	for _, want := range []string{
		"Showing 1–20 of 22 discussions",
		"Page 1 of 2",
		`href="/w/default/discussions?page=2"`,
		`data-live-discussions`,
		`/w/default/discussions/events`,
		`/w/default/discussions/fragments/list`,
		`live-discussions.js`,
		`search-highlight.js`,
		`pagination-transition.js`,
		`nav-menu.js`,
		`@view-transition`,
		`href="/w/default/discussions/new">New discussion</a>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("discussion list missing %q", want)
		}
	}
	if got := res.Header.Get("Speculation-Rules"); !strings.HasPrefix(got, `"/static/speculation-rules.json?v=`) {
		t.Errorf("Speculation-Rules = %q, want quoted static rules URL", got)
	}

	res, err = client.Get(srv.URL + "/w/default/discussions?sort=oldest&page=2")
	if err != nil {
		t.Fatalf("GET page 2: %v", err)
	}
	body = readBody(t, res)
	if !strings.Contains(body, "Showing 21–22 of 22 discussions") || !strings.Contains(body, "Page 2 of 2") {
		t.Errorf("oldest page 2 pagination mismatch:\n%s", body)
	}
	res, err = client.Get(srv.URL + "/w/default/discussions?sort=oldest")
	if err != nil {
		t.Fatalf("GET oldest page 1: %v", err)
	}
	if !strings.Contains(readBody(t, res), fmt.Sprintf("/w/default/discussions/%d", firstID)) {
		t.Errorf("oldest page 1 does not contain the first-created discussion")
	}

	for path, want := range map[string]struct {
		count, text string
	}{
		"/w/default/discussions?category=qa":    {"Showing 1–1 of 1 discussions", "question in qa"},
		"/w/default/discussions?answered=yes":   {"Showing 1–1 of 1 discussions", "question in qa"},
		"/w/default/discussions?answered=no":    {"Showing 1–20 of 21 discussions", "filter-me discussion-20"},
		"/w/default/discussions?q=filter-me":    {"Showing 1–20 of 21 discussions", "filter-me discussion-20"},
		"/w/default/discussions?answered=bogus": {"Showing 1–20 of 22 discussions", "filter-me discussion-20"},
	} {
		res, err = client.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		body = readBody(t, res)
		if !strings.Contains(body, want.count) || !strings.Contains(body, want.text) {
			t.Errorf("%s mismatch:\n%s", path, body)
		}
	}

	res, err = client.Get(srv.URL + "/w/default/discussions?page=999")
	if err != nil {
		t.Fatalf("GET clamped page: %v", err)
	}
	body = readBody(t, res)
	if !strings.Contains(body, "Showing 21–22 of 22 discussions") || !strings.Contains(body, "Page 2 of 2") {
		t.Errorf("page 999 was not clamped to the last page:\n%s", body)
	}

	res, err = client.Get(srv.URL + "/w/default/discussions/fragments/list?answered=yes")
	if err != nil {
		t.Fatalf("GET discussion fragment: %v", err)
	}
	fragment := readBody(t, res)
	if !strings.Contains(fragment, `id="discussion-list"`) || !strings.Contains(fragment, "question in qa") || !strings.Contains(fragment, "badge-answered") {
		t.Errorf("answered fragment mismatch: %.160q", fragment)
	}
	if strings.Contains(fragment, "<!DOCTYPE") || strings.Contains(fragment, "site-header") {
		t.Errorf("fragment should not include the page layout")
	}
}

func TestDiscussionCreateUsesLaravelRoutes(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	categories, err := st.ListDiscussionCategories(t.Context())
	if err != nil || len(categories) == 0 {
		t.Fatalf("ListDiscussionCategories: %v len=%d", err, len(categories))
	}
	categoryID := categories[0].ID

	labelA, err := st.CreateLabel(t.Context(), 1, store.KindLabelDiscussion, store.LabelInput{Name: "migration-a", Color: "#123456"})
	if err != nil {
		t.Fatal(err)
	}
	labelB, err := st.CreateLabel(t.Context(), 1, store.KindLabelDiscussion, store.LabelInput{Name: "migration-b", Color: "#654321"})
	if err != nil {
		t.Fatal(err)
	}

	res, err := client.Get(srv.URL + "/w/default/discussions/new")
	if err != nil {
		t.Fatalf("GET new discussion: %v", err)
	}
	formHTML := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET new discussion status = %d, want 200", res.StatusCode)
	}
	for _, want := range []string{
		`action="/w/default/discussions"`,
		`page-form.js`,
		`name="label_id[]"`,
		`data-error="f-title-error"`,
		`href="/w/default/discussions/new">New discussion</a>`,
	} {
		if !strings.Contains(formHTML, want) {
			t.Errorf("new discussion form missing %q", want)
		}
	}
	token := csrfToken(t, formHTML)

	draftKey := "draft:anonymous:/w/default/discussions:f-body"
	res, err = client.PostForm(srv.URL+"/w/default/discussions", url.Values{
		"_token":      {token},
		"title":       {"  Laravel discussion  "},
		"body":        {"created **bold**"},
		"category_id": {strconv.FormatInt(categoryID, 10)},
		"label_id[]":  {strconv.FormatInt(labelA, 10), strconv.FormatInt(labelB, 10), "bogus"},
		"draft_key":   {draftKey},
	})
	if err != nil {
		t.Fatalf("POST discussion: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("create status = %d, want 303", res.StatusCode)
	}
	location := res.Header.Get("Location")
	if !strings.HasPrefix(location, "/w/default/discussions/") {
		t.Fatalf("create Location = %q, want discussion detail", location)
	}
	var cookie *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == "zatudan_draft_posted" {
			cookie = c
		}
	}
	if cookie == nil || cookie.Value != url.QueryEscape(draftKey) {
		t.Fatalf("draft cookie = %#v, want escaped %q", cookie, draftKey)
	}

	id, err := strconv.ParseInt(strings.TrimPrefix(location, "/w/default/discussions/"), 10, 64)
	if err != nil {
		t.Fatalf("parse created id from %q: %v", location, err)
	}
	created, err := st.GetDiscussion(t.Context(), id)
	if err != nil {
		t.Fatalf("GetDiscussion: %v", err)
	}
	if created.Title != "Laravel discussion" || created.Body != "created **bold**" || created.Category.ID != categoryID {
		t.Errorf("created discussion mismatch: %+v", created)
	}
	if len(created.Labels) != 2 {
		t.Errorf("created labels = %+v, want two valid labels", created.Labels)
	}
}

func TestDiscussionCreateValidationRedirectsBackWithOldInput(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/w/default/discussions/new")
	if err != nil {
		t.Fatalf("GET new discussion: %v", err)
	}
	token := csrfToken(t, readBody(t, res))
	res, err = client.PostForm(srv.URL+"/w/default/discussions", url.Values{
		"_token":      {token},
		"title":       {"   "},
		"body":        {"keep me"},
		"category_id": {""},
	})
	if err != nil {
		t.Fatalf("POST invalid discussion: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("invalid create status = %d, want redirect-back 302", res.StatusCode)
	}
	location := res.Header.Get("Location")
	if u, err := url.Parse(location); err != nil || u.Path != "/w/default/discussions/new" {
		t.Fatalf("redirect-back Location = %q, want form path", location)
	}
	for _, c := range res.Cookies() {
		if c.Name == "zatudan_draft_posted" {
			t.Fatalf("invalid create set draft cookie: %#v", c)
		}
	}

	res, err = client.Get(location)
	if err != nil {
		t.Fatalf("GET redirect-back: %v", err)
	}
	body := readBody(t, res)
	for _, want := range []string{
		"Title is required.",
		"Category is required.",
		`>keep me</textarea>`,
		`aria-invalid="true"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("validation re-render missing %q", want)
		}
	}
}

func TestDiscussionCreatePartialPostUses422FormFragment(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	labelID, err := st.CreateLabel(t.Context(), 1, store.KindLabelDiscussion, store.LabelInput{Name: "partial-discussion", Color: "#123456"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := client.Get(srv.URL + "/w/default/discussions/new")
	if err != nil {
		t.Fatalf("GET new discussion: %v", err)
	}
	formHTML := readBody(t, res)
	if !strings.Contains(formHTML, `data-partial`) || !strings.Contains(formHTML, `partial-submit.js`) {
		t.Fatalf("discussion form is not wired for partial submit")
	}
	token := csrfToken(t, formHTML)

	res = postPartialForm(t, client, srv.URL+"/w/default/discussions", url.Values{
		"_token":     {token},
		"title":      {""},
		"body":       {"keep the partial draft"},
		"label_id[]": {strconv.FormatInt(labelID, 10)},
	})
	body := readBody(t, res)
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid partial status = %d, want 422", res.StatusCode)
	}
	if !strings.HasPrefix(strings.TrimSpace(body), "<form") {
		t.Fatalf("422 partial response must start with the re-rendered form: %.160q", body)
	}
	if strings.Contains(body, "<!DOCTYPE") || strings.Contains(body, "site-header") {
		t.Errorf("422 partial response includes the page layout")
	}
	for _, want := range []string{
		"Title is required.",
		"Category is required.",
		`>keep the partial draft</textarea>`,
		fmt.Sprintf(`value="%d" checked`, labelID),
		`aria-invalid="true"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("422 partial form missing %q: %s", want, body)
		}
	}
}

func TestDiscussionCreatePartialPostReturnsRedirectFragment(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	categories, err := st.ListDiscussionCategories(t.Context())
	if err != nil || len(categories) == 0 {
		t.Fatalf("ListDiscussionCategories: %v len=%d", err, len(categories))
	}
	res, err := client.Get(srv.URL + "/w/default/discussions/new")
	if err != nil {
		t.Fatalf("GET new discussion: %v", err)
	}
	token := csrfToken(t, readBody(t, res))

	draftKey := "draft:anonymous:/w/default/discussions:f-body"
	res = postPartialForm(t, client, srv.URL+"/w/default/discussions", url.Values{
		"_token":      {token},
		"title":       {"partial created discussion"},
		"body":        {"created through a fragment"},
		"category_id": {strconv.FormatInt(categories[0].ID, 10)},
		"draft_key":   {draftKey},
	})
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("successful partial status = %d, want 200", res.StatusCode)
	}
	if !strings.HasPrefix(strings.TrimSpace(body), `<div id="discussion-form-content" data-partial-redirect="/w/default/discussions/`) {
		t.Fatalf("success partial response must be a redirect fragment: %.200q", body)
	}
	if strings.Contains(body, "<!DOCTYPE") || strings.Contains(body, "site-header") {
		t.Errorf("success partial response includes the page layout")
	}
	var cookie *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == "zatudan_draft_posted" {
			cookie = c
		}
	}
	if cookie == nil || cookie.Value != url.QueryEscape(draftKey) {
		t.Fatalf("draft cookie = %#v, want escaped %q", cookie, draftKey)
	}

	created, err := st.GetDiscussion(t.Context(), 1)
	if err != nil {
		t.Fatalf("GetDiscussion: %v", err)
	}
	if created.Title != "partial created discussion" || created.Body != "created through a fragment" {
		t.Errorf("created discussion mismatch: %+v", created)
	}
}

func TestIssueCreateUsesLaravelRoutesAndLegacyAuthorSession(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	userID, err := st.CreateUser(t.Context(), "alice", "hash")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	sessionToken, err := st.CreateSession(t.Context(), userID, 30*24*time.Hour)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	serverURL, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	client.Jar.SetCookies(serverURL, []*http.Cookie{{Name: "session", Value: sessionToken}})

	labelA, err := st.CreateLabel(t.Context(), 1, store.KindLabelIssue, store.LabelInput{Name: "create-issue-a", Color: "#123456"})
	if err != nil {
		t.Fatal(err)
	}
	labelB, err := st.CreateLabel(t.Context(), 1, store.KindLabelIssue, store.LabelInput{Name: "create-issue-b", Color: "#654321"})
	if err != nil {
		t.Fatal(err)
	}

	res, err := client.Get(srv.URL + "/w/default/issues/new")
	if err != nil {
		t.Fatalf("GET new issue: %v", err)
	}
	formHTML := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET new issue status = %d, want 200", res.StatusCode)
	}
	for _, want := range []string{
		`action="/w/default/issues"`,
		`page-form.js`,
		`partial-submit.js`,
		`name="label_id[]"`,
		`data-error="f-title-error"`,
		`href="/w/default/issues/new">New issue</a>`,
	} {
		if !strings.Contains(formHTML, want) {
			t.Errorf("new issue form missing %q", want)
		}
	}
	token := csrfToken(t, formHTML)

	draftKey := "draft:anonymous:/w/default/issues:f-body"
	res, err = client.PostForm(srv.URL+"/w/default/issues", url.Values{
		"_token":     {token},
		"title":      {"  Laravel issue  "},
		"body":       {"created **bold**"},
		"label_id[]": {strconv.FormatInt(labelA, 10), strconv.FormatInt(labelB, 10), "bogus"},
		"draft_key":  {draftKey},
	})
	if err != nil {
		t.Fatalf("POST issue: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("create status = %d, want 303", res.StatusCode)
	}
	location := res.Header.Get("Location")
	if !strings.HasPrefix(location, "/w/default/issues/") {
		t.Fatalf("create Location = %q, want issue detail", location)
	}
	var cookie *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == "zatudan_draft_posted" {
			cookie = c
		}
	}
	if cookie == nil || cookie.Value != url.QueryEscape(draftKey) {
		t.Fatalf("draft cookie = %#v, want escaped %q", cookie, draftKey)
	}

	id, err := strconv.ParseInt(strings.TrimPrefix(location, "/w/default/issues/"), 10, 64)
	if err != nil {
		t.Fatalf("parse created id from %q: %v", location, err)
	}
	created, err := st.GetIssue(t.Context(), id)
	if err != nil {
		t.Fatalf("GetIssue: %v", err)
	}
	if created.Title != "Laravel issue" || created.Body != "created **bold**" || created.Status != store.StatusOpen {
		t.Errorf("created issue mismatch: %+v", created)
	}
	if len(created.Labels) != 2 {
		t.Errorf("created labels = %+v, want two valid labels", created.Labels)
	}
	if created.Author == nil || created.Author.ID != userID || created.Author.Name != "alice" {
		t.Errorf("created author = %+v, want alice (%d)", created.Author, userID)
	}
}

func TestIssueCreateValidationRedirectsBackWithOldInput(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/w/default/issues/new")
	if err != nil {
		t.Fatalf("GET new issue: %v", err)
	}
	token := csrfToken(t, readBody(t, res))
	res, err = client.PostForm(srv.URL+"/w/default/issues", url.Values{
		"_token": {token},
		"title":  {"   "},
		"body":   {"keep me"},
	})
	if err != nil {
		t.Fatalf("POST invalid issue: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("invalid create status = %d, want redirect-back 302", res.StatusCode)
	}
	location := res.Header.Get("Location")
	if u, err := url.Parse(location); err != nil || u.Path != "/w/default/issues/new" {
		t.Fatalf("redirect-back Location = %q, want form path", location)
	}
	for _, c := range res.Cookies() {
		if c.Name == "zatudan_draft_posted" {
			t.Fatalf("invalid create set draft cookie: %#v", c)
		}
	}

	res, err = client.Get(location)
	if err != nil {
		t.Fatalf("GET redirect-back: %v", err)
	}
	body := readBody(t, res)
	for _, want := range []string{
		"Title is required.",
		`>keep me</textarea>`,
		`aria-invalid="true"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("validation re-render missing %q", want)
		}
	}
}

func TestIssueCreatePartialPostUses422FormAndRedirectFragment(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	labelID, err := st.CreateLabel(t.Context(), 1, store.KindLabelIssue, store.LabelInput{Name: "partial-create-issue", Color: "#123456"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := client.Get(srv.URL + "/w/default/issues/new")
	if err != nil {
		t.Fatalf("GET new issue: %v", err)
	}
	formHTML := readBody(t, res)
	if !strings.Contains(formHTML, `data-partial`) || !strings.Contains(formHTML, `partial-submit.js`) {
		t.Fatalf("issue form is not wired for partial submit")
	}
	token := csrfToken(t, formHTML)

	res = postPartialForm(t, client, srv.URL+"/w/default/issues", url.Values{
		"_token":     {token},
		"title":      {""},
		"body":       {"keep the partial issue draft"},
		"label_id[]": {strconv.FormatInt(labelID, 10)},
	})
	body := readBody(t, res)
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid partial status = %d, want 422", res.StatusCode)
	}
	if !strings.HasPrefix(strings.TrimSpace(body), "<form") {
		t.Fatalf("422 partial response must start with the re-rendered form: %.160q", body)
	}
	if strings.Contains(body, "<!DOCTYPE") || strings.Contains(body, "site-header") {
		t.Errorf("422 partial response includes the page layout")
	}
	for _, want := range []string{
		"Title is required.",
		`>keep the partial issue draft</textarea>`,
		fmt.Sprintf(`value="%d" checked`, labelID),
		`aria-invalid="true"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("422 partial form missing %q: %s", want, body)
		}
	}

	res, err = client.Get(srv.URL + "/w/default/issues/new")
	if err != nil {
		t.Fatalf("GET create after partial validation: %v", err)
	}
	body = readBody(t, res)
	if strings.Contains(body, "keep the partial issue draft") {
		t.Errorf("partial validation input leaked into the next full-page GET")
	}
	token = csrfToken(t, body)

	draftKey := "draft:anonymous:/w/default/issues:f-body"
	res = postPartialForm(t, client, srv.URL+"/w/default/issues", url.Values{
		"_token":    {token},
		"title":     {"partial created issue"},
		"body":      {"created through a fragment"},
		"draft_key": {draftKey},
	})
	body = readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("successful partial status = %d, want 200", res.StatusCode)
	}
	if !strings.HasPrefix(strings.TrimSpace(body), `<div id="issue-form-content" data-partial-redirect="/w/default/issues/`) {
		t.Fatalf("success partial response must be a redirect fragment: %.200q", body)
	}
	if strings.Contains(body, "<!DOCTYPE") || strings.Contains(body, "site-header") {
		t.Errorf("success partial response includes the page layout")
	}
	var cookie *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == "zatudan_draft_posted" {
			cookie = c
		}
	}
	if cookie == nil || cookie.Value != url.QueryEscape(draftKey) {
		t.Fatalf("draft cookie = %#v, want escaped %q", cookie, draftKey)
	}

	created, err := st.GetIssue(t.Context(), 1)
	if err != nil {
		t.Fatalf("GetIssue: %v", err)
	}
	if created.Title != "partial created issue" || created.Body != "created through a fragment" {
		t.Errorf("created issue mismatch: %+v", created)
	}
}

func TestIssueEditUsesLaravelRoutes(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	labelID, err := st.CreateLabel(t.Context(), 1, store.KindLabelIssue, store.LabelInput{Name: "edit-issue-label", Color: "#123456"})
	if err != nil {
		t.Fatal(err)
	}
	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "before issue edit", Body: "before **body**", LabelIDs: []int64{labelID}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/w/default/issues/%d/edit", issueID)
	res, err := client.Get(srv.URL + path)
	if err != nil {
		t.Fatalf("GET edit: %v", err)
	}
	formHTML := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET edit status = %d, want 200", res.StatusCode)
	}
	for _, want := range []string{
		`action="/w/default/issues/` + strconv.FormatInt(issueID, 10) + `/edit"`,
		`value="before issue edit"`,
		`before **body**`,
		`name="version" value="1"`,
		`name="label_id[]"`,
		`page-form.js`,
		`partial-submit.js`,
	} {
		if !strings.Contains(formHTML, want) {
			t.Errorf("edit form missing %q", want)
		}
	}
	token := csrfToken(t, formHTML)

	draftKey := "draft:anonymous:/w/default/issues/" + strconv.FormatInt(issueID, 10) + "/edit:f-body:version=1"
	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":    {token},
		"title":     {"after issue edit"},
		"body":      {"after **body**"},
		"version":   {"1"},
		"draft_key": {draftKey},
	})
	if err != nil {
		t.Fatalf("POST edit: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("edit status = %d, want 303", res.StatusCode)
	}
	if got, want := res.Header.Get("Location"), fmt.Sprintf("/w/default/issues/%d", issueID); got != want {
		t.Fatalf("edit redirect = %q, want %q", got, want)
	}
	var cookie *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == "zatudan_draft_posted" {
			cookie = c
		}
	}
	if cookie == nil || cookie.Value != url.QueryEscape(draftKey) {
		t.Fatalf("draft cookie = %#v, want escaped %q", cookie, draftKey)
	}
	updated, err := st.GetIssue(t.Context(), issueID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "after issue edit" || updated.Body != "after **body**" || updated.Version != 2 {
		t.Errorf("updated issue mismatch: %+v", updated)
	}
	if len(updated.Labels) != 0 {
		t.Errorf("unchecked labels should be replaced, got %+v", updated.Labels)
	}
}

func TestIssueEditValidationAndConflict(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "validation target", Body: "before"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/w/default/issues/%d/edit", issueID)
	res, err := client.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))

	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":  {token},
		"title":   {""},
		"body":    {"edited issue draft"},
		"version": {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("invalid edit status = %d, want redirect-back 302", res.StatusCode)
	}
	res, err = client.Get(res.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, "Title is required.") || !strings.Contains(body, `>edited issue draft</textarea>`) {
		t.Errorf("edit validation re-render missing error/old input")
	}

	if err := st.UpdateIssue(t.Context(), issueID, store.IssueInput{Title: "someone else", Body: "concurrent"}); err != nil {
		t.Fatal(err)
	}
	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":  {token},
		"title":   {"stale write"},
		"body":    {"stale"},
		"version": {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("stale edit status = %d, want 409", res.StatusCode)
	}
}

func TestIssueEditPartialPostUses422FormAndRedirectFragment(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	labelID, err := st.CreateLabel(t.Context(), 1, store.KindLabelIssue, store.LabelInput{Name: "partial-issue", Color: "#123456"})
	if err != nil {
		t.Fatal(err)
	}
	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "partial target", Body: "before"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/w/default/issues/%d/edit", issueID)
	res, err := client.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))

	res = postPartialForm(t, client, srv.URL+path, url.Values{
		"_token":     {token},
		"title":      {""},
		"body":       {"keep the issue draft"},
		"label_id[]": {strconv.FormatInt(labelID, 10)},
		"version":    {"1"},
	})
	body := readBody(t, res)
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid partial status = %d, want 422", res.StatusCode)
	}
	if !strings.HasPrefix(strings.TrimSpace(body), "<form") {
		t.Fatalf("422 partial response must start with the re-rendered form: %.160q", body)
	}
	for _, want := range []string{
		"Title is required.",
		`>keep the issue draft</textarea>`,
		fmt.Sprintf(`value="%d" checked`, labelID),
		`aria-invalid="true"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("422 partial form missing %q", want)
		}
	}

	res, err = client.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, res)
	if strings.Contains(body, "keep the issue draft") {
		t.Errorf("partial old input leaked into the next full-page GET")
	}

	draftKey := "draft:anonymous:/w/default/issues/" + strconv.FormatInt(issueID, 10) + "/edit:f-body:version=1"
	res = postPartialForm(t, client, srv.URL+path, url.Values{
		"_token":    {token},
		"title":     {"partial issue edit"},
		"body":      {"edited through a fragment"},
		"version":   {"1"},
		"draft_key": {draftKey},
	})
	body = readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("successful partial status = %d, want 200", res.StatusCode)
	}
	if !strings.HasPrefix(strings.TrimSpace(body), `<div id="issue-form-content" data-partial-redirect="/w/default/issues/`) {
		t.Fatalf("success partial response must be a redirect fragment: %.200q", body)
	}
	var cookie *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == "zatudan_draft_posted" {
			cookie = c
		}
	}
	if cookie == nil || cookie.Value != url.QueryEscape(draftKey) {
		t.Fatalf("draft cookie = %#v, want escaped %q", cookie, draftKey)
	}
	updated, err := st.GetIssue(t.Context(), issueID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "partial issue edit" || updated.Body != "edited through a fragment" {
		t.Errorf("updated issue mismatch: %+v", updated)
	}
}

func TestDiscussionEditUsesLaravelRoutes(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	categories, err := st.ListDiscussionCategories(t.Context())
	if err != nil || len(categories) < 2 {
		t.Fatalf("ListDiscussionCategories: %v len=%d", err, len(categories))
	}
	labelID, err := st.CreateLabel(t.Context(), 1, store.KindLabelDiscussion, store.LabelInput{Name: "edit-label", Color: "#123456"})
	if err != nil {
		t.Fatal(err)
	}
	discussionID, err := st.CreateDiscussion(t.Context(), 1, store.DiscussionInput{Title: "before edit", Body: "before **body**", CategoryID: categories[0].ID, LabelIDs: []int64{labelID}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/w/default/discussions/%d/edit", discussionID)
	res, err := client.Get(srv.URL + path)
	if err != nil {
		t.Fatalf("GET edit: %v", err)
	}
	formHTML := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET edit status = %d, want 200", res.StatusCode)
	}
	for _, want := range []string{
		`action="/w/default/discussions/` + strconv.FormatInt(discussionID, 10) + `/edit"`,
		`value="before edit"`,
		`before **body**`,
		`name="version" value="1"`,
		`name="label_id[]"`,
		`page-form.js`,
		`partial-submit.js`,
	} {
		if !strings.Contains(formHTML, want) {
			t.Errorf("edit form missing %q", want)
		}
	}
	token := csrfToken(t, formHTML)

	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":      {token},
		"title":       {"after edit"},
		"body":        {"after **body**"},
		"category_id": {strconv.FormatInt(categories[1].ID, 10)},
		"version":     {"1"},
		"draft_key":   {"draft:anonymous:/w/default/discussions/" + strconv.FormatInt(discussionID, 10) + "/edit:f-body"},
	})
	if err != nil {
		t.Fatalf("POST edit: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("edit status = %d, want 303", res.StatusCode)
	}
	if got, want := res.Header.Get("Location"), fmt.Sprintf("/w/default/discussions/%d", discussionID); got != want {
		t.Fatalf("edit redirect = %q, want %q", got, want)
	}
	updated, err := st.GetDiscussion(t.Context(), discussionID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "after edit" || updated.Body != "after **body**" || updated.Category.ID != categories[1].ID || updated.Version != 2 {
		t.Errorf("updated discussion mismatch: %+v", updated)
	}
	if len(updated.Labels) != 0 {
		t.Errorf("unchecked labels should be replaced, got %+v", updated.Labels)
	}
}

func TestDiscussionEditValidationAndConflict(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	categories, err := st.ListDiscussionCategories(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	discussionID, err := st.CreateDiscussion(t.Context(), 1, store.DiscussionInput{Title: "validation target", Body: "before", CategoryID: categories[0].ID}, 0)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/w/default/discussions/%d/edit", discussionID)
	res, err := client.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))

	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":      {token},
		"title":       {""},
		"body":        {"edited draft"},
		"category_id": {strconv.FormatInt(categories[0].ID, 10)},
		"version":     {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("invalid edit status = %d, want redirect-back 302", res.StatusCode)
	}
	res, err = client.Get(res.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, "Title is required.") || !strings.Contains(body, `>edited draft</textarea>`) {
		t.Errorf("edit validation re-render missing error/old input")
	}

	if err := st.UpdateDiscussion(t.Context(), discussionID, store.DiscussionInput{Title: "someone else", Body: "concurrent", CategoryID: categories[0].ID}); err != nil {
		t.Fatal(err)
	}
	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":      {token},
		"title":       {"stale write"},
		"body":        {"stale"},
		"category_id": {strconv.FormatInt(categories[0].ID, 10)},
		"version":     {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("stale edit status = %d, want 409", res.StatusCode)
	}
}

func TestDiscussionDeleteUsesLaravelRoutes(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	categories, err := st.ListDiscussionCategories(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	discussionID, err := st.CreateDiscussion(t.Context(), 1, store.DiscussionInput{Title: "delete me", Body: "body", CategoryID: categories[0].ID}, 0)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/w/default/discussions/%d/delete", discussionID)
	res, err := client.Get(srv.URL + path)
	if err != nil {
		t.Fatalf("GET delete confirm: %v", err)
	}
	form := readBody(t, res)
	if res.StatusCode != http.StatusOK || !strings.Contains(form, "Are you sure you want to delete") {
		t.Fatalf("delete confirm status/body = %d/%.160q", res.StatusCode, form)
	}
	token := csrfToken(t, form)

	res, err = client.PostForm(srv.URL+path, url.Values{"_token": {token}})
	if err != nil {
		t.Fatalf("POST delete: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("delete status = %d, want 303", res.StatusCode)
	}
	if got := res.Header.Get("Location"); got != "/w/default/discussions" {
		t.Errorf("delete redirect = %q, want /w/default/discussions", got)
	}
	if _, err := st.GetDiscussion(t.Context(), discussionID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("GetDiscussion after delete error = %v, want ErrNotFound", err)
	}
}

func TestDiscussionEventsUsesLaravelEventStream(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SeedMasterData(t.Context()); err != nil {
		t.Fatal(err)
	}
	hub := events.NewHub()
	legacy := legacyweb.New(st)
	app, err := bootstrap.New(st, legacy, nil, hub)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	srv := httptest.NewServer(app)
	defer srv.Close()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/w/default/discussions/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("events status/content-type = %d/%q", res.StatusCode, res.Header.Get("Content-Type"))
	}

	frames := make(chan string, 1)
	go func() {
		buf := make([]byte, 256)
		n, err := res.Body.Read(buf)
		if err != nil {
			frames <- err.Error()
			return
		}
		frames <- string(buf[:n])
	}()
	hub.Publish(events.Change{Topic: events.DiscussionsTopic, Kind: events.KindEdit, Target: 99})

	select {
	case frame := <-frames:
		if !strings.Contains(frame, "event: edit") {
			t.Fatalf("SSE frame = %q, want edit hint on discussions", frame)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for SSE frame")
	}
}

func TestIssueDetailUsesLaravelRouteAndRendersSharedContract(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	linkedID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "linked target", Body: "target"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{
		Title: "detail **title**",
		Body:  "body with **bold** and #" + strconv.FormatInt(linkedID, 10),
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	commentID, err := st.CreateComment(t.Context(), issueID, "existing **comment**", 0)
	if err != nil {
		t.Fatal(err)
	}

	res, err := client.Get(srv.URL + fmt.Sprintf("/w/default/issues/%d", issueID))
	if err != nil {
		t.Fatalf("GET issue detail: %v", err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET issue detail status = %d, want 200", res.StatusCode)
	}
	for _, want := range []string{
		`page-detail.js`,
		`<article class="card issue-detail" id="issue-article">`,
		`<span class="badge badge-open">Open</span>`,
		`body with <strong>bold</strong>`,
		fmt.Sprintf(`href="/w/default/issues/%d"`, linkedID),
		`data-live-kind="issue"`,
		fmt.Sprintf(`data-live-events="/w/default/issues/%d/events"`, issueID),
		fmt.Sprintf(`action="/w/default/issues/%d/comments"`, issueID),
		fmt.Sprintf(`id="comment-%d"`, commentID),
		`existing <strong>comment</strong>`,
		`name="_token"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("issue detail missing %q", want)
		}
	}
	if !strings.Contains(body, `href="/w/default/issues/`+strconv.FormatInt(issueID, 10)+`/markdown"`) &&
		!strings.Contains(body, `data-url="/w/default/issues/`+strconv.FormatInt(issueID, 10)+`/markdown"`) {
		t.Errorf("issue detail does not expose the legacy markdown endpoint")
	}

	var sawLaravelSession bool
	for _, cookie := range res.Cookies() {
		if cookie.Name == "zatudan_laravel_session" {
			sawLaravelSession = true
		}
	}
	if !sawLaravelSession {
		t.Errorf("Laravel detail response did not establish its session")
	}

	res, err = client.Get(srv.URL + fmt.Sprintf("/w/default/issues/%d", issueID+999))
	if err != nil {
		t.Fatalf("GET missing issue detail: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("missing issue status = %d, want 404", res.StatusCode)
	}
}

func TestIssueStatusUsesLaravelRouteWithCSRFAndPartialArticle(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "toggle me", Body: "status **body**"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	detailPath := fmt.Sprintf("/w/default/issues/%d", issueID)
	res, err := client.Get(srv.URL + detailPath)
	if err != nil {
		t.Fatalf("GET detail: %v", err)
	}
	token := csrfToken(t, readBody(t, res))

	res, err = client.PostForm(srv.URL+detailPath+"/status", url.Values{"status": {"closed"}})
	if err != nil {
		t.Fatalf("POST status without CSRF: %v", err)
	}
	_ = readBody(t, res)
	assertCSRFMismatch(t, res)

	res, err = client.PostForm(srv.URL+detailPath+"/status", url.Values{
		"_token": {token},
		"status": {"closed"},
	})
	if err != nil {
		t.Fatalf("POST status: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("status POST status = %d, want 303", res.StatusCode)
	}
	if got := res.Header.Get("Location"); got != detailPath {
		t.Fatalf("status redirect = %q, want %q", got, detailPath)
	}
	issue, err := st.GetIssue(t.Context(), issueID)
	if err != nil {
		t.Fatal(err)
	}
	if issue.Status != store.StatusClosed {
		t.Fatalf("issue status = %q, want closed", issue.Status)
	}

	res = postPartialForm(t, client, srv.URL+detailPath+"/status", url.Values{
		"_token": {token},
		"status": {"open"},
	})
	fragment := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("partial status = %d, want 200", res.StatusCode)
	}
	if !strings.HasPrefix(strings.TrimSpace(fragment), `<article class="card issue-detail" id="issue-article">`) {
		t.Fatalf("partial status response is not the article fragment: %.160q", fragment)
	}
	if strings.Contains(fragment, "<!DOCTYPE") || strings.Contains(fragment, "site-header") {
		t.Errorf("partial status response includes the page layout")
	}
	for _, want := range []string{
		`<span class="badge badge-open">Open</span>`,
		`status <strong>body</strong>`,
		fmt.Sprintf(`action="/w/default/issues/%d/status"`, issueID),
		`name="_token"`,
		`id="delete-dialog"`,
	} {
		if !strings.Contains(fragment, want) {
			t.Errorf("partial article fragment missing %q", want)
		}
	}
	issue, err = st.GetIssue(t.Context(), issueID)
	if err != nil {
		t.Fatal(err)
	}
	if issue.Status != store.StatusOpen {
		t.Fatalf("issue status after partial = %q, want open", issue.Status)
	}

	res, err = client.PostForm(srv.URL+detailPath+"/status", url.Values{
		"_token": {token},
		"status": {"bogus"},
	})
	if err != nil {
		t.Fatalf("POST invalid status: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid status status = %d, want 400", res.StatusCode)
	}
}

func TestIssueCommentCreateUsesLaravelRouteAndLegacyAuthorSession(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	userID, err := st.CreateUser(t.Context(), "commenter", "hash")
	if err != nil {
		t.Fatal(err)
	}
	sessionToken, err := st.CreateSession(t.Context(), userID, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	serverURL, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	client.Jar.SetCookies(serverURL, []*http.Cookie{{Name: "session", Value: sessionToken}})

	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "comment target", Body: "body"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	detailPath := fmt.Sprintf("/w/default/issues/%d", issueID)
	res, err := client.Get(srv.URL + detailPath)
	if err != nil {
		t.Fatalf("GET detail: %v", err)
	}
	formHTML := readBody(t, res)
	if !strings.Contains(formHTML, "Posting as") {
		t.Errorf("detail comment form does not show the legacy session author")
	}
	token := csrfToken(t, formHTML)

	before, err := st.LatestChangeSeq(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	res, err = client.PostForm(srv.URL+detailPath+"/comments", url.Values{
		"_token": {token},
		"body":   {"  first **comment**  "},
	})
	if err != nil {
		t.Fatalf("POST comment: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("comment POST status = %d, want 303", res.StatusCode)
	}
	location := res.Header.Get("Location")
	if !strings.HasPrefix(location, detailPath+"#comment-") {
		t.Fatalf("comment redirect = %q, want detail anchor", location)
	}

	comments, err := st.ListComments(t.Context(), issueID)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 1 {
		t.Fatalf("comments len = %d, want 1", len(comments))
	}
	comment := comments[0]
	if comment.Body != "first **comment**" {
		t.Errorf("comment body = %q, want trimmed body", comment.Body)
	}
	if comment.Author == nil || comment.Author.ID != userID || comment.Author.Name != "commenter" {
		t.Errorf("comment author = %+v, want legacy session user", comment.Author)
	}

	changes, err := st.ListChanges(t.Context(), before)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].Topic != events.IssueTopic(issueID) || changes[0].Kind != events.KindComment || changes[0].Target != comment.ID {
		t.Errorf("changes = %+v, want one issue comment hint", changes)
	}

	res, err = client.PostForm(srv.URL+detailPath+"/comments", url.Values{"body": {"csrfless"}})
	if err != nil {
		t.Fatalf("POST comment without CSRF: %v", err)
	}
	_ = readBody(t, res)
	assertCSRFMismatch(t, res)
}

func TestIssueCommentPartialPostUsesAppendAndValidationFragments(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "partial comment target", Body: "body"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	detailPath := fmt.Sprintf("/w/default/issues/%d", issueID)
	res, err := client.Get(srv.URL + detailPath)
	if err != nil {
		t.Fatalf("GET detail: %v", err)
	}
	token := csrfToken(t, readBody(t, res))

	tooLong := strings.Repeat("x", store.MaxBodyRunes+1)
	res = postPartialForm(t, client, srv.URL+detailPath+"/comments", url.Values{
		"_token": {token},
		"body":   {tooLong},
	})
	body := readBody(t, res)
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid partial status = %d, want 422", res.StatusCode)
	}
	if !strings.HasPrefix(strings.TrimSpace(body), `<form method="post"`) {
		t.Fatalf("422 partial response must start with the comment form: %.160q", body)
	}
	if strings.Contains(body, "<!DOCTYPE") || strings.Contains(body, "site-header") {
		t.Errorf("422 partial response includes the page layout")
	}
	for _, want := range []string{
		"Body must be",
		`aria-invalid="true"`,
		strings.Repeat("x", 80),
	} {
		if !strings.Contains(body, want) {
			t.Errorf("422 partial form missing %q", want)
		}
	}

	res, err = client.Get(srv.URL + detailPath)
	if err != nil {
		t.Fatalf("GET detail after partial validation: %v", err)
	}
	body = readBody(t, res)
	if strings.Contains(body, strings.Repeat("x", 80)) {
		t.Errorf("partial validation input leaked into the next full-page GET")
	}

	res = postPartialForm(t, client, srv.URL+detailPath+"/comments", url.Values{
		"_token": {token},
		"body":   {"partial **comment**"},
	})
	fragment := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("successful partial status = %d, want 200", res.StatusCode)
	}
	if !strings.HasPrefix(strings.TrimSpace(fragment), `<p class="issue-meta" id="issue-meta" data-swap>`) {
		t.Fatalf("partial append does not start with the issue meta swap node: %.160q", fragment)
	}
	if strings.Contains(fragment, "<!DOCTYPE") || strings.Contains(fragment, "site-header") {
		t.Errorf("partial append response includes the page layout")
	}
	for _, want := range []string{
		`<li class="card comment" id="comment-`,
		`partial <strong>comment</strong>`,
		fmt.Sprintf(`data-url="/w/default/issues/%d#comment-`, issueID),
	} {
		if !strings.Contains(fragment, want) {
			t.Errorf("partial append fragment missing %q", want)
		}
	}

	comments, err := st.ListComments(t.Context(), issueID)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 1 || comments[0].Body != "partial **comment**" || comments[0].Author != nil {
		t.Errorf("comments = %+v, want one anonymous partial comment", comments)
	}
}

func TestIssueDetailFragmentsUseLaravelRenderers(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "fragment target", Body: "fragment **body**"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	commentA, err := st.CreateComment(t.Context(), issueID, "comment A", 0)
	if err != nil {
		t.Fatal(err)
	}
	commentB, err := st.CreateComment(t.Context(), issueID, "comment B", 0)
	if err != nil {
		t.Fatal(err)
	}
	detailPath := fmt.Sprintf("/w/default/issues/%d", issueID)

	res, err := client.Get(srv.URL + detailPath + "/fragments/article")
	if err != nil {
		t.Fatalf("GET article fragment: %v", err)
	}
	article := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("article fragment status = %d, want 200", res.StatusCode)
	}
	if !strings.HasPrefix(strings.TrimSpace(article), `<article class="card issue-detail" id="issue-article">`) {
		t.Fatalf("article fragment has unexpected shape: %.160q", article)
	}
	for _, want := range []string{`name="_token"`, `fragment <strong>body</strong>`, `id="delete-dialog"`} {
		if !strings.Contains(article, want) {
			t.Errorf("article fragment missing %q", want)
		}
	}
	if strings.Contains(article, "<!DOCTYPE") || strings.Contains(article, "site-header") {
		t.Errorf("article fragment includes the page layout")
	}

	res, err = client.Get(srv.URL + detailPath + "/fragments/comments?ids=" + strconv.FormatInt(commentB, 10))
	if err != nil {
		t.Fatalf("GET comments fragment: %v", err)
	}
	comments := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("comments fragment status = %d, want 200", res.StatusCode)
	}
	if !strings.HasPrefix(strings.TrimSpace(comments), `<p class="issue-meta" id="issue-meta" data-swap>`) {
		t.Fatalf("comments fragment does not start with meta swap node: %.160q", comments)
	}
	if strings.Contains(comments, fmt.Sprintf(`id="comment-%d"`, commentA)) {
		t.Errorf("comments fragment included unrequested comment %d", commentA)
	}
	if !strings.Contains(comments, fmt.Sprintf(`id="comment-%d"`, commentB)) || !strings.Contains(comments, "comment B") {
		t.Errorf("comments fragment missing requested comment %d", commentB)
	}

	res, err = client.Get(srv.URL + detailPath + "/fragments/comments?ids=bogus")
	if err != nil {
		t.Fatalf("GET invalid comments fragment: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid ids status = %d, want 400", res.StatusCode)
	}
}

func TestIssueCommentValidationRedirectsBackWithOldInput(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "comment validation target", Body: "body"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	detailPath := fmt.Sprintf("/w/default/issues/%d", issueID)
	res, err := client.Get(srv.URL + detailPath)
	if err != nil {
		t.Fatalf("GET detail: %v", err)
	}
	token := csrfToken(t, readBody(t, res))

	tooLong := strings.Repeat("x", store.MaxBodyRunes+1)
	res, err = client.PostForm(srv.URL+detailPath+"/comments", url.Values{
		"_token": {token},
		"body":   {tooLong},
	})
	if err != nil {
		t.Fatalf("POST invalid comment: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("invalid comment status = %d, want redirect-back 302", res.StatusCode)
	}
	location := res.Header.Get("Location")
	if u, err := url.Parse(location); err != nil || u.Path != detailPath {
		t.Fatalf("redirect-back Location = %q, want %s", location, detailPath)
	}

	backURL := location
	if strings.HasPrefix(backURL, "/") {
		backURL = srv.URL + backURL
	}
	res, err = client.Get(backURL)
	if err != nil {
		t.Fatalf("GET redirect-back: %v", err)
	}
	body := readBody(t, res)
	for _, want := range []string{
		"Body must be",
		`aria-invalid="true"`,
		strings.Repeat("x", 80),
	} {
		if !strings.Contains(body, want) {
			t.Errorf("validation re-render missing %q", want)
		}
	}
}

func TestIssueCommentEditUsesLaravelRouteWithValidationConflictAndDraftCleanup(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "comment edit target", Body: "body"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	commentID, err := st.CreateComment(t.Context(), issueID, "original **body**", 0)
	if err != nil {
		t.Fatal(err)
	}
	editPath := fmt.Sprintf("/w/default/issues/%d/comments/%d/edit", issueID, commentID)
	res, err := client.Get(srv.URL + editPath)
	if err != nil {
		t.Fatalf("GET comment edit: %v", err)
	}
	formHTML := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET comment edit status = %d, want 200", res.StatusCode)
	}
	for _, want := range []string{`name="_token"`, `name="version" value="1"`, "original **body**", `page-form.js`} {
		if !strings.Contains(formHTML, want) {
			t.Errorf("comment edit form missing %q", want)
		}
	}
	token := csrfToken(t, formHTML)

	tooLong := strings.Repeat("x", store.MaxBodyRunes+1)
	res, err = client.PostForm(srv.URL+editPath, url.Values{
		"_token":  {token},
		"version": {"1"},
		"body":    {tooLong},
	})
	if err != nil {
		t.Fatalf("POST invalid comment edit: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("invalid comment edit status = %d, want redirect-back 302", res.StatusCode)
	}
	backURL := res.Header.Get("Location")
	if strings.HasPrefix(backURL, "/") {
		backURL = srv.URL + backURL
	}
	res, err = client.Get(backURL)
	if err != nil {
		t.Fatalf("GET comment edit redirect-back: %v", err)
	}
	body := readBody(t, res)
	for _, want := range []string{"Body must be", `aria-invalid="true"`, strings.Repeat("x", 80)} {
		if !strings.Contains(body, want) {
			t.Errorf("comment edit validation re-render missing %q", want)
		}
	}

	draftKey := "draft:anonymous:/w/default/issues/1/comments/2/edit:comment-body:version=1"
	res, err = client.PostForm(srv.URL+editPath, url.Values{
		"_token":    {token},
		"version":   {"1"},
		"body":      {"  edited **body**  "},
		"draft_key": {draftKey},
	})
	if err != nil {
		t.Fatalf("POST comment edit: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("comment edit status = %d, want 303", res.StatusCode)
	}
	wantLocation := fmt.Sprintf("/w/default/issues/%d#comment-%d", issueID, commentID)
	if got := res.Header.Get("Location"); got != wantLocation {
		t.Errorf("comment edit redirect = %q, want %q", got, wantLocation)
	}
	var cleanup *http.Cookie
	for _, cookie := range res.Cookies() {
		if cookie.Name == "zatudan_draft_posted" {
			cleanup = cookie
		}
	}
	if cleanup == nil || cleanup.Value == "" {
		t.Errorf("comment edit did not return the draft cleanup cookie")
	}

	comment, err := st.GetComment(t.Context(), issueID, commentID)
	if err != nil {
		t.Fatal(err)
	}
	if comment.Body != "edited **body**" || !comment.Edited() || comment.Version != 2 {
		t.Errorf("comment after edit = %+v, want trimmed edited body at version 2", comment)
	}

	res, err = client.PostForm(srv.URL+editPath, url.Values{
		"_token":  {token},
		"version": {"1"},
		"body":    {"stale write"},
	})
	if err != nil {
		t.Fatalf("POST stale comment edit: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("stale comment edit status = %d, want 409", res.StatusCode)
	}
}

func TestIssueCommentDeleteUsesLaravelRouteAndRecordsRemoveHint(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "comment delete target", Body: "body"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	commentID, err := st.CreateComment(t.Context(), issueID, "delete this comment", 0)
	if err != nil {
		t.Fatal(err)
	}
	deletePath := fmt.Sprintf("/w/default/issues/%d/comments/%d/delete", issueID, commentID)
	res, err := client.Get(srv.URL + deletePath)
	if err != nil {
		t.Fatalf("GET comment delete: %v", err)
	}
	formHTML := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET comment delete status = %d, want 200", res.StatusCode)
	}
	for _, want := range []string{"delete this comment", `name="_token"`} {
		if !strings.Contains(formHTML, want) {
			t.Errorf("comment delete confirmation missing %q", want)
		}
	}
	token := csrfToken(t, formHTML)

	before, err := st.LatestChangeSeq(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	res, err = client.PostForm(srv.URL+deletePath, url.Values{"_token": {token}})
	if err != nil {
		t.Fatalf("POST comment delete: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("comment delete status = %d, want 303", res.StatusCode)
	}
	if got, want := res.Header.Get("Location"), fmt.Sprintf("/w/default/issues/%d", issueID); got != want {
		t.Errorf("comment delete redirect = %q, want %q", got, want)
	}
	if _, err := st.GetComment(t.Context(), issueID, commentID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("GetComment after delete error = %v, want ErrNotFound", err)
	}
	changes, err := st.ListChanges(t.Context(), before)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].Topic != events.IssueTopic(issueID) || changes[0].Kind != events.KindRemove || changes[0].Target != commentID {
		t.Errorf("changes = %+v, want one issue comment remove hint", changes)
	}
}

func TestIssueCommentHideUnhideUseLaravelCSRFAndPartialFragments(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "moderation target", Body: "body"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	commentID, err := st.CreateComment(t.Context(), issueID, "moderated **comment**", 0)
	if err != nil {
		t.Fatal(err)
	}
	detailPath := fmt.Sprintf("/w/default/issues/%d", issueID)
	res, err := client.Get(srv.URL + detailPath)
	if err != nil {
		t.Fatalf("GET detail: %v", err)
	}
	detail := readBody(t, res)
	token := csrfToken(t, detail)
	hidePath := fmt.Sprintf("%s/comments/%d/hide", detailPath, commentID)
	unhidePath := fmt.Sprintf("%s/comments/%d/unhide", detailPath, commentID)
	if !strings.Contains(detail, `action="`+hidePath+`"`) {
		t.Errorf("detail does not render the comment hide action with a CSRF-bearing form")
	}

	res = postPartialForm(t, client, srv.URL+hidePath, url.Values{
		"_token": {token},
		"reason": {store.HideReasonSpam},
	})
	fragment := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("partial hide status = %d, want 200", res.StatusCode)
	}
	if !strings.HasPrefix(strings.TrimSpace(fragment), `<li class="card comment comment-hidden" id="comment-`) {
		t.Fatalf("partial hide response is not the hidden comment fragment: %.160q", fragment)
	}
	for _, want := range []string{"marked as spam", `action="` + unhidePath + `"`, `name="_token"`} {
		if !strings.Contains(fragment, want) {
			t.Errorf("hidden comment fragment missing %q", want)
		}
	}
	comment, err := st.GetComment(t.Context(), issueID, commentID)
	if err != nil {
		t.Fatal(err)
	}
	if !comment.Hidden || comment.HiddenReason != store.HideReasonSpam {
		t.Errorf("comment moderation = %+v, want hidden spam", comment.Moderation)
	}

	res = postPartialForm(t, client, srv.URL+unhidePath, url.Values{"_token": {token}})
	fragment = readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("partial unhide status = %d, want 200", res.StatusCode)
	}
	if strings.Contains(fragment, "comment-hidden") || !strings.Contains(fragment, "moderated <strong>comment</strong>") || !strings.Contains(fragment, `action="`+hidePath+`"`) {
		t.Errorf("unhidden comment fragment has unexpected shape: %.200q", fragment)
	}

	res, err = client.PostForm(srv.URL+hidePath, url.Values{
		"_token": {token},
		"reason": {store.HideReasonOutdated},
	})
	if err != nil {
		t.Fatalf("POST full hide: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("full hide status = %d, want 303", res.StatusCode)
	}
	if got, want := res.Header.Get("Location"), fmt.Sprintf("%s#comment-%d", detailPath, commentID); got != want {
		t.Errorf("full hide redirect = %q, want %q", got, want)
	}

	res, err = client.PostForm(srv.URL+hidePath, url.Values{
		"_token": {token},
		"reason": {"bogus"},
	})
	if err != nil {
		t.Fatalf("POST invalid hide reason: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid hide reason status = %d, want 400", res.StatusCode)
	}
}

func TestIssueMarkdownAndDetailEventsUseLaravelRoutes(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SeedMasterData(t.Context()); err != nil {
		t.Fatal(err)
	}
	hub := events.NewHub()
	legacy := legacyweb.New(st)
	app, err := bootstrap.New(st, legacy, nil, hub)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	srv := httptest.NewServer(bootstrap.FrontController(app, legacy))
	defer srv.Close()

	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "markdown target", Body: "issue **body**"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateComment(t.Context(), issueID, "exported **comment**", 0); err != nil {
		t.Fatal(err)
	}
	res, err := srv.Client().Get(srv.URL + fmt.Sprintf("/w/default/issues/%d/markdown", issueID))
	if err != nil {
		t.Fatalf("GET markdown: %v", err)
	}
	markdown := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("markdown status = %d, want 200", res.StatusCode)
	}
	if got := res.Header.Get("Content-Type"); got != "text/markdown; charset=utf-8" {
		t.Errorf("markdown content type = %q", got)
	}
	if got := res.Header.Get("Content-Disposition"); !strings.Contains(got, "inline;") || !strings.Contains(got, fmt.Sprintf("issue-%d.md", issueID)) {
		t.Errorf("markdown disposition = %q", got)
	}
	for _, want := range []string{"# markdown target", "- **Workspace**: default", "issue **body**", "exported **comment**"} {
		if !strings.Contains(markdown, want) {
			t.Errorf("markdown export missing %q", want)
		}
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+fmt.Sprintf("/w/default/issues/%d/events", issueID), nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err = srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("detail events status/content-type = %d/%q", res.StatusCode, res.Header.Get("Content-Type"))
	}
	frames := make(chan string, 1)
	go func() {
		buf := make([]byte, 256)
		n, err := res.Body.Read(buf)
		if err != nil {
			frames <- err.Error()
			return
		}
		frames <- string(buf[:n])
	}()
	hub.Publish(events.Change{Topic: events.IssueTopic(issueID), Kind: events.KindComment, Target: 77})
	select {
	case frame := <-frames:
		for _, want := range []string{"event: comment\n", `"target":77`, "id: 1\n"} {
			if !strings.Contains(frame, want) {
				t.Fatalf("detail SSE frame missing %q: %q", want, frame)
			}
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for issue detail event")
	}
}

func getRedirectBack(t *testing.T, srvURL string, res *http.Response) string {
	t.Helper()
	location := res.Header.Get("Location")
	if location == "" {
		t.Fatal("redirect-back response has no Location")
	}
	if strings.HasPrefix(location, "/") {
		location = srvURL + location
	}
	return location
}

func TestStaleIssueEditValidationPreservesSubmittedVersion(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "stale validation target", Body: "before"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/w/default/issues/%d/edit", issueID)
	res, err := client.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))

	if err := st.UpdateIssue(t.Context(), issueID, store.IssueInput{Title: "concurrent title", Body: "concurrent body"}); err != nil {
		t.Fatal(err)
	}
	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":  {token},
		"title":   {""},
		"body":    {"stale draft body"},
		"version": {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("invalid stale edit status = %d, want redirect-back 302", res.StatusCode)
	}
	res, err = client.Get(getRedirectBack(t, srv.URL, res))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	for _, want := range []string{`name="version" value="1"`, `>stale draft body</textarea>`} {
		if !strings.Contains(body, want) {
			t.Errorf("stale validation re-render missing %q", want)
		}
	}
	if strings.Contains(body, `name="version" value="2"`) {
		t.Error("stale validation re-render replaced the submitted version with the current row version")
	}

	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":  {token},
		"title":   {"corrected title"},
		"body":    {"stale draft body"},
		"version": {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("corrected stale edit status = %d, want 409", res.StatusCode)
	}
	updated, err := st.GetIssue(t.Context(), issueID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "concurrent title" || updated.Body != "concurrent body" {
		t.Errorf("stale corrected edit overwrote concurrent update: %+v", updated)
	}

	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token": {token},
		"title":  {"missing version overwrite"},
		"body":   {"missing version body"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("missing-version edit status = %d, want 409", res.StatusCode)
	}
}

func TestStaleIssueEditPartialValidationPreservesSubmittedVersion(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "partial stale validation target", Body: "before"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/w/default/issues/%d/edit", issueID)
	res, err := client.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))

	if err := st.UpdateIssue(t.Context(), issueID, store.IssueInput{Title: "concurrent title", Body: "concurrent body"}); err != nil {
		t.Fatal(err)
	}
	res = postPartialForm(t, client, srv.URL+path, url.Values{
		"_token":  {token},
		"title":   {""},
		"body":    {"stale partial draft"},
		"version": {"1"},
	})
	body := readBody(t, res)
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid stale partial status = %d, want 422", res.StatusCode)
	}
	for _, want := range []string{`name="version" value="1"`, `>stale partial draft</textarea>`} {
		if !strings.Contains(body, want) {
			t.Errorf("stale partial form missing %q", want)
		}
	}
	if strings.Contains(body, `name="version" value="2"`) {
		t.Error("stale partial form replaced the submitted version with the current row version")
	}

	res = postPartialForm(t, client, srv.URL+path, url.Values{
		"_token":  {token},
		"title":   {"corrected partial title"},
		"body":    {"stale partial draft"},
		"version": {"1"},
	})
	_ = readBody(t, res)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("corrected stale partial status = %d, want 409", res.StatusCode)
	}
	updated, err := st.GetIssue(t.Context(), issueID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "concurrent title" || updated.Body != "concurrent body" {
		t.Errorf("stale corrected partial edit overwrote concurrent update: %+v", updated)
	}
}

func TestStaleDiscussionEditValidationPreservesSubmittedVersion(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	categories, err := st.ListDiscussionCategories(t.Context())
	if err != nil || len(categories) == 0 {
		t.Fatalf("ListDiscussionCategories: %v len=%d", err, len(categories))
	}
	discussionID, err := st.CreateDiscussion(t.Context(), 1, store.DiscussionInput{Title: "stale validation target", Body: "before", CategoryID: categories[0].ID}, 0)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/w/default/discussions/%d/edit", discussionID)
	res, err := client.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))

	if err := st.UpdateDiscussion(t.Context(), discussionID, store.DiscussionInput{Title: "concurrent title", Body: "concurrent body", CategoryID: categories[0].ID}); err != nil {
		t.Fatal(err)
	}
	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":      {token},
		"title":       {""},
		"body":        {"stale discussion draft"},
		"category_id": {strconv.FormatInt(categories[0].ID, 10)},
		"version":     {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("invalid stale discussion edit status = %d, want redirect-back 302", res.StatusCode)
	}
	res, err = client.Get(getRedirectBack(t, srv.URL, res))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	for _, want := range []string{`name="version" value="1"`, `>stale discussion draft</textarea>`} {
		if !strings.Contains(body, want) {
			t.Errorf("stale discussion validation re-render missing %q", want)
		}
	}

	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":      {token},
		"title":       {"corrected discussion title"},
		"body":        {"stale discussion draft"},
		"category_id": {strconv.FormatInt(categories[0].ID, 10)},
		"version":     {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("corrected stale discussion edit status = %d, want 409", res.StatusCode)
	}
	updated, err := st.GetDiscussion(t.Context(), discussionID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "concurrent title" || updated.Body != "concurrent body" {
		t.Errorf("stale corrected discussion edit overwrote concurrent update: %+v", updated)
	}
}

func TestStaleCommentEditValidationPreservesSubmittedVersion(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "comment stale target", Body: "body"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	commentID, err := st.CreateComment(t.Context(), issueID, "before", 0)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/w/default/issues/%d/comments/%d/edit", issueID, commentID)
	res, err := client.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))

	if err := st.UpdateCommentVersion(t.Context(), issueID, commentID, "concurrent body", 1); err != nil {
		t.Fatal(err)
	}
	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":  {token},
		"body":    {""},
		"version": {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("invalid stale comment edit status = %d, want redirect-back 302", res.StatusCode)
	}
	res, err = client.Get(getRedirectBack(t, srv.URL, res))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, `name="version" value="1"`) {
		t.Errorf("stale comment validation re-render does not preserve version 1")
	}

	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":  {token},
		"body":    {"corrected comment body"},
		"version": {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("corrected stale comment edit status = %d, want 409", res.StatusCode)
	}
	comment, err := st.GetComment(t.Context(), issueID, commentID)
	if err != nil {
		t.Fatal(err)
	}
	if comment.Body != "concurrent body" {
		t.Errorf("stale corrected comment edit overwrote concurrent update: %+v", comment)
	}
}

func TestStaleLabelEditValidationPreservesSubmittedVersion(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	labelID, err := st.CreateLabel(t.Context(), 1, store.KindLabelIssue, store.LabelInput{Name: "stale-label", Color: "#123456"})
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/w/default/labels/%d/edit", labelID)
	res, err := client.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))

	if err := st.UpdateLabel(t.Context(), labelID, store.LabelInput{Name: "concurrent-label", Color: "#654321"}); err != nil {
		t.Fatal(err)
	}
	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":  {token},
		"name":    {"stale-label"},
		"color":   {"red"},
		"kind":    {store.KindLabelIssue},
		"version": {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("invalid stale label edit status = %d, want redirect-back 302", res.StatusCode)
	}
	res, err = client.Get(getRedirectBack(t, srv.URL, res))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, `name="version" value="1"`) {
		t.Errorf("stale label validation re-render does not preserve version 1")
	}

	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":  {token},
		"name":    {"corrected-label"},
		"color":   {"#abcdef"},
		"kind":    {store.KindLabelIssue},
		"version": {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("corrected stale label edit status = %d, want 409", res.StatusCode)
	}
	label, err := st.GetLabel(t.Context(), labelID)
	if err != nil {
		t.Fatal(err)
	}
	if label.Name != "concurrent-label" || label.Color != "#654321" {
		t.Errorf("stale corrected label edit overwrote concurrent update: %+v", label)
	}
}
