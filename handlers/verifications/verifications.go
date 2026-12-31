package verifications

import (
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	callbackURL, err := urls.Route(r, "worker.dashboard")
	if err != nil {
		return web.Fail(err)
	}

	hostedURL, err := actions.StartVerification(r, user, callbackURL)
	if err != nil {
		switch {
		case errors.Is(err, actions.ErrUnderageLocked):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrVerificationNotStartable):
			return web.Abort(http.StatusConflict)
		default:
			return web.Fail(err)
		}
	}

	if strings.HasPrefix(hostedURL, "http://") || strings.HasPrefix(hostedURL, "https://") {
		return inertia.Location(hostedURL)
	}

	return web.Redirect(hostedURL)
}
