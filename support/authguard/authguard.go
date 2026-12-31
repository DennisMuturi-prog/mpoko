package authguard

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
)

type RejectSuspended struct{}

func (RejectSuspended) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user == nil || !user.IsSuspended() {
		return next(r)
	}

	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	if r.WantsJSON() || r.URL.Path == "/broadcasting/auth" {
		return web.Abort(http.StatusForbidden)
	}

	inertia.ClearHistory(r)

	return web.RedirectRoute("login").With("error", "This account has been suspended.")
}

type RoleMiddleware struct {
	Role models.UserRole
}

func RequireRole(role models.UserRole) RoleMiddleware {
	return RoleMiddleware{Role: role}
}

func (m RoleMiddleware) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	if user.Role != m.Role {
		return web.Abort(http.StatusForbidden)
	}

	return next(r)
}

type RequireAdmin struct{}

func (RequireAdmin) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	if !user.IsAdmin {
		return web.Abort(http.StatusForbidden)
	}

	return next(r)
}

type RedirectIfAuthenticated struct{}

func (RedirectIfAuthenticated) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return next(r)
	}

	return web.Redirect(user.HomePath())
}
