package pokedeclines

import (
	"errors"
	"net/http"
	"net/url"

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
	if _, err := actions.DeclinePoke(r, user, pokeID); err != nil {
		switch {
		case errors.Is(err, actions.ErrPokeNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, actions.ErrPokeForbidden), errors.Is(err, actions.ErrUserBlocked):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrPokeExpired):
			return web.Invalid("poke", "This Poke has expired and can no longer be declined.")
		case errors.Is(err, actions.ErrPokeNotPending):
			return web.Invalid("poke", "This Poke is no longer pending.")
		default:
			return web.Fail(err)
		}
	}

	if referer := r.Header.Get("Referer"); referer != "" {
		if parsed, err := url.Parse(referer); err == nil && parsed.Path == "/worker" {
			return web.RedirectRoute("worker.dashboard").With("status", "Poke declined.")
		}
	}

	return web.RedirectRoute("worker.pokes.index").With("status", "Poke declined.")
}
