package factories

import (
	"go.laravel.com/factory"

	"github.com/podhmo/go-classic-mpa-sample/models"
)

// Discussion makes a discussion with its own workspace, category, and author.
var Discussion = factory.New(func(fake *factory.Faker) models.Discussion {
	return models.Discussion{
		Title: fake.Sentence(),
		Body:  fake.Paragraph(),
	}
}).For("workspace", Workspace).For("category", DiscussionCategory).For("author", User)

// AnonymousDiscussion removes the discussion's author.
func AnonymousDiscussion(_ *factory.Faker, discussion *models.Discussion) {
	discussion.AuthorID = nil
	discussion.Author = nil
}
