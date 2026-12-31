package factories

import (
	"time"

	"go.laravel.com/factory"

	"app/models"
)

var User = factory.New(func(fake *factory.Faker) models.User {
	displayName := fake.Name()
	now := fake.Now().UTC()
	dob := time.Date(now.Year()-25, now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	return models.User{
		Name:            displayName,
		DisplayName:     displayName,
		Email:           fake.Unique().Email(),
		EmailVerifiedAt: new(now),
		Password:        fake.Password(),
		Role:            models.RoleSexEnjoyer,
		DateOfBirth:     &dob,
	}
})

func Unverified(_ *factory.Faker, user *models.User) {
	user.EmailVerifiedAt = nil
}

func SexWorker(_ *factory.Faker, user *models.User) {
	user.Role = models.RoleSexWorker
}

func SexEnjoyer(_ *factory.Faker, user *models.User) {
	user.Role = models.RoleSexEnjoyer
}

func Admin(_ *factory.Faker, user *models.User) {
	user.IsAdmin = true
}

func Suspended(fake *factory.Faker, user *models.User) {
	user.SuspendedAt = new(fake.Now().UTC())
}
