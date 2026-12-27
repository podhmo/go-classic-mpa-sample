package factories

import (
	"go.laravel.com/factory"

	"github.com/podhmo/go-classic-mpa-sample/models"
)

// DiscussionThread makes a thread with its own discussion and author.
var DiscussionThread = factory.New(func(fake *factory.Faker) models.DiscussionThread {
	return models.DiscussionThread{Body: fake.Paragraph()}
}).For(Discussion, "discussion").For(User, "author")

// AnswerThread makes the thread the discussion's answer.
func AnswerThread(_ *factory.Faker, thread *models.DiscussionThread) {
	thread.IsAnswer = true
}
