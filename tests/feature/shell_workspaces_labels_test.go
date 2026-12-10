package feature_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/bootstrap"
	"github.com/podhmo/go-classic-mpa-sample/database/factories"
	"github.com/podhmo/go-classic-mpa-sample/liveupdates"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/resources"
	"github.com/podhmo/go-classic-mpa-sample/support/fallback"
	"github.com/podhmo/go-classic-mpa-sample/support/inputlimits"
	"github.com/podhmo/go-classic-mpa-sample/tests"
)

func TestWorkspaceStoreUsesLaravelRouteAndRecordsChange(t *testing.T) {
	client := tests.New(t)

	client.Get("/workspaces/new").AssertOK().
		AssertHeader("X-Frame-Options", "DENY")
	before, err := actions.LatestChangeSeq(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.WithoutRedirects().Post("/workspaces", url.Values{
		"slug":        {"laraveltest"},
		"name":        {"Laravel Test"},
		"description": {"created through the Laravel slice"},
	}).AssertStatus(http.StatusSeeOther).
		AssertRedirect("/w/laraveltest/issues")

	created := workspaceBySlug(t, client.Context(), "laraveltest")
	changes, err := actions.ListChanges(client.Context(), before)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].Topic != liveupdates.WorkspacesTopic || changes[0].Kind != liveupdates.KindNew || changes[0].Target != created.ID {
		t.Errorf("workspace creation changes = %#v, want one workspaces/new hint for %d", changes, created.ID)
	}

	client.Get("/workspaces").AssertOK().
		AssertSee(`data-preview-url="/preview"`).
		AssertSee("Laravel Test")
}

func TestWorkspaceListUsesModelRelationshipCounts(t *testing.T) {
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	if _, err := actions.CreateIssue(client.Context(), ws.ID, actions.IssueInput{Title: "counted issue", Body: "body"}, 0); err != nil {
		t.Fatal(err)
	}
	category := discussionCategoryBySlug(t, client.Context(), "general")
	if _, err := actions.CreateDiscussion(client.Context(), ws.ID, actions.DiscussionInput{Title: "counted discussion", Body: "body", CategoryID: category.ID}, 0); err != nil {
		t.Fatal(err)
	}

	client.Get("/workspaces").AssertOK().
		AssertSee("1 issues").
		AssertSee("1 discussions")
}

func TestWorkspaceStoreRejectsMissingCSRFToken(t *testing.T) {
	client := tests.New(t)

	client.WithHeader("Sec-Fetch-Site", "cross-site").Post("/workspaces", url.Values{
		"slug": {"csrfless"},
	}).AssertStatus(http.StatusForbidden).
		AssertHeader("X-CSRF-Error", "token-mismatch")
}

func TestShellHomeRedirectsToDefaultThenFirstWorkspace(t *testing.T) {
	client := tests.New(t)

	res := client.WithoutRedirects().Get("/")
	res.AssertStatus(http.StatusFound).
		AssertRedirect("/w/default/issues")
	if setCookies := res.Header.Values("Set-Cookie"); len(setCookies) != 0 {
		t.Fatalf("root set cookies = %v, want none", setCookies)
	}

	aaa := client.Create(factories.Workspace, func(workspace *models.Workspace) {
		workspace.Slug = "aaa"
		workspace.Name = "AAA"
	})
	client.Create(factories.Workspace, func(workspace *models.Workspace) {
		workspace.Slug = "zzz"
		workspace.Name = "ZZZ"
	})
	if err := actions.DeleteWorkspace(client.Context(), "default"); err != nil {
		t.Fatal(err)
	}
	client.WithoutRedirects().Get("/").
		AssertStatus(http.StatusFound).
		AssertRedirect("/w/" + aaa.Slug + "/issues")
}

func TestShellLocaleCookieAndRefererParity(t *testing.T) {
	client := tests.New(t)

	res := client.WithoutRedirects().Get("/?lang=ja")
	res.AssertStatus(http.StatusSeeOther).
		AssertRedirect("/").
		AssertCookie("lang", "ja")

	target := "/w/default/issues?label=bug&view=open"
	client.From("http://example.com"+target).
		WithoutRedirects().
		Get("/locale?lang=en").
		AssertStatus(http.StatusSeeOther).
		AssertRedirect(target).
		AssertCookie("lang", "en")
	client.From("https://evil.example/w/default/issues").
		WithoutRedirects().
		Get("/locale?lang=ja").
		AssertStatus(http.StatusSeeOther).
		AssertRedirect("/")
}

