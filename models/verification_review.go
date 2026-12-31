package models

import (
	"time"

	"go.laravel.com/model"
)

type VerificationReview struct {
	model.Model

	ID                 int64              `json:"id"`
	SexWorkerProfileID int64              `json:"sex_worker_profile_id"`
	ReviewerID         int64              `json:"reviewer_id"`
	Decision           VerificationStatus `json:"decision"`
	Note               string             `json:"note" db:",default"`
	CreatedAt          time.Time          `json:"created_at"`
	UpdatedAt          time.Time          `json:"updated_at"`

	SexWorkerProfile *SexWorkerProfile `json:"sex_worker_profile,omitzero" model:"belongs_to"`
	Reviewer         *User             `json:"reviewer,omitzero" model:"belongs_to"`
}
