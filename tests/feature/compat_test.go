package feature_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

func TestLegacyCompatibilityCollectionRedirects(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/issues?status=closed")
	if err != nil {
		t.Fatalf("GET /issues: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("GET /issues status = %d, want 302", res.StatusCode)
	}
	if got, want := res.Header.Get("Location"), "/w/default/issues?status=closed"; got != want {
		t.Errorf("GET /issues Location = %q, want %q", got, want)
	}
	if cookie := res.Header.Get("Set-Cookie"); strings.Contains(cookie, "zatudan_laravel_session") {
		t.Errorf("compat redirect unexpectedly starts a Laravel session: %q", cookie)
	}

	req, err := http.NewRequest(http.MethodHead, srv.URL+"/discussions?answered=yes", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err = client.Do(req)
	if err != nil {
		t.Fatalf("HEAD /discussions: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("HEAD /discussions status = %d, want 302", res.StatusCode)
	}
	if got, want := res.Header.Get("Location"), "/w/default/discussions?answered=yes"; got != want {
		t.Errorf("HEAD /discussions Location = %q, want %q", got, want)
	}
}

func TestLegacyCompatibilityPostRedirectKeepsMethodWithoutParsingBody(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	req, err := http.NewRequest(http.MethodPost, srv.URL+"/issues", strings.NewReader(`{"title"`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST /issues: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusTemporaryRedirect {
		t.Fatalf("POST /issues status = %d, want 307", res.StatusCode)
	}
	if got, want := res.Header.Get("Location"), "/w/default/issues"; got != want {
		t.Errorf("POST /issues Location = %q, want %q", got, want)
	}
}

func TestLegacyCompatibilityLangPostPersistsLocaleBeforeForwarding(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	res, err := client.PostForm(srv.URL+"/issues?lang=ja", url.Values{"title": {"language switch"}})
	if err != nil {
		t.Fatalf("POST /issues?lang=ja: %v", err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("POST /issues?lang=ja status = %d, want 303", res.StatusCode)
	}
	if got, want := res.Header.Get("Location"), "/issues"; got != want {
		t.Errorf("lang POST Location = %q, want %q", got, want)
	}
	var langCookie *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == "lang" {
			langCookie = c
		}
	}
	if langCookie == nil || langCookie.Value != "ja" {
		t.Fatalf("lang cookie = %+v, want ja", langCookie)
	}

	res, err = client.Get(srv.URL + "/issues")
	if err != nil {
		t.Fatalf("GET /issues after lang switch: %v", err)
	}
	res.Body.Close()
	if got, want := res.Header.Get("Location"), "/w/default/issues"; got != want {
		t.Errorf("forwarded Location = %q, want %q", got, want)
	}
}

func TestLegacyCompatibilityResourceRedirectsToRealWorkspace(t *testing.T) {
	srv, database := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	ctx := database.DB.Context(t.Context())
	workspace, err := actions.CreateWorkspace(ctx, actions.WorkspaceInput{Slug: "team", Name: "Team"})
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	issue, err := actions.CreateIssue(ctx, workspace.ID, actions.IssueInput{Title: "team issue", Body: "body"}, 0)
	if err != nil {
		t.Fatalf("CreateIssue: %v", err)
	}
	categoryID := discussionCategoryID(t, ctx, models.DiscussionFormatOpen)
	discussion, err := actions.CreateDiscussion(ctx, workspace.ID, actions.DiscussionInput{Title: "team discussion", Body: "body", CategoryID: categoryID}, 0)
	if err != nil {
		t.Fatalf("CreateDiscussion: %v", err)
	}
	issueID, discussionID := issue.ID, discussion.ID

	for _, tc := range []struct {
		path string
		want string
	}{
		{fmt.Sprintf("/issues/%d/edit?x=1", issueID), fmt.Sprintf("/w/team/issues/%d/edit?x=1", issueID)},
		{fmt.Sprintf("/discussions/%d/threads?x=1", discussionID), fmt.Sprintf("/w/team/discussions/%d/threads?x=1", discussionID)},
		{"/issues/new", "/w/default/issues/new"},
	} {
		res, err := client.Get(srv.URL + tc.path)
		if err != nil {
			t.Fatalf("GET %s: %v", tc.path, err)
		}
		_ = readBody(t, res)
		if res.StatusCode != http.StatusFound {
			t.Errorf("GET %s status = %d, want 302", tc.path, res.StatusCode)
		}
		if got := res.Header.Get("Location"); got != tc.want {
			t.Errorf("GET %s Location = %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestLegacyCompatibilityInvalidResourceIsLegacyNotFound(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	res, err := client.Get(srv.URL + "/issues/abc")
	if err != nil {
		t.Fatalf("GET /issues/abc: %v", err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /issues/abc status = %d, want 404", res.StatusCode)
	}
	if !strings.Contains(body, "404") {
		t.Error("invalid compat resource should delegate to the styled legacy 404")
	}
}

func TestLegacyCompatibilityRejectsCrossSitePosts(t *testing.T) {
	srv, _ := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	req, err := http.NewRequest(http.MethodPost, srv.URL+"/issues", strings.NewReader("title=x"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST /issues: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-site POST /issues status = %d, want 403", res.StatusCode)
	}
}
