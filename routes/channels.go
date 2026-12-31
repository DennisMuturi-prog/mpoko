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
	channel.Private("link-ups.{linkup}.location", authorizeLinkUpLocationChannel)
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

func authorizeLinkUpLocationChannel(r *web.Request, user *models.User) (bool, error) {
	if user == nil || user.IsSuspended() {
		return false, nil
	}

	linkUpID, err := strconv.ParseInt(r.PathValue("linkup"), 10, 64)
	if err != nil || linkUpID <= 0 {
		return false, nil
	}

	linkUp, err := model.Find[models.LinkUp](r, linkUpID)
	if err != nil {
		if db.IsNotFound(err) {
			return false, nil
		}

		return false, err
	}

	if user.ID != linkUp.WorkerID {
		return false, nil
	}
	if linkUp.Status != models.LinkUpConfirmed && linkUp.Status != models.LinkUpEnRoute {
		return false, nil
	}

	return linkUp.LocationSharingActive, nil
}
