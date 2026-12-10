package feature_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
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
	"github.com/podhmo/go-classic-mpa-sample/support/fallback"
	"github.com/podhmo/go-classic-mpa-sample/tests"
)

func workspaceBySlug(t *testing.T, ctx context.Context, slug string) models.Workspace {
	t.Helper()
	workspace, err := model.Query[models.Workspace]().Where("slug", "=", slug).First(ctx)
	if err != nil {
		t.Fatalf("workspace %q: %v", slug, err)
	}
	return workspace
}

func discussionCategoryBySlug(t *testing.T, ctx context.Context, slug string) models.DiscussionCategory {
	t.Helper()
	category, err := model.Query[models.DiscussionCategory]().Where("slug", "=", slug).First(ctx)
	if err != nil {
		t.Fatalf("discussion category %q: %v", slug, err)
	}
	return category
}

func discussionWithRelations(t *testing.T, ctx context.Context, id int64) models.Discussion {
	t.Helper()
	discussion, err := model.Query[models.Discussion]().
		With("category", "labels").
		WithExists("answer_threads").
		Where("id", "=", id).
		First(ctx)
	if err != nil {
		t.Fatalf("discussion %d: %v", id, err)
	}
	return discussion
}

func TestDiscussionEventsOutliveServerWriteTimeout(t *testing.T) {
	legacy := fallback.NotFound()
	app, err := bootstrap.NewComparison(legacy, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	hub := applicationHub(t, app)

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
	hub.Publish(liveupdates.Change{Topic: liveupdates.DiscussionsTopic, Kind: liveupdates.KindNew, Target: 100})

	select {
	case frame := <-frames:
		if !strings.Contains(frame, "event: new") {
			t.Fatalf("SSE frame after write timeout = %q, want new event", frame)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for SSE frame after write timeout")
	}
}

func TestDiscussionListLaravelFiltersPaginationAndLiveWiring(t *testing.T) {
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	general := discussionCategoryBySlug(t, client.Context(), "general")
	qa := discussionCategoryBySlug(t, client.Context(), "qa")
	label := client.Create(factories.Label.For("workspace", ws).State(factories.DiscussionLabel), func(label *models.Label) {
		label.Name = "migration"
		label.Color = "#123456"
	})

	var firstID int64
	for i := 0; i < 21; i++ {
		labels := []int64(nil)
		if i == 20 {
			labels = []int64{label.ID}
		}
		discussion, err := actions.CreateDiscussion(client.Context(), ws.ID, actions.DiscussionInput{
			Title:      fmt.Sprintf("filter-me discussion-%02d", i),
			Body:       "body",
			CategoryID: general.ID,
			LabelIDs:   labels,
		}, 0)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			firstID = discussion.ID
		}
	}
	qaDiscussion, err := actions.CreateDiscussion(client.Context(), ws.ID, actions.DiscussionInput{Title: "question in qa", Body: "body", CategoryID: qa.ID}, 0)
	if err != nil {
		t.Fatal(err)
	}
	thread, err := actions.CreateDiscussionThread(client.Context(), qaDiscussion.ID, "the answer", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := actions.SetThreadAnswer(client.Context(), qaDiscussion.ID, thread.ID, true); err != nil {
		t.Fatal(err)
	}

	res := client.Get("/w/default/discussions").AssertOK().
		AssertSee("Showing 1–20 of 22 discussions").
		AssertSee("Page 1 of 2").
		AssertSee(`href="/w/default/discussions?page=2"`).
		AssertSee(`data-live-discussions`).
		AssertSee(`/w/default/discussions/events`).
		AssertSee(`/w/default/discussions/fragments/list`).
		AssertSee(`live-discussions.js`).
		AssertSee(`search-highlight.js`).
		AssertSee(`pagination-transition.js`).
		AssertSee(`nav-menu.js`).
		AssertSee(`@view-transition`).
		AssertSee(`href="/w/default/discussions/new">New discussion</a>`)
	if got := res.Header.Get("Speculation-Rules"); !strings.HasPrefix(got, `"/static/speculation-rules.json?v=`) {
		t.Errorf("Speculation-Rules = %q, want quoted static rules URL", got)
	}

	client.Get("/w/default/discussions?sort=oldest&page=2").AssertOK().
		AssertSee("Showing 21–22 of 22 discussions").
		AssertSee("Page 2 of 2")
	client.Get("/w/default/discussions?sort=oldest").AssertOK().
		AssertSee(fmt.Sprintf("/w/default/discussions/%d", firstID))

	for path, want := range map[string]struct {
		count, text string
	}{
		"/w/default/discussions?category=qa":    {"Showing 1–1 of 1 discussions", "question in qa"},
		"/w/default/discussions?answered=yes":   {"Showing 1–1 of 1 discussions", "question in qa"},
		"/w/default/discussions?answered=no":    {"Showing 1–20 of 21 discussions", "filter-me discussion-20"},
		"/w/default/discussions?q=filter-me":    {"Showing 1–20 of 21 discussions", "filter-me discussion-20"},
		"/w/default/discussions?q=+filter-me+":  {"Showing 1–20 of 21 discussions", "filter-me discussion-20"},
		"/w/default/discussions?answered=bogus": {"Showing 1–20 of 22 discussions", "filter-me discussion-20"},
	} {
		client.Get(path).AssertOK().
			AssertSee(want.count).
			AssertSee(want.text)
	}

	client.Get("/w/default/discussions?sort=bogus&page=abc").AssertOK().
		AssertSee("Showing 1–20 of 22 discussions").
		AssertDontSee("filter-me discussion-00")

	client.Get("/w/default/discussions?page=999").AssertOK().
		AssertSee("Showing 21–22 of 22 discussions").
		AssertSee("Page 2 of 2")

	client.Get("/w/default/discussions/fragments/list?answered=yes").AssertOK().
		AssertSee(`id="discussion-list"`).
		AssertSee("question in qa").
		AssertSee("badge-answered").
		AssertDontSee("<!DOCTYPE").
		AssertDontSee("site-header")
}

func TestDiscussionCreateUsesLaravelRoutes(t *testing.T) {
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	category := discussionCategoryBySlug(t, client.Context(), "general")
	labelA := client.Create(factories.Label.For("workspace", ws).State(factories.DiscussionLabel), func(label *models.Label) {
		label.Name = "migration-a"
		label.Color = "#123456"
	})
	labelB := client.Create(factories.Label.For("workspace", ws).State(factories.DiscussionLabel), func(label *models.Label) {
		label.Name = "migration-b"
		label.Color = "#654321"
	})

	client.Get("/w/default/discussions/new").AssertOK().
		AssertSee(`action="/w/default/discussions"`).
		AssertSee(`page-form.js`).
		AssertSee(`name="label_id[]"`).
		AssertSee(`data-error="f-title-error"`).
		AssertSee(`href="/w/default/discussions/new">New discussion</a>`)

	draftKey := "draft:anonymous:/w/default/discussions:f-body"
	res := client.WithoutRedirects().Post("/w/default/discussions", url.Values{
		"title":       {"  Laravel discussion  "},
		"body":        {"created **bold**"},
		"category_id": {strconv.FormatInt(category.ID, 10)},
		"label_id[]":  {strconv.FormatInt(labelA.ID, 10), strconv.FormatInt(labelA.ID, 10), strconv.FormatInt(labelB.ID, 10), "bogus"},
		"draft_key":   {draftKey},
	})
	res.AssertStatus(http.StatusSeeOther).AssertCookie("zatudan_draft_posted", draftKey)
	location := res.Header.Get("Location")
	if !strings.HasPrefix(location, "/w/default/discussions/") {
		t.Fatalf("create Location = %q, want discussion detail", location)
	}

	id, err := strconv.ParseInt(strings.TrimPrefix(location, "/w/default/discussions/"), 10, 64)
	if err != nil {
		t.Fatalf("parse created id from %q: %v", location, err)
	}
	created := discussionWithRelations(t, client.Context(), id)
	if created.Title != "Laravel discussion" || created.Body != "created **bold**" || created.Category.ID != category.ID || created.Version != 1 {
		t.Errorf("created discussion mismatch: %+v", created)
	}
	if len(created.Labels) != 2 {
		t.Errorf("created labels = %+v, want two valid labels", created.Labels)
	}

	changes, err := actions.ListChanges(client.Context(), 0)
	if err != nil {
		t.Fatalf("ListChanges: %v", err)
	}
	if len(changes) != 2 {
		t.Fatalf("create changes = %#v, want discussions/new and workspaces/edit hints", changes)
	}
	if changes[0].Topic != liveupdates.DiscussionsTopic || changes[0].Kind != liveupdates.KindNew || changes[0].Target != id {
		t.Errorf("first create change = %#v, want discussions/new for %d", changes[0], id)
	}
	if changes[1].Topic != liveupdates.WorkspacesTopic || changes[1].Kind != liveupdates.KindEdit || changes[1].Target != created.WorkspaceID {
		t.Errorf("second create change = %#v, want workspaces/edit for %d", changes[1], created.WorkspaceID)
	}
}

func TestDiscussionCreateValidationRedirectsBackWithOldInput(t *testing.T) {
	client := tests.New(t)
	formURL := "/w/default/discussions/new"
	client.Get(formURL).AssertOK()

	res := client.WithoutRedirects().From(formURL).Post("/w/default/discussions", url.Values{
		"title":       {"   "},
		"body":        {"keep me"},
		"category_id": {""},
	})
	res.AssertRedirectBackWithErrors("title", "category_id")
	res.AssertCookieMissing("zatudan_draft_posted")

	client.Get(formURL).AssertOK().
		AssertSee("Title is required.").
		AssertSee("Category is required.").
		AssertSee(`>keep me</textarea>`).
		AssertSee(`aria-invalid="true"`)

	client.WithoutRedirects().From(formURL).Post("/w/default/discussions", url.Values{
		"title":       {"unknown category"},
		"body":        {"keep me"},
		"category_id": {"999999"},
	}).AssertRedirectBackWithErrors("category_id")
	client.Get(formURL).AssertOK().
		AssertSee("Category is required.").
		AssertSee(`value="unknown category"`)
}

func TestDiscussionCreatePartialPostUses422FormFragment(t *testing.T) {
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	label := client.Create(factories.Label.For("workspace", ws).State(factories.DiscussionLabel), func(label *models.Label) {
		label.Name = "partial-discussion"
		label.Color = "#123456"
	})
	client.Get("/w/default/discussions/new").AssertOK().
		AssertSee(`data-partial`).
		AssertSee(`partial-submit.js`)

	res := client.WithHeader("X-Partial", "1").Post("/w/default/discussions", url.Values{
		"title":      {""},
		"body":       {"keep the partial draft"},
		"label_id[]": {strconv.FormatInt(label.ID, 10)},
	})
	res.AssertStatus(http.StatusUnprocessableEntity).
		AssertSee("Title is required.").
		AssertSee("Category is required.").
		AssertSee(`>keep the partial draft</textarea>`).
		AssertSee(fmt.Sprintf(`value="%d" checked`, label.ID)).
		AssertSee(`aria-invalid="true"`).
		AssertDontSee("<!DOCTYPE").
		AssertDontSee("site-header")
	if !strings.HasPrefix(strings.TrimSpace(res.Body), "<form") {
		t.Fatalf("422 partial response must start with the re-rendered form: %.160q", res.Body)
	}
}

func TestDiscussionCreatePartialPostReturnsRedirectFragment(t *testing.T) {
	client := tests.New(t)
	category := discussionCategoryBySlug(t, client.Context(), "general")
	client.Get("/w/default/discussions/new").AssertOK()

	draftKey := "draft:anonymous:/w/default/discussions:f-body"
	res := client.WithHeader("X-Partial", "1").Post("/w/default/discussions", url.Values{
		"title":       {"partial created discussion"},
		"body":        {"created through a fragment"},
		"category_id": {strconv.FormatInt(category.ID, 10)},
		"draft_key":   {draftKey},
	})
	res.AssertOK().
		AssertSee(`<div id="discussion-form-content" data-partial-redirect="/w/default/discussions/`).
		AssertDontSee("<!DOCTYPE").
		AssertDontSee("site-header").
		AssertCookie("zatudan_draft_posted", draftKey)

	created, err := model.Query[models.Discussion]().Where("title", "=", "partial created discussion").First(client.Context())
	if err != nil {
		t.Fatalf("created discussion: %v", err)
	}
	if created.Body != "created through a fragment" {
		t.Errorf("created discussion mismatch: %+v", created)
	}
}

func TestDiscussionEditUsesLaravelRoutes(t *testing.T) {
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	general := discussionCategoryBySlug(t, client.Context(), "general")
	ideas := discussionCategoryBySlug(t, client.Context(), "ideas")
	label := client.Create(factories.Label.For("workspace", ws).State(factories.DiscussionLabel), func(label *models.Label) {
		label.Name = "edit-label"
		label.Color = "#123456"
	})
	discussion, err := actions.CreateDiscussion(client.Context(), ws.ID, actions.DiscussionInput{
		Title:      "before edit",
		Body:       "before **body**",
		CategoryID: general.ID,
		LabelIDs:   []int64{label.ID},
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	editURL := fmt.Sprintf("/w/default/discussions/%d/edit", discussion.ID)

	client.Get(editURL).AssertOK().
		AssertSee(`action="/w/default/discussions/` + strconv.FormatInt(discussion.ID, 10) + `/edit"`).
		AssertSee(`value="before edit"`).
		AssertSee(`before **body**`).
		AssertSee(`name="version" value="1"`).
		AssertSee(`name="label_id[]"`).
		AssertSee(`page-form.js`).
		AssertSee(`partial-submit.js`)

	draftKey := "draft:anonymous:/w/default/discussions/" + strconv.FormatInt(discussion.ID, 10) + "/edit:f-body"
	res := client.WithoutRedirects().Post(editURL, url.Values{
		"title":       {"after edit"},
		"body":        {"after **body**"},
		"category_id": {strconv.FormatInt(ideas.ID, 10)},
		"version":     {"1"},
		"draft_key":   {draftKey},
	})
	res.AssertStatus(http.StatusSeeOther).
		AssertRedirect(fmt.Sprintf("/w/default/discussions/%d", discussion.ID)).
		AssertCookie("zatudan_draft_posted", draftKey)

	updated := discussionWithRelations(t, client.Context(), discussion.ID)
	if updated.Title != "after edit" || updated.Body != "after **body**" || updated.Category.ID != ideas.ID || updated.Version != 2 {
		t.Errorf("updated discussion mismatch: %+v", updated)
	}
	if len(updated.Labels) != 0 {
		t.Errorf("unchecked labels should be replaced, got %+v", updated.Labels)
	}
}

func TestDiscussionEditValidationAndConflict(t *testing.T) {
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	category := discussionCategoryBySlug(t, client.Context(), "general")
	discussion, err := actions.CreateDiscussion(client.Context(), ws.ID, actions.DiscussionInput{Title: "validation target", Body: "before", CategoryID: category.ID}, 0)
	if err != nil {
		t.Fatal(err)
	}
	editURL := fmt.Sprintf("/w/default/discussions/%d/edit", discussion.ID)
	client.Get(editURL).AssertOK()

	client.WithoutRedirects().From(editURL).Post(editURL, url.Values{
		"title":       {""},
		"body":        {"edited draft"},
		"category_id": {strconv.FormatInt(category.ID, 10)},
		"version":     {"1"},
	}).AssertRedirectBackWithErrors("title")
	client.Get(editURL).AssertOK().
		AssertSee("Title is required.").
		AssertSee(`>edited draft</textarea>`)

	if err := actions.UpdateDiscussion(client.Context(), discussion.ID, actions.DiscussionInput{Title: "someone else", Body: "concurrent", CategoryID: category.ID}); err != nil {
		t.Fatal(err)
	}
	client.Post(editURL, url.Values{
		"title":       {"stale write"},
		"body":        {"stale"},
		"category_id": {strconv.FormatInt(category.ID, 10)},
		"version":     {"1"},
	}).AssertStatus(http.StatusConflict)
}

func TestDiscussionEditMovingToOpenClearsAnswerThroughModelAction(t *testing.T) {
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	qa := discussionCategoryBySlug(t, client.Context(), "qa")
	open := discussionCategoryBySlug(t, client.Context(), "general")
	discussion, err := actions.CreateDiscussion(client.Context(), ws.ID, actions.DiscussionInput{Title: "answered question", Body: "body", CategoryID: qa.ID}, 0)
	if err != nil {
		t.Fatal(err)
	}
	thread, err := actions.CreateDiscussionThread(client.Context(), discussion.ID, "answer", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := actions.SetThreadAnswer(client.Context(), discussion.ID, thread.ID, true); err != nil {
		t.Fatal(err)
	}

	editURL := fmt.Sprintf("/w/default/discussions/%d/edit", discussion.ID)
	client.Get(editURL).AssertOK()
	before, err := actions.LatestChangeSeq(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.WithoutRedirects().Post(editURL, url.Values{
		"title":       {"answered question"},
		"body":        {"body"},
		"category_id": {strconv.FormatInt(open.ID, 10)},
		"version":     {"1"},
	}).AssertStatus(http.StatusSeeOther)

	updated := discussionWithRelations(t, client.Context(), discussion.ID)
	if updated.Category.ID != open.ID || updated.Answered {
		t.Fatalf("updated discussion = %+v, want open category without answer", updated)
	}

	changes, err := actions.ListChanges(client.Context(), before)
	if err != nil {
		t.Fatal(err)
	}
	var resync bool
	for _, change := range changes {
		if change.Topic == liveupdates.DiscussionTopic(discussion.ID) && change.Kind == liveupdates.KindResync && change.Target == discussion.ID {
			resync = true
		}
	}
	if !resync {
		t.Fatalf("moving to open did not record discussion resync hint: %#v", changes)
	}
}

func TestDiscussionDeleteUsesLaravelRoutes(t *testing.T) {
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	category := discussionCategoryBySlug(t, client.Context(), "general")
	discussion := client.Create(factories.Discussion.For("workspace", ws).For("category", category), func(discussion *models.Discussion) {
		discussion.Title = "delete me"
		discussion.Body = "body"
	})
	deleteURL := fmt.Sprintf("/w/default/discussions/%d/delete", discussion.ID)

	client.Get(deleteURL).AssertOK().
		AssertSee("Are you sure you want to delete")
	client.WithoutRedirects().Post(deleteURL, url.Values{}).
		AssertStatus(http.StatusSeeOther).
		AssertRedirect("/w/default/discussions")
	if _, err := model.Find[models.Discussion](client.Context(), discussion.ID); !db.IsNotFound(err) {
		t.Errorf("find discussion after delete error = %v, want not found", err)
	}
}

func TestDiscussionEventsUsesLaravelEventStream(t *testing.T) {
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
	hub.Publish(liveupdates.Change{Topic: liveupdates.DiscussionsTopic, Kind: liveupdates.KindEdit, Target: 99})

	select {
	case frame := <-frames:
		if !strings.Contains(frame, "event: edit") {
			t.Fatalf("SSE frame = %q, want edit hint on discussions", frame)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for SSE frame")
	}
}
