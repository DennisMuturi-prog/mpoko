package models

import (
	"time"

	"go.laravel.com/model"
)

type Message struct {
	model.Model

	ID             int64     `json:"id"`
	ConversationID int64     `json:"conversation_id"`
	SenderID       int64     `json:"sender_id"`
	Body           string    `json:"body"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`

	Conversation *Conversation `json:"conversation,omitzero" model:"belongs_to"`
	Sender       *User         `json:"sender,omitzero" model:"belongs_to"`
}
