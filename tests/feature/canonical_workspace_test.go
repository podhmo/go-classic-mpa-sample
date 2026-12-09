package feature_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/podhmo/go-classic-mpa-sample/database/factories"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/tests"
)

func TestIssueDetailRedirectsGETToCanonicalWorkspace(t *testing.T) {
	client := tests.New(t)
	team := client.Create(factories.Workspace, func(workspace *models.Workspace) {
		workspace.Slug = "team"
		workspace.Name = "Team"
	})
	issue := client.Create(factories.Issue.For("workspace", team), func(issue *models.Issue) {
		issue.Title = "canonical issue"
		issue.Body = "body"
	})

	for _, suffix := range []string{"", "/markdown", "/fragments/article?x=1"} {
		want := fmt.Sprintf("/w/team/issues/%d%s", issue.ID, suffix)
		client.WithoutRedirects().Get(fmt.Sprintf("/w/default/issues/%d%s", issue.ID, suffix)).
			AssertStatus(http.StatusFound).
			AssertRedirect(want)
	}

	client.Get(fmt.Sprintf("/w/team/issues/%d", issue.ID)).AssertOK()
	client.Post(fmt.Sprintf("/w/default/issues/%d/comments", issue.ID), url.Values{
		"body": {"wrong workspace"},
	}).AssertNotFound()
}
