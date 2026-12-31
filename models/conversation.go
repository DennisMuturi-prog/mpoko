package models

import (
	"time"

	"go.laravel.com/model"
)

type ConversationStatus string

const (
	ConversationOpen    ConversationStatus = "open"
	ConversationClosed  ConversationStatus = "closed"
	ConversationBlocked ConversationStatus = "blocked"
)

type Conversation struct {
	model.Model

	ID            int64              `json:"id"`
	PokeID        int64              `json:"poke_id"`
	WorkerID      int64              `json:"worker_id"`
	EnjoyerID     int64              `json:"enjoyer_id"`
	Status        ConversationStatus `json:"status" db:",default"`
	ClosedByID    *int64             `json:"closed_by_id"`
	ClosedAt      *time.Time         `json:"closed_at"`
	GraceClosesAt *time.Time         `json:"grace_closes_at"`
	CreatedAt     time.Time          `json:"created_at"`
	UpdatedAt     time.Time          `json:"updated_at"`

	Poke     *Poke     `json:"poke,omitzero" model:"belongs_to"`
	Worker   *User     `json:"worker,omitzero" model:"belongs_to"`
	Enjoyer  *User     `json:"enjoyer,omitzero" model:"belongs_to"`
	ClosedBy *User     `json:"closed_by,omitzero" model:"belongs_to"`
	Messages []Message `json:"messages,omitzero" model:"has_many"`
	LinkUps  []LinkUp  `json:"link_ups,omitzero" model:"has_many"`
}

func (c Conversation) IsParticipant(userID int64) bool {
	return c.WorkerID == userID || c.EnjoyerID == userID
}
