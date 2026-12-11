package feature_test

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/database/factories"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/moderation"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
	"github.com/podhmo/go-classic-mpa-sample/tests"
)

func TestInertiaIssuePages(t *testing.T) {
	t.Setenv("ZATUDAN_FRONTEND", "inertia")
	client := tests.New(t, laraveltest.SeedOnce("demo"))

	client.Get("/w/default/issues").AssertOK().
		AssertInertia("Issues/Index").
		AssertProp("workspace.slug", "default").
		AssertProp("appUrls.home", "/").
		AssertProp("appUrls.login", "/login").
		AssertProp("urls.index", "/w/default/issues").
		AssertProp("pageMessages.IssuesFilterAria", uimessages.MessageText("en", "IssuesFilterAria"))

	client.Get("/w/default/issues/1").AssertOK().
		AssertInertia("Issues/Show").
		AssertProp("issue.id", 1).
		AssertProp("urls.events", "/w/default/issues/1/events").
		AssertProp("comments.0.urls.update", "/w/default/issues/1/comments/1/edit").
		AssertProp("comments.0.urls.destroy", "/w/default/issues/1/comments/1/delete").
		AssertProp("comments.0.urls.hide", "/w/default/issues/1/comments/1/hide").
		AssertProp("comments.0.urls.unhide", "/w/default/issues/1/comments/1/unhide").
		AssertProp("hideReasons.0.value", "spam").
		AssertProp("pageMessages.BtnDeleteIssue", "Delete issue")

	client.Get("/w/default/issues/new").AssertOK().
		AssertInertia("Issues/Form").
		AssertProp("workspace.slug", "default").
		AssertProp("urls.issueUrlTemplate", "/w/default/issues/__ID__").
		AssertProp("messages.JSPreview", "Preview")
}

func TestInertiaIssueListURLsPreserveFilters(t *testing.T) {
	t.Setenv("ZATUDAN_FRONTEND", "inertia")
	client := tests.New(t)
	label, err := model.Query[models.Label]().Where("name", "=", "Feature").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 21; i++ {
		if _, err := actions.CreateIssue(client.Context(), 1, actions.IssueInput{
			Title:    fmt.Sprintf("inertia-url-probe-%02d", i),
			Body:     "body",
			LabelIDs: []int64{label.ID},
		}, 0); err != nil {
			t.Fatal(err)
		}
	}

	assertPagerURL := func(props *webtest.JSON, path string, page string) {
		props.Where(path, func(raw string) bool {
			u, err := url.Parse(raw)
			if err != nil || u.Path != "/w/default/issues" {
				return false
			}
			query := u.Query()
			return query.Get("status") == "all" &&
				query.Get("label") == fmt.Sprint(label.ID) &&
				query.Get("sort") == "oldest" &&
				query.Get("q") == "inertia-url-probe" &&
				query.Get("page") == page
		})
	}

	client.Get(fmt.Sprintf("/w/default/issues?status=all&label=%d&sort=oldest&q=inertia-url-probe", label.ID)).AssertOK().
		AssertInertia("Issues/Index").
		AssertProp("filter.status", "all").
		AssertProp("filter.statusExplicit", true).
		AssertProp("filter.query", "inertia-url-probe").
		AssertProp("filter.sort", "oldest").
		AssertProp("filter.labelId", label.ID).
		AssertProp("pagination.total", 21).
		AssertProp("pagination.totalPages", 2).
		AssertInertiaMatches(func(props *webtest.JSON) {
			assertPagerURL(props, "pagination.nextUrl", "2")
			props.Etc()
		})

	client.Get(fmt.Sprintf("/w/default/issues?status=all&label=%d&sort=oldest&q=inertia-url-probe&page=2", label.ID)).AssertOK().
		AssertInertia("Issues/Index").
		AssertProp("pagination.page", 2).
		AssertProp("pagination.rangeStart", 21).
		AssertProp("pagination.rangeEnd", 21).
		AssertInertiaMatches(func(props *webtest.JSON) {
			assertPagerURL(props, "pagination.prevUrl", "")
			props.Etc()
		})
}

