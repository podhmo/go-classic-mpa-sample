package factories

import (
	"go.laravel.com/factory"

	"github.com/podhmo/go-classic-mpa-sample/models"
)

// User makes an account whose password is "password".
var User = factory.New(func(fake *factory.Faker) models.User {
	password := fake.Password()
	return models.User{
		Name:     fake.Unique().UserName(),
		Password: &password,
	}
})
