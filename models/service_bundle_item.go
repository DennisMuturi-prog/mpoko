package models

import (
	"time"

	"go.laravel.com/model"
)

type ServiceBundleItem struct {
	model.Model

	ID              int64     `json:"id"`
	ServiceBundleID int64     `json:"service_bundle_id"`
	ServiceID       int64     `json:"service_id"`
	ListedRateKES   int       `json:"listed_rate_kes" db:"listed_rate_kes,default"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`

	ServiceBundle *ServiceBundle `json:"service_bundle,omitzero" model:"belongs_to"`
	Service       *Service       `json:"service,omitzero" model:"belongs_to"`
}
