package linkupratings

import (
	"errors"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type StoreRating struct {
	Score   int    `json:"score"`
	Comment string `json:"comment"`
}

func (f *StoreRating) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Score, rule.Required, rule.Between(actions.MinRatingScore, actions.MaxRatingScore)).Label("rating"),
		rule.Field(&f.Comment, rule.Max(actions.MaxRatingCommentRunes)).Label("comment"),
	)
}

func Store(r *web.Request) *web.Response {
	linkUpID, err := r.PathInt("linkup")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	linkUp, err := model.Find[models.LinkUp](r, linkUpID)
	if err != nil {
		if db.IsNotFound(err) {
			return web.Abort(http.StatusNotFound)
		}

		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	if !linkUp.IsParticipant(user.ID) {
		return web.Abort(http.StatusForbidden)
	}

	form, err := r.Validate[StoreRating]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := actions.SubmitRating(r, user, linkUp.ID, form.Score, form.Comment); err != nil {
		switch {
		case errors.Is(err, actions.ErrLinkUpNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, actions.ErrForbidden), errors.Is(err, actions.ErrUserBlocked):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrLinkUpNotCompleted):
			return web.Invalid("rating", "Ratings can only be submitted after a completed Link-Up.")
		case errors.Is(err, actions.ErrRatingAlreadySubmitted):
			return web.Invalid("rating", "You have already submitted a Rating for this Link-Up.")
		case errors.Is(err, actions.ErrInvalidRatingScore):
			return web.Invalid("score", "Please select a Rating between 1 and 5.")
		case errors.Is(err, actions.ErrRatingCommentTooLong):
			return web.Invalid("comment", "Your comment may not exceed 500 characters.")
		default:
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("conversations.show", linkUp.ConversationID).With("status", "Rating submitted. Thank you!")
}
