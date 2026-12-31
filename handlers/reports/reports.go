package reports

import (
	"errors"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type StoreReport struct {
	ReportedUserID int64               `json:"reported_user_id"`
	Reason         models.ReportReason `json:"reason"`
	Details        string              `json:"details"`
	ConversationID *int64              `json:"conversation_id"`
	LinkUpID       *int64              `json:"link_up_id"`
	AlsoBlock      bool                `json:"also_block"`
}

func (f *StoreReport) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ReportedUserID, rule.Required, rule.Min(1)).Label("reported user"),
		rule.Field(&f.Reason, rule.Required, rule.In(models.AllReportReasons...)).Label("reason"),
		rule.Field(&f.Details, rule.Max(actions.MaxReportDetailsRunes)).Label("details"),
		rule.Field(&f.ConversationID, rule.Min(1)).Label("conversation"),
		rule.Field(&f.LinkUpID, rule.Min(1)).Label("link-up"),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[StoreReport]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	report, err := actions.CreateReport(r, user, actions.CreateReportInput{
		ReportedUserID: form.ReportedUserID,
		Reason:         form.Reason,
		Details:        form.Details,
		ConversationID: form.ConversationID,
		LinkUpID:       form.LinkUpID,
		AlsoBlock:      form.AlsoBlock,
	})
	if err != nil {
		switch {
		case errors.Is(err, actions.ErrSafetyForbidden):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrCannotReportSelf):
			return web.Invalid("reported_user_id", "You cannot Report yourself.")
		case errors.Is(err, actions.ErrNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, actions.ErrInvalidReportReason):
			return web.Invalid("reason", "Please select a valid Report reason.")
		case errors.Is(err, actions.ErrReportDetailsTooLong):
			return web.Invalid("details", "Report details may not exceed 2000 characters.")
		case errors.Is(err, actions.ErrReportContextInvalid):
			return web.Invalid("conversation_id", "The selected Conversation or Link-Up does not match this Report.")
		default:
			return web.Fail(err)
		}
	}

	if r.ExpectsJSON() && r.Header.Get("X-Inertia") == "" {
		return web.Created(map[string]any{
			"ok":        true,
			"report_id": report.ID,
			"status":    report.Status,
			"blocked":   form.AlsoBlock,
		})
	}

	if form.AlsoBlock {
		return web.Redirect(user.HomePath()).With("status", "Report submitted and user blocked.")
	}

	return web.Back().With("status", "Report submitted for safety review.")
}
