package factories

import (
	"go.laravel.com/factory"

	"github.com/podhmo/go-classic-mpa-sample/models"
)

// Label makes a shared issue label. Use For("workspace", Workspace) for a
// workspace-scoped label.
var Label = factory.New(func(fake *factory.Faker) models.Label {
	return models.Label{
		Kind:  "issue",
		Name:  fake.Unique().Word(),
		Color: fake.Pick("#d73a4a", "#1f6feb", "#a2eeef", "#0075ca"),
	}
})

// DiscussionLabel makes the label part of the discussion label pool.
func DiscussionLabel(_ *factory.Faker, label *models.Label) {
	label.Kind = "discussion"
}

// ArchivedLabel archives the label.
func ArchivedLabel(_ *factory.Faker, label *models.Label) {
	label.Archived = true
}
