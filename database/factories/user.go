package factories

import (
	"strings"

	"go.laravel.com/factory"

	"app/models"
)

var User = factory.New(func(fake *factory.Faker) models.User {
	return models.User{
		Name:            fake.Name(),
		Email:           strings.ToLower(fake.Unique().Email()),
		EmailVerifiedAt: new(fake.Now()),
		Palette:         "chalk",
	}
})

func Unverified(_ *factory.Faker, user *models.User) {
	user.EmailVerifiedAt = nil
}
