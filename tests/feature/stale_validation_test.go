package feature_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

func TestStaleIssueEditValidationPreservesSubmittedVersion(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "stale validation target", Body: "before"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/w/default/issues/%d/edit", issueID)
	res, err := client.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))

	if err := st.UpdateIssue(t.Context(), issueID, store.IssueInput{Title: "concurrent title", Body: "concurrent body"}); err != nil {
		t.Fatal(err)
	}
	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":  {token},
		"title":   {""},
		"body":    {"stale draft body"},
		"version": {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("invalid stale edit status = %d, want redirect-back 302", res.StatusCode)
	}
	res, err = client.Get(getRedirectBack(t, srv.URL, res))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	for _, want := range []string{`name="version" value="1"`, `>stale draft body</textarea>`} {
		if !strings.Contains(body, want) {
			t.Errorf("stale validation re-render missing %q", want)
		}
	}
	if strings.Contains(body, `name="version" value="2"`) {
		t.Error("stale validation re-render replaced the submitted version with the current row version")
	}

	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":  {token},
		"title":   {"corrected title"},
		"body":    {"stale draft body"},
		"version": {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("corrected stale edit status = %d, want 409", res.StatusCode)
	}
	updated, err := st.GetIssue(t.Context(), issueID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "concurrent title" || updated.Body != "concurrent body" {
		t.Errorf("stale corrected edit overwrote concurrent update: %+v", updated)
	}

	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token": {token},
		"title":  {"missing version overwrite"},
		"body":   {"missing version body"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("missing-version edit status = %d, want 409", res.StatusCode)
	}
}

func TestStaleIssueEditPartialValidationPreservesSubmittedVersion(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "partial stale validation target", Body: "before"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/w/default/issues/%d/edit", issueID)
	res, err := client.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))

	if err := st.UpdateIssue(t.Context(), issueID, store.IssueInput{Title: "concurrent title", Body: "concurrent body"}); err != nil {
		t.Fatal(err)
	}
	res = postPartialForm(t, client, srv.URL+path, url.Values{
		"_token":  {token},
		"title":   {""},
		"body":    {"stale partial draft"},
		"version": {"1"},
	})
	body := readBody(t, res)
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid stale partial status = %d, want 422", res.StatusCode)
	}
	for _, want := range []string{`name="version" value="1"`, `>stale partial draft</textarea>`} {
		if !strings.Contains(body, want) {
			t.Errorf("stale partial form missing %q", want)
		}
	}
	if strings.Contains(body, `name="version" value="2"`) {
		t.Error("stale partial form replaced the submitted version with the current row version")
	}

	res = postPartialForm(t, client, srv.URL+path, url.Values{
		"_token":  {token},
		"title":   {"corrected partial title"},
		"body":    {"stale partial draft"},
		"version": {"1"},
	})
	_ = readBody(t, res)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("corrected stale partial status = %d, want 409", res.StatusCode)
	}
	updated, err := st.GetIssue(t.Context(), issueID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "concurrent title" || updated.Body != "concurrent body" {
		t.Errorf("stale corrected partial edit overwrote concurrent update: %+v", updated)
	}
}

