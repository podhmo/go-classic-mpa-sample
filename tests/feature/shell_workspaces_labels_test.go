package feature_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/bootstrap"
	"github.com/podhmo/go-classic-mpa-sample/internal/auth"
	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/resources"
)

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
	created, err := st.WorkspaceRefBySlug(t.Context(), "laraveltest")
	if err != nil {
		t.Fatalf("created workspace lookup: %v", err)
	}
	changes, err := st.ListChanges(t.Context(), 0)
	if err != nil {
		t.Fatalf("ListChanges: %v", err)
	}
	if len(changes) != 1 || changes[0].Topic != events.WorkspacesTopic || changes[0].Kind != events.KindNew || changes[0].Target != created.ID {
		t.Errorf("workspace creation changes = %#v, want one workspaces/new hint for %d", changes, created.ID)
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

func TestWorkspaceListUsesModelRelationshipCounts(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()

	workspace, err := st.WorkspaceRefBySlug(t.Context(), "default")
	if err != nil {
		t.Fatalf("WorkspaceRefBySlug: %v", err)
	}
	if _, err := st.CreateIssue(t.Context(), workspace.ID, store.IssueInput{Title: "counted issue", Body: "body"}, 0); err != nil {
		t.Fatalf("CreateIssue: %v", err)
	}
	categoryID := discussionCategoryID(t, st, store.CategoryFormatOpen)
	if _, err := st.CreateDiscussion(t.Context(), workspace.ID, store.DiscussionInput{Title: "counted discussion", Body: "body", CategoryID: categoryID}, 0); err != nil {
		t.Fatalf("CreateDiscussion: %v", err)
	}

	res, err := experimentClient(t).Get(srv.URL + "/workspaces")
	if err != nil {
		t.Fatalf("GET workspaces: %v", err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, "1 issues") || !strings.Contains(body, "1 discussions") {
		t.Errorf("workspace list does not include model relationship counts: %s", body)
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

func TestWorkspaceLayoutShowsAuthenticatedUser(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	hash, err := auth.HashBcryptPassword("password")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if _, err := st.CreateUser(t.Context(), "alice", hash); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	loginLaravel(t, client, srv.URL, "alice", "password")

	res, err := client.Get(srv.URL + "/workspaces")
	if err != nil {
		t.Fatalf("GET workspaces: %v", err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, "@alice") {
		t.Errorf("workspace layout does not show the authenticated user")
	}
	if !strings.Contains(body, `action="/logout"`) {
		t.Errorf("workspace layout does not link the logout action")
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

func TestWorkspaceDestroyDeletesThroughModelActionAndRecordsChange(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	createdID, err := st.CreateWorkspace(t.Context(), store.WorkspaceInput{Slug: "disposable"})
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	before, err := st.LatestChangeSeq(t.Context())
	if err != nil {
		t.Fatalf("LatestChangeSeq: %v", err)
	}

	res, err := client.Get(srv.URL + "/w/disposable/delete")
	if err != nil {
		t.Fatalf("GET delete: %v", err)
	}
	token := csrfToken(t, readBody(t, res))
	res, err = client.PostForm(srv.URL+"/w/disposable/delete", url.Values{"_token": {token}})
	if err != nil {
		t.Fatalf("POST delete: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("delete status = %d, want 303", res.StatusCode)
	}
	if _, err := st.WorkspaceRefBySlug(t.Context(), "disposable"); err == nil {
		t.Error("deleted workspace still exists")
	}

	changes, err := st.ListChanges(t.Context(), before)
	if err != nil {
		t.Fatalf("ListChanges: %v", err)
	}
	if len(changes) != 1 || changes[0].Topic != events.WorkspacesTopic || changes[0].Kind != events.KindDelete || changes[0].Target != createdID {
		t.Errorf("workspace deletion changes = %#v, want one workspaces/delete hint for %d", changes, createdID)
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

func TestProductionAPIKeepsFrozenJSONErrorsAndTrailingSlashNotFound(t *testing.T) {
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

	req, err = http.NewRequest(http.MethodGet, srv.URL+"/api/v1/workspaces", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Authorization", "Bearer test-token")
	res, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET API workspaces: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Errorf("API workspaces status = %d, want 200", res.StatusCode)
	}

	req, err = http.NewRequest(http.MethodGet, srv.URL+"/api/v1/workspaces/", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Authorization", "Bearer test-token")
	res, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET trailing slash API: %v", err)
	}
	body = readBody(t, res)
	if res.StatusCode != http.StatusNotFound || !strings.Contains(body, "Not found.") {
		t.Errorf("trailing slash API status/body = %d/%.120q, want frozen JSON 404", res.StatusCode, body)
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

func TestProductionStaticAssetsUseResourcesHandler(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()

	res, err := srv.Client().Get(srv.URL + resources.StaticURL("app.css"))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("versioned app.css status = %d, want 200", res.StatusCode)
	}
	if got := res.Header.Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Errorf("Cache-Control = %q, want immutable", got)
	}
	if got := res.Header.Get("Content-Security-Policy"); !strings.Contains(got, "default-src 'none'") {
		t.Errorf("static asset missing CSP: %q", got)
	}
	if !strings.Contains(body, "--bg-light") {
		t.Errorf("app.css body missing expected custom property")
	}

	res, err = srv.Client().Get(srv.URL + "/static/app.css?v=stale")
	if err != nil {
		t.Fatal(err)
	}
	readBody(t, res)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("stale app.css status = %d, want 404", res.StatusCode)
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
	legacy := legacyweb.New(st)
	app, err := bootstrap.NewComparison(legacy, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	hub := applicationHub(t, app)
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
	created, err := st.LabelByName(t.Context(), 1, store.KindLabelDiscussion, "duplicate-check")
	if err != nil {
		t.Fatalf("created label lookup: %v", err)
	}
	if created.Version != 1 {
		t.Fatalf("created label version = %d, want database default 1", created.Version)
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

func TestLabelCreateRestoresArchivedLabelThroughModelAction(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	labelID, err := st.CreateLabel(t.Context(), 1, store.KindLabelIssue, store.LabelInput{Name: "restore-me", Color: "#111111"})
	if err != nil {
		t.Fatalf("CreateLabel: %v", err)
	}
	if err := st.ArchiveLabel(t.Context(), labelID, true); err != nil {
		t.Fatalf("ArchiveLabel: %v", err)
	}

	res, err := client.Get(srv.URL + "/w/default/labels")
	if err != nil {
		t.Fatalf("GET labels: %v", err)
	}
	token := csrfToken(t, readBody(t, res))
	res, err = client.PostForm(srv.URL+"/w/default/labels", url.Values{
		"_token": {token},
		"name":   {"restore-me"},
		"color":  {"#222222"},
		"kind":   {store.KindLabelIssue},
		"scope":  {"workspace"},
	})
	if err != nil {
		t.Fatalf("POST labels: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("restore create status = %d, want 303", res.StatusCode)
	}

	restored, err := st.GetLabel(t.Context(), labelID)
	if err != nil {
		t.Fatalf("GetLabel: %v", err)
	}
	if restored.Archived || restored.Color != "#222222" || restored.Version != 2 {
		t.Errorf("restored label = %+v, want active color #222222 version 2", restored)
	}
}

func TestLabelUpdateRejectsStaleVersionThroughModelAction(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	labelID, err := st.CreateLabel(t.Context(), 1, store.KindLabelIssue, store.LabelInput{Name: "optimistic", Color: "#111111"})
	if err != nil {
		t.Fatalf("CreateLabel: %v", err)
	}
	res, err := client.Get(fmt.Sprintf("%s/w/default/labels/%d/edit", srv.URL, labelID))
	if err != nil {
		t.Fatalf("GET edit: %v", err)
	}
	token := csrfToken(t, readBody(t, res))
	if err := st.UpdateLabel(t.Context(), labelID, store.LabelInput{Name: "optimistic", Color: "#333333"}); err != nil {
		t.Fatalf("concurrent UpdateLabel: %v", err)
	}

	res, err = client.PostForm(fmt.Sprintf("%s/w/default/labels/%d/edit", srv.URL, labelID), url.Values{
		"_token":  {token},
		"name":    {"stale-write"},
		"color":   {"#222222"},
		"kind":    {store.KindLabelIssue},
		"version": {"1"},
	})
	if err != nil {
		t.Fatalf("POST edit: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("stale update status = %d, want 409", res.StatusCode)
	}
	current, err := st.GetLabel(t.Context(), labelID)
	if err != nil {
		t.Fatalf("GetLabel: %v", err)
	}
	if current.Name != "optimistic" || current.Color != "#333333" || current.Version != 2 {
		t.Errorf("label after stale update = %+v, want concurrent write preserved", current)
	}
}
