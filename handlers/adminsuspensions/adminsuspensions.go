package adminsuspensions

import (
	"errors"
	"net/http"

	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

func Store(r *web.Request) *web.Response {
	targetUserID, err := r.PathInt("user")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	admin := models.CurrentUser(r)
	if _, err := actions.AdminSuspendUser(r, admin, targetUserID); err != nil {
		switch {
		case errors.Is(err, actions.ErrAdminForbidden):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrCannotSuspendSelf):
			return web.Invalid("user", "You cannot suspend your own account.")
		case errors.Is(err, actions.ErrNotFound):
			return web.Abort(http.StatusNotFound)
		default:
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("admin.index").With("status", "Account suspended.")
}

func Destroy(r *web.Request) *web.Response {
	targetUserID, err := r.PathInt("user")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	admin := models.CurrentUser(r)
	if _, err := actions.AdminUnsuspendUser(r, admin, targetUserID); err != nil {
		switch {
		case errors.Is(err, actions.ErrAdminForbidden):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrNotFound):
			return web.Abort(http.StatusNotFound)
		default:
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("admin.index").With("status", "Account unsuspended.")
}
