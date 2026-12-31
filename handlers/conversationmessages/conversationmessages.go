package conversationmessages

import (
	"errors"
	"net/http"

	"go.laravel.com/broadcast"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type StoreMessage struct {
	Body string `json:"body"`
}

func (f *StoreMessage) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Body, rule.Required, rule.Max(actions.MaxMessageBodyRunes)).Label("message"),
	)
}

func Store(r *web.Request) *web.Response {
	convID, err := r.PathInt("conversation")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[StoreMessage]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	if _, err := actions.SendMessage(broadcast.ToOthers(r), user, convID, form.Body); err != nil {
		switch {
		case errors.Is(err, actions.ErrConversationNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, actions.ErrConversationForbidden), errors.Is(err, actions.ErrUserBlocked):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrConversationClosed):
			return web.Invalid("body", "This Conversation is closed and can no longer receive messages.")
		case errors.Is(err, actions.ErrEmptyMessage):
			return web.Invalid("body", "Please enter a message.")
		case errors.Is(err, actions.ErrMessageTooLong):
			return web.Invalid("body", "Messages may not exceed 2000 characters.")
		default:
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("conversations.show", convID)
}
