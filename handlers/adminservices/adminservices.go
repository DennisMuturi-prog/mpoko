package adminservices

import (
	"errors"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
)

type StoreService struct {
	Name string `json:"name"`
}

func (f *StoreService) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Min(actions.MinServiceNameRunes), rule.Max(actions.MaxServiceNameRunes)).Label("service name"),
	)
}

type UpdateService struct {
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

func (f *UpdateService) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Min(actions.MinServiceNameRunes), rule.Max(actions.MaxServiceNameRunes)).Label("service name"),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[StoreService]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := actions.AdminCreateService(r, form.Name); err != nil {
		switch {
		case errors.Is(err, actions.ErrServiceNameInvalid):
			return web.Invalid("name", "Service name must be between 2 and 80 characters.")
		case errors.Is(err, actions.ErrServiceNameTaken):
			return web.Invalid("name", "A Service with that name already exists.")
		default:
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("admin.index").With("status", "Service added to catalog.")
}

func Update(r *web.Request) *web.Response {
	serviceID, err := r.PathInt("service")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[UpdateService]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := actions.AdminUpdateService(r, serviceID, form.Name, form.Active); err != nil {
		switch {
		case errors.Is(err, actions.ErrServiceNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, actions.ErrServiceNameInvalid):
			return web.Invalid("name", "Service name must be between 2 and 80 characters.")
		case errors.Is(err, actions.ErrServiceNameTaken):
			return web.Invalid("name", "A Service with that name already exists.")
		default:
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("admin.index").With("status", "Service updated.")
}
