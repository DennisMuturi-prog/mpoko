package linkuplocations

import (
	"errors"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type UpdateLocation struct {
	Lat        *float64 `json:"lat"`
	Lng        *float64 `json:"lng"`
	Background bool     `json:"background"`
}

func (f *UpdateLocation) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Lat, rule.Required, rule.Between(-90, 90)).Label("latitude"),
		rule.Field(&f.Lng, rule.Required, rule.Between(-180, 180)).Label("longitude"),
	)
}

func Show(r *web.Request) *web.Response {
	linkUpID, err := r.PathInt("linkup")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	user := models.CurrentUser(r)
	snapshot, err := actions.GetLinkUpLocationForWorker(r, user, linkUpID)
	if err != nil {
		switch {
		case errors.Is(err, actions.ErrLinkUpNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, actions.ErrLinkUpForbidden):
			return web.Abort(http.StatusForbidden)
		default:
			return web.Fail(err)
		}
	}

	return web.JSON(snapshot)
}

func Update(r *web.Request) *web.Response {
	linkUpID, err := r.PathInt("linkup")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[UpdateLocation]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	linkUp, err := actions.UpdateLinkUpLocation(r, user, linkUpID, *form.Lat, *form.Lng, form.Background)
	if err != nil {
		switch {
		case errors.Is(err, actions.ErrLinkUpNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, actions.ErrLinkUpForbidden):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrLocationSharingNotActive):
			return web.JSON(map[string]any{
				"ok":      false,
				"error":   "location_sharing_not_active",
				"message": "Live location sharing is no longer active.",
			}).WithStatus(http.StatusConflict)
		case errors.Is(err, actions.ErrLocationSharingExpired):
			return web.JSON(map[string]any{
				"ok":      false,
				"error":   "location_sharing_expired",
				"message": "Live location sharing automatically expired after 2 hours.",
			}).WithStatus(http.StatusConflict)
		case errors.Is(err, actions.ErrLocationSharingUnavailable):
			return web.Invalid("location", "Live location sharing is only available while a Link-Up is Confirmed or En Route.")
		case errors.Is(err, actions.ErrInvalidCoordinates):
			return web.Invalid("lat", "Valid GPS coordinates are required.")
		default:
			return web.Fail(err)
		}
	}

	return web.JSON(map[string]any{
		"ok":                          true,
		"location_sharing_active":     linkUp.LocationSharingActive,
		"location_sharing_started_at": linkUp.LocationSharingStartedAt,
		"live_updated_at":             linkUp.LiveUpdatedAt,
	})
}

func Destroy(r *web.Request) *web.Response {
	linkUpID, err := r.PathInt("linkup")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	user := models.CurrentUser(r)
	linkUp, err := actions.StopLinkUpLocation(r, user, linkUpID)
	if err != nil {
		switch {
		case errors.Is(err, actions.ErrLinkUpNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, actions.ErrLinkUpForbidden):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrLocationSharingUnavailable):
			return web.Invalid("location", "Live location sharing can only be stopped while a Link-Up is Confirmed or En Route.")
		default:
			return web.Fail(err)
		}
	}

	if r.ExpectsJSON() && r.Header.Get("X-Inertia") == "" {
		return web.JSON(map[string]any{
			"ok":                      true,
			"location_sharing_active": false,
		})
	}

	return web.RedirectRoute("conversations.show", linkUp.ConversationID).With("status", "Live location sharing stopped.")
}
