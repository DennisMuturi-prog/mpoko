package models

import (
	"time"

	"go.laravel.com/model"
)

type ServiceBundle struct {
	model.Model

	ID             int64     `json:"id"`
	WorkerID       int64     `json:"worker_id"`
	ListedTotalKES int       `json:"listed_total_kes" db:"listed_total_kes,default"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`

	Worker *User               `json:"worker,omitzero" model:"belongs_to"`
	Items  []ServiceBundleItem `json:"items,omitzero" model:"has_many"`
}

type ServiceBundleItemSummary struct {
	ServiceID     int64  `json:"service_id"`
	ServiceName   string `json:"service_name"`
	ListedRateKES int    `json:"listed_rate_kes"`
}

type ServiceBundleSummary struct {
	ID             int64                      `json:"id"`
	ListedTotalKES int                        `json:"listed_total_kes"`
	Items          []ServiceBundleItemSummary `json:"items"`
}
