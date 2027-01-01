package actions

import (
	"context"
	"errors"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"app/models"
	"app/support/images"
)

const DefaultMaxGalleryPhotos = 10

var (
	ErrGalleryFull          = errors.New("gallery: maximum photo limit reached")
	ErrGalleryPhotoNotFound = errors.New("gallery: photo not found")
	ErrInvalidGalleryOrder  = errors.New("gallery: order must include every existing photo exactly once")
)

func UploadGalleryPhoto(ctx context.Context, profile *models.SexWorkerProfile, fileBytes []byte, maxPhotos int) (models.GalleryPhoto, error) {
	if maxPhotos <= 0 {
		maxPhotos = DefaultMaxGalleryPhotos
	}

	existingCount, err := model.Query[models.GalleryPhoto]().
		WhereEq("sex_worker_profile_id", profile.ID).
		Count(ctx)
	if err != nil {
		return models.GalleryPhoto{}, fmt.Errorf("count gallery photos: %w", err)
	}
	if int(existingCount) >= maxPhotos {
		return models.GalleryPhoto{}, ErrGalleryFull
	}

	processed, err := images.Sanitize(fileBytes)
	if err != nil {
		return models.GalleryPhoto{}, err
	}

	storagePath := images.StoragePath(profile.ID, processed.Extension)
	if err := storage.Put(ctx, storagePath, processed.Bytes); err != nil {
		return models.GalleryPhoto{}, fmt.Errorf("store private gallery photo: %w", err)
	}

	photo, err := db.TransactionValue(ctx, func(ctx context.Context) (models.GalleryPhoto, error) {
		existing, err := model.Query[models.GalleryPhoto]().
			WhereEq("sex_worker_profile_id", profile.ID).
			OrderBy("sort_order").
			OrderBy("id").
			Get(ctx)
		if err != nil {
			return models.GalleryPhoto{}, fmt.Errorf("load gallery photos: %w", err)
		}
		if len(existing) >= maxPhotos {
			return models.GalleryPhoto{}, ErrGalleryFull
		}

		nextOrder := 0
		hasCover := false
		for _, item := range existing {
			if item.SortOrder >= nextOrder {
				nextOrder = item.SortOrder + 1
			}
			if item.IsCover {
				hasCover = true
			}
		}

		created := models.GalleryPhoto{
			SexWorkerProfileID: profile.ID,
			StoragePath:        storagePath,
			MimeType:           processed.MimeType,
			IsCover:            !hasCover,
			SortOrder:          nextOrder,
		}
		if err := model.Create(ctx, &created); err != nil {
			return models.GalleryPhoto{}, fmt.Errorf("create gallery photo record: %w", err)
		}

		return created, nil
	})
	if err != nil {
		_ = storage.Delete(ctx, storagePath)
		return models.GalleryPhoto{}, err
	}

	return photo, nil
}

func SetGalleryCover(ctx context.Context, profile *models.SexWorkerProfile, photoID int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		photo, err := model.Query[models.GalleryPhoto]().
			WhereEq("id", photoID).
			WhereEq("sex_worker_profile_id", profile.ID).
			First(ctx)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrGalleryPhotoNotFound
			}
			return fmt.Errorf("find gallery photo: %w", err)
		}

		if _, err := model.Query[models.GalleryPhoto]().
			WhereEq("sex_worker_profile_id", profile.ID).
			Update(ctx, db.Values{"is_cover": false}); err != nil {
			return fmt.Errorf("clear existing gallery cover: %w", err)
		}

		if err := model.Update(ctx, &photo, db.Values{"is_cover": true}); err != nil {
			return fmt.Errorf("set gallery cover: %w", err)
		}

		return nil
	})
}

func ReorderGalleryPhotos(ctx context.Context, profile *models.SexWorkerProfile, photoIDs []int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		existing, err := model.Query[models.GalleryPhoto]().
			WhereEq("sex_worker_profile_id", profile.ID).
			Get(ctx)
		if err != nil {
			return fmt.Errorf("load gallery photos for reorder: %w", err)
		}

		if len(photoIDs) != len(existing) {
			return ErrInvalidGalleryOrder
		}

		allowed := make(map[int64]struct{}, len(existing))
		for _, photo := range existing {
			allowed[photo.ID] = struct{}{}
		}

		seen := make(map[int64]struct{}, len(photoIDs))
		for _, id := range photoIDs {
			if _, ok := allowed[id]; !ok {
				return ErrInvalidGalleryOrder
			}
			if _, dup := seen[id]; dup {
				return ErrInvalidGalleryOrder
			}
			seen[id] = struct{}{}
		}

		for order, id := range photoIDs {
			if _, err := model.Query[models.GalleryPhoto]().
				WhereEq("id", id).
				WhereEq("sex_worker_profile_id", profile.ID).
				Update(ctx, db.Values{"sort_order": order}); err != nil {
				return fmt.Errorf("update gallery photo %d order: %w", id, err)
			}
		}

		return nil
	})
}

func DeleteGalleryPhoto(ctx context.Context, profile *models.SexWorkerProfile, photoID int64) error {
	storagePath, err := db.TransactionValue(ctx, func(ctx context.Context) (string, error) {
		photo, err := model.Query[models.GalleryPhoto]().
			WhereEq("id", photoID).
			WhereEq("sex_worker_profile_id", profile.ID).
			First(ctx)
		if err != nil {
			if db.IsNotFound(err) {
				return "", ErrGalleryPhotoNotFound
			}
			return "", fmt.Errorf("find gallery photo for deletion: %w", err)
		}

		wasCover := photo.IsCover
		path := photo.StoragePath

		if err := model.Delete(ctx, &photo); err != nil {
			return "", fmt.Errorf("delete gallery photo record: %w", err)
		}

		if wasCover {
			nextCover, err := model.Query[models.GalleryPhoto]().
				WhereEq("sex_worker_profile_id", profile.ID).
				OrderBy("sort_order").
				OrderBy("id").
				First(ctx)
			if err != nil && !db.IsNotFound(err) {
				return "", fmt.Errorf("find fallback cover photo: %w", err)
			}
			if err == nil {
				if err := model.Update(ctx, &nextCover, db.Values{"is_cover": true}); err != nil {
					return "", fmt.Errorf("promote fallback cover photo: %w", err)
				}
			}
		}

		if err := enforceOnlineProfileCompletenessInTx(ctx, profile.ID); err != nil {
			return "", err
		}

		return path, nil
	})
	if err != nil {
		return err
	}

	if err := storage.Delete(ctx, storagePath); err != nil {
		return fmt.Errorf("delete private gallery photo file: %w", err)
	}

	return nil
}
