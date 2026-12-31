package workeravailability

import (
	"errors"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type UpdateAvailability struct {
	Availability models.WorkerAvailability `json:"availability"`
	Lat          *float64                  `json:"lat"`
	Lng          *float64                  `json:"lng"`
}

func (f *UpdateAvailability) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Availability, rule.Required, rule.In(models.AvailabilityOnline, models.AvailabilityOffline)).
			Label("worker availability"),
		rule.Field(&f.Lat, rule.When(f.Availability == models.AvailabilityOnline, rule.Required), rule.Between(-90, 90)).
			Label("latitude"),
		rule.Field(&f.Lng, rule.When(f.Availability == models.AvailabilityOnline, rule.Required), rule.Between(-180, 180)).
			Label("longitude"),
	)
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[UpdateAvailability]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)

	switch form.Availability {
	case models.AvailabilityOnline:
		if _, err := actions.GoOnline(r, user, *form.Lat, *form.Lng); err != nil {
			if errors.Is(err, actions.ErrWorkerBusy) {
				return web.Invalid("availability", "You cannot change Worker Availability while Busy in an active Link-Up.")
			}
			if notReady, ok := errors.AsType[*actions.NotReadyError](err); ok {
				return web.Invalid(
					"availability",
					"Cannot go Online yet: "+strings.Join(notReady.Readiness.Missing, " "),
				)
			}
			if errors.Is(err, actions.ErrInvalidCoordinates) {
				return web.Invalid("lat", "Valid GPS coordinates are required to go Online.")
			}

			return web.Fail(err)
		}

		return web.RedirectRoute("worker.dashboard").With("status", "You are now Online and visible in nearby Scans.")

	case models.AvailabilityOffline:
		if _, err := actions.GoOffline(r, user); err != nil {
			if errors.Is(err, actions.ErrWorkerBusy) {
				return web.Invalid("availability", "You cannot change Worker Availability while Busy in an active Link-Up.")
			}

			return web.Fail(err)
		}

		return web.RedirectRoute("worker.dashboard").With("status", "You are now Offline.")

	default:
		return web.Invalid("availability", "Invalid Worker Availability value.")
	}
}