func TestWorkspaceLayoutShowsAuthenticatedUser(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User, func(user *models.User) {
		user.Name = "alice"
	})

	client.ActingAs(&user).Get("/workspaces").AssertOK().
		AssertSee("@alice").
		AssertSee(`action="/logout"`)
}

func TestLaravelNavMarksCurrentSection(t *testing.T) {
	for _, tt := range []struct {
		path    string
		current string
		other   string
	}{
		{"/workspaces", `href="/workspaces" aria-current="page"`, `href="/w/default/issues" aria-current="page"`},
		{"/w/default/issues", `href="/w/default/issues" aria-current="page"`, `href="/w/default/labels" aria-current="page"`},
		{"/w/default/labels", `href="/w/default/labels" aria-current="page"`, `href="/workspaces" aria-current="page"`},
	} {
		t.Run(tt.path, func(t *testing.T) {
			client := tests.New(t)
			client.Get(tt.path).AssertOK().
				AssertSee(tt.current).
				AssertDontSee(tt.other)
		})
	}
}

func TestWorkspaceStoreValidationRedirectsBackWithErrorsAndOldInput(t *testing.T) {
	client := tests.New(t)
	client.Get("/workspaces/new").AssertOK()

	client.From("/workspaces/new").Post("/workspaces", url.Values{
		"slug": {"default"},
		"name": {"Duplicate"},
	}).AssertRedirectBackWithErrors("slug").
		AssertInvalidMessage("slug", "already taken").
		AssertSee(`value="default"`)
}

func TestWorkspaceDestroyRejectsLastWorkspace(t *testing.T) {
	client := tests.New(t)

	client.Get("/w/default/delete").AssertOK()
	res := client.Post("/w/default/delete", url.Values{})
	res.AssertStatus(http.StatusUnprocessableEntity).
		AssertSee("The last remaining workspace cannot be deleted.")
	if count := strings.Count(res.Body, "The last remaining workspace cannot be deleted."); count != 1 {
		t.Errorf("last-workspace message count = %d, want 1", count)
	}
}

func TestWorkspaceDestroyDeletesThroughModelActionAndRecordsChange(t *testing.T) {
	client := tests.New(t)

	created, err := actions.CreateWorkspace(client.Context(), actions.WorkspaceInput{Slug: "disposable"})
	if err != nil {
		t.Fatal(err)
	}
	before, err := actions.LatestChangeSeq(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.Get("/w/disposable/delete").AssertOK()
	client.WithoutRedirects().Post("/w/disposable/delete", url.Values{}).
		AssertStatus(http.StatusSeeOther).
		AssertRedirect("/workspaces")
	if _, err := model.Find[models.Workspace](client.Context(), created.ID); !db.IsNotFound(err) {
		t.Errorf("find workspace after delete error = %v, want not found", err)
	}

	changes, err := actions.ListChanges(client.Context(), before)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].Topic != liveupdates.WorkspacesTopic || changes[0].Kind != liveupdates.KindDelete || changes[0].Target != created.ID {
		t.Errorf("workspace deletion changes = %#v, want one workspaces/delete hint for %d", changes, created.ID)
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
	client := tests.New(t)

	for _, path := range []string{"/preview", "/w/default/preview"} {
		res := client.Post(path, url.Values{"body": {"# hello\n\n[go](https://go.dev)"}})
		res.AssertOK().
			AssertHeader("Content-Type", "text/html; charset=utf-8").
			AssertSee(`<h1>hello</h1>`).
			AssertSee(`class="markdown-body"`).
			AssertSee(`href="https://go.dev"`).
			AssertDontSee(`action=`)
	}
}

func TestMarkdownPreviewRejectsUnknownWorkspaceRouteModel(t *testing.T) {
	client := tests.New(t)

	client.Post("/w/missing/preview", url.Values{"body": {"x"}}).AssertStatus(http.StatusNotFound)
}

func TestMarkdownPreviewPreservesLeadingMarkdownWhitespace(t *testing.T) {
	client := tests.New(t)

	client.Post("/preview", url.Values{"body": {"    indented code"}}).AssertOK().
		AssertSee(`<pre><code>indented code`)
}

func TestMarkdownPreviewKeepsCrossOriginProtectionAndBodyLimit(t *testing.T) {
	client := tests.New(t)

	client.WithHeader("Sec-Fetch-Site", "cross-site").Post("/preview", url.Values{
		"body": {"x"},
	}).AssertStatus(http.StatusForbidden)

	tooLarge := strings.Repeat("x", inputlimits.MaxFormBytes)
	client.Post("/preview", url.Values{"body": {tooLarge}}).
		AssertStatus(http.StatusRequestEntityTooLarge)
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

	res, err = srv.Client().Get(srv.URL + "/static/not-present.js")
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, res)
	if res.StatusCode != http.StatusNotFound || !strings.Contains(body, "<h1>Not found</h1>") {
		t.Fatalf("unknown static status/body = %d/%.80q, want styled 404", res.StatusCode, body)
	}
}

