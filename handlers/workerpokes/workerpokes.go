package workerpokes

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	items, err := actions.ListIncomingPokes(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Worker/Pokes", inertia.Props{
		"pokes": items,
	})
}