func TestInertiaIssueVersionConflictRedirectsBackWithError(t *testing.T) {
	t.Setenv("ZATUDAN_FRONTEND", "inertia")
	client := tests.New(t)
	issue, err := actions.CreateIssue(client.Context(), 1, actions.IssueInput{Title: "before", Body: "before"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	staleVersion := issue.Version
	if err := actions.UpdateIssue(client.Context(), issue.ID, actions.IssueInput{
		Title:           "concurrent",
		Body:            "concurrent body",
		ExpectedVersion: staleVersion,
	}); err != nil {
		t.Fatal(err)
	}

	editURL := fmt.Sprintf("/w/default/issues/%d/edit", issue.ID)
	staleForm := url.Values{
		"title":   {"stale title"},
		"body":    {"stale body"},
		"version": {fmt.Sprint(staleVersion)},
	}
	inertiaClient := client.WithHeader("X-Inertia", "true")
	inertiaClient.WithoutRedirects().Post(editURL, staleForm).
		AssertStatus(http.StatusFound).
		AssertHeader("Location", editURL)

	client.Get(editURL).AssertOK().
		AssertInertia("Issues/Form").
		AssertProp("errors.version", uimessages.MessageText("en", "JSVersionConflict")).
		AssertProp("input.title", "stale title").
		AssertProp("input.body", "stale body").
		AssertProp("input.expectedVersion", staleVersion)

	client.WithoutRedirects().Post(editURL, staleForm).AssertStatus(http.StatusConflict)
}

func TestInertiaCommentVersionConflictUsesFormErrorBag(t *testing.T) {
	t.Setenv("ZATUDAN_FRONTEND", "inertia")
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	issue := client.Create(factories.Issue.For("workspace", ws), func(issue *models.Issue) {
		issue.Title = "inertia comment conflict"
		issue.Body = "body"
	})
	comment, err := actions.CreateComment(client.Context(), issue.ID, "before", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := actions.UpdateComment(client.Context(), issue.ID, comment.ID, "concurrent body", comment.Version); err != nil {
		t.Fatal(err)
	}

	detailURL := fmt.Sprintf("/w/default/issues/%d", issue.ID)
	editURL := fmt.Sprintf("%s/comments/%d/edit", detailURL, comment.ID)
	bag := fmt.Sprintf("comment-edit-%d", comment.ID)
	inertiaClient := client.WithHeader("X-Inertia", "true")
	inertiaClient.WithoutRedirects().Post(editURL, url.Values{
		"_form":   {bag},
		"body":    {"stale body"},
		"version": {fmt.Sprint(comment.Version)},
	}).AssertStatus(http.StatusFound).AssertHeader("Location", detailURL)

	client.Get(detailURL).AssertOK().
		AssertInertia("Issues/Show").
		AssertProp("errors."+bag+".body", uimessages.MessageText("en", "JSVersionConflict"))
}

func TestInertiaCSRFMismatchRedirectsBackWithStatus(t *testing.T) {
	t.Setenv("ZATUDAN_FRONTEND", "inertia")
	client := tests.New(t)
	formURL := "/w/default/issues/new"
	inertiaClient := client.WithHeader("X-Inertia", "true").
		WithHeader("Sec-Fetch-Site", "cross-site").
		From(formURL)

	inertiaClient.WithoutRedirects().Post("/w/default/issues", url.Values{
		"title":      {"expired csrf"},
		"body":       {"body"},
		"label_id[]": {"1"},
	}).AssertStatus(http.StatusSeeOther).AssertHeader("Location", formURL)

	client.Get(formURL).AssertOK().
		AssertInertia("Issues/Form").
		AssertProp("status", uimessages.MessageText("en", "ErrPageExpired")).
		AssertProp("input.title", "expired csrf").
		AssertProp("input.body", "body").
		AssertProp("input.labelIds.0", float64(1))
}

func TestInertiaCSRFMismatchStatusIsLocalized(t *testing.T) {
	t.Setenv("ZATUDAN_FRONTEND", "inertia")
	client := tests.New(t).WithCookie("lang", "ja")
	formURL := "/w/default/issues/new"
	inertiaClient := client.WithHeader("X-Inertia", "true").
		WithHeader("Sec-Fetch-Site", "cross-site").
		From(formURL)

	inertiaClient.WithoutRedirects().Post("/w/default/issues", url.Values{
		"title": {"expired csrf"},
	}).AssertStatus(http.StatusSeeOther).AssertHeader("Location", formURL)

	client.Get(formURL).AssertOK().
		AssertInertia("Issues/Form").
		AssertProp("status", uimessages.MessageText("ja", "ErrPageExpired"))
}

func TestCSRFMismatchOutsideInertiaKeepsForbidden(t *testing.T) {
	t.Setenv("ZATUDAN_FRONTEND", "inertia")
	client := tests.New(t).WithHeader("Sec-Fetch-Site", "cross-site")

	client.Post("/w/default/issues", url.Values{
		"title": {"expired csrf"},
		"body":  {"body"},
	}).AssertStatus(http.StatusForbidden)
}

func TestInertiaCommentCreateCleansMarkdownDraft(t *testing.T) {
	t.Setenv("ZATUDAN_FRONTEND", "inertia")
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	issue := client.Create(factories.Issue.For("workspace", ws), func(issue *models.Issue) {
		issue.Title = "inertia markdown draft cleanup"
		issue.Body = "body"
	})

	detailURL := fmt.Sprintf("/w/default/issues/%d", issue.ID)
	commentsURL := fmt.Sprintf("%s/comments", detailURL)
	draftKey := fmt.Sprintf("draft:anonymous:%s:comment-body", commentsURL)
	client.WithoutRedirects().Post(commentsURL, url.Values{
		"body":      {"created **bold**"},
		"draft_key": {draftKey},
	}).AssertStatus(http.StatusSeeOther).AssertCookie("zatudan_draft_posted", draftKey)
}

func TestInertiaCommentCreateFlashesPoliteNotice(t *testing.T) {
	t.Setenv("ZATUDAN_FRONTEND", "inertia")
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	issue := client.Create(factories.Issue.For("workspace", ws), func(issue *models.Issue) {
		issue.Title = "inertia comment notice"
		issue.Body = "body"
	})

	detailURL := fmt.Sprintf("/w/default/issues/%d", issue.ID)
	inertiaClient := client.WithHeader("X-Inertia", "true")
	res := inertiaClient.WithoutRedirects().Post(detailURL+"/comments", url.Values{
		"body": {"created comment"},
	}).AssertStatus(http.StatusConflict).AssertHeaderPresent("X-Inertia-Redirect")

	redirect := res.Header.Get("X-Inertia-Redirect")
	if redirect == "" {
		redirect = res.Header.Get("Location")
	}
	location, err := url.Parse(redirect)
	if err != nil {
		t.Fatal(err)
	}
	var firstNoticeID string
	client.Get(location.Path).AssertOK().
		AssertInertia("Issues/Show").
		AssertProp("notice", uimessages.MessageText("en", "JSCommentPosted")).
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("noticeId", func(id string) bool {
				firstNoticeID = id
				return id != ""
			}).Etc()
		})

	res = inertiaClient.WithoutRedirects().Post(detailURL+"/comments", url.Values{
		"body": {"second comment"},
	}).AssertStatus(http.StatusConflict).AssertHeaderPresent("X-Inertia-Redirect")
	location, err = url.Parse(res.Header.Get("X-Inertia-Redirect"))
	if err != nil {
		t.Fatal(err)
	}
	var secondNoticeID string
	client.Get(location.Path).AssertOK().
		AssertInertia("Issues/Show").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("noticeId", func(id string) bool {
				secondNoticeID = id
				return id != ""
			}).Etc()
		})
	if firstNoticeID == secondNoticeID {
		t.Fatalf("notice ids should differ between posts, both were %q", firstNoticeID)
	}
}

