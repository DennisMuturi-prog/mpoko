package workerservices

import (
	"errors"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type ServiceRow struct {
	ServiceID int64  `json:"service_id"`
	Enabled   bool   `json:"enabled"`
	RateKES   *int   `json:"rate_kes"`
	Note      string `json:"note"`
}

type UpdateWorkerServices struct {
	Services []ServiceRow `json:"services"`
}

func (f *UpdateWorkerServices) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Services, rule.Max(50)),
	)
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[UpdateWorkerServices]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	profile, err := model.Query[models.SexWorkerProfile]().
		WhereEq("user_id", user.ID).
		First(r)
	if err != nil {
		return web.Fail(err)
	}

	items := make([]actions.WorkerServiceItem, 0, len(form.Services))
	for _, row := range form.Services {
		rate := 0
		if row.RateKES != nil {
			rate = *row.RateKES
		}
		items = append(items, actions.WorkerServiceItem{
			ServiceID: row.ServiceID,
			Enabled:   row.Enabled,
			RateKES:   rate,
			Note:      row.Note,
		})
	}

	if err := actions.SyncWorkerServices(r, &profile, items); err != nil {
		if invalid, ok := errors.AsType[*actions.ValidationError](err); ok {
			return web.InvalidErrors(invalid.Fields)
		}

		return web.Fail(err)
	}

	return web.RedirectRoute("worker.profile.edit").With("status", "Services and Rates saved.")
}
