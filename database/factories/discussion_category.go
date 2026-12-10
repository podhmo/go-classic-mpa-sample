package factories

import (
	"go.laravel.com/factory"

	"github.com/podhmo/go-classic-mpa-sample/models"
)

// DiscussionCategory makes an open-format discussion category.
var DiscussionCategory = factory.New(func(fake *factory.Faker) models.DiscussionCategory {
	name := fake.Unique().Company()
	return models.DiscussionCategory{
		Name:        name,
		Slug:        fake.Unique().Slug(),
		Description: fake.Sentence(),
		Format:      models.DiscussionFormatOpen,
	}
})

// QA makes the discussion category question-and-answer formatted.
func QA(_ *factory.Faker, category *models.DiscussionCategory) {
	category.Format = models.DiscussionFormatQA
}