func TestInertiaMutationSuccessFlashNotices(t *testing.T) {
	t.Setenv("ZATUDAN_FRONTEND", "inertia")
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	issue := client.Create(factories.Issue.For("workspace", ws), func(issue *models.Issue) {
		issue.Title = "inertia mutation notices"
		issue.Body = "body"
	})
	comment, err := actions.CreateComment(client.Context(), issue.ID, "moderated comment", 0)
	if err != nil {
		t.Fatal(err)
	}

	detailURL := fmt.Sprintf("/w/default/issues/%d", issue.ID)
	inertiaClient := client.WithHeader("X-Inertia", "true")
	follow := func(res *webtest.Response) *webtest.Response {
		t.Helper()
		redirect := res.Header.Get("X-Inertia-Redirect")
		if redirect == "" {
			redirect = res.Header.Get("Location")
		}
		location, err := url.Parse(redirect)
		if err != nil {
			t.Fatal(err)
		}
		return client.Get(location.Path).AssertOK().AssertInertia("Issues/Show")
	}
	assertNoticeID := func(res *webtest.Response) {
		t.Helper()
		res.AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("noticeId", func(id string) bool { return id != "" }).Etc()
		})
	}

	res := inertiaClient.WithoutRedirects().Post(detailURL+"/status", url.Values{"status": {models.IssueStatusClosed}}).
		AssertStatus(http.StatusSeeOther).AssertHeaderPresent("Location")
	pageRes := follow(res)
	pageRes.AssertProp("notice", uimessages.MessageText("en", "AnnounceIssueClosed"))
	assertNoticeID(pageRes)

	hideURL := fmt.Sprintf("%s/comments/%d/hide", detailURL, comment.ID)
	res = inertiaClient.WithoutRedirects().Post(hideURL, url.Values{"reason": {moderation.HideReasonSpam}}).
		AssertStatus(http.StatusConflict).AssertHeaderPresent("X-Inertia-Redirect")
	pageRes = follow(res)
	pageRes.AssertProp("notice", fmt.Sprintf(uimessages.MessageText("en", "AnnounceHidden"), uimessages.NounTitleFor("en", "comment")))
	assertNoticeID(pageRes)

	unhideURL := fmt.Sprintf("%s/comments/%d/unhide", detailURL, comment.ID)
	res = inertiaClient.WithoutRedirects().Post(unhideURL, url.Values{}).
		AssertStatus(http.StatusConflict).AssertHeaderPresent("X-Inertia-Redirect")
	pageRes = follow(res)
	pageRes.AssertProp("notice", fmt.Sprintf(uimessages.MessageText("en", "AnnounceRestored"), uimessages.NounTitleFor("en", "comment")))
	assertNoticeID(pageRes)
}

