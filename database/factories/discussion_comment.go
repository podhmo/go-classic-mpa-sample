package factories

import (
	"go.laravel.com/factory"

	"github.com/podhmo/go-classic-mpa-sample/models"
)

// DiscussionComment makes a reply with its own thread and author.
var DiscussionComment = factory.New(func(fake *factory.Faker) models.DiscussionComment {
	return models.DiscussionComment{Body: fake.Paragraph()}
}).For(DiscussionThread, "thread").For(User, "author")