func TestStaleDiscussionEditValidationPreservesSubmittedVersion(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	categories, err := st.ListDiscussionCategories(t.Context())
	if err != nil || len(categories) == 0 {
		t.Fatalf("ListDiscussionCategories: %v len=%d", err, len(categories))
	}
	discussionID, err := st.CreateDiscussion(t.Context(), 1, store.DiscussionInput{Title: "stale validation target", Body: "before", CategoryID: categories[0].ID}, 0)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/w/default/discussions/%d/edit", discussionID)
	res, err := client.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))

	if err := st.UpdateDiscussion(t.Context(), discussionID, store.DiscussionInput{Title: "concurrent title", Body: "concurrent body", CategoryID: categories[0].ID}); err != nil {
		t.Fatal(err)
	}
	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":      {token},
		"title":       {""},
		"body":        {"stale discussion draft"},
		"category_id": {strconv.FormatInt(categories[0].ID, 10)},
		"version":     {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("invalid stale discussion edit status = %d, want redirect-back 302", res.StatusCode)
	}
	res, err = client.Get(getRedirectBack(t, srv.URL, res))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	for _, want := range []string{`name="version" value="1"`, `>stale discussion draft</textarea>`} {
		if !strings.Contains(body, want) {
			t.Errorf("stale discussion validation re-render missing %q", want)
		}
	}

	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":      {token},
		"title":       {"corrected discussion title"},
		"body":        {"stale discussion draft"},
		"category_id": {strconv.FormatInt(categories[0].ID, 10)},
		"version":     {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("corrected stale discussion edit status = %d, want 409", res.StatusCode)
	}
	updated, err := st.GetDiscussion(t.Context(), discussionID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "concurrent title" || updated.Body != "concurrent body" {
		t.Errorf("stale corrected discussion edit overwrote concurrent update: %+v", updated)
	}
}

func TestStaleCommentEditValidationPreservesSubmittedVersion(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "comment stale target", Body: "body"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	commentID, err := st.CreateComment(t.Context(), issueID, "before", 0)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/w/default/issues/%d/comments/%d/edit", issueID, commentID)
	res, err := client.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))

	if err := st.UpdateCommentVersion(t.Context(), issueID, commentID, "concurrent body", 1); err != nil {
		t.Fatal(err)
	}
	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":  {token},
		"body":    {""},
		"version": {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("invalid stale comment edit status = %d, want redirect-back 302", res.StatusCode)
	}
	res, err = client.Get(getRedirectBack(t, srv.URL, res))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, `name="version" value="1"`) {
		t.Errorf("stale comment validation re-render does not preserve version 1")
	}

	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":  {token},
		"body":    {"corrected comment body"},
		"version": {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("corrected stale comment edit status = %d, want 409", res.StatusCode)
	}
	comment, err := st.GetComment(t.Context(), issueID, commentID)
	if err != nil {
		t.Fatal(err)
	}
	if comment.Body != "concurrent body" {
		t.Errorf("stale corrected comment edit overwrote concurrent update: %+v", comment)
	}
}

func TestStaleLabelEditValidationPreservesSubmittedVersion(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	labelID, err := st.CreateLabel(t.Context(), 1, store.KindLabelIssue, store.LabelInput{Name: "stale-label", Color: "#123456"})
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/w/default/labels/%d/edit", labelID)
	res, err := client.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	token := csrfToken(t, readBody(t, res))

	if err := st.UpdateLabel(t.Context(), labelID, store.LabelInput{Name: "concurrent-label", Color: "#654321"}); err != nil {
		t.Fatal(err)
	}
	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":  {token},
		"name":    {"stale-label"},
		"color":   {"red"},
		"kind":    {store.KindLabelIssue},
		"version": {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusFound {
		t.Fatalf("invalid stale label edit status = %d, want redirect-back 302", res.StatusCode)
	}
	res, err = client.Get(getRedirectBack(t, srv.URL, res))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, res)
	if !strings.Contains(body, `name="version" value="1"`) {
		t.Errorf("stale label validation re-render does not preserve version 1")
	}

	res, err = client.PostForm(srv.URL+path, url.Values{
		"_token":  {token},
		"name":    {"corrected-label"},
		"color":   {"#abcdef"},
		"kind":    {store.KindLabelIssue},
		"version": {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("corrected stale label edit status = %d, want 409", res.StatusCode)
	}
	label, err := st.GetLabel(t.Context(), labelID)
	if err != nil {
		t.Fatal(err)
	}
	if label.Name != "concurrent-label" || label.Color != "#654321" {
		t.Errorf("stale corrected label edit overwrote concurrent update: %+v", label)
	}
}
