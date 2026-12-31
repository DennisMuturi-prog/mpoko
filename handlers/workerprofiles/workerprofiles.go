package workerprofiles

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type GalleryPhotoItem struct {
	ID        int64  `json:"id"`
	URL       string `json:"url"`
	MimeType  string `json:"mime_type"`
	IsCover   bool   `json:"is_cover"`
	SortOrder int    `json:"sort_order"`
}

type UpdateWorkerProfile struct {
	DisplayName string `json:"display_name"`
	Bio         string `json:"bio"`
}

func (f *UpdateWorkerProfile) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.DisplayName, rule.Required, rule.Min(2), rule.Max(60)).Label("display name"),
		rule.Field(&f.Bio, rule.Max(500)).Label("bio"),
	)
}

func Edit(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	profile, err := model.Query[models.SexWorkerProfile]().
		WhereEq("user_id", user.ID).
		First(r)
	if err != nil {
		return web.Fail(err)
	}

	services, err := model.Query[models.Service]().
		WhereEq("active", true).
		OrderBy("sort_order").
		OrderBy("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	workerServices, err := model.Query[models.WorkerService]().
		WhereEq("sex_worker_profile_id", profile.ID).
		WhereEq("active", true).
		OrderBy("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	photos, err := model.Query[models.GalleryPhoto]().
		WhereEq("sex_worker_profile_id", profile.ID).
		OrderBy("sort_order").
		OrderBy("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	galleryPhotos := make([]GalleryPhotoItem, 0, len(photos))
	for _, photo := range photos {
		galleryPhotos = append(galleryPhotos, GalleryPhotoItem{
			ID:        photo.ID,
			URL:       photo.URL(),
			MimeType:  photo.MimeType,
			IsCover:   photo.IsCover,
			SortOrder: photo.SortOrder,
		})
	}

	return inertia.Render("Worker/Profile", inertia.Props{
		"profile":          profile,
		"services":         services,
		"workerServices":   workerServices,
		"galleryPhotos":    galleryPhotos,
		"maxGalleryPhotos": actions.DefaultMaxGalleryPhotos,
	})
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[UpdateWorkerProfile]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	if _, err := actions.UpdateWorkerProfile(r, user, form.DisplayName, form.Bio); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("worker.profile.edit").With("status", "Profile updated.")
}
