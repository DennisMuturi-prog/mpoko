package models

import (
	"time"

	"go.laravel.com/model"
)

type WorkerService struct {
	model.Model

	ID                 int64     `json:"id"`
	SexWorkerProfileID int64     `json:"sex_worker_profile_id"`
	ServiceID          int64     `json:"service_id"`
	RateKES            int       `json:"rate_kes" db:"rate_kes"`
	Note               string    `json:"note" db:",default"`
	Active             bool      `json:"active"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`

	SexWorkerProfile *SexWorkerProfile `json:"sex_worker_profile,omitzero" model:"belongs_to"`
	Service          *Service          `json:"service,omitzero" model:"belongs_to"`
}
