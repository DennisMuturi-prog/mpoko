package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var Block = factory.New(func(_ *factory.Faker) models.Block {
	return models.Block{}
}).For(User.State(SexEnjoyer), "blocker").For(User.State(SexWorker), "blocked")
