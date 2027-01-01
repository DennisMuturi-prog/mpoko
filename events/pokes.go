package events

import (
	"fmt"
	"time"

	"go.laravel.com/broadcast"

	"app/models"
)

type PokeCreated struct {
	ID                        int64                        `json:"id"`
	WorkerID                  int64                        `json:"-"`
	EnjoyerID                 int64                        `json:"enjoyer_id"`
	DisplayName               string                       `json:"display_name"`
	Age                       int                          `json:"age"`
	RatingAverage             *float64                     `json:"rating_average"`
	RatingCount               int                          `json:"rating_count"`
	CompletedLinkUpsCount     int                          `json:"completed_link_ups_count"`
	EnRouteCancellationsCount int                          `json:"en_route_cancellations_count"`
	ServiceBundle             *models.ServiceBundleSummary `json:"service_bundle"`
	Note                      string                       `json:"note"`
	Status                    models.PokeStatus            `json:"status"`
	ExpiresAt                 time.Time                    `json:"expires_at"`
	CreatedAt                 time.Time                    `json:"created_at"`
}

func (e PokeCreated) BroadcastOn() []broadcast.Channel {
	return []broadcast.Channel{
		broadcast.Private(fmt.Sprintf("users.%d", e.WorkerID)),
	}
}

func (PokeCreated) BroadcastNow() bool {
	return true
}

type PokeUpdated struct {
	ID             int64             `json:"id"`
	WorkerID       int64             `json:"-"`
	EnjoyerID      int64             `json:"-"`
	Status         models.PokeStatus `json:"status"`
	ConversationID *int64            `json:"conversation_id"`
	RespondedAt    *time.Time        `json:"responded_at"`
}

func (e PokeUpdated) BroadcastOn() []broadcast.Channel {
	return []broadcast.Channel{
		broadcast.Private(fmt.Sprintf("users.%d", e.WorkerID)),
		broadcast.Private(fmt.Sprintf("users.%d", e.EnjoyerID)),
	}
}

func (PokeUpdated) BroadcastNow() bool {
	return true
}
