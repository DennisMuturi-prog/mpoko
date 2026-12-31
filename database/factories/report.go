package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var Report = factory.New(func(_ *factory.Faker) models.Report {
	return models.Report{
		Reason:  models.ReportReasonHarassment,
		Details: "",
		Status:  models.ReportStatusOpen,
	}
}).For(User.State(SexEnjoyer), "reporter").For(User.State(SexWorker), "reported")