func TestWorkspacesI18NAndAuthLinks(t *testing.T) {
	client := tests.New(t)

	client.WithHeader("Accept-Language", "ja,en;q=0.8").Get("/workspaces").AssertOK().
		AssertSee(`<html lang="ja"`).
		AssertSee("ワークスペース").
		AssertSee("/locale?lang=en").
		AssertSee(`/static/app.css?v=`)

	client.WithoutRedirects().Get("/workspaces?lang=ja").
		AssertStatus(http.StatusSeeOther).
		AssertRedirect("/workspaces").
		AssertCookie("lang", "ja")

	client.Get("/workspaces/new").AssertOK().
		AssertSee(`/login?next=%2Fworkspaces%2Fnew`).
		AssertSee(`/register?next=%2Fworkspaces%2Fnew`)
}

func TestWorkspaceStoreValidationUsesCookieLocale(t *testing.T) {
	client := tests.New(t).WithCookie("lang", "ja")
	client.Get("/workspaces/new").AssertOK()

	client.From("/workspaces/new").Post("/workspaces", url.Values{
		"slug": {"default"},
	}).AssertRedirectBackWithErrors("slug").
		AssertSee("このスラッグはすでに使われています。")
}

func TestWorkspaceListFragmentAndLiveWiring(t *testing.T) {
	client := tests.New(t)

	client.Get("/workspaces").AssertOK().
		AssertSee(`data-live-workspaces`).
		AssertSee(`/workspaces/events`).
		AssertSee(`/workspaces/fragments/list`).
		AssertSee(`live-workspaces.js`).
		AssertSee(`data-i18n`)

	client.Get("/workspaces/fragments/list").AssertOK().
		AssertSee(`id="workspace-list"`).
		AssertSee(`w/default`).
		AssertDontSee("<!DOCTYPE").
		AssertDontSee("site-header")
}

