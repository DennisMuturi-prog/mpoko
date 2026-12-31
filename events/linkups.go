package events

import (
	"fmt"
	"time"

	"go.laravel.com/broadcast"

	"app/models"
)

type LinkUpUpdated struct {
	ID                        int64                     `json:"id"`
	ConversationID            int64                     `json:"conversation_id"`
	ProposerID                int64                     `json:"proposer_id"`
	WorkerID                  int64                     `json:"worker_id"`
	EnjoyerID                 int64                     `json:"enjoyer_id"`
	ServiceID                 int64                     `json:"service_id"`
	ServiceName               string                    `json:"service_name"`
	AgreedRateKES             int                       `json:"agreed_rate_kes"`
	MeetingNote               string                    `json:"meeting_note"`
	Status                    models.LinkUpStatus       `json:"status"`
	CancelledByID             *int64                    `json:"cancelled_by_id"`
	CancelledWhileEnRoute     bool                      `json:"cancelled_while_en_route"`
	ConfirmedAt               *time.Time                `json:"confirmed_at"`
	EnRouteAt                 *time.Time                `json:"en_route_at"`
	ArrivedAt                 *time.Time                `json:"arrived_at"`
	CompletedAt               *time.Time                `json:"completed_at"`
	CancelledAt               *time.Time                `json:"cancelled_at"`
	LocationSharingActive     bool                      `json:"location_sharing_active"`
	LocationSharingStartedAt  *time.Time                `json:"location_sharing_started_at"`
	CreatedAt                 time.Time                 `json:"created_at"`
	UpdatedAt                 time.Time                 `json:"updated_at"`
	WorkerAvailability        models.WorkerAvailability `json:"worker_availability"`
	ConversationGraceClosesAt *time.Time                `json:"conversation_grace_closes_at"`
}

func (e LinkUpUpdated) BroadcastOn() []broadcast.Channel {
	return []broadcast.Channel{
		broadcast.Private(fmt.Sprintf("conversations.%d", e.ConversationID)),
		broadcast.Private(fmt.Sprintf("users.%d", e.WorkerID)),
		broadcast.Private(fmt.Sprintf("users.%d", e.EnjoyerID)),
	}
}

func (LinkUpUpdated) BroadcastNow() bool {
	return true
}
