package registrations

import (
	"context"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/event"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type StoreRegistration struct {
	Email       string `json:"email" transform:"lowercase"`
	Password    string `json:"password"`
	Role        string `json:"role"`
	DisplayName string `json:"display_name"`
	DateOfBirth string `json:"date_of_birth"`
}

func (f *StoreRegistration) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Bail, rule.Required, rule.Email, model.Unique[models.User]()),
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password, rule.Confirmed),
		rule.Field(&f.Role, rule.Required, rule.In(string(models.RoleSexWorker), string(models.RoleSexEnjoyer))),
		rule.Field(&f.DisplayName, rule.Required, rule.Min(2), rule.Max(60)).Label("display name"),
		rule.Field(&f.DateOfBirth,
			rule.Bail,
			rule.Required,
			rule.DateFormat(time.DateOnly),
			rule.Func(func(ctx context.Context, field validation.Field) error {
				dob, err := time.Parse(time.DateOnly, field.String())
				if err != nil {
					return field.Fail("The :attribute field must be a valid date.")
				}
				now := date.Now(ctx).UTC()
				today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
				if dob.After(today) {
					return field.Fail("The :attribute field cannot be in the future.")
				}
				if models.AgeAt(dob, now) < 18 {
					return field.Fail("You must be at least 18 years old to register.")
				}

				return nil
			}),
		).Label("date of birth"),
	)
}

func Create(r *web.Request) *web.Response {
	now := date.Now(r).UTC()
	return inertia.Render("Auth/Register", inertia.Props{
		"today":             now.Format(time.DateOnly),
		"max_date_of_birth": models.LatestAdultDOB(now).Format(time.DateOnly),
	})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[StoreRegistration]()
	if err != nil {
		return web.Fail(err)
	}

	dob, err := time.Parse(time.DateOnly, form.DateOfBirth)
	if err != nil {
		return web.Invalid("date_of_birth", "The date of birth field must be a valid date.")
	}

	user, err := actions.RegisterUser(r, actions.RegisterUserInput{
		Email:       form.Email,
		Password:    form.Password,
		Role:        models.UserRole(form.Role),
		DisplayName: form.DisplayName,
		DateOfBirth: dob,
	})
	if err != nil {
		return web.Fail(err)
	}

	if err := event.Dispatch(r, auth.Registered[models.User]{User: user}); err != nil {
		return web.Fail(err)
	}

	if err := auth.Login(r, &user, false); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(user.HomePath())
}
