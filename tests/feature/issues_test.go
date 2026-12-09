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
	if created.Title != "Laravel issue" || created.Body != "created **bold**" || created.Status != store.StatusOpen || created.Version != 1 {
		t.Errorf("created issue mismatch: %+v", created)
	}
	if len(created.Labels) != 2 {
		t.Errorf("created labels = %+v, want two valid labels", created.Labels)
	}
	if created.Author == nil || created.Author.ID != userID || created.Author.Name != "alice" {
		t.Errorf("created author = %+v, want alice (%d)", created.Author, userID)
	}

	changes, err := st.ListChanges(t.Context(), 0)
	if err != nil {
		t.Fatalf("ListChanges: %v", err)
	}
	if len(changes) != 2 {
		t.Fatalf("create changes = %#v, want issues/new and workspaces/edit hints", changes)
	}
	if changes[0].Topic != events.IssuesTopic || changes[0].Kind != events.KindNew || changes[0].Target != id {
		t.Errorf("first create change = %#v, want issues/new for %d", changes[0], id)
	}
	if changes[1].Topic != events.WorkspacesTopic || changes[1].Kind != events.KindEdit || changes[1].Target != created.WorkspaceID {
		t.Errorf("second create change = %#v, want workspaces/edit for %d", changes[1], created.WorkspaceID)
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

func TestIssueDetailUsesLaravelRouteAndRendersSharedContract(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	labelID, err := st.CreateLabel(t.Context(), 1, store.KindLabelIssue, store.LabelInput{Name: "detail-label", Color: "#2468ce"})
	if err != nil {
		t.Fatal(err)
	}
	linkedID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "linked target", Body: "target"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{
		Title:    "detail **title**",
		Body:     "body with **bold** and #" + strconv.FormatInt(linkedID, 10),
		LabelIDs: []int64{labelID},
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
		`style="--label-color: #2468ce"`,
		`>detail-label</a>`,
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
	updatedAt := issue.UpdatedAt
	res, err = client.PostForm(srv.URL+detailPath+"/status", url.Values{
		"_token": {token},
		"status": {"open"},
	})
	if err != nil {
		t.Fatalf("POST same status: %v", err)
	}
	_ = readBody(t, res)
	issue, err = st.GetIssue(t.Context(), issueID)
	if err != nil {
		t.Fatal(err)
	}
	if !issue.UpdatedAt.Equal(updatedAt) {
		t.Fatalf("same-status POST updated_at = %v, want unchanged %v", issue.UpdatedAt, updatedAt)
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
	if comment.Body != "first **comment**" || comment.Version != 1 {
		t.Errorf("comment body/version = %q/%d, want trimmed body and initial version", comment.Body, comment.Version)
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
	database, err := bootstrap.OpenDatabase("sqlite:" + filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	st := database.Store
	if err := st.SeedMasterData(t.Context()); err != nil {
		t.Fatal(err)
	}
	hub := events.NewHub()
	legacy := legacyweb.New(st)
	app, err := bootstrap.NewWithDatabase(st, legacy, nil, hub, database)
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
