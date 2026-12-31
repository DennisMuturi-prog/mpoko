package models

import (
	"time"

	"go.laravel.com/model"
)

type PokeStatus string

const (
	PokePending   PokeStatus = "pending"
	PokeAccepted  PokeStatus = "accepted"
	PokeDeclined  PokeStatus = "declined"
	PokeWithdrawn PokeStatus = "withdrawn"
	PokeExpired   PokeStatus = "expired"
)

type Poke struct {
	model.Model

	ID          int64      `json:"id"`
	EnjoyerID   int64      `json:"enjoyer_id"`
	WorkerID    int64      `json:"worker_id"`
	ServiceID   *int64     `json:"service_id"`
	Note        string     `json:"note" db:",default"`
	Status      PokeStatus `json:"status" db:",default"`
	ExpiresAt   time.Time  `json:"expires_at"`
	RespondedAt *time.Time `json:"responded_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`

	Enjoyer *User    `json:"enjoyer,omitzero" model:"belongs_to"`
	Worker  *User    `json:"worker,omitzero" model:"belongs_to"`
	Service *Service `json:"service,omitzero" model:"belongs_to"`
}

func (p Poke) EffectiveStatus(now time.Time) PokeStatus {
	if p.Status == PokePending && !p.ExpiresAt.After(now) {
		return PokeExpired
	}

	return p.Status
}
