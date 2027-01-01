package models

import (
	"time"

	"go.laravel.com/model"
)

type LinkUpStatus string

const (
	LinkUpProposed  LinkUpStatus = "proposed"
	LinkUpConfirmed LinkUpStatus = "confirmed"
	LinkUpEnRoute   LinkUpStatus = "en_route"
	LinkUpArrived   LinkUpStatus = "arrived"
	LinkUpCompleted LinkUpStatus = "completed"
	LinkUpDeclined  LinkUpStatus = "declined"
	LinkUpWithdrawn LinkUpStatus = "withdrawn"
	LinkUpCancelled LinkUpStatus = "cancelled"
)

var ActiveLinkUpStatuses = []LinkUpStatus{
	LinkUpConfirmed,
	LinkUpEnRoute,
	LinkUpArrived,
}

type LinkUp struct {
	model.Model

	ID                       int64        `json:"id"`
	ConversationID           int64        `json:"conversation_id"`
	ProposerID               int64        `json:"proposer_id"`
	WorkerID                 int64        `json:"worker_id"`
	EnjoyerID                int64        `json:"enjoyer_id"`
	ServiceBundleID          int64        `json:"service_bundle_id"`
	AgreedRateKES            int          `json:"agreed_rate_kes" db:"agreed_rate_kes"`
	MeetingNote              string       `json:"meeting_note" db:",default"`
	Status                   LinkUpStatus `json:"status" db:",default"`
	CancelledByID            *int64       `json:"cancelled_by_id"`
	CancelledWhileEnRoute    bool         `json:"cancelled_while_en_route" db:",default"`
	ConfirmedAt              *time.Time   `json:"confirmed_at"`
	EnRouteAt                *time.Time   `json:"en_route_at"`
	ArrivedAt                *time.Time   `json:"arrived_at"`
	CompletedAt              *time.Time   `json:"completed_at"`
	CancelledAt              *time.Time   `json:"cancelled_at"`
	LocationSharingActive    bool         `json:"location_sharing_active" db:",default"`
	LocationSharingStartedAt *time.Time   `json:"location_sharing_started_at"`
	LiveLat                  *float64     `json:"-"`
	LiveLng                  *float64     `json:"-"`
	LiveUpdatedAt            *time.Time   `json:"live_updated_at"`
	FallbackPinLat           *float64     `json:"-"`
	FallbackPinLng           *float64     `json:"-"`
	CreatedAt                time.Time    `json:"created_at"`
	UpdatedAt                time.Time    `json:"updated_at"`

	Conversation  *Conversation  `json:"conversation,omitzero" model:"belongs_to"`
	Proposer      *User          `json:"proposer,omitzero" model:"belongs_to"`
	Worker        *User          `json:"worker,omitzero" model:"belongs_to"`
	Enjoyer       *User          `json:"enjoyer,omitzero" model:"belongs_to"`
	ServiceBundle *ServiceBundle `json:"service_bundle,omitzero" model:"belongs_to"`
	CancelledBy   *User          `json:"cancelled_by,omitzero" model:"belongs_to"`
}

func (l LinkUp) IsActive() bool {
	return l.Status == LinkUpConfirmed || l.Status == LinkUpEnRoute || l.Status == LinkUpArrived
}

func (l LinkUp) IsParticipant(userID int64) bool {
	return l.WorkerID == userID || l.EnjoyerID == userID
}
