package models

import (
	"time"

	"go.laravel.com/model"
)

type VerificationStatus string

const (
	VerificationUnverified  VerificationStatus = "unverified"
	VerificationPending     VerificationStatus = "pending"
	VerificationVerified    VerificationStatus = "verified"
	VerificationNeedsReview VerificationStatus = "needs_review"
	VerificationRejected    VerificationStatus = "rejected"
)

type WorkerAvailability string

const (
	AvailabilityOffline WorkerAvailability = "offline"
	AvailabilityOnline  WorkerAvailability = "online"
	AvailabilityBusy    WorkerAvailability = "busy"
)

type SexWorkerProfile struct {
	model.Model

	ID                         int64              `json:"id"`
	UserID                     int64              `json:"user_id"`
	Bio                        string             `json:"bio" db:",default"`
	VerificationStatus         VerificationStatus `json:"verification_status" db:",default"`
	VerificationProviderRef    *string            `json:"-"`
	VerificationLockedUnderage bool               `json:"verification_locked_underage" db:",default"`
	VerifiedAt                 *time.Time         `json:"verified_at"`
	VerifiedBirthYear          *int               `json:"verified_birth_year"`
	Availability               WorkerAvailability `json:"availability" db:",default"`
	PresenceLat                *float64           `json:"-"`
	PresenceLng                *float64           `json:"-"`
	LastSeenAt                 *time.Time         `json:"last_seen_at"`
	CreatedAt                  time.Time          `json:"created_at"`
	UpdatedAt                  time.Time          `json:"updated_at"`

	User           *User           `json:"user,omitzero" model:"belongs_to"`
	WorkerServices []WorkerService `json:"worker_services,omitzero" model:"has_many"`
	GalleryPhotos  []GalleryPhoto  `json:"gallery_photos,omitzero" model:"has_many"`
}
