package laravelapp_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

func TestIssueDetailRedirectsGETToCanonicalWorkspace(t *testing.T) {
	srv, st := newExperimentServer(t)
	defer srv.Close()
	client := experimentClient(t)

	workspaceID, err := st.CreateWorkspace(t.Context(), store.WorkspaceInput{Slug: "team", Name: "Team"})
	if err != nil {
		t.Fatal(err)
	}
	issueID, err := st.CreateIssue(t.Context(), workspaceID, store.IssueInput{Title: "canonical issue", Body: "body"}, 0)
	if err != nil {
		t.Fatal(err)
	}

	for _, suffix := range []string{"", "/markdown", "/fragments/article?x=1"} {
		res, err := client.Get(srv.URL + fmt.Sprintf("/w/default/issues/%d%s", issueID, suffix))
		if err != nil {
			t.Fatalf("GET wrong-workspace issue %q: %v", suffix, err)
		}
		_ = readBody(t, res)
		want := fmt.Sprintf("/w/team/issues/%d%s", issueID, suffix)
		if res.StatusCode != http.StatusFound || res.Header.Get("Location") != want {
			t.Errorf("wrong-workspace GET %q status/location = %d/%q, want 302/%q", suffix, res.StatusCode, res.Header.Get("Location"), want)
		}
	}

	res, err := client.Get(srv.URL + fmt.Sprintf("/w/team/issues/%d", issueID))
	if err != nil {
		t.Fatalf("GET canonical detail: %v", err)
	}
	token := csrfToken(t, readBody(t, res))
	res, err = client.PostForm(srv.URL+fmt.Sprintf("/w/default/issues/%d/comments", issueID), url.Values{
		"_token": {token},
		"body":   {"wrong workspace"},
	})
	if err != nil {
		t.Fatalf("POST wrong-workspace issue comment: %v", err)
	}
	_ = readBody(t, res)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("wrong-workspace POST status = %d, want 404", res.StatusCode)
	}
}
