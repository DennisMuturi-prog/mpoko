package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/fakeverifications"
	"app/handlers/registrations"
	"app/handlers/scans"
	"app/handlers/sessions"
	"app/handlers/verifications"
	"app/handlers/verificationwebhooks"
	"app/handlers/welcome"
	"app/handlers/workerdashboard"
	"app/models"
	"app/support/authguard"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", welcome.Show).Name("home")

	route.Post("/webhooks/verification", verificationwebhooks.Store).
		Name("webhooks.verification.store").
		Without(middleware.ValidateCSRFToken{})

	guest := route.Middleware(authguard.RedirectIfAuthenticated{})
	guest.Get("/register", registrations.Create).Name("register")
	guest.Post("/register", registrations.Store)
	guest.Get("/login", sessions.Create).Name("login")
	guest.Post("/login", sessions.Store)

	authenticated := route.Middleware(auth.Authenticate{})
	authenticated.Post("/logout", sessions.Destroy).Name("logout")

	worker := authenticated.Middleware(authguard.RequireRole(models.RoleSexWorker))
	worker.Get("/worker", workerdashboard.Show).Name("worker.dashboard")
	worker.Post("/worker/verification", verifications.Store).Name("worker.verification.store")
	worker.Get("/worker/verification/fake", fakeverifications.Show).Name("worker.verification.fake.show")
	worker.Post("/worker/verification/fake", fakeverifications.Store).Name("worker.verification.fake.store")

	enjoyer := authenticated.Middleware(authguard.RequireRole(models.RoleSexEnjoyer))
	enjoyer.Get("/scan", scans.Index).Name("scan.index")

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
