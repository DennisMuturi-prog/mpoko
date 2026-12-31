package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/registrations"
	"app/handlers/scans"
	"app/handlers/sessions"
	"app/handlers/welcome"
	"app/handlers/workerdashboard"
	"app/models"
	"app/support/authguard"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", welcome.Show).Name("home")

	guest := route.Middleware(authguard.RedirectIfAuthenticated{})
	guest.Get("/register", registrations.Create).Name("register")
	guest.Post("/register", registrations.Store)
	guest.Get("/login", sessions.Create).Name("login")
	guest.Post("/login", sessions.Store)

	authenticated := route.Middleware(auth.Authenticate{})
	authenticated.Post("/logout", sessions.Destroy).Name("logout")

	worker := authenticated.Middleware(authguard.RequireRole(models.RoleSexWorker))
	worker.Get("/worker", workerdashboard.Show).Name("worker.dashboard")

	enjoyer := authenticated.Middleware(authguard.RequireRole(models.RoleSexEnjoyer))
	enjoyer.Get("/scan", scans.Index).Name("scan.index")

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
