package blocks

import (
	"errors"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type StoreBlock struct {
	BlockedUserID int64 `json:"blocked_user_id"`
}

func (f *StoreBlock) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.BlockedUserID, rule.Required, rule.Min(1)).Label("blocked user"),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[StoreBlock]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	if err := actions.BlockUser(r, user, form.BlockedUserID); err != nil {
		switch {
		case errors.Is(err, actions.ErrSafetyForbidden):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrCannotBlockSelf):
			return web.Invalid("blocked_user_id", "You cannot Block yourself.")
		case errors.Is(err, actions.ErrNotFound):
			return web.Abort(http.StatusNotFound)
		default:
			return web.Fail(err)
		}
	}

	if r.ExpectsJSON() && r.Header.Get("X-Inertia") == "" {
		return web.JSON(map[string]any{
			"ok":              true,
			"blocked_user_id": form.BlockedUserID,
		})
	}

	return web.Redirect(user.HomePath()).With("status", "User blocked. You are now mutually hidden and any active Conversation or Link-Up has been ended.")
}
