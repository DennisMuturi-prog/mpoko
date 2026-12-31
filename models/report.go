package models

import (
	"slices"
	"time"

	"go.laravel.com/model"
)

type ReportStatus string

const (
	ReportStatusOpen      ReportStatus = "open"
	ReportStatusResolved  ReportStatus = "resolved"
	ReportStatusDismissed ReportStatus = "dismissed"
)

type ReportReason string

const (
	ReportReasonHarassment      ReportReason = "harassment"
	ReportReasonSafetyConcern   ReportReason = "safety_concern"
	ReportReasonFakeProfile     ReportReason = "fake_profile"
	ReportReasonUnderageConcern ReportReason = "underage_concern"
	ReportReasonScamOrFraud     ReportReason = "scam_or_fraud"
	ReportReasonOther           ReportReason = "other"
)

var AllReportReasons = []ReportReason{
	ReportReasonHarassment,
	ReportReasonSafetyConcern,
	ReportReasonFakeProfile,
	ReportReasonUnderageConcern,
	ReportReasonScamOrFraud,
	ReportReasonOther,
}

func IsValidReportReason(reason ReportReason) bool {
	return slices.Contains(AllReportReasons, reason)
}

type Report struct {
	model.Model

	ID             int64        `json:"id"`
	ReporterID     int64        `json:"reporter_id"`
	ReportedID     int64        `json:"reported_id"`
	ConversationID *int64       `json:"conversation_id"`
	LinkUpID       *int64       `json:"link_up_id"`
	Reason         ReportReason `json:"reason"`
	Details        string       `json:"details" db:",default"`
	Status         ReportStatus `json:"status" db:",default"`
	ReviewedByID   *int64       `json:"reviewed_by_id"`
	ReviewedAt     *time.Time   `json:"reviewed_at"`
	ResolutionNote string       `json:"resolution_note" db:",default"`
	CreatedAt      time.Time    `json:"created_at"`
	UpdatedAt      time.Time    `json:"updated_at"`

	Reporter     *User         `json:"reporter,omitzero" model:"belongs_to"`
	Reported     *User         `json:"reported,omitzero" model:"belongs_to"`
	Conversation *Conversation `json:"conversation,omitzero" model:"belongs_to"`
	LinkUp       *LinkUp       `json:"link_up,omitzero" model:"belongs_to"`
	ReviewedBy   *User         `json:"reviewed_by,omitzero" model:"belongs_to"`
}
