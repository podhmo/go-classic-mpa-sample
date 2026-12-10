package factories

import (
	"go.laravel.com/factory"

	"github.com/podhmo/go-classic-mpa-sample/models"
)

// Workspace makes a workspace with a unique slug.
var Workspace = factory.New(func(fake *factory.Faker) models.Workspace {
	name := fake.Unique().Company()
	return models.Workspace{
		Slug:        fake.Unique().Slug(),
		Name:        name,
		Description: fake.Sentence(),
	}
})
