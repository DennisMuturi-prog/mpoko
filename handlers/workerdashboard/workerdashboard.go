package workerdashboard

import (
	"net/url"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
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

	enabledServicesCount, err := db.Table("worker_services as ws").
		Join("services as s", "s.id", "=", "ws.service_id").
		WhereEq("ws.sex_worker_profile_id", profile.ID).
		WhereEq("ws.active", true).
		WhereGt("ws.rate_kes", 0).
		WhereEq("s.active", true).
		Count(r)
	if err != nil {
		return web.Fail(err)
	}

	readiness, err := actions.CheckOnlineReadiness(r, user, &profile)
	if err != nil {
		return web.Fail(err)
	}

	pendingPokes, pendingPokesCount, err := actions.ListUnattendedIncomingPokes(r, user.ID, actions.DashboardRecentPokesLimit)
	if err != nil {
		return web.Fail(err)
	}

	var activeLinkUpConversationID *int64
	if profile.Availability == models.AvailabilityBusy {
		activeLinkUp, err := model.Query[models.LinkUp]().
			WhereEq("worker_id", user.ID).
			WhereIn("status", models.ActiveLinkUpStatuses).
			OrderByDesc("id").
			First(r)
		if err == nil {
			convID := activeLinkUp.ConversationID
			activeLinkUpConversationID = &convID
		} else if !db.IsNotFound(err) {
			return web.Fail(err)
		}
	}

	svc := services.From(r)
	props := inertia.Props{
		"profile": profile,
		"checklist": Checklist{
			HasDisplayName:       strings.TrimSpace(user.DisplayName) != "",
			HasCoverPhoto:        hasCoverPhoto,
			EnabledServicesCount: enabledServicesCount,
			GalleryPhotosCount:   galleryPhotosCount,
		},
		"readiness":                  readiness,
		"pendingPokes":               pendingPokes,
		"pendingPokesCount":          pendingPokesCount,
		"heartbeatIntervalSeconds":   int(svc.OnlineHeartbeatInterval.Seconds()),
		"activeLinkUpConversationId": activeLinkUpConversationID,
	}

	if _, isFake := svc.Verification.(*verification.FakeProvider); isFake &&
		profile.VerificationStatus == models.VerificationPending &&
		profile.VerificationProviderRef != nil {
		props["fakeVerificationUrl"] = "/worker/verification/fake?ref=" + url.QueryEscape(*profile.VerificationProviderRef)
	}

	return inertia.Render("Worker/Dashboard", props)
}
