package models

import (
	"time"

	"go.laravel.com/model"
)

type Rating struct {
	model.Model

	ID        int64     `json:"id"`
	LinkUpID  int64     `json:"link_up_id"`
	RaterID   int64     `json:"rater_id"`
	RateeID   int64     `json:"ratee_id"`
	Score     int       `json:"score"`
	Comment   string    `json:"comment" db:",default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	LinkUp *LinkUp `json:"link_up,omitzero" model:"belongs_to"`
	Rater  *User   `json:"rater,omitzero" model:"belongs_to"`
	Ratee  *User   `json:"ratee,omitzero" model:"belongs_to"`
}
