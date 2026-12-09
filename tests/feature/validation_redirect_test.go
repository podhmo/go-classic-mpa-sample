package feature_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/inputlimits"
)

func primeDetailEventStream(t *testing.T, client *http.Client, rawURL string) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET detail events: %v", err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("detail events status = %d, want 200", res.StatusCode)
	}
	_ = res.Body.Close()
}

func TestDiscussionValidationRedirectIgnoresEventStreamPreviousURL(t *testing.T) {
	srv, database := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	generalID := discussionCategoryID(t, database.DB.Context(t.Context()), models.DiscussionFormatOpen)
	discussion, err := actions.CreateDiscussion(database.DB.Context(t.Context()), 1, actions.DiscussionInput{Title: "redirect target", Body: "body", CategoryID: generalID}, 0)
	if err != nil {
		t.Fatal(err)
	}
	thread, err := actions.CreateDiscussionThread(database.DB.Context(t.Context()), discussion.ID, "thread", 0)
	if err != nil {
		t.Fatal(err)
	}
	discussionID, threadID := discussion.ID, thread.ID

	detailPath := fmt.Sprintf("/w/default/discussions/%d", discussionID)
	res, err := client.Get(srv.URL + detailPath)
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))
	primeDetailEventStream(t, client, srv.URL+detailPath+"/events")

	res, err = client.PostForm(srv.URL+detailPath+"/comments", url.Values{
		"_token":    {token},
		"thread_id": {fmt.Sprint(threadID)},
		"body":      {strings.Repeat("x", inputlimits.MaxBodyRunes+1)},
	})
	if err != nil {
		t.Fatalf("POST invalid reply: %v", err)
	}
	_ = readBody(t, res)
	want := fmt.Sprintf("%s#thread-%d", detailPath, threadID)
	if res.StatusCode != http.StatusFound || res.Header.Get("Location") != want {
		t.Fatalf("invalid reply redirect = %d %q, want 302 %q", res.StatusCode, res.Header.Get("Location"), want)
	}
}

func TestIssueCommentValidationRedirectIgnoresEventStreamPreviousURL(t *testing.T) {
	srv, database := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	issue, err := actions.CreateIssue(database.DB.Context(t.Context()), 1, actions.IssueInput{Title: "redirect target", Body: "body"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	issueID := issue.ID

	detailPath := fmt.Sprintf("/w/default/issues/%d", issueID)
	res, err := client.Get(srv.URL + detailPath)
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))
	primeDetailEventStream(t, client, srv.URL+detailPath+"/events")

	res, err = client.PostForm(srv.URL+detailPath+"/comments", url.Values{
		"_token": {token},
		"body":   {""},
	})
	if err != nil {
		t.Fatalf("POST invalid comment: %v", err)
	}
	_ = readBody(t, res)
	want := detailPath + "#comments"
	if res.StatusCode != http.StatusFound || res.Header.Get("Location") != want {
		t.Fatalf("invalid comment redirect = %d %q, want 302 %q", res.StatusCode, res.Header.Get("Location"), want)
	}
}
