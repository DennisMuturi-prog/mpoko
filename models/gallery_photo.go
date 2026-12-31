package models

import (
	"fmt"
	"time"

	"go.laravel.com/model"
)

type GalleryPhoto struct {
	model.Model

	ID                 int64     `json:"id"`
	SexWorkerProfileID int64     `json:"sex_worker_profile_id"`
	StoragePath        string    `json:"-"`
	MimeType           string    `json:"mime_type"`
	IsCover            bool      `json:"is_cover" db:",default"`
	SortOrder          int       `json:"sort_order" db:",default"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`

	SexWorkerProfile *SexWorkerProfile `json:"sex_worker_profile,omitzero" model:"belongs_to"`
}

func (p GalleryPhoto) URL() string {
	return fmt.Sprintf("/gallery-photos/%d", p.ID)
}
