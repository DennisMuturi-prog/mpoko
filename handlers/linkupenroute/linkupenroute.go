package linkupenroute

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
	linkUp, err := actions.MarkLinkUpEnRoute(r, user, linkUpID)
	if err != nil {
		switch {
		case errors.Is(err, actions.ErrLinkUpNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, actions.ErrLinkUpForbidden):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrLinkUpInvalidTransition):
			return web.Invalid("link_up", "Only a confirmed Link-Up can be marked En Route.")
		case errors.Is(err, actions.ErrLinkUpLocationRequired):
			return web.Invalid("link_up", "Wait for the Sex Enjoyer to share their location before marking En Route.")
		default:
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("conversations.show", linkUp.ConversationID).With("status", "Marked En Route.")
}
