package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var ServiceBundle = factory.New(func(_ *factory.Faker) models.ServiceBundle {
	return models.ServiceBundle{
		ListedTotalKES: 3000,
	}
}).For(User.State(SexWorker), "worker")

var ServiceBundleItem = factory.New(func(_ *factory.Faker) models.ServiceBundleItem {
	return models.ServiceBundleItem{
		ListedRateKES: 3000,
	}
}).For(ServiceBundle).For(Service)
