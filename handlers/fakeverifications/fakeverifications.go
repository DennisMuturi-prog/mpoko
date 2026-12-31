package fakeverifications

import (
	"encoding/json"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/services"
	"app/support/verification"
)

type fakeVerificationQuery struct {
	Ref string `json:"ref"`
}

type StoreFakeVerification struct {
	ProviderRef string `json:"provider_ref"`
	Decision    string `json:"decision"`
}

func (f *StoreFakeVerification) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ProviderRef, rule.Required),
		rule.Field(&f.Decision, rule.Required, rule.In("approve", "needs_review", "reject_retryable", "reject_underage")),
	)
}

func Show(r *web.Request) *web.Response {
	if _, ok := services.From(r).Verification.(*verification.FakeProvider); !ok {
		return web.Abort(http.StatusNotFound)
	}

	user := models.CurrentUser(r)
	profile, err := model.Query[models.SexWorkerProfile]().
		WhereEq("user_id", user.ID).
		First(r)
	if err != nil {
		return web.Fail(err)
	}

	if profile.VerificationProviderRef == nil {
		return web.RedirectRoute("worker.dashboard")
	}

	query, err := r.Query[fakeVerificationQuery]()
	if err != nil {
		return web.Fail(err)
	}

	if query.Ref != "" && query.Ref != *profile.VerificationProviderRef {
		return web.Abort(http.StatusNotFound)
	}

	return inertia.Render("Worker/FakeVerification", inertia.Props{
		"providerRef": *profile.VerificationProviderRef,
		"profile":     profile,
	})
}

func Store(r *web.Request) *web.Response {
	provider, ok := services.From(r).Verification.(*verification.FakeProvider)
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[StoreFakeVerification]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	profile, err := model.Query[models.SexWorkerProfile]().
		WhereEq("user_id", user.ID).
		First(r)
	if err != nil {
		return web.Fail(err)
	}

	if profile.VerificationProviderRef == nil || *profile.VerificationProviderRef != form.ProviderRef {
		return web.Abort(http.StatusNotFound)
	}

	payload := verification.FakeWebhookPayload{
		ProviderRef: form.ProviderRef,
	}

	var flashKey, flashMessage string
	switch form.Decision {
	case "approve":
		birthYear := date.Now(r).UTC().Year() - 25
		payload.Outcome = verification.DecisionVerified
		payload.BirthYear = &birthYear
		flashKey = "status"
		flashMessage = "Verification approved. You are now Verified."
	case "needs_review":
		payload.Outcome = verification.DecisionNeedsReview
		payload.Reason = "Manual review required"
		flashKey = "status"
		flashMessage = "Verification submitted for manual review."
	case "reject_retryable":
		payload.Outcome = verification.DecisionRejected
		payload.Reason = "Blurry ID photo"
		flashKey = "error"
		flashMessage = "Verification was rejected due to a blurry ID photo. You can retry Verification."
	case "reject_underage":
		payload.Outcome = verification.DecisionRejected
		payload.Underage = true
		payload.Reason = "Confirmed under 18"
		flashKey = "error"
		flashMessage = "Verification rejected because the 18+ age requirement was not met."
	}

	rawBody, err := json.Marshal(payload)
	if err != nil {
		return web.Fail(err)
	}

	headers := http.Header{}
	headers.Set(verification.FakeSignatureHeader, provider.Sign(rawBody))

	decision, err := provider.ParseWebhook(r, rawBody, headers)
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.ApplyVerificationWebhook(r, decision); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("worker.dashboard").With(flashKey, flashMessage)
}
