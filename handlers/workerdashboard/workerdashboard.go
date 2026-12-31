package workerdashboard

import (
	"net/url"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/verification"
)

type Checklist struct {
	HasDisplayName       bool `json:"has_display_name"`
	HasCoverPhoto        bool `json:"has_cover_photo"`
	EnabledServicesCount int  `json:"enabled_services_count"`
	GalleryPhotosCount   int  `json:"gallery_photos_count"`
}

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	profile, err := model.Query[models.SexWorkerProfile]().
		WhereEq("user_id", user.ID).
		First(r)
	if err != nil {
		return web.Fail(err)
	}

	hasCoverPhoto, err := model.Query[models.GalleryPhoto]().
		WhereEq("sex_worker_profile_id", profile.ID).
		WhereEq("is_cover", true).
		Exists(r)
	if err != nil {
		return web.Fail(err)
	}

	galleryPhotosCount, err := model.Query[models.GalleryPhoto]().
		WhereEq("sex_worker_profile_id", profile.ID).
		Count(r)
	if err != nil {
		return web.Fail(err)
	}

	enabledServicesCount, err := model.Query[models.WorkerService]().
		WhereEq("sex_worker_profile_id", profile.ID).
		WhereEq("active", true).
		Count(r)
	if err != nil {
		return web.Fail(err)
	}

	props := inertia.Props{
		"profile": profile,
		"checklist": Checklist{
			HasDisplayName:       strings.TrimSpace(user.DisplayName) != "",
			HasCoverPhoto:        hasCoverPhoto,
			EnabledServicesCount: enabledServicesCount,
			GalleryPhotosCount:   galleryPhotosCount,
		},
	}

	if _, isFake := services.From(r).Verification.(*verification.FakeProvider); isFake &&
		profile.VerificationStatus == models.VerificationPending &&
		profile.VerificationProviderRef != nil {
		props["fakeVerificationUrl"] = "/worker/verification/fake?ref=" + url.QueryEscape(*profile.VerificationProviderRef)
	}

	return inertia.Render("Worker/Dashboard", props)
}
