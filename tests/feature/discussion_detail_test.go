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

	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/bootstrap"
	"github.com/podhmo/go-classic-mpa-sample/database/factories"
	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/inputlimits"
	"github.com/podhmo/go-classic-mpa-sample/tests"
)

func discussionCategoryID(t *testing.T, st *store.Store, format string) int64 {
	t.Helper()
	categories, err := st.ListDiscussionCategories(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, category := range categories {
		if category.Format == format {
			return category.ID
		}
	}
	t.Fatalf("no discussion category with format %q", format)
	return 0
}

func TestDiscussionDetailAndFragmentsUseLaravelRenderers(t *testing.T) {
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	qa := discussionCategoryBySlug(t, client.Context(), "qa")
	discussion := client.Create(factories.Discussion.For("workspace", ws).For("category", qa), func(discussion *models.Discussion) {
		discussion.Title = "detail **question**"
		discussion.Body = "question **body**"
	})
	threadA, err := actions.CreateDiscussionThread(client.Context(), discussion.ID, "first **thread**", 0)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := actions.CreateDiscussionReply(client.Context(), discussion.ID, threadA.ID, "nested **reply**", 0)
	if err != nil {
		t.Fatal(err)
	}
	threadB, err := actions.CreateDiscussionThread(client.Context(), discussion.ID, "accepted **answer**", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := actions.SetThreadAnswer(client.Context(), discussion.ID, threadB.ID, true); err != nil {
		t.Fatal(err)
	}

	detailURL := fmt.Sprintf("/w/default/discussions/%d", discussion.ID)
	client.Get(detailURL).AssertOK().
		AssertSee(`page-detail.js`).
		AssertSee(`<article class="card issue-detail" id="discussion-article">`).
		AssertSee(`question <strong>body</strong>`).
		AssertSee(fmt.Sprintf(`data-live-events="/w/default/discussions/%d/events"`, discussion.ID)).
		AssertSee(fmt.Sprintf(`data-live-fragments="/w/default/discussions/%d/fragments"`, discussion.ID)).
		AssertSee(fmt.Sprintf(`action="/w/default/discussions/%d/comments"`, discussion.ID)).
		AssertSee(fmt.Sprintf(`id="thread-%d"`, threadA.ID)).
		AssertSee(fmt.Sprintf(`id="thread-%d"`, threadB.ID)).
		AssertSee(fmt.Sprintf(`id="comment-%d"`, reply.ID)).
		AssertSee(`first <strong>thread</strong>`).
		AssertSee(`nested <strong>reply</strong>`).
		AssertSee(`badge badge-answer`).
		AssertSee(`name="_token"`).
		AssertSee(fmt.Sprintf(`data-url="/w/default/discussions/%d/markdown"`, discussion.ID))

	res := client.Get(detailURL + "/fragments/article").AssertOK().
		AssertSee(`name="_token"`).
		AssertDontSee("<!DOCTYPE")
	if !strings.HasPrefix(strings.TrimSpace(res.Body), `<article class="card issue-detail" id="discussion-article">`) {
		t.Fatalf("article fragment has unexpected shape: %.160q", res.Body)
	}

	res = client.Get(detailURL + "/fragments/threads?ids=" + strconv.FormatInt(threadB.ID, 10)).AssertOK().
		AssertSee(fmt.Sprintf(`id="thread-%d"`, threadB.ID)).
		AssertSee("accepted <strong>answer</strong>").
		AssertDontSee(fmt.Sprintf(`id="thread-%d"`, threadA.ID))
	if !strings.HasPrefix(strings.TrimSpace(res.Body), `<p class="issue-meta" id="discussion-meta" data-swap>`) {
		t.Fatalf("threads fragment does not start with meta swap node: %.160q", res.Body)
	}

	res = client.Get(detailURL + "/fragments/replies?thread=" + strconv.FormatInt(threadA.ID, 10) + "&ids=" + strconv.FormatInt(reply.ID, 10)).AssertOK().
		AssertSee(fmt.Sprintf(`id="comment-%d"`, reply.ID)).
		AssertSee("nested <strong>reply</strong>")
	if !strings.HasPrefix(strings.TrimSpace(res.Body), `<p class="issue-meta" id="discussion-meta" data-swap>`) {
		t.Fatalf("replies fragment does not start with meta swap node: %.160q", res.Body)
	}

	client.Get(detailURL + "/fragments/threads?ids=bogus").AssertStatus(http.StatusBadRequest)
	client.Get(fmt.Sprintf("/w/default/discussions/%d", discussion.ID+999)).AssertNotFound()
}

func TestDiscussionThreadAndReplyPostsUseLaravelContracts(t *testing.T) {
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	general := discussionCategoryBySlug(t, client.Context(), "general")
	discussion := client.Create(factories.Discussion.For("workspace", ws).For("category", general), func(discussion *models.Discussion) {
		discussion.Title = "post target"
		discussion.Body = "body"
	})
	thread, err := actions.CreateDiscussionThread(client.Context(), discussion.ID, "parent thread", 0)
	if err != nil {
		t.Fatal(err)
	}
	detailURL := fmt.Sprintf("/w/default/discussions/%d", discussion.ID)
	client.Get(detailURL).AssertOK()
	partialClient := client.WithHeader("X-Partial", "1")

	tooLong := strings.Repeat("x", inputlimits.MaxBodyRunes+1)
	replyBag := fmt.Sprintf("reply-%d", thread.ID)
	res := partialClient.Post(detailURL+"/comments", url.Values{
		"_form":     {replyBag},
		"thread_id": {strconv.FormatInt(thread.ID, 10)},
		"body":      {tooLong},
	})
	res.AssertStatus(http.StatusUnprocessableEntity).
		AssertSee("Body must be").
		AssertSee(`aria-invalid="true"`).
		AssertSee(strings.Repeat("x", 80)).
		AssertSee(`name="_token"`)
	if !strings.HasPrefix(strings.TrimSpace(res.Body), `<form method="post"`) {
		t.Fatalf("422 partial response must start with the reply form: %.160q", res.Body)
	}

	client.Get(detailURL).AssertOK().
		AssertDontSee(strings.Repeat("x", 80))

	res = partialClient.Post(detailURL+"/comments", url.Values{
		"_form":     {replyBag},
		"thread_id": {strconv.FormatInt(thread.ID, 10)},
		"body":      {"  partial **reply**  "},
	})
	res.AssertOK().
		AssertSee(`<li class="card comment comment-reply"`).
		AssertSee(`partial <strong>reply</strong>`).
		AssertSee(`name="_token"`)
	if !strings.HasPrefix(strings.TrimSpace(res.Body), `<p class="issue-meta" id="discussion-meta" data-swap>`) {
		t.Fatalf("partial reply append does not start with meta swap node: %.160q", res.Body)
	}

	before, err := actions.LatestChangeSeq(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	res = client.WithoutRedirects().Post(detailURL+"/comments", url.Values{
		"_form": {"thread"},
		"body":  {"  top-level **thread**  "},
	})
	res.AssertStatus(http.StatusSeeOther)
	location := res.Header.Get("Location")
	if !strings.HasPrefix(location, detailURL+"#thread-") {
		t.Fatalf("top-level thread redirect = %q, want thread anchor", location)
	}
	createdThreadID, err := strconv.ParseInt(strings.TrimPrefix(location, detailURL+"#thread-"), 10, 64)
	if err != nil {
		t.Fatalf("parse created thread id from %q: %v", location, err)
	}
	createdThread, err := model.Find[models.DiscussionThread](client.Context(), createdThreadID)
	if err != nil {
		t.Fatal(err)
	}
	if createdThread.Version != 1 || createdThread.Body != "top-level **thread**" {
		t.Fatalf("created thread = %+v, want trimmed body at initial version 1", createdThread)
	}
	changes, err := actions.ListChanges(client.Context(), before)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].Topic != events.DiscussionTopic(discussion.ID) || changes[0].Kind != events.KindThread {
		t.Errorf("changes = %+v, want one discussion thread hint", changes)
	}

	res = partialClient.Post(detailURL+"/comments", url.Values{
		"_form":     {replyBag},
		"thread_id": {"bogus"},
		"body":      {"valid body"},
	})
	res.AssertStatus(http.StatusUnprocessableEntity).
		AssertSee(`id="comment-body"`).
		AssertSee("Invalid reply target.").
		AssertDontSee(`id="reply-body-`)

	client.WithoutRedirects().Post(detailURL+"/comments", url.Values{
		"_form":     {replyBag},
		"thread_id": {strconv.FormatInt(thread.ID, 10)},
		"body":      {tooLong},
	}).AssertRedirect(fmt.Sprintf("%s#thread-%d", detailURL, thread.ID)).
		AssertInvalidIn(replyBag, "body")
	client.Get(detailURL).AssertOK().
		AssertSee(`<details class="reply-details" open>`).
		AssertSee("Body must be").
		AssertSee(strings.Repeat("x", 80))

	client.WithHeader("Sec-Fetch-Site", "cross-site").Post(detailURL+"/comments", url.Values{"body": {"csrfless"}}).
		AssertStatus(http.StatusForbidden).
		AssertHeader("X-CSRF-Error", "token-mismatch")
}

func TestDiscussionAnswerMarkUsesLaravelPartialSwap(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	qaID := discussionCategoryID(t, st, store.CategoryFormatQA)
	discussionID, err := st.CreateDiscussion(t.Context(), 1, store.DiscussionInput{Title: "answer target", Body: "body", CategoryID: qaID}, 0)
	if err != nil {
		t.Fatal(err)
	}
	threadA, err := st.CreateDiscussionThread(t.Context(), discussionID, "first answer candidate", 0)
	if err != nil {
		t.Fatal(err)
	}
	threadB, err := st.CreateDiscussionThread(t.Context(), discussionID, "second answer candidate", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetThreadAnswer(t.Context(), discussionID, threadA, true); err != nil {
		t.Fatal(err)
	}
	detailPath := fmt.Sprintf("/w/default/discussions/%d", discussionID)
	res, err := client.Get(srv.URL + detailPath)
	if err != nil {
		t.Fatalf("GET detail: %v", err)
	}
	token := csrfToken(t, readBody(t, res))

	answerPath := fmt.Sprintf("%s/comments/%d/answer", detailPath, threadB)
	res, err = client.PostForm(srv.URL+answerPath, url.Values{"answer": {"1"}})
	if err != nil {
		t.Fatalf("POST answer without CSRF: %v", err)
	}
	_ = readBody(t, res)
	assertCSRFMismatch(t, res)

	res = postPartialForm(t, client, srv.URL+answerPath, url.Values{
		"_token": {token},
		"answer": {"1"},
	})
	fragment := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("partial answer status = %d, want 200: %.200q", res.StatusCode, fragment)
	}
	if !strings.HasPrefix(strings.TrimSpace(fragment), `<p class="issue-meta" id="discussion-meta" data-swap>`) {
		t.Fatalf("answer swap does not start with meta swap node: %.160q", fragment)
	}
	for _, want := range []string{fmt.Sprintf(`id="thread-%d"`, threadA), fmt.Sprintf(`id="thread-%d"`, threadB), `name="_token"`} {
		if !strings.Contains(fragment, want) {
			t.Errorf("answer swap missing %q", want)
		}
	}
	threads, err := st.ListDiscussionThreads(t.Context(), discussionID)
	if err != nil {
		t.Fatal(err)
	}
	if findDiscussionThread(threads, threadA).IsAnswer || !findDiscussionThread(threads, threadB).IsAnswer {
		t.Errorf("answer state did not move to thread %d", threadB)
	}

	res, err = client.PostForm(srv.URL+answerPath, url.Values{
		"_token": {token},
		"answer": {"bogus"},
	})
	if err != nil {
		t.Fatalf("POST invalid answer: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid answer status = %d, want 400", res.StatusCode)
	}
}

func TestDiscussionModerationUsesNestedLaravelRoutes(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	generalID := discussionCategoryID(t, st, store.CategoryFormatOpen)
	discussionID, err := st.CreateDiscussion(t.Context(), 1, store.DiscussionInput{Title: "moderation target", Body: "body", CategoryID: generalID}, 0)
	if err != nil {
		t.Fatal(err)
	}
	otherDiscussionID, err := st.CreateDiscussion(t.Context(), 1, store.DiscussionInput{Title: "other discussion", Body: "body", CategoryID: generalID}, 0)
	if err != nil {
		t.Fatal(err)
	}
	otherThreadID, err := st.CreateDiscussionThread(t.Context(), otherDiscussionID, "other thread", 0)
	if err != nil {
		t.Fatal(err)
	}
	threadID, err := st.CreateDiscussionThread(t.Context(), discussionID, "original **thread**", 0)
	if err != nil {
		t.Fatal(err)
	}
	replyID, err := st.CreateDiscussionComment(t.Context(), discussionID, threadID, "original **reply**", 0)
	if err != nil {
		t.Fatal(err)
	}
	detailPath := fmt.Sprintf("/w/default/discussions/%d", discussionID)

	editPath := fmt.Sprintf("%s/threads/%d/edit", detailPath, threadID)
	res, err := client.Get(srv.URL + editPath)
	if err != nil {
		t.Fatalf("GET thread edit: %v", err)
	}
	formHTML := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET thread edit status = %d, want 200: %.200q", res.StatusCode, formHTML)
	}
	for _, want := range []string{`name="_token"`, `name="version" value="1"`, "original **thread**", `page-form.js`} {
		if !strings.Contains(formHTML, want) {
			t.Errorf("thread edit form missing %q", want)
		}
	}
	token := csrfToken(t, formHTML)

	res, err = client.PostForm(srv.URL+editPath, url.Values{
		"_token":    {token},
		"body":      {"edited **thread**"},
		"version":   {"1"},
		"draft_key": {"draft:anonymous:thread"},
	})
	if err != nil {
		t.Fatalf("POST thread edit: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("thread edit status = %d, want 303", res.StatusCode)
	}
	if got := res.Header.Get("Location"); got != fmt.Sprintf("%s#thread-%d", detailPath, threadID) {
		t.Errorf("thread edit redirect = %q", got)
	}
	var sawDraftCleanup bool
	for _, cookie := range res.Cookies() {
		if cookie.Name == "zatudan_draft_posted" && cookie.Value == url.QueryEscape("draft:anonymous:thread") {
			sawDraftCleanup = true
		}
	}
	if !sawDraftCleanup {
		t.Errorf("thread edit did not set the draft cleanup cookie")
	}
	threads, err := st.ListDiscussionThreads(t.Context(), discussionID)
	if err != nil {
		t.Fatal(err)
	}
	thread := findDiscussionThread(threads, threadID)
	if thread.Body != "edited **thread**" || !thread.Edited() {
		t.Errorf("edited thread = %+v", thread)
	}

	res, err = client.PostForm(srv.URL+editPath, url.Values{
		"_token":  {token},
		"body":    {"missing version"},
		"version": {"0"},
	})
	if err != nil {
		t.Fatalf("POST missing-version thread edit: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("missing-version thread edit status = %d, want 409", res.StatusCode)
	}

	replyEditPath := fmt.Sprintf("%s/threads/%d/comments/%d/edit", detailPath, threadID, replyID)
	res, err = client.Get(srv.URL + replyEditPath)
	if err != nil {
		t.Fatalf("GET reply edit: %v", err)
	}
	replyForm := readBody(t, res)
	if res.StatusCode != http.StatusOK || !strings.Contains(replyForm, "original **reply**") {
		t.Fatalf("reply edit status/body = %d/%.160q", res.StatusCode, replyForm)
	}
	res, err = client.PostForm(srv.URL+replyEditPath, url.Values{
		"_token":  {token},
		"body":    {"edited **reply**"},
		"version": {"1"},
	})
	if err != nil {
		t.Fatalf("POST reply edit: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("reply edit status = %d, want 303", res.StatusCode)
	}

	res = postPartialForm(t, client, fmt.Sprintf("%s/threads/%d/hide", srv.URL+detailPath, threadID), url.Values{
		"_token": {token},
		"reason": {store.HideReasonSpam},
	})
	fragment := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("partial thread hide status = %d, want 200: %.200q", res.StatusCode, fragment)
	}
	if !strings.HasPrefix(strings.TrimSpace(fragment), fmt.Sprintf(`<li class="card comment comment-hidden" id="thread-%d">`, threadID)) {
		t.Fatalf("thread hide fragment has unexpected shape: %.160q", fragment)
	}
	if !strings.Contains(fragment, "was marked as spam") || !strings.Contains(fragment, `name="_token"`) {
		t.Errorf("thread hide fragment does not render the hidden state and replacement form token")
	}

	res = postPartialForm(t, client, fmt.Sprintf("%s/threads/%d/comments/%d/hide", srv.URL+detailPath, threadID, replyID), url.Values{
		"_token": {token},
		"reason": {store.HideReasonOutdated},
	})
	fragment = readBody(t, res)
	if res.StatusCode != http.StatusOK || !strings.Contains(fragment, fmt.Sprintf(`id="comment-%d"`, replyID)) || !strings.Contains(fragment, "was marked as outdated") {
		t.Fatalf("reply hide fragment = %d %.200q", res.StatusCode, fragment)
	}

	res, err = client.PostForm(srv.URL+fmt.Sprintf("%s/threads/%d/hide", detailPath, threadID), url.Values{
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

	res, err = client.Get(srv.URL + fmt.Sprintf("%s/threads/%d/edit", detailPath, otherThreadID))
	if err != nil {
		t.Fatalf("GET nested wrong-discussion thread edit: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("wrong-discussion nested edit status = %d, want 404", res.StatusCode)
	}

	deletePath := fmt.Sprintf("%s/threads/%d/delete", detailPath, threadID)
	res, err = client.Get(srv.URL + deletePath)
	if err != nil {
		t.Fatalf("GET thread delete: %v", err)
	}
	deletePage := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("thread delete status = %d, want 200: %.200q", res.StatusCode, deletePage)
	}
	for _, want := range []string{"Delete thread", "and its 1 reply", `name="_token"`} {
		if !strings.Contains(deletePage, want) {
			t.Errorf("thread delete confirmation missing %q", want)
		}
	}
	res, err = client.PostForm(srv.URL+deletePath, url.Values{"_token": {token}})
	if err != nil {
		t.Fatalf("POST thread delete: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("thread delete status = %d, want 303", res.StatusCode)
	}
	threads, err = st.ListDiscussionThreads(t.Context(), discussionID)
	if err != nil {
		t.Fatal(err)
	}
	if findDiscussionThread(threads, threadID) != nil {
		t.Errorf("thread %d still exists after delete", threadID)
	}
}

func TestDiscussionDetailRedirectsGETToCanonicalWorkspace(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	workspaceID, err := st.CreateWorkspace(t.Context(), store.WorkspaceInput{Slug: "team", Name: "Team"})
	if err != nil {
		t.Fatal(err)
	}
	generalID := discussionCategoryID(t, st, store.CategoryFormatOpen)
	discussionID, err := st.CreateDiscussion(t.Context(), workspaceID, store.DiscussionInput{Title: "canonical target", Body: "body", CategoryID: generalID}, 0)
	if err != nil {
		t.Fatal(err)
	}

	for _, suffix := range []string{"", "/markdown", "/fragments/article?ids=1,2"} {
		res, err := client.Get(srv.URL + fmt.Sprintf("/w/default/discussions/%d%s", discussionID, suffix))
		if err != nil {
			t.Fatalf("GET wrong-workspace discussion %q: %v", suffix, err)
		}
		_ = readBody(t, res)
		want := fmt.Sprintf("/w/team/discussions/%d%s", discussionID, suffix)
		if res.StatusCode != http.StatusFound || res.Header.Get("Location") != want {
			t.Errorf("wrong-workspace GET %q status/location = %d/%q, want 302/%q", suffix, res.StatusCode, res.Header.Get("Location"), want)
		}
	}

	res, err := client.Get(srv.URL + fmt.Sprintf("/w/team/discussions/%d", discussionID))
	if err != nil {
		t.Fatalf("GET canonical detail: %v", err)
	}
	token := csrfToken(t, readBody(t, res))
	res, err = client.PostForm(srv.URL+fmt.Sprintf("/w/default/discussions/%d/comments", discussionID), url.Values{
		"_token": {token},
		"_form":  {"thread"},
		"body":   {"wrong workspace"},
	})
	if err != nil {
		t.Fatalf("POST wrong-workspace discussion comment: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("wrong-workspace POST status = %d, want 404", res.StatusCode)
	}
}

func TestDiscussionMarkdownAndDetailEventsUseLaravelRoutes(t *testing.T) {
	database, err := bootstrap.OpenDatabase("sqlite:" + t.TempDir() + "/test.db")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	st, err := store.FromMigratedDB(database.DB.Pool())
	if err != nil {
		t.Fatalf("store.FromMigratedDB: %v", err)
	}
	if err := st.SeedMasterData(t.Context()); err != nil {
		t.Fatal(err)
	}
	legacy := legacyweb.New(st)
	app, err := bootstrap.NewComparisonWithDatabase(legacy, nil, database)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	hub := applicationHub(t, app)
	srv := httptest.NewServer(bootstrap.FrontController(app, legacy))
	defer srv.Close()

	generalID := discussionCategoryID(t, st, store.CategoryFormatOpen)
	discussionID, err := st.CreateDiscussion(t.Context(), 1, store.DiscussionInput{Title: "markdown discussion", Body: "discussion **body**", CategoryID: generalID}, 0)
	if err != nil {
		t.Fatal(err)
	}
	threadID, err := st.CreateDiscussionThread(t.Context(), discussionID, "exported **thread**", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateDiscussionComment(t.Context(), discussionID, threadID, "exported **reply**", 0); err != nil {
		t.Fatal(err)
	}

	res, err := srv.Client().Get(srv.URL + fmt.Sprintf("/w/default/discussions/%d/markdown", discussionID))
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
	for _, want := range []string{"# markdown discussion", "- **Workspace**: default", "discussion **body**", "exported **thread**", "exported **reply**"} {
		if !strings.Contains(markdown, want) {
			t.Errorf("markdown export missing %q", want)
		}
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+fmt.Sprintf("/w/default/discussions/%d/events", discussionID), nil)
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
	hub.Publish(events.Change{Topic: events.DiscussionTopic(discussionID), Kind: events.KindReply, Target: 77, Parent: threadID})
	select {
	case frame := <-frames:
		for _, want := range []string{"event: reply\n", `"target":77`, `"parent":` + strconv.FormatInt(threadID, 10)} {
			if !strings.Contains(frame, want) {
				t.Fatalf("discussion detail SSE frame missing %q: %q", want, frame)
			}
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for discussion detail event")
	}
}

func findDiscussionThread(threads []*store.DiscussionThread, id int64) *store.DiscussionThread {
	for _, thread := range threads {
		if thread.ID == id {
			return thread
		}
	}
	return nil
}
