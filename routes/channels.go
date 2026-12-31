package routes

import (
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/models"
)

func Channels(channel *routing.Channels) {
	channel.Private("users.{user}", authorizeUserChannel)
	channel.Private("conversations.{conversation}", authorizeConversationChannel)
}

func authorizeUserChannel(r *web.Request, user *models.User) (bool, error) {
	if user == nil || user.IsSuspended() {
		return false, nil
	}

	return strconv.FormatInt(user.ID, 10) == r.PathValue("user"), nil
}

func authorizeConversationChannel(r *web.Request, user *models.User) (bool, error) {
	if user == nil || user.IsSuspended() {
		return false, nil
	}

	convID, err := strconv.ParseInt(r.PathValue("conversation"), 10, 64)
	if err != nil || convID <= 0 {
		return false, nil
	}

	conv, err := model.Find[models.Conversation](r, convID)
	if err != nil {
		if db.IsNotFound(err) {
			return false, nil
		}

		return false, err
	}

	return conv.IsParticipant(user.ID) && conv.Status != models.ConversationBlocked, nil
}
