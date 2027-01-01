package linkupfallbackpins

import (
	"errors"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type UpdateFallbackPin struct {
	Lat *float64 `json:"lat"`
	Lng *float64 `json:"lng"`
}

func (f *UpdateFallbackPin) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Lat, rule.Required, rule.Between(-90, 90)).Label("latitude"),
		rule.Field(&f.Lng, rule.Required, rule.Between(-180, 180)).Label("longitude"),
	)
}

func Update(r *web.Request) *web.Response {
	linkUpID, err := r.PathInt("linkup")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[UpdateFallbackPin]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	linkUp, err := actions.SetLinkUpFallbackPin(r, user, linkUpID, *form.Lat, *form.Lng)
	if err != nil {
		switch {
		case errors.Is(err, actions.ErrLinkUpNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, actions.ErrLinkUpForbidden):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrLocationSharingExpired):
			return web.JSON(map[string]any{
				"ok":      false,
				"error":   "location_sharing_expired",
				"message": "Live location sharing automatically expired after 2 hours.",
			}).WithStatus(http.StatusConflict)
		case errors.Is(err, actions.ErrLocationSharingUnavailable):
			return web.Invalid("location", "A static meeting-point pin is only available while a Link-Up is Confirmed or En Route.")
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
