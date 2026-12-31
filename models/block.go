package models

import (
	"time"

	"go.laravel.com/model"
)

type Block struct {
	model.Model

	ID        int64     `json:"id"`
	BlockerID int64     `json:"blocker_id"`
	BlockedID int64     `json:"blocked_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Blocker *User `json:"blocker,omitzero" model:"belongs_to"`
	Blocked *User `json:"blocked,omitzero" model:"belongs_to"`
}
