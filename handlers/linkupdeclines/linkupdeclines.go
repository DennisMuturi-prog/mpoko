package linkupdeclines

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
	linkUp, err := actions.DeclineLinkUp(r, user, linkUpID)
	if err != nil {
		switch {
		case errors.Is(err, actions.ErrLinkUpNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, actions.ErrLinkUpForbidden):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrLinkUpInvalidTransition):
			return web.Invalid("link_up", "Only a proposed Link-Up can be declined.")
		default:
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("conversations.show", linkUp.ConversationID).With("status", "Link-Up proposal declined.")
}
