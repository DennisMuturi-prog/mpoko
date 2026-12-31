package events

import (
	"fmt"
	"time"

	"go.laravel.com/broadcast"
)

type LinkUpLocationUpdated struct {
	LinkUpID       int64      `json:"link_up_id"`
	LiveLat        *float64   `json:"live_lat"`
	LiveLng        *float64   `json:"live_lng"`
	LiveUpdatedAt  *time.Time `json:"live_updated_at"`
	FallbackPinLat *float64   `json:"fallback_pin_lat"`
	FallbackPinLng *float64   `json:"fallback_pin_lng"`
}

func (e LinkUpLocationUpdated) BroadcastOn() []broadcast.Channel {
	return []broadcast.Channel{
		broadcast.Private(fmt.Sprintf("link-ups.%d.location", e.LinkUpID)),
	}
}

func (LinkUpLocationUpdated) BroadcastNow() bool {
	return true
}

type LinkUpLocationStopped struct {
	LinkUpID       int64  `json:"link_up_id"`
	ConversationID int64  `json:"conversation_id"`
	Reason         string `json:"reason"`
}

func (e LinkUpLocationStopped) BroadcastOn() []broadcast.Channel {
	return []broadcast.Channel{
		broadcast.Private(fmt.Sprintf("link-ups.%d.location", e.LinkUpID)),
		broadcast.Private(fmt.Sprintf("conversations.%d", e.ConversationID)),
	}
}

func (LinkUpLocationStopped) BroadcastNow() bool {
	return true
}
