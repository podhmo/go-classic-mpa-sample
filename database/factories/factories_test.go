package factories

import (
	"context"
	"path/filepath"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/factory"
	"go.laravel.com/hash"

	"github.com/podhmo/go-classic-mpa-sample/database/migrations"
)

func openTestDatabase(t *testing.T) context.Context {
	t.Helper()
	database, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "test.db")}, sqlite.Driver)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	if _, err := (db.Migrator{DB: database, Migrations: migrations.SchemaBaseline}).Migrate(context.Background()); err != nil {
		t.Fatalf("migrate schema baseline: %v", err)
	}
	return factory.WithFaker(database.Context(context.Background()), &factory.Faker{
		Hasher: hash.Hasher{Rounds: hash.MinRounds},
	})
}

func TestIssueFactoryCreatesWorkspaceAndAuthorGraph(t *testing.T) {
	ctx := openTestDatabase(t)

	issue, err := Issue.Create(ctx)
	if err != nil {
		t.Fatalf("create issue: %v", err)
	}
	if issue.ID == 0 || issue.WorkspaceID == 0 || issue.AuthorID == nil {
		t.Fatalf("incomplete issue graph: %+v", issue)
	}
	if issue.Workspace == nil || issue.Author == nil {
		t.Fatalf("parents were not attached: workspace=%v author=%v", issue.Workspace, issue.Author)
	}
	if issue.Version != 1 || issue.CreatedAt.IsZero() || issue.UpdatedAt.IsZero() {
		t.Fatalf("defaults/timestamps missing: %+v", issue)
	}
}

func TestDiscussionFactoryCreatesCategoryWorkspaceAndAuthorGraph(t *testing.T) {
	ctx := openTestDatabase(t)

	discussion, err := Discussion.Create(ctx)
	if err != nil {
		t.Fatalf("create discussion: %v", err)
	}
	if discussion.ID == 0 || discussion.WorkspaceID == 0 || discussion.CategoryID == 0 || discussion.AuthorID == nil {
		t.Fatalf("incomplete discussion graph: %+v", discussion)
	}
	if discussion.Workspace == nil || discussion.Category == nil || discussion.Author == nil {
		t.Fatalf("parents were not attached: %+v", discussion)
	}
}

func TestNestedCommentFactoriesCreateTheirParents(t *testing.T) {
	ctx := openTestDatabase(t)

	comment, err := Comment.Create(ctx)
	if err != nil {
		t.Fatalf("create issue comment: %v", err)
	}
	if comment.IssueID == 0 || comment.AuthorID == nil || comment.Issue == nil {
		t.Fatalf("incomplete issue comment graph: %+v", comment)
	}

	reply, err := DiscussionComment.Create(ctx)
	if err != nil {
		t.Fatalf("create discussion reply: %v", err)
	}
	if reply.ThreadID == 0 || reply.AuthorID == nil || reply.Thread == nil {
		t.Fatalf("incomplete discussion reply graph: %+v", reply)
	}
}

func TestPullCommentFactoryCreatesPullRequestAndAuthorGraph(t *testing.T) {
	ctx := openTestDatabase(t)

	comment, err := PullComment.Create(ctx)
	if err != nil {
		t.Fatalf("create pull comment: %v", err)
	}
	if comment.PRID == 0 || comment.AuthorID == nil || comment.PullRequest == nil {
		t.Fatalf("incomplete pull comment graph: %+v", comment)
	}
}

func TestWorkspaceScopedLabelFactoryAppliesStates(t *testing.T) {
	ctx := openTestDatabase(t)

	label, err := Label.For("workspace", Workspace).State(DiscussionLabel, ArchivedLabel).Create(ctx)
	if err != nil {
		t.Fatalf("create label: %v", err)
	}
	if label.WorkspaceID == nil || label.Workspace == nil {
		t.Fatalf("workspace parent missing: %+v", label)
	}
	if label.Kind != "discussion" || !label.Archived || label.Version != 1 {
		t.Fatalf("states/defaults not applied: %+v", label)
	}
}
