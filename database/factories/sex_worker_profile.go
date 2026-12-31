package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var SexWorkerProfile = factory.New(func(_ *factory.Faker) models.SexWorkerProfile {
	return models.SexWorkerProfile{
		Bio:                "",
		VerificationStatus: models.VerificationUnverified,
		Availability:       models.AvailabilityOffline,
	}
}).For(User.State(SexWorker))

func VerifiedProfile(fake *factory.Faker, profile *models.SexWorkerProfile) {
	now := fake.Now().UTC()
	birthYear := now.Year() - 25

	profile.VerificationStatus = models.VerificationVerified
	profile.VerifiedAt = &now
	profile.VerifiedBirthYear = &birthYear
}

func OnlineProfile(fake *factory.Faker, profile *models.SexWorkerProfile) {
	VerifiedProfile(fake, profile)
	profile.Availability = models.AvailabilityOnline
	profile.LastSeenAt = new(fake.Now().UTC())
}

func BusyProfile(fake *factory.Faker, profile *models.SexWorkerProfile) {
	VerifiedProfile(fake, profile)
	profile.Availability = models.AvailabilityBusy
	profile.LastSeenAt = new(fake.Now().UTC())
}
