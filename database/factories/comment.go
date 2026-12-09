package factories

import (
	"go.laravel.com/factory"

	"github.com/podhmo/go-classic-mpa-sample/models"
)

// Comment makes an issue comment with its own issue and author.
var Comment = factory.New(func(fake *factory.Faker) models.Comment {
	return models.Comment{Body: fake.Paragraph()}
}).For("issue", Issue).For("author", User)
