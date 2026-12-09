package factories

import (
	"go.laravel.com/factory"

	"github.com/podhmo/go-classic-mpa-sample/models"
)

// PullComment makes a conversation comment with its own pull request and
// author.
var PullComment = factory.New(func(fake *factory.Faker) models.PullComment {
	return models.PullComment{Body: fake.Paragraph()}
}).For("pull_request", PullRequest).For("author", User)
