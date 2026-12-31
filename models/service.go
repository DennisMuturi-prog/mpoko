package models

import (
	"time"

	"go.laravel.com/model"
)

type Service struct {
	model.Model

	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	Active    bool      `json:"active"`
	SortOrder int       `json:"sort_order" db:",default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
