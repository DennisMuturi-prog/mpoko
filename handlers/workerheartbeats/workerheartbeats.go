package workerheartbeats

import (
	"errors"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type StoreHeartbeat struct {
	Lat *float64 `json:"lat"`
	Lng *float64 `json:"lng"`
}

func (f *StoreHeartbeat) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Lat, rule.Required, rule.Between(-90, 90)).Label("latitude"),
		rule.Field(&f.Lng, rule.Required, rule.Between(-180, 180)).Label("longitude"),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[StoreHeartbeat]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	profile, err := actions.RecordWorkerHeartbeat(r, user, *form.Lat, *form.Lng)
	if err != nil {
		if errors.Is(err, actions.ErrWorkerNotOnline) {
			return web.JSON(map[string]any{
				"ok":      false,
				"message": "Worker Availability must be Online to send a heartbeat.",
			}).WithStatus(http.StatusConflict)
		}
		if errors.Is(err, actions.ErrInvalidCoordinates) {
			return web.Invalid("lat", "Valid GPS coordinates are required.")
		}

		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"ok":           true,
		"last_seen_at": profile.LastSeenAt,
	})
}
