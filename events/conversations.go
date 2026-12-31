package events

import (
	"fmt"
	"time"

	"go.laravel.com/broadcast"

	"app/models"
)

type MessageSent struct {
	ID                int64     `json:"id"`
	ConversationID    int64     `json:"conversation_id"`
	SenderID          int64     `json:"sender_id"`
	SenderDisplayName string    `json:"sender_display_name"`
	Body              string    `json:"body"`
	CreatedAt         time.Time `json:"created_at"`
}

func (e MessageSent) BroadcastOn() []broadcast.Channel {
	return []broadcast.Channel{
		broadcast.Private(fmt.Sprintf("conversations.%d", e.ConversationID)),
	}
}

func (MessageSent) BroadcastNow() bool {
	return true
}

type ConversationClosed struct {
	ConversationID int64                     `json:"conversation_id"`
	WorkerID       int64                     `json:"-"`
	EnjoyerID      int64                     `json:"-"`
	Status         models.ConversationStatus `json:"status"`
	ClosedByID     *int64                    `json:"closed_by_id"`
	ClosedAt       *time.Time                `json:"closed_at"`
}

func (e ConversationClosed) BroadcastOn() []broadcast.Channel {
	return []broadcast.Channel{
		broadcast.Private(fmt.Sprintf("conversations.%d", e.ConversationID)),
		broadcast.Private(fmt.Sprintf("users.%d", e.WorkerID)),
		broadcast.Private(fmt.Sprintf("users.%d", e.EnjoyerID)),
	}
}

func (ConversationClosed) BroadcastNow() bool {
	return true
}
