package actions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

var (
	ErrEmptyServiceBundle     = errors.New("service_bundles: at least one service is required")
	ErrDuplicateBundleService = errors.New("service_bundles: duplicate service selected")
	ErrInvalidBundleService   = errors.New("service_bundles: selected service is not actively offered by this sex worker")
)

type bundleCandidateRow struct {
	ServiceID     int64  `db:"service_id"`
	ServiceName   string `db:"service_name"`
	ListedRateKES int    `db:"listed_rate_kes"`
}

type serviceBundleRow struct {
	ID             int64 `db:"id"`
	ListedTotalKES int   `db:"listed_total_kes"`
}

type serviceBundleItemRow struct {
	ServiceBundleID int64  `db:"service_bundle_id"`
	ServiceID       int64  `db:"service_id"`
	ServiceName     string `db:"service_name"`
	ListedRateKES   int    `db:"listed_rate_kes"`
}

func CreateServiceBundle(
	ctx context.Context,
	workerUserID int64,
	serviceIDs []int64,
) (models.ServiceBundle, models.ServiceBundleSummary, error) {
	if len(serviceIDs) == 0 {
		return models.ServiceBundle{}, models.ServiceBundleSummary{}, ErrEmptyServiceBundle
	}

	seen := make(map[int64]struct{}, len(serviceIDs))
	for _, id := range serviceIDs {
		if id <= 0 {
			return models.ServiceBundle{}, models.ServiceBundleSummary{}, ErrInvalidBundleService
		}
		if _, dup := seen[id]; dup {
			return models.ServiceBundle{}, models.ServiceBundleSummary{}, ErrDuplicateBundleService
		}
		seen[id] = struct{}{}
	}

	var bundle models.ServiceBundle
	var items []models.ServiceBundleItemSummary

	err := db.Transaction(ctx, func(ctx context.Context) error {
		rows, err := db.Select[bundleCandidateRow](ctx, `
			select
				s.id as service_id,
				s.name as service_name,
				ws.rate_kes as listed_rate_kes
			from worker_services as ws
			join sex_worker_profiles as swp on swp.id = ws.sex_worker_profile_id
			join services as s on s.id = ws.service_id
			where swp.user_id = ?
				and ws.service_id in (?)
				and ws.active = true
				and ws.rate_kes > 0
				and s.active = true
			order by s.sort_order asc, s.name asc, s.id asc
		`, workerUserID, db.In(serviceIDs))
		if err != nil {
			return fmt.Errorf("load worker services for bundle: %w", err)
		}
		if len(rows) != len(serviceIDs) {
			return ErrInvalidBundleService
		}

		listedTotalKES := 0
		for _, row := range rows {
			listedTotalKES += row.ListedRateKES
		}

		bundle = models.ServiceBundle{
			WorkerID:       workerUserID,
			ListedTotalKES: listedTotalKES,
		}
		if err := model.Create(ctx, &bundle); err != nil {
			return fmt.Errorf("create service bundle: %w", err)
		}

		items = make([]models.ServiceBundleItemSummary, 0, len(rows))
		for _, row := range rows {
			item := models.ServiceBundleItem{
				ServiceBundleID: bundle.ID,
				ServiceID:       row.ServiceID,
				ListedRateKES:   row.ListedRateKES,
			}
			if err := model.Create(ctx, &item); err != nil {
				return fmt.Errorf("create service bundle item: %w", err)
			}

			items = append(items, models.ServiceBundleItemSummary{
				ServiceID:     row.ServiceID,
				ServiceName:   row.ServiceName,
				ListedRateKES: row.ListedRateKES,
			})
		}

		return nil
	})
	if err != nil {
		return models.ServiceBundle{}, models.ServiceBundleSummary{}, err
	}

	summary := models.ServiceBundleSummary{
		ID:             bundle.ID,
		ListedTotalKES: bundle.ListedTotalKES,
		Items:          items,
	}

	return bundle, summary, nil
}

func LoadServiceBundlesByID(ctx context.Context, bundleIDs []int64) (map[int64]models.ServiceBundleSummary, error) {
	result := make(map[int64]models.ServiceBundleSummary, len(bundleIDs))
	if len(bundleIDs) == 0 {
		return result, nil
	}

	uniqueIDs := make([]int64, 0, len(bundleIDs))
	seen := make(map[int64]struct{}, len(bundleIDs))
	for _, id := range bundleIDs {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniqueIDs = append(uniqueIDs, id)
	}
	if len(uniqueIDs) == 0 {
		return result, nil
	}

	bundles, err := db.Select[serviceBundleRow](ctx, `
		select id, listed_total_kes
		from service_bundles
		where id in (?)
	`, db.In(uniqueIDs))
	if err != nil {
		return nil, fmt.Errorf("load service bundles: %w", err)
	}
	if len(bundles) == 0 {
		return result, nil
	}

	for _, b := range bundles {
		result[b.ID] = models.ServiceBundleSummary{
			ID:             b.ID,
			ListedTotalKES: b.ListedTotalKES,
			Items:          []models.ServiceBundleItemSummary{},
		}
	}

	itemRows, err := db.Select[serviceBundleItemRow](ctx, `
		select
			sbi.service_bundle_id as service_bundle_id,
			sbi.service_id as service_id,
			s.name as service_name,
			sbi.listed_rate_kes as listed_rate_kes
		from service_bundle_items as sbi
		join services as s on s.id = sbi.service_id
		where sbi.service_bundle_id in (?)
		order by s.sort_order asc, s.name asc, sbi.id asc
	`, db.In(uniqueIDs))
	if err != nil {
		return nil, fmt.Errorf("load service bundle items: %w", err)
	}

	for _, row := range itemRows {
		summary, ok := result[row.ServiceBundleID]
		if !ok {
			continue
		}
		summary.Items = append(summary.Items, models.ServiceBundleItemSummary{
			ServiceID:     row.ServiceID,
			ServiceName:   row.ServiceName,
			ListedRateKES: row.ListedRateKES,
		})
		result[row.ServiceBundleID] = summary
	}

	return result, nil
}

func LoadServiceBundle(ctx context.Context, bundleID int64) (models.ServiceBundleSummary, error) {
	bundles, err := LoadServiceBundlesByID(ctx, []int64{bundleID})
	if err != nil {
		return models.ServiceBundleSummary{}, err
	}

	summary, ok := bundles[bundleID]
	if !ok {
		return models.ServiceBundleSummary{}, fmt.Errorf("service bundle %d not found: %w", bundleID, sql.ErrNoRows)
	}

	return summary, nil
}

func OptionalServiceBundle(bundles map[int64]models.ServiceBundleSummary, bundleID *int64) *models.ServiceBundleSummary {
	if bundleID == nil {
		return nil
	}

	loaded, ok := bundles[*bundleID]
	if !ok {
		return nil
	}

	return &loaded
}
