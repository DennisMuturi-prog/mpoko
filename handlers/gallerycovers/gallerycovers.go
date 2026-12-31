package gallerycovers

import (
	"errors"
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

func Update(r *web.Request) *web.Response {
	photo, err := model.FromRoute[models.GalleryPhoto](r, "photo")
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	profile, err := model.Query[models.SexWorkerProfile]().
		WhereEq("user_id", user.ID).
		First(r)
	if err != nil {
		return web.Fail(err)
	}

	if photo.SexWorkerProfileID != profile.ID {
		return web.Abort(http.StatusForbidden)
	}

	if err := actions.SetGalleryCover(r, &profile, photo.ID); err != nil {
		if errors.Is(err, actions.ErrGalleryPhotoNotFound) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	return web.RedirectRoute("worker.profile.edit").With("status", "Scan cover photo updated.")
}
