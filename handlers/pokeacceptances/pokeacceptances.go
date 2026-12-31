package pokeacceptances

import (
	"errors"
	"net/http"

	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

func Store(r *web.Request) *web.Response {
	pokeID, err := r.PathInt("poke")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	user := models.CurrentUser(r)
	_, conv, err := actions.AcceptPoke(r, user, pokeID)
	if err != nil {
		switch {
		case errors.Is(err, actions.ErrPokeNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, actions.ErrPokeForbidden), errors.Is(err, actions.ErrUserBlocked):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrPokeExpired):
			return web.Invalid("poke", "This Poke has expired and can no longer be accepted.")
		case errors.Is(err, actions.ErrPokeNotPending):
			return web.Invalid("poke", "This Poke is no longer pending.")
		default:
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("conversations.show", &conv).With("status", "Poke accepted! Conversation opened.")
}
