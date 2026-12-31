package galleryorders

import (
	"errors"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type UpdateGalleryOrder struct {
	PhotoIDs []int64 `json:"photo_ids"`
}

func (f *UpdateGalleryOrder) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(
			&f.PhotoIDs,
			rule.Required,
			rule.Min(1),
			rule.Max(actions.DefaultMaxGalleryPhotos),
			rule.Each(rule.Distinct),
		).Label("photo order"),
	)
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[UpdateGalleryOrder]()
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

	if err := actions.ReorderGalleryPhotos(r, &profile, form.PhotoIDs); err != nil {
		if errors.Is(err, actions.ErrInvalidGalleryOrder) {
			return web.Invalid("photo_ids", "Gallery order must include every existing photo.")
		}
		return web.Fail(err)
	}

	return web.RedirectRoute("worker.profile.edit").With("status", "Gallery order updated.")
}
