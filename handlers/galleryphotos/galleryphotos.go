package galleryphotos

import (
	"errors"
	"io"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/support/images"
)

type StoreGalleryPhoto struct {
	Photo *web.Upload `json:"photo"`
}

func (f *StoreGalleryPhoto) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Photo, rule.Required, rule.File, rule.Max(8192)).Label("photo"),
	)
}

func Show(r *web.Request) *web.Response {
	photo, err := model.FromRoute[models.GalleryPhoto](r, "photo")
	if err != nil {
		return web.Fail(err)
	}

	profile, err := model.Find[models.SexWorkerProfile](r, photo.SexWorkerProfileID)
	if err != nil {
		if db.IsNotFound(err) {
			return web.Abort(http.StatusNotFound)
		}

		return web.Fail(err)
	}

	viewer := models.CurrentUser(r)
	if viewer.ID != profile.UserID {
		if viewer.Age(date.Now(r).UTC()) < 18 {
			return web.Abort(http.StatusForbidden)
		}

		owner, err := model.Find[models.User](r, profile.UserID)
		if err != nil {
			if db.IsNotFound(err) {
				return web.Abort(http.StatusNotFound)
			}

			return web.Fail(err)
		}

		if owner.IsSuspended() ||
			profile.VerificationStatus != models.VerificationVerified ||
			profile.VerificationLockedUnderage {
			return web.Abort(http.StatusNotFound)
		}

		blocked, err := actions.IsBlockedBetween(r, viewer.ID, profile.UserID)
		if err != nil {
			return web.Fail(err)
		}
		if blocked {
			return web.Abort(http.StatusNotFound)
		}
	}

	return web.DiskFile(storage.From(r), photo.StoragePath).
		WithHeader("Content-Type", photo.MimeType).
		WithHeader("Cache-Control", "private, max-age=300").
		WithHeader("X-Content-Type-Options", "nosniff")
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[StoreGalleryPhoto]()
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

	file, err := form.Photo.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer file.Close()

	raw, err := io.ReadAll(io.LimitReader(file, images.MaxUploadBytes+1))
	if err != nil {
		return web.Fail(err)
	}

	if _, err := actions.UploadGalleryPhoto(r, &profile, raw, actions.DefaultMaxGalleryPhotos); err != nil {
		switch {
		case errors.Is(err, actions.ErrGalleryFull):
			return web.Invalid("photo", "Your Gallery can hold at most 10 photos.")
		case errors.Is(err, images.ErrImageTooLarge):
			return web.Invalid("photo", "Photo must not exceed 8 MB.")
		case errors.Is(err, images.ErrUnsupportedImageType):
			return web.Invalid("photo", "Photo must be a JPEG, PNG, or WebP image.")
		case errors.Is(err, images.ErrInvalidImage):
			return web.Invalid("photo", "Photo could not be decoded as a valid image.")
		case errors.Is(err, images.ErrImageDimensionsExceeded):
			return web.Invalid("photo", "Photo dimensions exceed the allowed limit.")
		default:
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("worker.profile.edit").With("status", "Photo added to Gallery.")
}

func Destroy(r *web.Request) *web.Response {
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

	if err := actions.DeleteGalleryPhoto(r, &profile, photo.ID); err != nil {
		if errors.Is(err, actions.ErrGalleryPhotoNotFound) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	return web.RedirectRoute("worker.profile.edit").With("status", "Photo removed from Gallery.")
}
