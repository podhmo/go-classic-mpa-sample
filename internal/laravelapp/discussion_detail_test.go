package laravelapp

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

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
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
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	qaID := discussionCategoryID(t, st, store.CategoryFormatQA)
	discussionID, err := st.CreateDiscussion(t.Context(), 1, store.DiscussionInput{
		Title:      "detail **question**",
		Body:       "question **body**",
		CategoryID: qaID,
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	threadA, err := st.CreateDiscussionThread(t.Context(), discussionID, "first **thread**", 0)
	if err != nil {
		t.Fatal(err)
	}
	replyID, err := st.CreateDiscussionComment(t.Context(), discussionID, threadA, "nested **reply**", 0)
	if err != nil {
		t.Fatal(err)
	}
	threadB, err := st.CreateDiscussionThread(t.Context(), discussionID, "accepted **answer**", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetThreadAnswer(t.Context(), discussionID, threadB, true); err != nil {
		t.Fatal(err)
	}

	detailPath := fmt.Sprintf("/w/default/discussions/%d", discussionID)
	res, err := client.Get(srv.URL + detailPath)
	if err != nil {
		t.Fatalf("GET discussion detail: %v", err)
	}
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET discussion detail status = %d, want 200: %.200q", res.StatusCode, body)
	}
	for _, want := range []string{
		`page-detail.js`,
		`<article class="card issue-detail" id="discussion-article">`,
		`<nav class="thread-index" id="thread-index"`,
		`aria-labelledby="thread-index-heading"`,
		fmt.Sprintf(`href="#thread-%d"`, threadA),
		fmt.Sprintf(`href="#thread-%d"`, threadB),
		`first thread`,
		`1 reply`,
		`question <strong>body</strong>`,
		fmt.Sprintf(`data-live-events="/w/default/discussions/%d/events"`, discussionID),
		fmt.Sprintf(`data-live-fragments="/w/default/discussions/%d/fragments"`, discussionID),
		fmt.Sprintf(`action="/w/default/discussions/%d/comments"`, discussionID),
		fmt.Sprintf(`id="thread-%d"`, threadA),
		fmt.Sprintf(`id="thread-%d"`, threadB),
		fmt.Sprintf(`id="comment-%d"`, replyID),
		`first <strong>thread</strong>`,
		`nested <strong>reply</strong>`,
		`badge badge-answer`,
		`name="_token"`,
		fmt.Sprintf(`data-url="/w/default/discussions/%d/markdown"`, discussionID),
	} {
		if !strings.Contains(body, want) {
			t.Errorf("discussion detail missing %q", want)
		}
	}

	res, err = client.Get(srv.URL + detailPath + "/fragments/article")
	if err != nil {
		t.Fatalf("GET article fragment: %v", err)
	}
	article := readBody(t, res)
	if !strings.HasPrefix(strings.TrimSpace(article), `<article class="card issue-detail" id="discussion-article">`) {
		t.Fatalf("article fragment has unexpected shape: %.160q", article)
	}
	if strings.Contains(article, "<!DOCTYPE") || !strings.Contains(article, `name="_token"`) {
		t.Errorf("article fragment layout/CSRF contract is wrong")
	}

	res, err = client.Get(srv.URL + detailPath + "/fragments/threads?ids=" + strconv.FormatInt(threadB, 10))
	if err != nil {
		t.Fatalf("GET threads fragment: %v", err)
	}
	threads := readBody(t, res)
	if !strings.HasPrefix(strings.TrimSpace(threads), `<p class="issue-meta" id="discussion-meta" data-swap>`) {
		t.Fatalf("threads fragment does not start with meta swap node: %.160q", threads)
	}
	if strings.Contains(threads, fmt.Sprintf(`id="thread-%d"`, threadA)) {
		t.Errorf("threads fragment included unrequested thread %d", threadA)
	}
	for _, want := range []string{`id="thread-index"`, fmt.Sprintf(`href="#thread-%d"`, threadA), fmt.Sprintf(`href="#thread-%d"`, threadB)} {
		if !strings.Contains(threads, want) {
			t.Errorf("threads fragment index missing %q", want)
		}
	}
	if !strings.Contains(threads, fmt.Sprintf(`id="thread-%d"`, threadB)) || !strings.Contains(threads, "accepted <strong>answer</strong>") {
		t.Errorf("threads fragment missing requested thread %d", threadB)
	}

	res, err = client.Get(srv.URL + detailPath + "/fragments/replies?thread=" + strconv.FormatInt(threadA, 10) + "&ids=" + strconv.FormatInt(replyID, 10))
	if err != nil {
		t.Fatalf("GET replies fragment: %v", err)
	}
	replies := readBody(t, res)
	if !strings.HasPrefix(strings.TrimSpace(replies), `<p class="issue-meta" id="discussion-meta" data-swap>`) {
		t.Fatalf("replies fragment does not start with meta swap node: %.160q", replies)
	}
	if !strings.Contains(replies, fmt.Sprintf(`id="comment-%d"`, replyID)) || !strings.Contains(replies, "nested <strong>reply</strong>") {
		t.Errorf("replies fragment missing requested reply %d", replyID)
	}
	if !strings.Contains(replies, `id="thread-index"`) || !strings.Contains(replies, `1 reply`) {
		t.Errorf("replies fragment missing refreshed thread index")
	}

	res, err = client.Get(srv.URL + detailPath + "/fragments/threads?ids=bogus")
	if err != nil {
		t.Fatalf("GET invalid threads fragment: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid thread ids status = %d, want 400", res.StatusCode)
	}

	res, err = client.Get(srv.URL + fmt.Sprintf("/w/default/discussions/%d", discussionID+999))
	if err != nil {
		t.Fatalf("GET missing discussion detail: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("missing discussion status = %d, want 404", res.StatusCode)
	}
}

func TestDiscussionThreadAndReplyPostsUseLaravelContracts(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	generalID := discussionCategoryID(t, st, store.CategoryFormatOpen)
	discussionID, err := st.CreateDiscussion(t.Context(), 1, store.DiscussionInput{Title: "post target", Body: "body", CategoryID: generalID}, 0)
	if err != nil {
		t.Fatal(err)
	}
	threadID, err := st.CreateDiscussionThread(t.Context(), discussionID, "parent thread", 0)
	if err != nil {
		t.Fatal(err)
	}
	detailPath := fmt.Sprintf("/w/default/discussions/%d", discussionID)
	res, err := client.Get(srv.URL + detailPath)
	if err != nil {
		t.Fatalf("GET detail: %v", err)
	}
	token := csrfToken(t, readBody(t, res))

	tooLong := strings.Repeat("x", store.MaxBodyRunes+1)
	replyBag := fmt.Sprintf("reply-%d", threadID)
	res = postPartialForm(t, client, srv.URL+detailPath+"/comments", url.Values{
		"_token":    {token},
		"_form":     {replyBag},
		"thread_id": {strconv.FormatInt(threadID, 10)},
		"body":      {tooLong},
	})
	invalid := readBody(t, res)
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid partial reply status = %d, want 422", res.StatusCode)
	}
	if !strings.HasPrefix(strings.TrimSpace(invalid), `<form method="post"`) {
		t.Fatalf("422 partial response must start with the reply form: %.160q", invalid)
	}
	for _, want := range []string{"Body must be", `aria-invalid="true"`, strings.Repeat("x", 80), `name="_token"`} {
		if !strings.Contains(invalid, want) {
			t.Errorf("422 partial reply form missing %q", want)
		}
	}

	res, err = client.Get(srv.URL + detailPath)
	if err != nil {
		t.Fatalf("GET detail after partial validation: %v", err)
	}
	body := readBody(t, res)
	if strings.Contains(body, strings.Repeat("x", 80)) {
		t.Errorf("partial validation input leaked into the next full-page GET")
	}

	res = postPartialForm(t, client, srv.URL+detailPath+"/comments", url.Values{
		"_token":    {token},
		"_form":     {replyBag},
		"thread_id": {strconv.FormatInt(threadID, 10)},
		"body":      {"  partial **reply**  "},
	})
	fragment := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("successful partial reply status = %d, want 200: %.200q", res.StatusCode, fragment)
	}
	if !strings.HasPrefix(strings.TrimSpace(fragment), `<p class="issue-meta" id="discussion-meta" data-swap>`) {
		t.Fatalf("partial reply append does not start with meta swap node: %.160q", fragment)
	}
	for _, want := range []string{`<li class="card comment comment-reply"`, `partial <strong>reply</strong>`, `id="thread-index"`, `1 reply`, `name="_token"`} {
		if !strings.Contains(fragment, want) {
			t.Errorf("partial reply append missing %q", want)
		}
	}

	before, err := st.LatestChangeSeq(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	res, err = client.PostForm(srv.URL+detailPath+"/comments", url.Values{
		"_token": {token},
		"_form":  {"thread"},
		"body":   {"  top-level **thread**  "},
	})
	if err != nil {
		t.Fatalf("POST top-level thread: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("top-level thread POST status = %d, want 303", res.StatusCode)
	}
	if location := res.Header.Get("Location"); !strings.HasPrefix(location, detailPath+"#thread-") {
		t.Fatalf("top-level thread redirect = %q, want thread anchor", location)
	}
	changes, err := st.ListChanges(t.Context(), before)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].Topic != events.DiscussionTopic(discussionID) || changes[0].Kind != events.KindThread {
		t.Errorf("changes = %+v, want one discussion thread hint", changes)
	}

	res = postPartialForm(t, client, srv.URL+detailPath+"/comments", url.Values{
		"_token":    {token},
		"_form":     {replyBag},
		"thread_id": {"bogus"},
		"body":      {"valid body"},
	})
	invalid = readBody(t, res)
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("malformed thread_id partial status = %d, want 422", res.StatusCode)
	}
	if !strings.Contains(invalid, `id="comment-body"`) || strings.Contains(invalid, `id="reply-body-`) || !strings.Contains(invalid, "Invalid reply target.") {
		t.Fatalf("malformed thread_id partial did not fall back to the bottom thread form: %.200q", invalid)
	}

	res, err = client.PostForm(srv.URL+detailPath+"/comments", url.Values{
		"_token":    {token},
		"_form":     {replyBag},
		"thread_id": {strconv.FormatInt(threadID, 10)},
		"body":      {tooLong},
	})
	if err != nil {
		t.Fatalf("POST invalid reply: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("invalid reply status = %d, want redirect-back 302", res.StatusCode)
	}
	res, err = client.Get(getRedirectBack(t, srv.URL, res))
	if err != nil {
		t.Fatalf("GET redirect-back: %v", err)
	}
	body = readBody(t, res)
	for _, want := range []string{`<details class="reply-details" open>`, "Body must be", strings.Repeat("x", 80)} {
		if !strings.Contains(body, want) {
			t.Errorf("redirect-back reply validation re-render missing %q", want)
		}
	}

	res, err = client.PostForm(srv.URL+detailPath+"/comments", url.Values{"body": {"csrfless"}})
	if err != nil {
		t.Fatalf("POST comment without CSRF: %v", err)
	}
	_ = readBody(t, res)
	assertCSRFMismatch(t, res)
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
	for _, want := range []string{fmt.Sprintf(`id="thread-%d"`, threadA), fmt.Sprintf(`id="thread-%d"`, threadB), `id="thread-index"`, `name="_token"`} {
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
	if !strings.HasPrefix(strings.TrimSpace(fragment), `<nav class="thread-index" id="thread-index"`) {
		t.Fatalf("thread hide fragment does not start with the replacement index: %.160q", fragment)
	}
	if !strings.Contains(fragment, fmt.Sprintf(`<li class="card comment comment-hidden" id="thread-%d">`, threadID)) {
		t.Fatalf("thread hide fragment missing the hidden thread: %.160q", fragment)
	}
	if !strings.Contains(fragment, `<span class="thread-index-title">Thread `+strconv.FormatInt(threadID, 10)+`</span>`) || strings.Contains(fragment, `<span class="thread-index-title">edited thread</span>`) {
		t.Errorf("thread hide fragment index leaks or misses the hidden thread title")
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
	st, err := store.Open(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SeedMasterData(t.Context()); err != nil {
		t.Fatal(err)
	}
	hub := events.NewHub()
	legacy := newLegacyTestHandler(st, "", nil)
	app, err := New(st, legacy, nil, hub)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	srv := httptest.NewServer(FrontController(app, legacy))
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