func TestInertiaAuthPages(t *testing.T) {
	t.Setenv("ZATUDAN_FRONTEND", "inertia")
	client := tests.New(t)
	next := "/w/default/issues"
	encodedNext := "%2Fw%2Fdefault%2Fissues"

	client.Get("/login?next="+next).AssertOK().
		AssertInertia("Auth/Login").
		AssertProp("next", next).
		AssertProp("urls.action", "/login?next="+encodedNext).
		AssertProp("urls.switch", "/register?next="+encodedNext).
		AssertProp("pageMessages.AuthLogin", "Log in")

	client.Get("/register?next="+next).AssertOK().
		AssertInertia("Auth/Register").
		AssertProp("next", next).
		AssertProp("urls.action", "/register?next="+encodedNext).
		AssertProp("urls.switch", "/login?next="+encodedNext).
		AssertProp("pageMessages.AuthRegisterHeading", "Create an account")
}

func TestInertiaAuthValidationUsesSharedErrorProps(t *testing.T) {
	t.Setenv("ZATUDAN_FRONTEND", "inertia")
	client := tests.New(t)
	next := "/w/default/issues"
	if _, err := actions.CreateUser(client.Context(), "taken-user", "hash"); err != nil {
		t.Fatal(err)
	}

	inertiaClient := client.WithHeader("X-Inertia", "true")
	inertiaClient.WithoutRedirects().Post("/register", url.Values{
		"name":     {"taken-user"},
		"password": {"password123"},
		"next":     {next},
	}).AssertStatus(http.StatusFound)
	client.Get("/register?next="+next).AssertOK().
		AssertInertia("Auth/Register").
		AssertProp("errors.name", uimessages.MessageText("en", "AuthNameTaken")).
		AssertProp("input.name", "taken-user")

	inertiaClient.WithoutRedirects().Post("/login", url.Values{
		"name":     {"missing-user"},
		"password": {"wrong-password"},
		"next":     {next},
	}).AssertStatus(http.StatusFound)
	client.Get("/login?next="+next).AssertOK().
		AssertInertia("Auth/Login").
		AssertProp("errors.name", uimessages.MessageText("en", "AuthLoginFailed")).
		AssertProp("input.name", "missing-user")
}

func TestInertiaWorkspacePages(t *testing.T) {
	t.Setenv("ZATUDAN_FRONTEND", "inertia")
	client := tests.New(t)

	client.Get("/workspaces").AssertOK().
		AssertInertia("Workspaces/Index").
		AssertProp("workspace.slug", "default").
		AssertProp("workspaces.0.slug", "default").
		AssertProp("workspaces.0.urls.delete", "/w/default/delete").
		AssertProp("urls.events", "/workspaces/events")

	client.Get("/workspaces/new").AssertOK().
		AssertInertia("Workspaces/Create").
		AssertProp("urls.action", "/workspaces").
		AssertProp("urls.index", "/workspaces").
		AssertProp("pageMessages.NewWorkspace", "New workspace")

	client.Get("/w/default/delete").AssertOK().
		AssertInertia("Workspaces/Delete").
		AssertProp("workspace.slug", "default").
		AssertProp("urls.destroy", "/w/default/delete").
		AssertProp("deleteDescriptionHTML", "This deletes the workspace <strong>w/default</strong> and everything in it — 0 issues and 0 discussions. This cannot be undone.")
}