func TestWorkspaceEventsUsesLaravelEventStream(t *testing.T) {
	legacy := fallback.NotFound()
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
	hub.Publish(liveupdates.Change{Topic: liveupdates.WorkspacesTopic, Kind: liveupdates.KindNew, Target: 99})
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
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	label := client.Create(factories.Label.For("workspace", ws), func(label *models.Label) {
		label.Name = "migration"
		label.Color = "#123456"
	})
	shared := client.Create(factories.Label.State(factories.DiscussionLabel), func(label *models.Label) {
		label.Name = "shared-question"
		label.Color = "#654321"
	})
	labelsURL := "/w/default/labels"

	client.Get(labelsURL).AssertOK().
		AssertSee("migration").
		AssertSee("shared-question").
		AssertSee(`action="/w/default/labels"`).
		AssertSee(`data-error="f-label-name-error"`)

	editURL := fmt.Sprintf("/w/default/labels/%d/edit", label.ID)
	client.Get(editURL).AssertOK().
		AssertSee(`value="migration"`)
	client.WithoutRedirects().Post(editURL, url.Values{
		"name":    {"migration-renamed"},
		"color":   {"#abcdef"},
		"kind":    {models.LabelKindIssue},
		"version": {"1"},
	}).AssertStatus(http.StatusSeeOther).
		AssertRedirect(labelsURL)
	updated, err := model.Find[models.Label](client.Context(), label.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "migration-renamed" || updated.Color != "#abcdef" {
		t.Fatalf("updated label = %+v", updated)
	}
	client.Create(factories.Label.For("workspace", ws), func(label *models.Label) {
		label.Name = "collision"
		label.Color = "#654321"
	})
	client.From(editURL).Post(editURL, url.Values{
		"name":    {"collision"},
		"color":   {"#abcdef"},
		"kind":    {models.LabelKindIssue},
		"version": {"2"},
	}).AssertRedirectBackWithErrors("name").
		AssertSee("A label with this name already exists in that scope.")

	client.WithoutRedirects().Post(fmt.Sprintf("/w/default/labels/%d/archive", shared.ID), url.Values{
		"archived": {"bogus"},
	}).AssertStatus(http.StatusBadRequest)
	unarchived, err := model.Find[models.Label](client.Context(), shared.ID)
	if err != nil {
		t.Fatal(err)
	}
	if unarchived.Archived {
		t.Fatal("invalid archive value mutated the shared label")
	}

	client.WithoutRedirects().Post(fmt.Sprintf("/w/default/labels/%d/archive", shared.ID), url.Values{
		"archived": {"1"},
	}).AssertStatus(http.StatusSeeOther).
		AssertRedirect(labelsURL)
	archived, err := model.Find[models.Label](client.Context(), shared.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !archived.Archived {
		t.Fatal("shared label was not archived")
	}

	otherWS := client.Create(factories.Workspace, func(workspace *models.Workspace) {
		workspace.Slug = "other"
		workspace.Name = "Other"
	})
	otherLabel := client.Create(factories.Label.For("workspace", otherWS), func(label *models.Label) {
		label.Name = "other-only"
	})
	client.Get(fmt.Sprintf("/w/default/labels/%d/edit", otherLabel.ID)).AssertNotFound()
	client.WithoutRedirects().Post(fmt.Sprintf("/w/default/labels/%d/archive", otherLabel.ID), url.Values{
		"archived": {"1"},
	}).AssertNotFound()

	client.Get("/w/default/labels/abc/edit").AssertNotFound()
	client.Get("/w/default/labels/999999/edit").AssertNotFound()
}

func TestLabelCreateValidationAndDuplicateUseRedirectBack(t *testing.T) {
	client := tests.New(t)
	labelsURL := "/w/default/labels"
	client.Get(labelsURL).AssertOK()

	client.From(labelsURL).Post(labelsURL, url.Values{
		"color": {"not-a-color"},
		"kind":  {models.LabelKindIssue},
	}).AssertRedirectBackWithErrors("name", "color").
		AssertSee("Name is required.").
		AssertSee("Color must be a hex color")

	create := url.Values{
		"name":  {"duplicate-check"},
		"color": {"#112233"},
		"kind":  {models.LabelKindDiscussion},
		"scope": {"shared"},
	}
	client.From(labelsURL).Post(labelsURL, create).AssertRedirect(labelsURL)
	created, err := model.Query[models.Label]().
		Where("kind", "=", models.LabelKindDiscussion).
		Where("name", "=", "duplicate-check").
		WhereNull("workspace_id").
		First(client.Context())
	if err != nil {
		t.Fatalf("created shared label lookup: %v", err)
	}
	if created.Version != 1 {
		t.Fatalf("created label version = %d, want database default 1", created.Version)
	}

	client.From(labelsURL).Post(labelsURL, create).
		AssertRedirectBackWithErrors("name").
		AssertSee("A label with this name already exists in that scope.")
}

func TestLabelCreatePartialPostUses422FormFragment(t *testing.T) {
	client := tests.New(t)
	labelsURL := "/w/default/labels"
	client.Get(labelsURL).AssertOK().
		AssertSee(`data-partial`).
		AssertSee(`partial-submit.js`)

	res := client.WithHeader("X-Partial", "1").Post(labelsURL, url.Values{
		"name":  {""},
		"color": {"#ff0000"},
		"kind":  {models.LabelKindDiscussion},
		"scope": {"shared"},
	})
	res.AssertStatus(http.StatusUnprocessableEntity).
		AssertSee("Name is required.").
		AssertSee(`value="#ff0000"`).
		AssertSee(`value="discussion" selected`).
		AssertSee(`value="shared" selected`).
		AssertDontSee("<!DOCTYPE").
		AssertDontSee("site-header")
	if !strings.HasPrefix(strings.TrimSpace(res.Body), "<form") {
		t.Fatalf("422 partial response must start with the re-rendered form: %.160q", res.Body)
	}
}

func TestLabelCreatePartialPostReturnsReplacementContent(t *testing.T) {
	client := tests.New(t)
	labelsURL := "/w/default/labels"
	client.Get(labelsURL).AssertOK()
	partialClient := client.WithHeader("X-Partial", "1")
	form := url.Values{
		"name":  {"partial-migration"},
		"color": {"#123456"},
		"kind":  {models.LabelKindIssue},
		"scope": {"workspace"},
	}

	res := partialClient.Post(labelsURL, form)
	res.AssertOK().
		AssertSee("partial-migration").
		AssertSee(`<form method="post"`).
		AssertDontSee(`value="partial-migration"`).
		AssertDontSee("<!DOCTYPE").
		AssertDontSee("site-header")
	if !strings.HasPrefix(strings.TrimSpace(res.Body), `<div id="labels-content">`) {
		t.Fatalf("success partial response must replace labels-content: %.160q", res.Body)
	}

	partialClient.Post(labelsURL, form).
		AssertStatus(http.StatusUnprocessableEntity).
		AssertSee("A label with this name already exists in that scope.")
}

func TestLabelCreateRestoresArchivedLabelThroughModelAction(t *testing.T) {
	client := tests.New(t)
	ws, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(client.Context())
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	label := client.Create(
		factories.Label.For("workspace", ws).State(factories.ArchivedLabel),
		func(label *models.Label) {
			label.Name = "restore-me"
			label.Color = "#111111"
		},
	)

	labelsURL := "/w/default/labels"
	client.Get(labelsURL).AssertOK()
	client.From(labelsURL).Post(labelsURL, url.Values{
		"name":  {"restore-me"},
		"color": {"#222222"},
		"kind":  {models.LabelKindIssue},
		"scope": {"workspace"},
	}).AssertRedirect(labelsURL)

	restored, err := model.Find[models.Label](client.Context(), label.ID)
	if err != nil {
		t.Fatalf("find restored label: %v", err)
	}
	if restored.Archived || restored.Color != "#222222" || restored.Version != 2 {
		t.Errorf("restored label = %+v, want active color #222222 version 2", restored)
	}
}

func TestLabelUpdateRejectsStaleVersionThroughModelAction(t *testing.T) {
	client := tests.New(t)
	ws, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(client.Context())
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	label := client.Create(factories.Label.For("workspace", ws), func(label *models.Label) {
		label.Name = "optimistic"
		label.Color = "#111111"
	})

	editURL := fmt.Sprintf("/w/default/labels/%d/edit", label.ID)
	client.Get(editURL).AssertOK()
	if err := actions.UpdateLabel(client.Context(), label.ID, actions.LabelInput{Name: "optimistic", Color: "#333333"}); err != nil {
		t.Fatalf("concurrent UpdateLabel: %v", err)
	}

	client.From(editURL).Post(editURL, url.Values{
		"name":    {"stale-write"},
		"color":   {"#222222"},
		"kind":    {models.LabelKindIssue},
		"version": {"1"},
	}).AssertStatus(http.StatusConflict)
	current, err := model.Find[models.Label](client.Context(), label.ID)
	if err != nil {
		t.Fatalf("find label after stale update: %v", err)
	}
	if current.Name != "optimistic" || current.Color != "#333333" || current.Version != 2 {
		t.Errorf("label after stale update = %+v, want concurrent write preserved", current)
	}
}
