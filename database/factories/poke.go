package factories

import (
	"time"

	"go.laravel.com/factory"

	"app/models"
)

var Poke = factory.New(func(fake *factory.Faker) models.Poke {
	now := fake.Now().UTC()

	return models.Poke{
		Note:      "",
		Status:    models.PokePending,
		ExpiresAt: now.Add(30 * time.Minute),
	}
}).For(User.State(SexEnjoyer), "enjoyer").For(User.State(SexWorker), "worker")

func AcceptedPoke(fake *factory.Faker, poke *models.Poke) {
	now := fake.Now().UTC()
	poke.Status = models.PokeAccepted
	poke.RespondedAt = &now
}

func DeclinedPoke(fake *factory.Faker, poke *models.Poke) {
	now := fake.Now().UTC()
	poke.Status = models.PokeDeclined
	poke.RespondedAt = &now
}

func ExpiredPoke(fake *factory.Faker, poke *models.Poke) {
	now := fake.Now().UTC()
	poke.Status = models.PokeExpired
	poke.ExpiresAt = now.Add(-time.Minute)
	poke.RespondedAt = &now
}

func WithServiceBundle(bundle models.ServiceBundle) func(*factory.Faker, *models.Poke) {
	return func(_ *factory.Faker, poke *models.Poke) {
		id := bundle.ID
		poke.ServiceBundleID = &id
	}
}
