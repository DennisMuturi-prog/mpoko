package adminverifications

import (
	"errors"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type StoreVerificationReview struct {
	Decision models.VerificationStatus `json:"decision"`
	Note     string                    `json:"note"`
}

func (f *StoreVerificationReview) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Decision, rule.Required, rule.In(models.VerificationVerified, models.VerificationRejected)).Label("decision"),
		rule.Field(&f.Note, rule.Required, rule.Min(actions.MinReviewNoteRunes), rule.Max(actions.MaxReviewNoteRunes)).Label("audit note"),
	)
}

func Store(r *web.Request) *web.Response {
	profileID, err := r.PathInt("profile")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[StoreVerificationReview]()
	if err != nil {
		return web.Fail(err)
	}

	admin := models.CurrentUser(r)
	if _, err := actions.AdminReviewVerification(r, admin, profileID, form.Decision, form.Note); err != nil {
		switch {
		case errors.Is(err, actions.ErrAdminForbidden):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrVerificationProfileNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, actions.ErrVerificationNotInReview):
			return web.Invalid("decision", "Only Needs Review profiles that are not underage-locked can be manually reviewed.")
		case errors.Is(err, actions.ErrInvalidVerificationDecision):
			return web.Invalid("decision", "Verification decision must be verified or rejected.")
		case errors.Is(err, actions.ErrReviewNoteRequired):
			return web.Invalid("note", "An audit note is required.")
		case errors.Is(err, actions.ErrReviewNoteTooLong):
			return web.Invalid("note", "Audit note may not exceed 500 characters.")
		default:
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("admin.index").With("status", "Verification review saved.")
}
