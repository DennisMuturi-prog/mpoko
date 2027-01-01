package linkups

import (
	"context"
	"errors"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type StoreLinkUp struct {
	ServiceIDs    []int64 `json:"service_ids"`
	AgreedRateKES int     `json:"agreed_rate_kes"`
	MeetingNote   string  `json:"meeting_note"`
}

func (f *StoreLinkUp) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ServiceIDs, rule.Required, rule.Func(func(_ context.Context, field validation.Field) error {
			seen := make(map[int64]struct{}, len(f.ServiceIDs))
			for _, id := range f.ServiceIDs {
				if id <= 0 {
					return field.Fail("Please choose active Services offered by this Sex Worker.")
				}
				if _, dup := seen[id]; dup {
					return field.Fail("Each Service can only be selected once.")
				}
				seen[id] = struct{}{}
			}

			return nil
		})).Label("services"),
		rule.Field(&f.AgreedRateKES, rule.Required, rule.Min(1)).Label("agreed rate"),
		rule.Field(&f.MeetingNote, rule.Max(actions.MaxLinkUpMeetingNoteRunes)).Label("arrival note"),
	)
}

func Store(r *web.Request) *web.Response {
	convID, err := r.PathInt("conversation")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[StoreLinkUp]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	linkUp, err := actions.ProposeLinkUp(r, user, convID, form.ServiceIDs, form.AgreedRateKES, form.MeetingNote)
	if err != nil {
		switch {
		case errors.Is(err, actions.ErrConversationNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, actions.ErrLinkUpForbidden), errors.Is(err, actions.ErrUserBlocked):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrConversationClosed):
			return web.Invalid("link_up", "This Conversation is closed and cannot accept new Link-Up proposals.")
		case errors.Is(err, actions.ErrConversationHasActiveLinkUp):
			return web.Invalid("link_up", "This Conversation already has an active Link-Up.")
		case errors.Is(err, actions.ErrEmptyServiceBundle):
			return web.Invalid("service_ids", "Please select at least one active Service.")
		case errors.Is(err, actions.ErrDuplicateBundleService):
			return web.Invalid("service_ids", "Each Service can only be selected once.")
		case errors.Is(err, actions.ErrInvalidBundleService), errors.Is(err, actions.ErrLinkUpServiceInvalid):
			return web.Invalid("service_ids", "Please choose active Services offered by this Sex Worker.")
		case errors.Is(err, actions.ErrLinkUpRateInvalid):
			return web.Invalid("agreed_rate_kes", "Please enter a positive KES Rate.")
		case errors.Is(err, actions.ErrLinkUpMeetingNoteTooLong):
			return web.Invalid("meeting_note", "The arrival note may not exceed 500 characters.")
		default:
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("conversations.show", linkUp.ConversationID).With("status", "Link-Up proposed.")
}

func Destroy(r *web.Request) *web.Response {
	linkUpID, err := r.PathInt("linkup")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	user := models.CurrentUser(r)
	linkUp, err := actions.WithdrawLinkUp(r, user, linkUpID)
	if err != nil {
		switch {
		case errors.Is(err, actions.ErrLinkUpNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, actions.ErrLinkUpForbidden), errors.Is(err, actions.ErrUserBlocked):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrLinkUpInvalidTransition):
			return web.Invalid("link_up", "Only a proposed Link-Up can be withdrawn.")
		default:
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("conversations.show", linkUp.ConversationID).With("status", "Link-Up proposal withdrawn.")
}
