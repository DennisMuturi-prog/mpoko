package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/adminconsole"
	"app/handlers/adminreports"
	"app/handlers/adminservices"
	"app/handlers/adminsuspensions"
	"app/handlers/adminverifications"
	"app/handlers/blocks"
	"app/handlers/conversationclosures"
	"app/handlers/conversationmessages"
	"app/handlers/conversations"
	"app/handlers/discoveredworkers"
	"app/handlers/fakeverifications"
	"app/handlers/gallerycovers"
	"app/handlers/galleryorders"
	"app/handlers/galleryphotos"
	"app/handlers/linkuparrivals"
	"app/handlers/linkupcancellations"
	"app/handlers/linkupcompletions"
	"app/handlers/linkupconfirmations"
	"app/handlers/linkupdeclines"
	"app/handlers/linkupenroute"
	"app/handlers/linkupfallbackpins"
	"app/handlers/linkuplocations"
	"app/handlers/linkupratings"
	"app/handlers/linkups"
	"app/handlers/pokeacceptances"
	"app/handlers/pokedeclines"
	"app/handlers/pokes"
	"app/handlers/registrations"
	"app/handlers/reports"
	"app/handlers/scans"
	"app/handlers/sessions"
	"app/handlers/verifications"
	"app/handlers/verificationwebhooks"
	"app/handlers/welcome"
	"app/handlers/workeravailability"
	"app/handlers/workerdashboard"
	"app/handlers/workerheartbeats"
	"app/handlers/workerpokes"
	"app/handlers/workerprofiles"
	"app/handlers/workerservices"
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
	authenticated.Get("/gallery-photos/{photo}", galleryphotos.Show).Name("gallery.photos.show")
	authenticated.Get("/conversations", conversations.Index).Name("conversations.index")
	authenticated.Get("/conversations/{conversation}", conversations.Show).Name("conversations.show")
	authenticated.Post("/conversations/{conversation}/messages", conversationmessages.Store).Name("conversations.messages.store")
	authenticated.Post("/conversations/{conversation}/close", conversationclosures.Store).Name("conversations.close")
	authenticated.Post("/conversations/{conversation}/link-ups", linkups.Store).Name("conversations.linkups.store")
	authenticated.Delete("/link-ups/{linkup}", linkups.Destroy).Name("linkups.destroy")
	authenticated.Post("/link-ups/{linkup}/confirmation", linkupconfirmations.Store).Name("linkups.confirm")
	authenticated.Post("/link-ups/{linkup}/decline", linkupdeclines.Store).Name("linkups.decline")
	authenticated.Post("/link-ups/{linkup}/en-route", linkupenroute.Store).Name("linkups.enroute")
	authenticated.Post("/link-ups/{linkup}/arrival", linkuparrivals.Store).Name("linkups.arrive")
	authenticated.Post("/link-ups/{linkup}/completion", linkupcompletions.Store).Name("linkups.complete")
	authenticated.Post("/link-ups/{linkup}/cancellation", linkupcancellations.Store).Name("linkups.cancel")
	authenticated.Get("/link-ups/{linkup}/location", linkuplocations.Show).Name("linkups.location.show")
	authenticated.Put("/link-ups/{linkup}/location", linkuplocations.Update).Name("linkups.location.update")
	authenticated.Delete("/link-ups/{linkup}/location", linkuplocations.Destroy).Name("linkups.location.destroy")
	authenticated.Put("/link-ups/{linkup}/fallback-pin", linkupfallbackpins.Update).Name("linkups.fallbackpin.update")
	authenticated.Post("/link-ups/{linkup}/ratings", linkupratings.Store).Name("linkups.ratings.store")
	authenticated.Post("/blocks", blocks.Store).Name("blocks.store")
	authenticated.Post("/reports", reports.Store).Name("reports.store")

	worker := authenticated.Middleware(authguard.RequireRole(models.RoleSexWorker))
	worker.Get("/worker", workerdashboard.Show).Name("worker.dashboard")
	worker.Put("/worker/availability", workeravailability.Update).Name("worker.availability.update")
	worker.Post("/worker/heartbeat", workerheartbeats.Store).Name("worker.heartbeat.store")
	worker.Get("/worker/profile", workerprofiles.Edit).Name("worker.profile.edit")
	worker.Patch("/worker/profile", workerprofiles.Update).Name("worker.profile.update")
	worker.Put("/worker/services", workerservices.Update).Name("worker.services.update")
	worker.Post("/worker/gallery", galleryphotos.Store).Name("worker.gallery.store")
	worker.Put("/worker/gallery/order", galleryorders.Update).Name("worker.gallery.order")
	worker.Put("/worker/gallery/{photo}/cover", gallerycovers.Update).Name("worker.gallery.cover")
	worker.Delete("/worker/gallery/{photo}", galleryphotos.Destroy).Name("worker.gallery.destroy")
	worker.Post("/worker/verification", verifications.Store).Name("worker.verification.store")
	worker.Get("/worker/verification/fake", fakeverifications.Show).Name("worker.verification.fake.show")
	worker.Post("/worker/verification/fake", fakeverifications.Store).Name("worker.verification.fake.store")
	worker.Get("/worker/pokes", workerpokes.Index).Name("worker.pokes.index")
	worker.Post("/worker/pokes/{poke}/acceptance", pokeacceptances.Store).Name("worker.pokes.accept")
	worker.Post("/worker/pokes/{poke}/decline", pokedeclines.Store).Name("worker.pokes.decline")

	enjoyer := authenticated.Middleware(authguard.RequireRole(models.RoleSexEnjoyer))
	enjoyer.Get("/scan", scans.Index).Name("scan.index")
	enjoyer.Get("/workers/{user}", discoveredworkers.Show).Name("workers.show")
	enjoyer.Get("/pokes", pokes.Index).Name("enjoyer.pokes.index")
	enjoyer.Post("/workers/{user}/pokes", pokes.Store).Name("pokes.store")
	enjoyer.Delete("/pokes/{poke}", pokes.Destroy).Name("pokes.destroy")

	admin := authenticated.Middleware(authguard.RequireAdmin{})
	admin.Get("/admin", adminconsole.Index).Name("admin.index")
	admin.Post("/admin/services", adminservices.Store).Name("admin.services.store")
	admin.Patch("/admin/services/{service}", adminservices.Update).Name("admin.services.update")
	admin.Patch("/admin/reports/{report}", adminreports.Update).Name("admin.reports.update")
	admin.Post("/admin/users/{user}/suspension", adminsuspensions.Store).Name("admin.users.suspend")
	admin.Delete("/admin/users/{user}/suspension", adminsuspensions.Destroy).Name("admin.users.unsuspend")
	admin.Post("/admin/verifications/{profile}/review", adminverifications.Store).Name("admin.verifications.review")

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
