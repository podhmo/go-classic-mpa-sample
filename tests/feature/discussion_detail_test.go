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
	"github.com/podhmo/go-classic-mpa-sample/database/seeders"
	"github.com/podhmo/go-classic-mpa-sample/liveupdates"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/fallback"
	"github.com/podhmo/go-classic-mpa-sample/support/inputlimits"
	"github.com/podhmo/go-classic-mpa-sample/support/moderation"
	"github.com/podhmo/go-classic-mpa-sample/tests"
)

func discussionCategoryID(t *testing.T, ctx context.Context, format string) int64 {
	t.Helper()
	category, err := model.Query[models.DiscussionCategory]().Where("format", "=", format).OrderBy("id").First(ctx)
	if err != nil {
		t.Fatalf("discussion category with format %q: %v", format, err)
	}
	return category.ID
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
		AssertSee(fmt.Sprintf(`data-live-article="/w/default/discussions/%d/fragments/article"`, discussion.ID)).
		AssertSee(fmt.Sprintf(`data-live-threads="/w/default/discussions/%d/fragments/threads"`, discussion.ID)).
		AssertSee(fmt.Sprintf(`data-live-replies="/w/default/discussions/%d/fragments/replies"`, discussion.ID)).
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
	client.Get(detailURL + "/fragments/replies").AssertStatus(http.StatusBadRequest)
	client.Get(detailURL + "/fragments/replies?thread=bogus").AssertStatus(http.StatusBadRequest)
	client.Get(detailURL + "/fragments/replies?thread=0").AssertStatus(http.StatusBadRequest)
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
	if len(changes) != 1 || changes[0].Topic != liveupdates.DiscussionTopic(discussion.ID) || changes[0].Kind != liveupdates.KindThread {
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
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	qa := discussionCategoryBySlug(t, client.Context(), "qa")
	discussion := client.Create(factories.Discussion.For("workspace", ws).For("category", qa), func(discussion *models.Discussion) {
		discussion.Title = "answer target"
		discussion.Body = "body"
	})
	threadA, err := actions.CreateDiscussionThread(client.Context(), discussion.ID, "first answer candidate", 0)
	if err != nil {
		t.Fatal(err)
	}
	threadB, err := actions.CreateDiscussionThread(client.Context(), discussion.ID, "second answer candidate", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := actions.SetThreadAnswer(client.Context(), discussion.ID, threadA.ID, true); err != nil {
		t.Fatal(err)
	}
	detailURL := fmt.Sprintf("/w/default/discussions/%d", discussion.ID)
	client.Get(detailURL).AssertOK()

	answerURL := fmt.Sprintf("%s/comments/%d/answer", detailURL, threadB.ID)
	client.WithHeader("Sec-Fetch-Site", "cross-site").Post(answerURL, url.Values{"answer": {"1"}}).
		AssertStatus(http.StatusForbidden).
		AssertHeader("X-CSRF-Error", "token-mismatch")

	res := client.WithHeader("X-Partial", "1").Post(answerURL, url.Values{"answer": {"1"}})
	res.AssertOK().
		AssertSee(fmt.Sprintf(`id="thread-%d"`, threadA.ID)).
		AssertSee(fmt.Sprintf(`id="thread-%d"`, threadB.ID)).
		AssertSee(`name="_token"`)
	if !strings.HasPrefix(strings.TrimSpace(res.Body), `<p class="issue-meta" id="discussion-meta" data-swap>`) {
		t.Fatalf("answer swap does not start with meta swap node: %.160q", res.Body)
	}
	currentA, err := model.Find[models.DiscussionThread](client.Context(), threadA.ID)
	if err != nil {
		t.Fatal(err)
	}
	currentB, err := model.Find[models.DiscussionThread](client.Context(), threadB.ID)
	if err != nil {
		t.Fatal(err)
	}
	if currentA.IsAnswer || !currentB.IsAnswer {
		t.Errorf("answer state did not move to thread %d", threadB.ID)
	}

	otherDiscussion := client.Create(factories.Discussion.For("workspace", ws).For("category", qa), func(discussion *models.Discussion) {
		discussion.Title = "other answer target"
		discussion.Body = "body"
	})
	otherThread, err := actions.CreateDiscussionThread(client.Context(), otherDiscussion.ID, "other answer candidate", 0)
	if err != nil {
		t.Fatal(err)
	}
	client.Post(fmt.Sprintf("%s/comments/%d/answer", detailURL, otherThread.ID), url.Values{"answer": {"1"}}).AssertNotFound()

	client.Post(answerURL, url.Values{"answer": {"bogus"}}).AssertStatus(http.StatusBadRequest)
}

func TestDiscussionModerationUsesNestedLaravelRoutes(t *testing.T) {
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	general := discussionCategoryBySlug(t, client.Context(), "general")
	discussion := client.Create(factories.Discussion.For("workspace", ws).For("category", general), func(discussion *models.Discussion) {
		discussion.Title = "moderation target"
		discussion.Body = "body"
	})
	otherDiscussion := client.Create(factories.Discussion.For("workspace", ws).For("category", general), func(discussion *models.Discussion) {
		discussion.Title = "other discussion"
		discussion.Body = "body"
	})
	otherThread, err := actions.CreateDiscussionThread(client.Context(), otherDiscussion.ID, "other thread", 0)
	if err != nil {
		t.Fatal(err)
	}
	thread, err := actions.CreateDiscussionThread(client.Context(), discussion.ID, "original **thread**", 0)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := actions.CreateDiscussionReply(client.Context(), discussion.ID, thread.ID, "original **reply**", 0)
	if err != nil {
		t.Fatal(err)
	}
	detailURL := fmt.Sprintf("/w/default/discussions/%d", discussion.ID)
	client.Get(detailURL + "/threads/abc/edit").AssertNotFound()
	client.Get(detailURL + "/threads/" + strconv.FormatInt(thread.ID, 10) + "/comments/abc/edit").AssertNotFound()

	editURL := fmt.Sprintf("%s/threads/%d/edit", detailURL, thread.ID)
	client.Get(editURL).AssertOK().
		AssertSee(`name="_token"`).
		AssertSee(`name="version" value="1"`).
		AssertSee("original **thread**").
		AssertSee(`page-form.js`)

	draftKey := "draft:anonymous:thread"
	res := client.WithoutRedirects().Post(editURL, url.Values{
		"body":      {"edited **thread**"},
		"version":   {"1"},
		"draft_key": {draftKey},
	})
	res.AssertStatus(http.StatusSeeOther).
		AssertRedirect(fmt.Sprintf("%s#thread-%d", detailURL, thread.ID)).
		AssertCookie("zatudan_draft_posted", draftKey)
	updatedThread, err := model.Find[models.DiscussionThread](client.Context(), thread.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updatedThread.Body != "edited **thread**" || !updatedThread.Edited() {
		t.Errorf("edited thread = %+v", updatedThread)
	}

	client.Post(editURL, url.Values{
		"body":    {"missing version"},
		"version": {"0"},
	}).AssertStatus(http.StatusConflict)

	replyEditURL := fmt.Sprintf("%s/threads/%d/comments/%d/edit", detailURL, thread.ID, reply.ID)
	client.Get(replyEditURL).AssertOK().
		AssertSee("original **reply**")
	client.WithoutRedirects().Post(replyEditURL, url.Values{
		"body":    {"edited **reply**"},
		"version": {"1"},
	}).AssertStatus(http.StatusSeeOther).
		AssertRedirect(fmt.Sprintf("%s#comment-%d", detailURL, reply.ID))
	updatedReply, err := model.Find[models.DiscussionComment](client.Context(), reply.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updatedReply.Body != "edited **reply**" || !updatedReply.Edited() {
		t.Errorf("edited reply = %+v", updatedReply)
	}

	partialClient := client.WithHeader("X-Partial", "1")
	threadHideURL := fmt.Sprintf("%s/threads/%d/hide", detailURL, thread.ID)
	res = partialClient.Post(threadHideURL, url.Values{"reason": {moderation.HideReasonSpam}})
	res.AssertOK().
		AssertSee("was marked as spam").
		AssertSee(`name="_token"`)
	if !strings.HasPrefix(strings.TrimSpace(res.Body), fmt.Sprintf(`<li class="card comment comment-hidden" id="thread-%d">`, thread.ID)) {
		t.Fatalf("thread hide fragment has unexpected shape: %.160q", res.Body)
	}
	updatedThread, err = model.Find[models.DiscussionThread](client.Context(), thread.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !updatedThread.Hidden() || updatedThread.HiddenReason == nil || *updatedThread.HiddenReason != moderation.HideReasonSpam {
		t.Errorf("hidden thread = %+v, want spam moderation", updatedThread)
	}

	replyHideURL := fmt.Sprintf("%s/threads/%d/comments/%d/hide", detailURL, thread.ID, reply.ID)
	res = partialClient.Post(replyHideURL, url.Values{"reason": {moderation.HideReasonOutdated}})
	res.AssertOK().
		AssertSee(fmt.Sprintf(`id="comment-%d"`, reply.ID)).
		AssertSee("was marked as outdated")
	updatedReply, err = model.Find[models.DiscussionComment](client.Context(), reply.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !updatedReply.Hidden() || updatedReply.HiddenReason == nil || *updatedReply.HiddenReason != moderation.HideReasonOutdated {
		t.Errorf("hidden reply = %+v, want outdated moderation", updatedReply)
	}

	client.Post(threadHideURL, url.Values{"reason": {"bogus"}}).AssertStatus(http.StatusBadRequest)
	client.Get(fmt.Sprintf("%s/threads/%d/edit", detailURL, otherThread.ID)).AssertNotFound()

	deleteURL := fmt.Sprintf("%s/threads/%d/delete", detailURL, thread.ID)
	client.Get(deleteURL).AssertOK().
		AssertSee("Delete thread").
		AssertSee("and its 1 reply").
		AssertSee(`name="_token"`)
	client.WithoutRedirects().Post(deleteURL, url.Values{}).
		AssertStatus(http.StatusSeeOther).
		AssertRedirect(detailURL)
	if _, err := model.Find[models.DiscussionThread](client.Context(), thread.ID); !db.IsNotFound(err) {
		t.Errorf("find thread after delete error = %v, want not found", err)
	}
}

func TestDiscussionDetailRedirectsGETToCanonicalWorkspace(t *testing.T) {
	client := tests.New(t)
	team := client.Create(factories.Workspace, func(workspace *models.Workspace) {
		workspace.Slug = "team"
		workspace.Name = "Team"
	})
	category := discussionCategoryBySlug(t, client.Context(), "general")
	discussion := client.Create(factories.Discussion.For("workspace", team).For("category", category), func(discussion *models.Discussion) {
		discussion.Title = "canonical target"
		discussion.Body = "body"
	})

	for _, suffix := range []string{"", "/markdown", "/fragments/article?ids=1,2"} {
		want := fmt.Sprintf("/w/team/discussions/%d%s", discussion.ID, suffix)
		client.WithoutRedirects().Get(fmt.Sprintf("/w/default/discussions/%d%s", discussion.ID, suffix)).
			AssertStatus(http.StatusFound).
			AssertRedirect(want)
	}

	detailURL := fmt.Sprintf("/w/team/discussions/%d", discussion.ID)
	client.Get(detailURL).AssertOK()
	client.Post(fmt.Sprintf("/w/default/discussions/%d/comments", discussion.ID), url.Values{
		"_form": {"thread"},
		"body":  {"wrong workspace"},
	}).AssertNotFound()
}

func TestDiscussionMarkdownUsesLaravelRoute(t *testing.T) {
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	category := discussionCategoryBySlug(t, client.Context(), "general")
	discussion := client.Create(factories.Discussion.For("workspace", ws).For("category", category), func(discussion *models.Discussion) {
		discussion.Title = "markdown discussion"
		discussion.Body = "discussion **body**"
	})
	thread, err := actions.CreateDiscussionThread(client.Context(), discussion.ID, "exported **thread**", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := actions.CreateDiscussionReply(client.Context(), discussion.ID, thread.ID, "exported **reply**", 0); err != nil {
		t.Fatal(err)
	}

	res := client.Get(fmt.Sprintf("/w/default/discussions/%d/markdown", discussion.ID)).AssertOK().
		AssertHeader("Content-Type", "text/markdown; charset=utf-8").
		AssertSee("# markdown discussion").
		AssertSee("- **Workspace**: default").
		AssertSee("discussion **body**").
		AssertSee("exported **thread**").
		AssertSee("exported **reply**")
	if got := res.Header.Get("Content-Disposition"); !strings.Contains(got, "inline;") || !strings.Contains(got, fmt.Sprintf("discussion-%d.md", discussion.ID)) {
		t.Errorf("markdown disposition = %q", got)
	}
}

func TestDiscussionDetailEventsUseLaravelEventStream(t *testing.T) {
	database, err := bootstrap.OpenDatabase("sqlite:" + t.TempDir() + "/test.db")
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

	generalID := discussionCategoryID(t, database.DB.Context(t.Context()), models.DiscussionFormatOpen)
	discussion, err := actions.CreateDiscussion(database.DB.Context(t.Context()), 1, actions.DiscussionInput{Title: "event discussion", Body: "body", CategoryID: generalID}, 0)
	if err != nil {
		t.Fatal(err)
	}
	thread, err := actions.CreateDiscussionThread(database.DB.Context(t.Context()), discussion.ID, "thread", 0)
	if err != nil {
		t.Fatal(err)
	}
	discussionID, threadID := discussion.ID, thread.ID

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+fmt.Sprintf("/w/default/discussions/%d/events", discussionID), nil)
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
	hub.Publish(liveupdates.Change{Topic: liveupdates.DiscussionTopic(discussionID), Kind: liveupdates.KindReply, Target: 77, Parent: threadID})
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
