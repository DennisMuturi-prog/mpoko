package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var Rating = factory.New(func(_ *factory.Faker) models.Rating {
	return models.Rating{
		Score:   5,
		Comment: "",
	}
}).For(LinkUp.State(CompletedLinkUp)).For(User.State(SexEnjoyer), "rater").For(User.State(SexWorker), "ratee")
