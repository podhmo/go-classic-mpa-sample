package factories

import (
	"fmt"

	"go.laravel.com/factory"

	"github.com/podhmo/go-classic-mpa-sample/models"
)

// PullRequest makes an open pull request with its own author. Refs are fake
// branch names because git-derived content remains outside the model layer.
var PullRequest = factory.New(func(fake *factory.Faker) models.PullRequest {
	slug := fake.Unique().Slug()
	return models.PullRequest{
		BaseRef: "refs/heads/main",
		HeadRef: fmt.Sprintf("refs/heads/%s", slug),
		Title:   fake.Sentence(),
		Body:    fake.Paragraph(),
		Status:  "open",
	}
}).For("author", User)

// ClosedPullRequest makes the pull request closed.
func ClosedPullRequest(fake *factory.Faker, pull *models.PullRequest) {
	pull.Status = "closed"
	closedAt := fake.Now()
	pull.ClosedAt = &closedAt
}
