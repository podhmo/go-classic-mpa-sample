package factories

import (
	"go.laravel.com/factory"

	"github.com/podhmo/go-classic-mpa-sample/models"
)

// Issue makes an open issue with its own workspace and author.
var Issue = factory.New(func(fake *factory.Faker) models.Issue {
	return models.Issue{
		Title:  fake.Sentence(),
		Body:   fake.Paragraph(),
		Status: "open",
	}
}).For("workspace", Workspace).For("author", User)

// ClosedIssue makes the issue closed.
func ClosedIssue(_ *factory.Faker, issue *models.Issue) {
	issue.Status = "closed"
}

// AnonymousIssue removes the issue's author.
func AnonymousIssue(_ *factory.Faker, issue *models.Issue) {
	issue.AuthorID = nil
	issue.Author = nil
}