func TestInertiaWorkspaceValidationAndLastDeleteUseSharedErrors(t *testing.T) {
	t.Setenv("ZATUDAN_FRONTEND", "inertia")
	client := tests.New(t)
	inertiaClient := client.WithHeader("X-Inertia", "true")

	inertiaClient.WithoutRedirects().Post("/workspaces", url.Values{
		"slug": {"default"},
	}).AssertStatus(http.StatusFound)
	client.Get("/workspaces/new").AssertOK().
		AssertInertia("Workspaces/Create").
		AssertProp("errors.slug", uimessages.MessageText("en", "ErrSlugTaken")).
		AssertProp("input.slug", "default").
		AssertProp("input.name", "").
		AssertProp("input.description", "")

	inertiaClient.WithoutRedirects().Post("/w/default/delete", url.Values{}).
		AssertStatus(http.StatusSeeOther).
		AssertHeader("Location", "/w/default/delete")
	client.Get("/w/default/delete").AssertOK().
		AssertInertia("Workspaces/Delete").
		AssertProp("errors.workspace", uimessages.MessageText("en", "DeleteLastWorkspace"))
}

func TestInertiaWorkspaceDestroyRedirectsToIndex(t *testing.T) {
	t.Setenv("ZATUDAN_FRONTEND", "inertia")
	client := tests.New(t)
	if _, err := actions.CreateWorkspace(client.Context(), actions.WorkspaceInput{Slug: "disposable-inertia"}); err != nil {
		t.Fatal(err)
	}

	client.WithHeader("X-Inertia", "true").WithoutRedirects().Post("/w/disposable-inertia/delete", url.Values{}).
		AssertStatus(http.StatusSeeOther).
		AssertHeader("Location", "/workspaces")
}

func TestInertiaBuildAssetRouteUsesGzip(t *testing.T) {
	t.Setenv("ZATUDAN_FRONTEND", "inertia")
	t.Chdir("../..")
	if err := os.MkdirAll(filepath.Join("public", "build", "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	name := "gzip-route-test.js"
	filename := filepath.Join("public", "build", "assets", name)
	if err := os.WriteFile(filename, []byte(strings.Repeat("console.log('gzip route test');\n", 80)), 0o644); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(filename)

	client := tests.New(t)
	client.WithHeader("Accept-Encoding", "gzip").Get("/build/assets/"+name).AssertOK().
		AssertHeader("Content-Encoding", "gzip").
		AssertHeader("Cache-Control", "public, max-age=31536000, immutable").
		AssertHeader("Vary", "Accept-Encoding")
}

func TestInertiaPartialReloadReturnsOnlyRequestedProps(t *testing.T) {
	t.Setenv("ZATUDAN_FRONTEND", "inertia")
	client := tests.New(t, laraveltest.SeedOnce("demo"))

	index := client.Get("/w/default/issues").AssertOK().AssertInertia("Issues/Index")
	index.ReloadOnly("issues").AssertOK().
		AssertInertia("Issues/Index").
		AssertProp("issues.0.id", 6).
		AssertPropMissing("workspace").
		AssertPropMissing("labels").
		AssertPropMissing("filter").
		AssertPropMissing("pagination").
		AssertPropMissing("urls")

	detail := client.Get("/w/default/issues/1").AssertOK().AssertInertia("Issues/Show")
	detail.ReloadOnly("comments").AssertOK().
		AssertInertia("Issues/Show").
		AssertProp("comments.0.id", 1).
		AssertPropMissing("workspace").
		AssertPropMissing("issue").
		AssertPropMissing("hideReasons").
		AssertPropMissing("urls")
}

func TestInertiaMiddlewareDoesNotWrapClassicFragmentsOrMarkdown(t *testing.T) {
	t.Setenv("ZATUDAN_FRONTEND", "inertia")
	client := tests.New(t, laraveltest.SeedOnce("demo")).WithHeader("X-Inertia", "true")

	client.Get("/w/default/issues/fragments/list").AssertOK().
		AssertSee(`id="issue-list"`).
		AssertDontSee(`data-page=`)
	client.Get("/w/default/issues/1/markdown").AssertOK().
		AssertDontSee(`data-page=`)
	client.Get("/workspaces/fragments/list").AssertOK().
		AssertSee(`id="workspace-list"`).
		AssertDontSee(`data-page=`)
}
