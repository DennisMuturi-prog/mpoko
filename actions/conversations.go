package actions

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"

	"app/events"
	"app/models"
)

const MaxMessageBodyRunes = 2000

var (
	ErrConversationNotFound  = errors.New("conversations: conversation not found")
	ErrConversationForbidden = errors.New("conversations: user is not a participant")
	ErrConversationClosed    = errors.New("conversations: conversation is no longer open")
	ErrEmptyMessage          = errors.New("conversations: message body is required")
	ErrMessageTooLong        = errors.New("conversations: message exceeds 2000 characters")
)

func SendMessage(ctx context.Context, sender *models.User, conversationID int64, body string) (models.Message, error) {
	if sender == nil || sender.IsSuspended() {
		return models.Message{}, ErrConversationForbidden
	}

	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return models.Message{}, ErrEmptyMessage
	}
	if utf8.RuneCountInString(trimmed) > MaxMessageBodyRunes {
		return models.Message{}, ErrMessageTooLong
	}

	var msg models.Message
	var sentEvt events.MessageSent
	err := db.Transaction(ctx, func(ctx context.Context) error {
		conv, err := model.Find[models.Conversation](ctx, conversationID)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrConversationNotFound
			}

			return fmt.Errorf("load conversation: %w", err)
		}

		if !conv.IsParticipant(sender.ID) {
			return ErrConversationForbidden
		}
		blocked, err := IsBlockedBetween(ctx, conv.WorkerID, conv.EnjoyerID)
		if err != nil {
			return err
		}
		if blocked || conv.Status == models.ConversationBlocked {
			return ErrUserBlocked
		}
		if conv.Status != models.ConversationOpen {
			return ErrConversationClosed
		}

		msg = models.Message{
			ConversationID: conv.ID,
			SenderID:       sender.ID,
			Body:           trimmed,
		}
		if err := model.Create(ctx, &msg); err != nil {
			return fmt.Errorf("create message: %w", err)
		}

		now := date.Now(ctx).UTC()
		if err := model.Update(ctx, &conv, db.Values{
			"updated_at": now,
		}); err != nil {
			return fmt.Errorf("touch conversation timestamp: %w", err)
		}

		sentEvt = events.MessageSent{
			ID:                msg.ID,
			ConversationID:    conv.ID,
			SenderID:          sender.ID,
			SenderDisplayName: sender.DisplayName,
			Body:              msg.Body,
			CreatedAt:         msg.CreatedAt,
		}

		return nil
	})
	if err != nil {
		return models.Message{}, err
	}

	if err := event.Dispatch(ctx, sentEvt); err != nil {
		return msg, fmt.Errorf("dispatch message sent event: %w", err)
	}

	return msg, nil
}

func CloseConversation(ctx context.Context, actor *models.User, conversationID int64) (models.Conversation, error) {
	if actor == nil || actor.IsSuspended() {
		return models.Conversation{}, ErrConversationForbidden
	}

	var conv models.Conversation
	var closedEvt events.ConversationClosed
	var withdrawnLinkUpEvt *events.LinkUpUpdated

	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		conv, err = model.Find[models.Conversation](ctx, conversationID)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrConversationNotFound
			}

			return fmt.Errorf("load conversation: %w", err)
		}

		if !conv.IsParticipant(actor.ID) {
			return ErrConversationForbidden
		}
		blocked, err := IsBlockedBetween(ctx, conv.WorkerID, conv.EnjoyerID)
		if err != nil {
			return err
		}
		if blocked || conv.Status == models.ConversationBlocked {
			return ErrUserBlocked
		}
		if conv.Status != models.ConversationOpen {
			return ErrConversationClosed
		}

		hasActive, err := conversationHasActiveLinkUp(ctx, conv.ID)
		if err != nil {
			return err
		}
		if hasActive {
			return ErrConversationHasActiveLinkUp
		}

		now := date.Now(ctx).UTC()

		proposedLinkUp, err := model.Query[models.LinkUp]().
			WhereEq("conversation_id", conv.ID).
			WhereEq("status", models.LinkUpProposed).
			First(ctx)
		if err == nil {
			if err := model.Update(ctx, &proposedLinkUp, db.Values{
				"status": models.LinkUpWithdrawn,
			}); err != nil {
				return fmt.Errorf("withdraw proposed link-up on conversation close: %w", err)
			}

			evt, err := loadLinkUpUpdatedEvent(ctx, proposedLinkUp)
			if err != nil {
				return err
			}
			withdrawnLinkUpEvt = &evt
		} else if !db.IsNotFound(err) {
			return fmt.Errorf("check proposed link-up on conversation close: %w", err)
		}

		actorID := actor.ID
		if err := model.Update(ctx, &conv, db.Values{
			"status":       models.ConversationClosed,
			"closed_by_id": &actorID,
			"closed_at":    &now,
		}); err != nil {
			return fmt.Errorf("close conversation: %w", err)
		}

		closedEvt = events.ConversationClosed{
			ConversationID: conv.ID,
			WorkerID:       conv.WorkerID,
			EnjoyerID:      conv.EnjoyerID,
			Status:         conv.Status,
			ClosedByID:     conv.ClosedByID,
			ClosedAt:       conv.ClosedAt,
		}

		return nil
	})
	if err != nil {
		return models.Conversation{}, err
	}

	if withdrawnLinkUpEvt != nil {
		if err := event.Dispatch(ctx, *withdrawnLinkUpEvt); err != nil {
			return conv, fmt.Errorf("dispatch withdrawn link-up event: %w", err)
		}
	}
	if err := event.Dispatch(ctx, closedEvt); err != nil {
		return conv, fmt.Errorf("dispatch conversation closed event: %w", err)
	}

	return conv, nil
}
