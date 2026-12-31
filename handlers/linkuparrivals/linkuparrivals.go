package linkuparrivals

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
	linkUp, err := actions.MarkLinkUpArrived(r, user, linkUpID)
	if err != nil {
		switch {
		case errors.Is(err, actions.ErrLinkUpNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, actions.ErrLinkUpForbidden):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrLinkUpInvalidTransition):
			return web.Invalid("link_up", "Only an En Route Link-Up can be marked Arrived.")
		default:
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("conversations.show", linkUp.ConversationID).With("status", "Link-Up marked as Arrived.")
}
