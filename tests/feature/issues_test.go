package feature_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/bootstrap"
	"github.com/podhmo/go-classic-mpa-sample/database/factories"
	"github.com/podhmo/go-classic-mpa-sample/database/seeders"
	"github.com/podhmo/go-classic-mpa-sample/liveupdates"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/fallback"
	"github.com/podhmo/go-classic-mpa-sample/support/inputlimits"
	"github.com/podhmo/go-classic-mpa-sample/support/moderation"
	"github.com/podhmo/go-classic-mpa-sample/tests"
)

func TestIssueListLaravelFiltersPaginationAndLiveWiring(t *testing.T) {
	client := tests.New(t)
	ws, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(client.Context())
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	label := client.Create(factories.Label.For(ws, "workspace"), func(label *models.Label) {
		label.Name = "migration"
		label.Color = "#123456"
	})
	var firstID int64
	for i := 0; i < 21; i++ {
		labels := []int64(nil)
		if i == 20 {
			labels = []int64{label.ID}
		}
		issue, err := actions.CreateIssue(client.Context(), ws.ID, actions.IssueInput{
			Title:    fmt.Sprintf("filter-me issue-%02d", i),
			Body:     "body",
			LabelIDs: labels,
		}, 0)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			firstID = issue.ID
		}
	}
	for i := 0; i < 2; i++ {
		issue, err := actions.CreateIssue(client.Context(), ws.ID, actions.IssueInput{Title: fmt.Sprintf("closed issue-%02d", i)}, 0)
		if err != nil {
			t.Fatal(err)
		}
		if err := actions.SetIssueStatus(client.Context(), issue.ID, models.IssueStatusClosed); err != nil {
			t.Fatal(err)
		}
	}

	res := client.Get("/w/default/issues").AssertOK().
		AssertSee(`data-preview-url="/w/default/preview"`).
		AssertSee("Showing 1–20 of 21 issues").
		AssertSee("Page 1 of 2").
		AssertSee(`href="/w/default/issues?page=2"`).
		AssertSee(`href="/w/default/issues?status=closed"`).
		AssertSee(`data-live-issues`).
		AssertSee(`/w/default/issues/events`).
		AssertSee(`/w/default/issues/fragments/list`).
		AssertSee(`live-issues.js`).
		AssertSee(`search-highlight.js`).
		AssertDontSee("closed issue-00")
	if got := res.Header.Get("Speculation-Rules"); !strings.HasPrefix(got, `"/static/speculation-rules.json?v=`) {
		t.Errorf("Speculation-Rules = %q, want quoted static rules URL", got)
	}

	client.Get("/w/default/issues?status=all&sort=oldest&page=2").AssertOK().
		AssertSee("Showing 21–23 of 23 issues").
		AssertSee("Page 2 of 2")
	client.Get("/w/default/issues?status=all&sort=oldest").AssertOK().
		AssertSee(fmt.Sprintf("/w/default/issues/%d", firstID))
	client.Get(fmt.Sprintf("/w/default/issues?status=all&label=%d", label.ID)).AssertOK().
		AssertSee("Showing 1–1 of 1 issues").
		AssertSee("filter-me issue-20")
	client.Get("/w/default/issues?q=+filter-me+").AssertOK().
		AssertSee("Showing 1–20 of 21 issues").
		AssertSee("filter-me issue-20")
	client.Get("/w/default/issues?q=" + url.QueryEscape("is:closed")).AssertOK().
		AssertSee("Showing 1–2 of 2 issues").
		AssertSee("closed issue-00")
	client.Get("/w/default/issues?status=bogus&sort=bogus&page=abc&label=abc").AssertOK().
		AssertSee("Showing 1–20 of 21 issues").
		AssertSee("filter-me issue-20").
		AssertDontSee("filter-me issue-00").
		AssertDontSee("closed issue-00")

	client.Get("/w/default/issues?status=open&q=" + url.QueryEscape("is:closed")).AssertOK().
		AssertSee(`data-live-fragment="/w/default/issues/fragments/list?q=is%3Aclosed&amp;status=open"`)
	client.Get("/w/default/issues/fragments/list?status=open&q=" + url.QueryEscape("is:closed")).AssertOK().
		AssertDontSee("closed issue-00")
	client.Get("/w/default/issues?status=all&page=999").AssertOK().
		AssertSee("Showing 21–23 of 23 issues").
		AssertSee("Page 2 of 2")
	client.Get("/w/default/issues/fragments/list?status=closed").AssertOK().
		AssertSee(`id="issue-list"`).
		AssertSee("closed issue-00").
		AssertDontSee("<!DOCTYPE").
		AssertDontSee("site-header")

	author := client.Create(factories.User, func(user *models.User) {
		user.Name = "search-author"
	})
	authored, err := actions.CreateIssue(client.Context(), ws.ID, actions.IssueInput{
		Title:    "authored label target",
		Body:     "body",
		LabelIDs: []int64{label.ID},
	}, author.ID)
	if err != nil {
		t.Fatal(err)
	}
	client.Get("/w/default/issues?q=" + url.QueryEscape("label:MIGRATION author:search-author")).AssertOK().
		AssertSee("authored label target").
		AssertSee(fmt.Sprintf("/w/default/issues/%d", authored.ID)).
		AssertDontSee("filter-me issue-20")
}

