package feature_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/database/factories"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/tests"
)

func TestStaleIssueEditValidationPreservesSubmittedVersion(t *testing.T) {
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	issue := client.Create(factories.Issue.For("workspace", ws), func(issue *models.Issue) {
		issue.Title = "stale validation target"
		issue.Body = "before"
	})
	editURL := fmt.Sprintf("/w/default/issues/%d/edit", issue.ID)
	client.Get(editURL).AssertOK()

	if err := actions.UpdateIssue(client.Context(), issue.ID, actions.IssueInput{Title: "concurrent title", Body: "concurrent body"}); err != nil {
		t.Fatal(err)
	}
	client.WithoutRedirects().From(editURL).Post(editURL, url.Values{
		"title":   {""},
		"body":    {"stale draft body"},
		"version": {"1"},
	}).AssertRedirectBackWithErrors("title")
	client.Get(editURL).AssertOK().
		AssertSee(`name="version" value="1"`).
		AssertSee(`>stale draft body</textarea>`).
		AssertDontSee(`name="version" value="2"`)

	client.Post(editURL, url.Values{
		"title":   {"corrected title"},
		"body":    {"stale draft body"},
		"version": {"1"},
	}).AssertStatus(http.StatusConflict)
	updated, err := model.Find[models.Issue](client.Context(), issue.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "concurrent title" || updated.Body != "concurrent body" {
		t.Errorf("stale corrected edit overwrote concurrent update: %+v", updated)
	}

	client.Post(editURL, url.Values{
		"title": {"missing version overwrite"},
		"body":  {"missing version body"},
	}).AssertStatus(http.StatusConflict)
}

func TestStaleIssueEditPartialValidationPreservesSubmittedVersion(t *testing.T) {
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	issue := client.Create(factories.Issue.For("workspace", ws), func(issue *models.Issue) {
		issue.Title = "partial stale validation target"
		issue.Body = "before"
	})
	editURL := fmt.Sprintf("/w/default/issues/%d/edit", issue.ID)
	client.Get(editURL).AssertOK()
	partialClient := client.WithHeader("X-Partial", "1")

	if err := actions.UpdateIssue(client.Context(), issue.ID, actions.IssueInput{Title: "concurrent title", Body: "concurrent body"}); err != nil {
		t.Fatal(err)
	}
	res := partialClient.Post(editURL, url.Values{
		"title":   {""},
		"body":    {"stale partial draft"},
		"version": {"1"},
	})
	res.AssertStatus(http.StatusUnprocessableEntity).
		AssertSee(`name="version" value="1"`).
		AssertSee(`>stale partial draft</textarea>`).
		AssertDontSee(`name="version" value="2"`)

	partialClient.Post(editURL, url.Values{
		"title":   {"corrected partial title"},
		"body":    {"stale partial draft"},
		"version": {"1"},
	}).AssertStatus(http.StatusConflict)
	updated, err := model.Find[models.Issue](client.Context(), issue.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "concurrent title" || updated.Body != "concurrent body" {
		t.Errorf("stale corrected partial edit overwrote concurrent update: %+v", updated)
	}
}

func TestStaleDiscussionEditValidationPreservesSubmittedVersion(t *testing.T) {
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	category := discussionCategoryBySlug(t, client.Context(), "general")
	discussion := client.Create(factories.Discussion.For("workspace", ws).For("category", category), func(discussion *models.Discussion) {
		discussion.Title = "stale validation target"
		discussion.Body = "before"
	})
	editURL := fmt.Sprintf("/w/default/discussions/%d/edit", discussion.ID)
	client.Get(editURL).AssertOK()

	if err := actions.UpdateDiscussion(client.Context(), discussion.ID, actions.DiscussionInput{Title: "concurrent title", Body: "concurrent body", CategoryID: category.ID}); err != nil {
		t.Fatal(err)
	}
	client.WithoutRedirects().From(editURL).Post(editURL, url.Values{
		"title":       {""},
		"body":        {"stale discussion draft"},
		"category_id": {strconv.FormatInt(category.ID, 10)},
		"version":     {"1"},
	}).AssertRedirectBackWithErrors("title")
	client.Get(editURL).AssertOK().
		AssertSee(`name="version" value="1"`).
		AssertSee(`>stale discussion draft</textarea>`)

	client.Post(editURL, url.Values{
		"title":       {"corrected discussion title"},
		"body":        {"stale discussion draft"},
		"category_id": {strconv.FormatInt(category.ID, 10)},
		"version":     {"1"},
	}).AssertStatus(http.StatusConflict)
	updated, err := model.Find[models.Discussion](client.Context(), discussion.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "concurrent title" || updated.Body != "concurrent body" {
		t.Errorf("stale corrected discussion edit overwrote concurrent update: %+v", updated)
	}
}

func TestStaleCommentEditValidationPreservesSubmittedVersion(t *testing.T) {
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	issue := client.Create(factories.Issue.For("workspace", ws), func(issue *models.Issue) {
		issue.Title = "comment stale target"
		issue.Body = "body"
	})
	comment, err := actions.CreateComment(client.Context(), issue.ID, "before", 0)
	if err != nil {
		t.Fatal(err)
	}
	editURL := fmt.Sprintf("/w/default/issues/%d/comments/%d/edit", issue.ID, comment.ID)
	client.Get(editURL).AssertOK()

	if err := actions.UpdateComment(client.Context(), issue.ID, comment.ID, "concurrent body", 1); err != nil {
		t.Fatal(err)
	}
	client.WithoutRedirects().From(editURL).Post(editURL, url.Values{
		"body":    {""},
		"version": {"1"},
	}).AssertRedirectBackWithErrors("body")
	client.Get(editURL).AssertOK().
		AssertSee(`name="version" value="1"`)

	client.Post(editURL, url.Values{
		"body":    {"corrected comment body"},
		"version": {"1"},
	}).AssertStatus(http.StatusConflict)
	updated, err := model.Find[models.Comment](client.Context(), comment.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Body != "concurrent body" {
		t.Errorf("stale corrected comment edit overwrote concurrent update: %+v", updated)
	}
}

func TestStaleLabelEditValidationPreservesSubmittedVersion(t *testing.T) {
	client := tests.New(t)
	ws := workspaceBySlug(t, client.Context(), "default")
	label := client.Create(factories.Label.For("workspace", ws), func(label *models.Label) {
		label.Name = "stale-label"
		label.Color = "#123456"
	})
	editURL := fmt.Sprintf("/w/default/labels/%d/edit", label.ID)
	client.Get(editURL).AssertOK()

	if err := actions.UpdateLabel(client.Context(), label.ID, actions.LabelInput{Name: "concurrent-label", Color: "#654321"}); err != nil {
		t.Fatal(err)
	}
	client.WithoutRedirects().From(editURL).Post(editURL, url.Values{
		"name":    {"stale-label"},
		"color":   {"red"},
		"kind":    {"issue"},
		"version": {"1"},
	}).AssertRedirectBackWithErrors("color")
	client.Get(editURL).AssertOK().
		AssertSee(`name="version" value="1"`)

	client.Post(editURL, url.Values{
		"name":    {"corrected-label"},
		"color":   {"#abcdef"},
		"kind":    {"issue"},
		"version": {"1"},
	}).AssertStatus(http.StatusConflict)
	updated, err := model.Find[models.Label](client.Context(), label.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "concurrent-label" || updated.Color != "#654321" {
		t.Errorf("stale corrected label edit overwrote concurrent update: %+v", updated)
	}
}
