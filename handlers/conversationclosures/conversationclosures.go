package conversationclosures

import (
	"errors"
	"net/http"

	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

func Store(r *web.Request) *web.Response {
	convID, err := r.PathInt("conversation")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	user := models.CurrentUser(r)
	conv, err := actions.CloseConversation(r, user, convID)
	if err != nil {
		switch {
		case errors.Is(err, actions.ErrConversationNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, actions.ErrConversationForbidden), errors.Is(err, actions.ErrUserBlocked):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrConversationClosed):
			return web.Invalid("conversation", "This Conversation is already closed.")
		case errors.Is(err, actions.ErrConversationHasActiveLinkUp):
			return web.Invalid("conversation", "This Conversation cannot be closed while a Link-Up is active.")
		default:
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("conversations.show", &conv).With("status", "Conversation closed.")
}