func TestIssueDeleteUsesLaravelRoutes(t *testing.T) {
	client := tests.New(t)
	ws, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(client.Context())
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	issue := client.Create(factories.Issue.For(ws, "workspace"), func(issue *models.Issue) {
		issue.Title = "delete me"
		issue.Body = "body"
	})
	deleteURL := fmt.Sprintf("/w/default/issues/%d/delete", issue.ID)

	client.Get(deleteURL).AssertOK().
		AssertSee("Are you sure you want to delete")
	client.WithoutRedirects().Post(deleteURL, url.Values{}).
		AssertStatus(http.StatusSeeOther).
		AssertRedirect("/w/default/issues")
	if _, err := model.Find[models.Issue](client.Context(), issue.ID); !db.IsNotFound(err) {
		t.Errorf("find issue after delete error = %v, want not found", err)
	}

	changes, err := actions.ListChanges(client.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	var listDelete bool
	for _, change := range changes {
		if change.Topic == liveupdates.IssuesTopic && change.Kind == liveupdates.KindDelete && change.Target == issue.ID {
			listDelete = true
		}
	}
	if !listDelete {
		t.Errorf("delete did not record an issues-list invalidation hint: %+v", changes)
	}
}

func TestIssueEventsUsesLaravelEventStream(t *testing.T) {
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
	hub.Publish(liveupdates.Change{Topic: liveupdates.IssuesTopic, Kind: liveupdates.KindStatus, Target: 42})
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

func TestIssueCreateUsesLaravelRoutesAndAuthenticatedAuthor(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User, func(user *models.User) { user.Name = "alice" })
	ws, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(client.Context())
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	labelA := client.Create(factories.Label.For(ws, "workspace"), func(label *models.Label) {
		label.Name = "create-issue-a"
		label.Color = "#123456"
	})
	labelB := client.Create(factories.Label.For(ws, "workspace"), func(label *models.Label) {
		label.Name = "create-issue-b"
		label.Color = "#654321"
	})

	client.Get("/login").AssertOK()
	client.Post("/login", url.Values{
		"name":     {"alice"},
		"password": {"password"},
		"next":     {"/w/default/issues/new"},
	}).AssertRedirect("/w/default/issues/new")

	formURL := "/w/default/issues/new"
	client.Get(formURL).AssertOK().
		AssertSee(`action="/w/default/issues"`).
		AssertSee(`page-form.js`).
		AssertSee(`partial-submit.js`).
		AssertSee(`name="label_id[]"`).
		AssertSee(`data-error="f-title-error"`).
		AssertSee(`href="/w/default/issues/new">New issue</a>`)

	draftKey := "draft:anonymous:/w/default/issues:f-body"
	res := client.WithoutRedirects().Post("/w/default/issues", url.Values{
		"title":      {"  Laravel issue  "},
		"body":       {"created **bold**"},
		"label_id[]": {strconv.FormatInt(labelA.ID, 10), strconv.FormatInt(labelA.ID, 10), strconv.FormatInt(labelB.ID, 10), "bogus"},
		"draft_key":  {draftKey},
	})
	res.AssertStatus(http.StatusSeeOther).AssertCookie("zatudan_draft_posted", draftKey)
	location := res.Header.Get("Location")
	if !strings.HasPrefix(location, "/w/default/issues/") {
		t.Fatalf("create Location = %q, want issue detail", location)
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(location, "/w/default/issues/"), 10, 64)
	if err != nil {
		t.Fatalf("parse created id from %q: %v", location, err)
	}

	created, err := model.Query[models.Issue]().With("author", "labels").Where("id", "=", id).First(client.Context())
	if err != nil {
		t.Fatalf("find created issue: %v", err)
	}
	if created.Title != "Laravel issue" || created.Body != "created **bold**" || created.Status != models.IssueStatusOpen || created.Version != 1 {
		t.Errorf("created issue mismatch: %+v", created)
	}
	if len(created.Labels) != 2 {
		t.Errorf("created labels = %+v, want two valid labels", created.Labels)
	}
	if created.Author == nil || created.Author.ID != user.ID || created.Author.Name != "alice" {
		t.Errorf("created author = %+v, want alice (%d)", created.Author, user.ID)
	}

	changes, err := actions.ListChanges(client.Context(), 0)
	if err != nil {
		t.Fatalf("ListChanges: %v", err)
	}
	if len(changes) != 2 {
		t.Fatalf("create changes = %#v, want issues/new and workspaces/edit hints", changes)
	}
	if changes[0].Topic != liveupdates.IssuesTopic || changes[0].Kind != liveupdates.KindNew || changes[0].Target != id {
		t.Errorf("first create change = %#v, want issues/new for %d", changes[0], id)
	}
	if changes[1].Topic != liveupdates.WorkspacesTopic || changes[1].Kind != liveupdates.KindEdit || changes[1].Target != created.WorkspaceID {
		t.Errorf("second create change = %#v, want workspaces/edit for %d", changes[1], created.WorkspaceID)
	}
}

func TestIssueCreateValidationRedirectsBackWithOldInput(t *testing.T) {
	client := tests.New(t)
	formURL := "/w/default/issues/new"
	client.Get(formURL).AssertOK()

	res := client.WithoutRedirects().From(formURL).Post("/w/default/issues", url.Values{
		"title": {"   "},
		"body":  {"keep me"},
	}).AssertRedirectBackWithErrors("title")
	res.AssertCookieMissing("zatudan_draft_posted")

	client.Get(formURL).AssertOK().
		AssertSee("Title is required.").
		AssertSee(`>keep me</textarea>`).
		AssertSee(`aria-invalid="true"`)
}

func TestIssueCreatePartialPostUses422FormAndRedirectFragment(t *testing.T) {
	client := tests.New(t)
	ws, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(client.Context())
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	label := client.Create(factories.Label.For(ws, "workspace"), func(label *models.Label) {
		label.Name = "partial-create-issue"
		label.Color = "#123456"
	})
	formURL := "/w/default/issues/new"
	client.Get(formURL).AssertOK().
		AssertSee(`data-partial`).
		AssertSee(`partial-submit.js`)
	partialClient := client.WithHeader("X-Partial", "1")

	res := partialClient.Post("/w/default/issues", url.Values{
		"title":      {""},
		"body":       {"keep the partial issue draft"},
		"label_id[]": {strconv.FormatInt(label.ID, 10)},
	})
	res.AssertStatus(http.StatusUnprocessableEntity).
		AssertSee("Title is required.").
		AssertSee(`>keep the partial issue draft</textarea>`).
		AssertSee(fmt.Sprintf(`value="%d" checked`, label.ID)).
		AssertSee(`aria-invalid="true"`).
		AssertDontSee("<!DOCTYPE").
		AssertDontSee("site-header")
	if !strings.HasPrefix(strings.TrimSpace(res.Body), "<form") {
		t.Fatalf("422 partial response must start with the re-rendered form: %.160q", res.Body)
	}

	client.Get(formURL).AssertOK().
		AssertDontSee("keep the partial issue draft")

	draftKey := "draft:anonymous:/w/default/issues:f-body"
	res = partialClient.Post("/w/default/issues", url.Values{
		"title":     {"partial created issue"},
		"body":      {"created through a fragment"},
		"draft_key": {draftKey},
	})
	res.AssertOK().
		AssertDontSee("<!DOCTYPE").
		AssertDontSee("site-header").
		AssertCookie("zatudan_draft_posted", draftKey)
	if !strings.HasPrefix(strings.TrimSpace(res.Body), `<div id="issue-form-content" data-partial-redirect="/w/default/issues/`) {
		t.Fatalf("success partial response must be a redirect fragment: %.200q", res.Body)
	}
	client.AssertDatabaseHas("issues", db.Values{
		"title": "partial created issue",
		"body":  "created through a fragment",
	})
}

func TestIssueEditUsesLaravelRoutes(t *testing.T) {
	client := tests.New(t)
	ws, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(client.Context())
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	label := client.Create(factories.Label.For(ws, "workspace"), func(label *models.Label) {
		label.Name = "edit-issue-label"
		label.Color = "#123456"
	})
	issue, err := actions.CreateIssue(client.Context(), ws.ID, actions.IssueInput{
		Title:    "before issue edit",
		Body:     "before **body**",
		LabelIDs: []int64{label.ID},
	}, 0)
	if err != nil {
		t.Fatalf("create issue: %v", err)
	}

	client.Get("/w/default/issues/abc/edit").AssertNotFound()
	editURL := fmt.Sprintf("/w/default/issues/%d/edit", issue.ID)
	client.Get(editURL).AssertOK().
		AssertSee(`action="` + editURL + `"`).
		AssertSee(`value="before issue edit"`).
		AssertSee(`before **body**`).
		AssertSee(`name="version" value="1"`).
		AssertSee(`name="label_id[]"`).
		AssertSee(`page-form.js`).
		AssertSee(`partial-submit.js`)

	draftKey := "draft:anonymous:/w/default/issues/" + strconv.FormatInt(issue.ID, 10) + "/edit:f-body:version=1"
	res := client.WithoutRedirects().Post(editURL, url.Values{
		"title":     {"after issue edit"},
		"body":      {"after **body**"},
		"version":   {"1"},
		"draft_key": {draftKey},
	})
	res.AssertStatus(http.StatusSeeOther).
		AssertRedirect(fmt.Sprintf("/w/default/issues/%d", issue.ID)).
		AssertCookie("zatudan_draft_posted", draftKey)
	updated, err := model.Find[models.Issue](client.Context(), issue.ID)
	if err != nil {
		t.Fatalf("find updated issue: %v", err)
	}
	if updated.Title != "after issue edit" || updated.Body != "after **body**" || updated.Version != 2 {
		t.Errorf("updated issue mismatch: %+v", updated)
	}
	client.AssertDatabaseMissing("issue_labels", db.Values{"issue_id": issue.ID})
}

func TestIssueEditRetainsArchivedLabelLinks(t *testing.T) {
	client := tests.New(t)
	ws, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(client.Context())
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	activeLabel := client.Create(factories.Label.For(ws, "workspace"), func(label *models.Label) {
		label.Name = "retained-active-label"
		label.Color = "#123456"
	})
	archivedLabel := client.Create(factories.Label.For(ws, "workspace"), func(label *models.Label) {
		label.Name = "retained-archived-label"
		label.Color = "#654321"
	})
	issue, err := actions.CreateIssue(client.Context(), ws.ID, actions.IssueInput{
		Title:    "label retention",
		Body:     "before",
		LabelIDs: []int64{activeLabel.ID, archivedLabel.ID},
	}, 0)
	if err != nil {
		t.Fatalf("create issue: %v", err)
	}
	if err := actions.ArchiveLabel(client.Context(), archivedLabel.ID, true); err != nil {
		t.Fatalf("archive label: %v", err)
	}

	editURL := fmt.Sprintf("/w/default/issues/%d/edit", issue.ID)
	client.Post(editURL, url.Values{
		"title":   {"label retention"},
		"body":    {"after"},
		"version": {"1"},
	}).AssertRedirect(fmt.Sprintf("/w/default/issues/%d", issue.ID))

	client.AssertDatabaseMissing("issue_labels", db.Values{"issue_id": issue.ID, "label_id": activeLabel.ID})
	client.AssertDatabaseHas("issue_labels", db.Values{"issue_id": issue.ID, "label_id": archivedLabel.ID})
}

func TestIssueEditValidationRedirectsBackWithOldInput(t *testing.T) {
	client := tests.New(t)
	ws, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(client.Context())
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	issue := client.Create(factories.Issue.For(ws, "workspace"), func(issue *models.Issue) {
		issue.Title = "validation target"
		issue.Body = "before"
	})

	editURL := fmt.Sprintf("/w/default/issues/%d/edit", issue.ID)
	client.Get(editURL).AssertOK()
	client.WithoutRedirects().From(editURL).Post(editURL, url.Values{
		"title":   {""},
		"body":    {"edited issue draft"},
		"version": {"1"},
	}).AssertRedirectBackWithErrors("title")

	client.Get(editURL).AssertOK().
		AssertSee("Title is required.").
		AssertSee(`>edited issue draft</textarea>`)
}

func TestIssueEditRejectsStaleVersion(t *testing.T) {
	client := tests.New(t)
	ws, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(client.Context())
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	issue := client.Create(factories.Issue.For(ws, "workspace"), func(issue *models.Issue) {
		issue.Title = "validation target"
		issue.Body = "before"
	})

	editURL := fmt.Sprintf("/w/default/issues/%d/edit", issue.ID)
	client.Get(editURL).AssertOK()
	if err := actions.UpdateIssue(client.Context(), issue.ID, actions.IssueInput{Title: "someone else", Body: "concurrent"}); err != nil {
		t.Fatalf("concurrent UpdateIssue: %v", err)
	}

	client.From(editURL).Post(editURL, url.Values{
		"title":   {"stale write"},
		"body":    {"stale"},
		"version": {"1"},
	}).AssertStatus(http.StatusConflict)
	current, err := model.Find[models.Issue](client.Context(), issue.ID)
	if err != nil {
		t.Fatalf("find issue after stale update: %v", err)
	}
	if current.Title != "someone else" || current.Body != "concurrent" || current.Version != 2 {
		t.Errorf("issue after stale update = %+v, want concurrent write preserved", current)
	}
}

func TestIssueEditPartialPostUses422FormAndRedirectFragment(t *testing.T) {
	client := tests.New(t)
	ws, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(client.Context())
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	label := client.Create(factories.Label.For(ws, "workspace"), func(label *models.Label) {
		label.Name = "partial-issue"
		label.Color = "#123456"
	})
	issue := client.Create(factories.Issue.For(ws, "workspace"), func(issue *models.Issue) {
		issue.Title = "partial target"
		issue.Body = "before"
	})
	editURL := fmt.Sprintf("/w/default/issues/%d/edit", issue.ID)
	client.Get(editURL).AssertOK()
	partialClient := client.WithHeader("X-Partial", "1")

	res := partialClient.Post(editURL, url.Values{
		"title":      {""},
		"body":       {"keep the issue draft"},
		"label_id[]": {strconv.FormatInt(label.ID, 10)},
		"version":    {"1"},
	})
	res.AssertStatus(http.StatusUnprocessableEntity).
		AssertSee("Title is required.").
		AssertSee(`>keep the issue draft</textarea>`).
		AssertSee(fmt.Sprintf(`value="%d" checked`, label.ID)).
		AssertSee(`aria-invalid="true"`)
	if !strings.HasPrefix(strings.TrimSpace(res.Body), "<form") {
		t.Fatalf("422 partial response must start with the re-rendered form: %.160q", res.Body)
	}

	client.Get(editURL).AssertOK().
		AssertDontSee("keep the issue draft")

	draftKey := "draft:anonymous:/w/default/issues/" + strconv.FormatInt(issue.ID, 10) + "/edit:f-body:version=1"
	res = partialClient.Post(editURL, url.Values{
		"title":     {"partial issue edit"},
		"body":      {"edited through a fragment"},
		"version":   {"1"},
		"draft_key": {draftKey},
	})
	res.AssertOK().
		AssertCookie("zatudan_draft_posted", draftKey)
	if !strings.HasPrefix(strings.TrimSpace(res.Body), `<div id="issue-form-content" data-partial-redirect="/w/default/issues/`) {
		t.Fatalf("success partial response must be a redirect fragment: %.200q", res.Body)
	}
	updated, err := model.Find[models.Issue](client.Context(), issue.ID)
	if err != nil {
		t.Fatalf("find updated issue: %v", err)
	}
	if updated.Title != "partial issue edit" || updated.Body != "edited through a fragment" {
		t.Errorf("updated issue mismatch: %+v", updated)
	}
}

func TestIssueDetailUsesLaravelRouteAndRendersSharedContract(t *testing.T) {
	client := tests.New(t)
	ws, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(client.Context())
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	label := client.Create(factories.Label.For(ws, "workspace"), func(label *models.Label) {
		label.Name = "detail-label"
		label.Color = "#2468ce"
	})
	linked, err := actions.CreateIssue(client.Context(), ws.ID, actions.IssueInput{Title: "linked target", Body: "target"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	issue, err := actions.CreateIssue(client.Context(), ws.ID, actions.IssueInput{
		Title:    "detail **title**",
		Body:     "body with **bold** and #" + strconv.FormatInt(linked.ID, 10),
		LabelIDs: []int64{label.ID},
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	comment, err := actions.CreateComment(client.Context(), issue.ID, "existing **comment**", 0)
	if err != nil {
		t.Fatal(err)
	}

	detailURL := fmt.Sprintf("/w/default/issues/%d", issue.ID)
	res := client.Get(detailURL).AssertOK().
		AssertSee(`page-detail.js`).
		AssertSee(`<article class="card issue-detail" id="issue-article">`).
		AssertSee(`<span class="badge badge-open">Open</span>`).
		AssertSee(`style="--label-color: #2468ce"`).
		AssertSee(`>detail-label</a>`).
		AssertSee(`body with <strong>bold</strong>`).
		AssertSee(fmt.Sprintf(`href="/w/default/issues/%d"`, linked.ID)).
		AssertSee(`data-live-kind="issue"`).
		AssertSee(fmt.Sprintf(`data-live-events="/w/default/issues/%d/events"`, issue.ID)).
		AssertSee(fmt.Sprintf(`action="/w/default/issues/%d/comments"`, issue.ID)).
		AssertSee(fmt.Sprintf(`id="comment-%d"`, comment.ID)).
		AssertSee(`existing <strong>comment</strong>`).
		AssertSee(`name="_token"`).
		AssertCookiePresent("zatudan_laravel_session")
	markdownURL := `/w/default/issues/` + strconv.FormatInt(issue.ID, 10) + `/markdown"`
	if !strings.Contains(res.Body, `href="`+markdownURL) && !strings.Contains(res.Body, `data-url="`+markdownURL) {
		t.Errorf("issue detail does not expose the legacy markdown endpoint")
	}

	client.Get(fmt.Sprintf("/w/default/issues/%d", issue.ID+999)).AssertStatus(http.StatusNotFound)
}

func TestIssueStatusUsesLaravelRouteWithCSRFAndPartialArticle(t *testing.T) {
	client := tests.New(t)
	ws, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(client.Context())
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	issue := client.Create(factories.Issue.For(ws, "workspace"), func(issue *models.Issue) {
		issue.Title = "toggle me"
		issue.Body = "status **body**"
	})
	detailURL := fmt.Sprintf("/w/default/issues/%d", issue.ID)
	statusURL := detailURL + "/status"
	client.Get(detailURL).AssertOK()

	client.WithHeader("Sec-Fetch-Site", "cross-site").Post(statusURL, url.Values{"status": {"closed"}}).
		AssertStatus(http.StatusForbidden).
		AssertHeader("X-CSRF-Error", "token-mismatch")

	beforeStatusChanges, err := actions.LatestChangeSeq(client.Context())
	if err != nil {
		t.Fatalf("LatestChangeSeq before status: %v", err)
	}
	client.WithoutRedirects().Post(statusURL, url.Values{"status": {"closed"}, "cause": {"browser-mutation-1"}}).
		AssertStatus(http.StatusSeeOther).
		AssertRedirect(detailURL)
	statusChanges, err := actions.ListChanges(client.Context(), beforeStatusChanges)
	if err != nil {
		t.Fatalf("ListChanges after status: %v", err)
	}
	if len(statusChanges) != 2 {
		t.Fatalf("len(statusChanges) = %d, want detail/list pair", len(statusChanges))
	}
	for _, change := range statusChanges {
		if change.Cause != "browser-mutation-1" {
			t.Fatalf("status change cause = %q, want browser-mutation-1: %+v", change.Cause, change)
		}
	}
	current, err := model.Find[models.Issue](client.Context(), issue.ID)
	if err != nil {
		t.Fatal(err)
	}
	if current.Status != models.IssueStatusClosed {
		t.Fatalf("issue status = %q, want closed", current.Status)
	}

	res := client.WithHeader("X-Partial", "1").Post(statusURL, url.Values{"status": {"open"}})
	res.AssertOK().
		AssertSee(`<span class="badge badge-open">Open</span>`).
		AssertSee(`status <strong>body</strong>`).
		AssertSee(fmt.Sprintf(`action="/w/default/issues/%d/status"`, issue.ID)).
		AssertSee(`name="_token"`).
		AssertSee(`id="delete-dialog"`).
		AssertDontSee("<!DOCTYPE").
		AssertDontSee("site-header")
	if !strings.HasPrefix(strings.TrimSpace(res.Body), `<article class="card issue-detail" id="issue-article">`) {
		t.Fatalf("partial status response is not the article fragment: %.160q", res.Body)
	}
	current, err = model.Find[models.Issue](client.Context(), issue.ID)
	if err != nil {
		t.Fatal(err)
	}
	if current.Status != models.IssueStatusOpen {
		t.Fatalf("issue status after partial = %q, want open", current.Status)
	}

	updatedAt := current.UpdatedAt
	client.WithoutRedirects().Post(statusURL, url.Values{"status": {"open"}}).AssertStatus(http.StatusSeeOther)
	current, err = model.Find[models.Issue](client.Context(), issue.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !current.UpdatedAt.Equal(updatedAt) {
		t.Fatalf("same-status POST updated_at = %v, want unchanged %v", current.UpdatedAt, updatedAt)
	}

	client.Post(statusURL, url.Values{"status": {"bogus"}}).AssertStatus(http.StatusBadRequest)
	client.Post(statusURL, url.Values{"status": {"open"}, "cause": {strings.Repeat("x", 129)}}).AssertStatus(http.StatusBadRequest)
}

func TestIssueCommentCreateUsesLaravelRouteAndAuthenticatedAuthor(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User, func(user *models.User) { user.Name = "commenter" })
	ws, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(client.Context())
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	issue := client.Create(factories.Issue.For(ws, "workspace"), func(issue *models.Issue) {
		issue.Title = "comment target"
		issue.Body = "body"
	})
	client.Get("/login").AssertOK()
	client.Post("/login", url.Values{
		"name":     {"commenter"},
		"password": {"password"},
		"next":     {fmt.Sprintf("/w/default/issues/%d", issue.ID)},
	}).AssertRedirect(fmt.Sprintf("/w/default/issues/%d", issue.ID))

	detailURL := fmt.Sprintf("/w/default/issues/%d", issue.ID)
	client.Get(detailURL).AssertOK().AssertSee("Posting as")

	before, err := actions.LatestChangeSeq(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	res := client.WithoutRedirects().Post(detailURL+"/comments", url.Values{
		"body":  {"  first **comment**  "},
		"cause": {"create-mutation-1"},
	})
	res.AssertStatus(http.StatusSeeOther)
	location := res.Header.Get("Location")
	if !strings.HasPrefix(location, detailURL+"#comment-") {
		t.Fatalf("comment redirect = %q, want detail anchor", location)
	}

	comments, err := model.Query[models.Comment]().With("author").Where("issue_id", "=", issue.ID).Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 1 {
		t.Fatalf("comments len = %d, want 1", len(comments))
	}
	comment := comments[0]
	if comment.Body != "first **comment**" || comment.Version != 1 {
		t.Errorf("comment body/version = %q/%d, want trimmed body and initial version", comment.Body, comment.Version)
	}
	if comment.Author == nil || comment.Author.ID != user.ID || comment.Author.Name != "commenter" {
		t.Errorf("comment author = %+v, want authenticated user", comment.Author)
	}

	changes, err := actions.ListChanges(client.Context(), before)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].Topic != liveupdates.IssueTopic(issue.ID) || changes[0].Kind != liveupdates.KindComment || changes[0].Target != comment.ID {
		t.Errorf("changes = %+v, want one issue comment hint", changes)
	}
	if changes[0].Cause != "create-mutation-1" {
		t.Errorf("create change cause = %q, want create-mutation-1", changes[0].Cause)
	}

	client.WithHeader("Sec-Fetch-Site", "cross-site").Post(detailURL+"/comments", url.Values{"body": {"csrfless"}}).
		AssertStatus(http.StatusForbidden).
		AssertHeader("X-CSRF-Error", "token-mismatch")
}

func TestIssueCommentPartialPostUsesAppendAndValidationFragments(t *testing.T) {
	client := tests.New(t)
	ws, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(client.Context())
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	issue := client.Create(factories.Issue.For(ws, "workspace"), func(issue *models.Issue) {
		issue.Title = "partial comment target"
		issue.Body = "body"
	})
	detailURL := fmt.Sprintf("/w/default/issues/%d", issue.ID)
	client.Get(detailURL).AssertOK()
	partialClient := client.WithHeader("X-Partial", "1")

	tooLong := strings.Repeat("x", inputlimits.MaxBodyRunes+1)
	res := partialClient.Post(detailURL+"/comments", url.Values{"body": {tooLong}})
	res.AssertStatus(http.StatusUnprocessableEntity).
		AssertSee("Body must be").
		AssertSee(`aria-invalid="true"`).
		AssertSee(strings.Repeat("x", 80)).
		AssertDontSee("<!DOCTYPE").
		AssertDontSee("site-header")
	if !strings.HasPrefix(strings.TrimSpace(res.Body), `<form method="post"`) {
		t.Fatalf("422 partial response must start with the comment form: %.160q", res.Body)
	}

	client.Get(detailURL).AssertOK().
		AssertDontSee(strings.Repeat("x", 80))

	res = partialClient.Post(detailURL+"/comments", url.Values{"body": {"partial **comment**"}})
	res.AssertOK().
		AssertSee(`<li class="card comment" id="comment-`).
		AssertSee(`partial <strong>comment</strong>`).
		AssertSee(fmt.Sprintf(`data-url="/w/default/issues/%d#comment-`, issue.ID)).
		AssertDontSee("<!DOCTYPE").
		AssertDontSee("site-header")
	if !strings.HasPrefix(strings.TrimSpace(res.Body), `<p class="issue-meta" id="issue-meta" data-swap>`) {
		t.Fatalf("partial append does not start with the issue meta swap node: %.160q", res.Body)
	}

	comments, err := model.Query[models.Comment]().Where("issue_id", "=", issue.ID).Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 1 || comments[0].Body != "partial **comment**" || comments[0].AuthorID != nil {
		t.Errorf("comments = %+v, want one anonymous partial comment", comments)
	}
}

func TestIssueDetailFragmentsUseLaravelRenderers(t *testing.T) {
	client := tests.New(t)
	ws, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(client.Context())
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	issue := client.Create(factories.Issue.For(ws, "workspace"), func(issue *models.Issue) {
		issue.Title = "fragment target"
		issue.Body = "fragment **body**"
	})
	commentA, err := actions.CreateComment(client.Context(), issue.ID, "comment A", 0)
	if err != nil {
		t.Fatal(err)
	}
	commentB, err := actions.CreateComment(client.Context(), issue.ID, "comment B", 0)
	if err != nil {
		t.Fatal(err)
	}
	detailURL := fmt.Sprintf("/w/default/issues/%d", issue.ID)

	res := client.Get(detailURL + "/fragments/article").AssertOK().
		AssertSee(`name="_token"`).
		AssertSee(`fragment <strong>body</strong>`).
		AssertSee(`id="delete-dialog"`).
		AssertDontSee("<!DOCTYPE").
		AssertDontSee("site-header")
	if !strings.HasPrefix(strings.TrimSpace(res.Body), `<article class="card issue-detail" id="issue-article">`) {
		t.Fatalf("article fragment has unexpected shape: %.160q", res.Body)
	}

	res = client.Get(detailURL + "/fragments/comments?ids=" + strconv.FormatInt(commentB.ID, 10)).AssertOK().
		AssertSee(fmt.Sprintf(`id="comment-%d"`, commentB.ID)).
		AssertSee("comment B").
		AssertDontSee(fmt.Sprintf(`id="comment-%d"`, commentA.ID))
	if !strings.HasPrefix(strings.TrimSpace(res.Body), `<p class="issue-meta" id="issue-meta" data-swap>`) {
		t.Fatalf("comments fragment does not start with meta swap node: %.160q", res.Body)
	}

	client.Get(detailURL + "/fragments/comments?ids=bogus").AssertStatus(http.StatusBadRequest)
}

func TestIssueCommentValidationRedirectsBackWithOldInput(t *testing.T) {
	client := tests.New(t)
	ws, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(client.Context())
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	issue := client.Create(factories.Issue.For(ws, "workspace"), func(issue *models.Issue) {
		issue.Title = "comment validation target"
		issue.Body = "body"
	})
	detailURL := fmt.Sprintf("/w/default/issues/%d", issue.ID)
	client.Get(detailURL).AssertOK()

	tooLong := strings.Repeat("x", inputlimits.MaxBodyRunes+1)
	client.WithoutRedirects().From(detailURL).Post(detailURL+"/comments", url.Values{"body": {tooLong}}).
		AssertRedirect(detailURL + "#comments").AssertInvalid("body")

	client.Get(detailURL).AssertOK().
		AssertSee("Body must be").
		AssertSee(`aria-invalid="true"`).
		AssertSee(strings.Repeat("x", 80))
}

func TestIssueCommentEditUsesLaravelRouteWithValidationConflictAndDraftCleanup(t *testing.T) {
	client := tests.New(t)
	ws, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(client.Context())
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	issue := client.Create(factories.Issue.For(ws, "workspace"), func(issue *models.Issue) {
		issue.Title = "comment edit target"
		issue.Body = "body"
	})
	comment, err := actions.CreateComment(client.Context(), issue.ID, "original **body**", 0)
	if err != nil {
		t.Fatal(err)
	}
	editURL := fmt.Sprintf("/w/default/issues/%d/comments/%d/edit", issue.ID, comment.ID)
	client.Get(editURL).AssertOK().
		AssertSee(`name="_token"`).
		AssertSee(`name="version" value="1"`).
		AssertSee("original **body**").
		AssertSee(`page-form.js`)

	tooLong := strings.Repeat("x", inputlimits.MaxBodyRunes+1)
	client.WithoutRedirects().From(editURL).Post(editURL, url.Values{
		"version": {"1"},
		"body":    {tooLong},
	}).AssertRedirectBackWithErrors("body")
	client.Get(editURL).AssertOK().
		AssertSee("Body must be").
		AssertSee(`aria-invalid="true"`).
		AssertSee(strings.Repeat("x", 80))

	draftKey := fmt.Sprintf("draft:anonymous:/w/default/issues/%d/comments/%d/edit:comment-body:version=1", issue.ID, comment.ID)
	res := client.WithoutRedirects().Post(editURL, url.Values{
		"version":   {"1"},
		"body":      {"  edited **body**  "},
		"draft_key": {draftKey},
	})
	res.AssertStatus(http.StatusSeeOther).
		AssertRedirect(fmt.Sprintf("/w/default/issues/%d#comment-%d", issue.ID, comment.ID)).
		AssertCookie("zatudan_draft_posted", draftKey)

	updated, err := model.Find[models.Comment](client.Context(), comment.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Body != "edited **body**" || !updated.Edited() || updated.Version != 2 {
		t.Errorf("comment after edit = %+v, want trimmed edited body at version 2", updated)
	}

	client.Post(editURL, url.Values{
		"version": {"1"},
		"body":    {"stale write"},
	}).AssertStatus(http.StatusConflict)
}

func TestIssueCommentDeleteUsesLaravelRouteAndRecordsRemoveHint(t *testing.T) {
	client := tests.New(t)
	ws, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(client.Context())
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	issue := client.Create(factories.Issue.For(ws, "workspace"), func(issue *models.Issue) {
		issue.Title = "comment delete target"
		issue.Body = "body"
	})
	comment, err := actions.CreateComment(client.Context(), issue.ID, "delete this comment", 0)
	if err != nil {
		t.Fatal(err)
	}
	deleteURL := fmt.Sprintf("/w/default/issues/%d/comments/%d/delete", issue.ID, comment.ID)
	client.Get(deleteURL).AssertOK().
		AssertSee("delete this comment").
		AssertSee(`name="_token"`)

	before, err := actions.LatestChangeSeq(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.WithoutRedirects().Post(deleteURL, url.Values{}).
		AssertStatus(http.StatusSeeOther).
		AssertRedirect(fmt.Sprintf("/w/default/issues/%d", issue.ID))
	if _, err := model.Find[models.Comment](client.Context(), comment.ID); !db.IsNotFound(err) {
		t.Errorf("find comment after delete error = %v, want not found", err)
	}
	changes, err := actions.ListChanges(client.Context(), before)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].Topic != liveupdates.IssueTopic(issue.ID) || changes[0].Kind != liveupdates.KindRemove || changes[0].Target != comment.ID {
		t.Errorf("changes = %+v, want one issue comment remove hint", changes)
	}
}

func TestIssueCommentHideUnhideUseLaravelCSRFAndPartialFragments(t *testing.T) {
	client := tests.New(t)
	ws, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(client.Context())
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	issue := client.Create(factories.Issue.For(ws, "workspace"), func(issue *models.Issue) {
		issue.Title = "moderation target"
		issue.Body = "body"
	})
	comment, err := actions.CreateComment(client.Context(), issue.ID, "moderated **comment**", 0)
	if err != nil {
		t.Fatal(err)
	}
	detailURL := fmt.Sprintf("/w/default/issues/%d", issue.ID)
	hideURL := fmt.Sprintf("%s/comments/%d/hide", detailURL, comment.ID)
	unhideURL := fmt.Sprintf("%s/comments/%d/unhide", detailURL, comment.ID)
	client.Get(detailURL).AssertOK().AssertSee(`action="` + hideURL + `"`)
	partialClient := client.WithHeader("X-Partial", "1")

	beforeHide, err := actions.LatestChangeSeq(client.Context())
	if err != nil {
		t.Fatalf("LatestChangeSeq before hide: %v", err)
	}
	res := partialClient.Post(hideURL, url.Values{"reason": {moderation.HideReasonSpam}, "cause": {"moderation-mutation-1"}})
	res.AssertOK().
		AssertSee("marked as spam").
		AssertSee(`action="` + unhideURL + `"`).
		AssertSee(`name="_token"`)
	if !strings.HasPrefix(strings.TrimSpace(res.Body), `<li class="card comment comment-hidden" id="comment-`) {
		t.Fatalf("partial hide response is not the hidden comment fragment: %.160q", res.Body)
	}
	hideChanges, err := actions.ListChanges(client.Context(), beforeHide)
	if err != nil {
		t.Fatalf("ListChanges after hide: %v", err)
	}
	if len(hideChanges) != 1 || hideChanges[0].Cause != "moderation-mutation-1" {
		t.Fatalf("hide changes = %+v, want one change with cause moderation-mutation-1", hideChanges)
	}
	current, err := model.Find[models.Comment](client.Context(), comment.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !current.Hidden() || current.HiddenReason == nil || *current.HiddenReason != moderation.HideReasonSpam {
		t.Errorf("comment moderation = %+v, want hidden spam", current)
	}

	beforeUnhide, err := actions.LatestChangeSeq(client.Context())
	if err != nil {
		t.Fatalf("LatestChangeSeq before unhide: %v", err)
	}
	res = partialClient.Post(unhideURL, url.Values{"cause": {"moderation-mutation-2"}})
	res.AssertOK().
		AssertSee("moderated <strong>comment</strong>").
		AssertSee(`action="` + hideURL + `"`).
		AssertDontSee("comment-hidden")
	unhideChanges, err := actions.ListChanges(client.Context(), beforeUnhide)
	if err != nil {
		t.Fatalf("ListChanges after unhide: %v", err)
	}
	if len(unhideChanges) != 1 || unhideChanges[0].Cause != "moderation-mutation-2" {
		t.Fatalf("unhide changes = %+v, want one change with cause moderation-mutation-2", unhideChanges)
	}

	client.WithoutRedirects().Post(hideURL, url.Values{"reason": {moderation.HideReasonOutdated}}).
		AssertStatus(http.StatusSeeOther).
		AssertRedirect(fmt.Sprintf("%s#comment-%d", detailURL, comment.ID))
	client.Post(hideURL, url.Values{"reason": {"bogus"}}).AssertStatus(http.StatusBadRequest)
	client.Post(hideURL, url.Values{"reason": {moderation.HideReasonSpam}, "cause": {strings.Repeat("x", 129)}}).AssertStatus(http.StatusBadRequest)
	client.Post(unhideURL, url.Values{"cause": {strings.Repeat("x", 129)}}).AssertStatus(http.StatusBadRequest)
}

func TestIssueMarkdownUsesLaravelRoute(t *testing.T) {
	client := tests.New(t)
	ws, err := model.Query[models.Workspace]().Where("slug", "=", "default").First(client.Context())
	if err != nil {
		t.Fatalf("default workspace: %v", err)
	}
	issue := client.Create(factories.Issue.For(ws, "workspace"), func(issue *models.Issue) {
		issue.Title = "markdown target"
		issue.Body = "issue **body**"
	})
	if _, err := actions.CreateComment(client.Context(), issue.ID, "exported **comment**", 0); err != nil {
		t.Fatal(err)
	}

	res := client.Get(fmt.Sprintf("/w/default/issues/%d/markdown", issue.ID)).AssertOK().
		AssertHeader("Content-Type", "text/markdown; charset=utf-8").
		AssertSee("# markdown target").
		AssertSee("- **Workspace**: default").
		AssertSee("issue **body**").
		AssertSee("exported **comment**")
	if got := res.Header.Get("Content-Disposition"); !strings.Contains(got, "inline;") || !strings.Contains(got, fmt.Sprintf("issue-%d.md", issue.ID)) {
		t.Errorf("markdown disposition = %q", got)
	}
}

func TestIssueDetailEventsUseLaravelEventStream(t *testing.T) {
	database, err := bootstrap.OpenDatabase("sqlite:" + filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if err := seeders.EnsureMasterData(database.DB.Context(t.Context())); err != nil {
		t.Fatal(err)
	}
	legacy := fallback.NotFound()
	app, err := bootstrap.NewComparisonWithDatabase(legacy, nil, database)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	hub := applicationHub(t, app)
	srv := httptest.NewServer(bootstrap.FrontController(app, legacy))
	defer srv.Close()

	issue, err := actions.CreateIssue(database.DB.Context(t.Context()), 1, actions.IssueInput{Title: "event target", Body: "body"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	issueID := issue.ID
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+fmt.Sprintf("/w/default/issues/%d/events", issueID), nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := srv.Client().Do(req)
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
	hub.Publish(liveupdates.Change{Topic: liveupdates.IssueTopic(issueID), Kind: liveupdates.KindComment, Target: 77})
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
