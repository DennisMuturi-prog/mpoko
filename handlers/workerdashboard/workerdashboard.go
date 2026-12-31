package workerdashboard

import (
	"net/url"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/verification"
)

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	profile, err := model.Query[models.SexWorkerProfile]().
		WhereEq("user_id", user.ID).
		First(r)
	if err != nil {
		return web.Fail(err)
	}

	props := inertia.Props{
		"profile": profile,
	}

	if _, isFake := services.From(r).Verification.(*verification.FakeProvider); isFake &&
		profile.VerificationStatus == models.VerificationPending &&
		profile.VerificationProviderRef != nil {
		props["fakeVerificationUrl"] = "/worker/verification/fake?ref=" + url.QueryEscape(*profile.VerificationProviderRef)
	}

	return inertia.Render("Worker/Dashboard", props)
}
