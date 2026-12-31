package linkupconfirmations

import (
	"errors"
	"net/http"

	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

func Store(r *web.Request) *web.Response {
	linkUpID, err := r.PathInt("linkup")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	user := models.CurrentUser(r)
	linkUp, err := actions.ConfirmLinkUp(r, user, linkUpID)
	if err != nil {
		switch {
		case errors.Is(err, actions.ErrLinkUpNotFound), errors.Is(err, actions.ErrConversationNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, actions.ErrLinkUpForbidden), errors.Is(err, actions.ErrUserBlocked):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrConversationClosed):
			return web.Invalid("link_up", "This Conversation is closed and can no longer confirm a Link-Up.")
		case errors.Is(err, actions.ErrActiveLinkUpConflict):
			return web.Invalid("link_up", "Either the Sex Worker or Sex Enjoyer already has an active Link-Up.")
		case errors.Is(err, actions.ErrLinkUpInvalidTransition):
			return web.Invalid("link_up", "This Link-Up proposal is no longer pending confirmation.")
		default:
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("conversations.show", linkUp.ConversationID).With("status", "Link-Up confirmed!")
}
