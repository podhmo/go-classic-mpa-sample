package feature_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/bootstrap"
	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
)

func TestDiscussionEventsOutliveServerWriteTimeout(t *testing.T) {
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
	if created.Title != "Laravel discussion" || created.Body != "created **bold**" || created.Category.ID != categoryID || created.Version != 1 {
		t.Errorf("created discussion mismatch: %+v", created)
	}
	if len(created.Labels) != 2 {
		t.Errorf("created labels = %+v, want two valid labels", created.Labels)
	}

	changes, err := st.ListChanges(t.Context(), 0)
	if err != nil {
		t.Fatalf("ListChanges: %v", err)
	}
	if len(changes) != 2 {
		t.Fatalf("create changes = %#v, want discussions/new and workspaces/edit hints", changes)
	}
	if changes[0].Topic != events.DiscussionsTopic || changes[0].Kind != events.KindNew || changes[0].Target != id {
		t.Errorf("first create change = %#v, want discussions/new for %d", changes[0], id)
	}
	if changes[1].Topic != events.WorkspacesTopic || changes[1].Kind != events.KindEdit || changes[1].Target != created.WorkspaceID {
		t.Errorf("second create change = %#v, want workspaces/edit for %d", changes[1], created.WorkspaceID)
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

func TestDiscussionEditMovingToOpenClearsAnswerThroughModelAction(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	qaID := discussionCategoryID(t, st, store.CategoryFormatQA)
	openID := discussionCategoryID(t, st, store.CategoryFormatOpen)
	discussionID, err := st.CreateDiscussion(t.Context(), 1, store.DiscussionInput{Title: "answered question", Body: "body", CategoryID: qaID}, 0)
	if err != nil {
		t.Fatal(err)
	}
	threadID, err := st.CreateDiscussionThread(t.Context(), discussionID, "answer", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetThreadAnswer(t.Context(), discussionID, threadID, true); err != nil {
		t.Fatal(err)
	}

	path := fmt.Sprintf("/w/default/discussions/%d/edit", discussionID)
	res, err := client.Get(srv.URL + path)
	if err != nil {
		t.Fatalf("GET edit: %v", err)
	}
	token := csrfToken(t, readBody(t, res))
	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":      {token},
		"title":       {"answered question"},
		"body":        {"body"},
		"category_id": {strconv.FormatInt(openID, 10)},
		"version":     {"1"},
	})
	if err != nil {
		t.Fatalf("POST edit: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("edit status = %d, want 303", res.StatusCode)
	}
	updated, err := st.GetDiscussion(t.Context(), discussionID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Category.ID != openID || updated.Answered {
		t.Fatalf("updated discussion = %+v, want open category without answer", updated)
	}

	changes, err := st.ListChanges(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	var resync bool
	for _, change := range changes {
		if change.Topic == events.DiscussionTopic(discussionID) && change.Kind == events.KindResync && change.Target == discussionID {
			resync = true
		}
	}
	if !resync {
		t.Fatalf("moving to open did not record discussion resync hint: %#v", changes)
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
