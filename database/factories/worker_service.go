package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var WorkerService = factory.New(func(_ *factory.Faker) models.WorkerService {
	return models.WorkerService{
		RateKES: 3000,
		Note:    "",
		Active:  true,
	}
}).For(SexWorkerProfile).For(Service)
