package adminreports

import (
	"errors"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type UpdateReport struct {
	Status         models.ReportStatus `json:"status"`
	ResolutionNote string              `json:"resolution_note"`
}

func (f *UpdateReport) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Status, rule.Required, rule.In(models.ReportStatusResolved, models.ReportStatusDismissed)).Label("status"),
		rule.Field(&f.ResolutionNote, rule.Max(actions.MaxResolutionNoteRunes)).Label("resolution note"),
	)
}

func Update(r *web.Request) *web.Response {
	reportID, err := r.PathInt("report")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[UpdateReport]()
	if err != nil {
		return web.Fail(err)
	}

	admin := models.CurrentUser(r)
	if _, err := actions.AdminReviewReport(r, admin, reportID, form.Status, form.ResolutionNote); err != nil {
		switch {
		case errors.Is(err, actions.ErrAdminForbidden):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrReportNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, actions.ErrInvalidReportStatus):
			return web.Invalid("status", "Report status must be resolved or dismissed.")
		case errors.Is(err, actions.ErrResolutionNoteTooLong):
			return web.Invalid("resolution_note", "Resolution note may not exceed 1000 characters.")
		default:
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("admin.index").With("status", "Report updated.")
}
