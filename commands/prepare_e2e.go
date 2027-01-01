package commands

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"app/actions"
	"app/models"
)

const DefaultE2ECredentialsPath = "tests/e2e/.e2e-accounts.json"

type E2ECredentialsFile struct {
	Workers  []E2EAccountCredential `json:"workers"`
	Enjoyers []E2EAccountCredential `json:"enjoyers"`
}

type E2EAccountCredential struct {
	Slot         int             `json:"slot"`
	DisplayName  string          `json:"display_name"`
	Email        string          `json:"email"`
	Password     string          `json:"password"`
	Role         models.UserRole `json:"role"`
	DateOfBirth  string          `json:"date_of_birth"`
	Verified     bool            `json:"verified,omitempty"`
	LocationName string          `json:"location_name,omitempty"`
	Latitude     *float64        `json:"latitude,omitempty"`
	Longitude    *float64        `json:"longitude,omitempty"`
}

type workerSeedSpec struct {
	slot         int
	displayName  string
	email        string
	dob          string
	bio          string
	locationName string
	latitude     float64
	longitude    float64
	accent       color.RGBA
}

type enjoyerSeedSpec struct {
	slot        int
	displayName string
	email       string
	dob         string
}

var defaultE2EWorkers = []workerSeedSpec{
	{1, "Nia", "e2e-worker-01@mpoko.test", "1997-05-14", "Warm, punctual outcall companionship around Westlands.", "Westlands, Nairobi", -1.2673, 36.8072, color.RGBA{225, 29, 72, 255}},
	{2, "Imani", "e2e-worker-02@mpoko.test", "1996-09-11", "Friendly outcall companionship around Kilimani.", "Kilimani, Nairobi", -1.2896, 36.7872, color.RGBA{217, 70, 239, 255}},
	{3, "Zuri", "e2e-worker-03@mpoko.test", "1998-02-22", "Verified Nairobi outcall profile around Kileleshwa.", "Kileleshwa, Nairobi", -1.2798, 36.7824, color.RGBA{139, 92, 246, 255}},
	{4, "Amina", "e2e-worker-04@mpoko.test", "1995-11-03", "Relaxed evening companionship around Lavington.", "Lavington, Nairobi", -1.2793, 36.7662, color.RGBA{14, 165, 233, 255}},
	{5, "Lulu", "e2e-worker-05@mpoko.test", "1999-01-19", "Discreet, respectful outcall companionship around Upper Hill.", "Upper Hill, Nairobi", -1.2996, 36.8165, color.RGBA{16, 185, 129, 255}},
	{6, "Wanjiku", "e2e-worker-06@mpoko.test", "1996-06-27", "Reliable outcall companionship around Thindigua and Kiambu Road.", "Thindigua, Kiambu", -1.2150, 36.8375, color.RGBA{245, 158, 11, 255}},
	{7, "Asha", "e2e-worker-07@mpoko.test", "1997-08-08", "Calm, easygoing outcall visits around Ruaka.", "Ruaka, Kiambu", -1.2094, 36.7824, color.RGBA{244, 63, 94, 255}},
	{8, "Makena", "e2e-worker-08@mpoko.test", "1994-12-15", "Attentive massage and companionship around Kiambu Town.", "Kiambu Town, Kiambu", -1.1714, 36.8356, color.RGBA{99, 102, 241, 255}},
	{9, "Sifa", "e2e-worker-09@mpoko.test", "1998-04-30", "Late-evening companionship around Kikuyu.", "Kikuyu, Kiambu", -1.2464, 36.6639, color.RGBA{20, 184, 166, 255}},
	{10, "Pendo", "e2e-worker-10@mpoko.test", "1995-07-04", "Thoughtful, verified companionship around Ruiru.", "Ruiru, Kiambu", -1.1458, 36.9611, color.RGBA{236, 72, 153, 255}},
}

var defaultE2EEnjoyers = []enjoyerSeedSpec{
	{1, "Kobe", "e2e-enjoyer-01@mpoko.test", "1995-08-20"},
	{2, "Tamu", "e2e-enjoyer-02@mpoko.test", "1994-03-12"},
	{3, "Tariq", "e2e-enjoyer-03@mpoko.test", "1993-10-05"},
	{4, "Dante", "e2e-enjoyer-04@mpoko.test", "1996-04-17"},
	{5, "Baraka", "e2e-enjoyer-05@mpoko.test", "1992-11-29"},
}

// PrepareE2E cleans legacy throwaway E2E users and seeds/resets the reusable E2E account pool.
type PrepareE2E struct {
	credentialsPath string
	pruneOnly       bool
}

func (*PrepareE2E) Name() string { return "e2e:prepare" }

func (*PrepareE2E) Description() string {
	return "Clean legacy E2E test users and seed/reset reusable verified E2E accounts"
}

func (p *PrepareE2E) Flags(flags *flag.FlagSet) {
	flags.StringVar(
		&p.credentialsPath,
		"credentials",
		DefaultE2ECredentialsPath,
		"Path to write gitignored E2E credentials JSON",
	)
	flags.BoolVar(
		&p.pruneOnly,
		"prune-only",
		false,
		"Only remove legacy/ephemeral E2E test users without seeding or resetting the reusable pool",
	)
}

func (p *PrepareE2E) Run(ctx context.Context, c *console.Console) error {
	if strings.EqualFold(string(config.From(ctx).App.Env), "production") {
		return errors.New("refusing to run e2e:prepare in production")
	}

	pruned, err := pruneLegacyE2EUsers(ctx)
	if err != nil {
		return err
	}

	if p.pruneOnly {
		c.Successf("Pruned %d legacy/ephemeral E2E user(s).", pruned)
		return nil
	}

	credsPath := p.credentialsPath
	if strings.TrimSpace(credsPath) == "" {
		credsPath = DefaultE2ECredentialsPath
	}

	creds, err := loadOrBuildCredentials(credsPath)
	if err != nil {
		return err
	}

	if err := ensureDefaultServices(ctx); err != nil {
		return err
	}

	if err := syncReusableE2EAccounts(ctx, creds); err != nil {
		return err
	}

	if err := writeCredentialsFile(credsPath, creds); err != nil {
		return err
	}

	c.Successf(
		"Pruned %d legacy E2E user(s); prepared %d verified Sex Workers and %d Sex Enjoyers (%s).",
		pruned,
		len(creds.Workers),
		len(creds.Enjoyers),
		credsPath,
	)

	return nil
}

func pruneLegacyE2EUsers(ctx context.Context) (int, error) {
	type idRow struct {
		ID int64 `db:"id"`
	}

	userRows, err := db.Table("users").
		Select("id").
		WhereGroup(func(q *db.Query) *db.Query {
			return q.
				WhereLike("email", "worker-%@example.com", false).
				OrWhereLike("email", "enjoyer-%@example.com", false).
				OrWhereLike("email", "datepicker-%@example.com", false).
				OrWhereLike("email", "granted-%@example.com", false)
		}).
		Get[idRow](ctx)
	if err != nil {
		return 0, fmt.Errorf("query legacy e2e users: %w", err)
	}
	if len(userRows) == 0 {
		return 0, nil
	}

	userIDs := make([]int64, 0, len(userRows))
	for _, row := range userRows {
		userIDs = append(userIDs, row.ID)
	}

	profileRows, err := db.Table("sex_worker_profiles").
		Select("id").
		WhereIn("user_id", userIDs).
		Get[idRow](ctx)
	if err != nil {
		return 0, fmt.Errorf("query legacy e2e worker profiles: %w", err)
	}

	profileIDs := make([]int64, 0, len(profileRows))
	for _, row := range profileRows {
		profileIDs = append(profileIDs, row.ID)
	}

	if err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := clearTransientRecordsInTx(ctx, userIDs, profileIDs); err != nil {
			return err
		}

		if _, err := db.Table("users").WhereIn("id", userIDs).Delete(ctx); err != nil {
			return fmt.Errorf("delete legacy e2e users: %w", err)
		}

		return nil
	}); err != nil {
		return 0, err
	}

	for _, profileID := range profileIDs {
		_ = storage.DeleteDirectory(ctx, fmt.Sprintf("gallery/%d", profileID))
	}

	return len(userIDs), nil
}

func clearTransientRecordsInTx(ctx context.Context, userIDs, profileIDs []int64) error {
	if len(userIDs) == 0 {
		return nil
	}

	type idRow struct {
		ID int64 `db:"id"`
	}

	convRows, err := db.Table("conversations").
		Select("id").
		WhereIn("worker_id", userIDs).
		OrWhereGroup(func(q *db.Query) *db.Query {
			return q.WhereIn("enjoyer_id", userIDs)
		}).
		Get[idRow](ctx)
	if err != nil {
		return fmt.Errorf("load conversations for cleanup: %w", err)
	}
	convIDs := make([]int64, 0, len(convRows))
	for _, row := range convRows {
		convIDs = append(convIDs, row.ID)
	}

	linkUpRows, err := db.Table("link_ups").
		Select("id").
		WhereIn("worker_id", userIDs).
		OrWhereGroup(func(q *db.Query) *db.Query {
			return q.WhereIn("enjoyer_id", userIDs)
		}).
		OrWhereGroup(func(q *db.Query) *db.Query {
			return q.WhereIn("proposer_id", userIDs)
		}).
		Get[idRow](ctx)
	if err != nil {
		return fmt.Errorf("load link-ups for cleanup: %w", err)
	}
	linkUpIDs := make([]int64, 0, len(linkUpRows))
	for _, row := range linkUpRows {
		linkUpIDs = append(linkUpIDs, row.ID)
	}

	if _, err := db.Table("ratings").
		WhereIn("rater_id", userIDs).
		OrWhereGroup(func(q *db.Query) *db.Query {
			return q.WhereIn("ratee_id", userIDs)
		}).
		OrWhereGroup(func(q *db.Query) *db.Query {
			return q.WhereIn("link_up_id", linkUpIDs)
		}).
		Delete(ctx); err != nil {
		return fmt.Errorf("delete ratings: %w", err)
	}

	if _, err := db.Table("reports").
		WhereIn("reporter_id", userIDs).
		OrWhereGroup(func(q *db.Query) *db.Query {
			return q.WhereIn("reported_id", userIDs)
		}).
		Delete(ctx); err != nil {
		return fmt.Errorf("delete reports: %w", err)
	}

	if _, err := db.Table("blocks").
		WhereIn("blocker_id", userIDs).
		OrWhereGroup(func(q *db.Query) *db.Query {
			return q.WhereIn("blocked_id", userIDs)
		}).
		Delete(ctx); err != nil {
		return fmt.Errorf("delete blocks: %w", err)
	}

	if _, err := db.Table("link_ups").
		WhereIn("id", linkUpIDs).
		Delete(ctx); err != nil {
		return fmt.Errorf("delete link-ups: %w", err)
	}

	if _, err := db.Table("messages").
		WhereIn("sender_id", userIDs).
		OrWhereGroup(func(q *db.Query) *db.Query {
			return q.WhereIn("conversation_id", convIDs)
		}).
		Delete(ctx); err != nil {
		return fmt.Errorf("delete messages: %w", err)
	}

	if _, err := db.Table("conversations").
		WhereIn("id", convIDs).
		Delete(ctx); err != nil {
		return fmt.Errorf("delete conversations: %w", err)
	}

	if _, err := db.Table("pokes").
		WhereIn("worker_id", userIDs).
		OrWhereGroup(func(q *db.Query) *db.Query {
			return q.WhereIn("enjoyer_id", userIDs)
		}).
		Delete(ctx); err != nil {
		return fmt.Errorf("delete pokes: %w", err)
	}

	if _, err := db.Table("service_bundles").
		WhereIn("worker_id", userIDs).
		Delete(ctx); err != nil {
		return fmt.Errorf("delete service bundles: %w", err)
	}

	if _, err := db.Table("verification_reviews").
		WhereIn("reviewer_id", userIDs).
		OrWhereGroup(func(q *db.Query) *db.Query {
			return q.WhereIn("sex_worker_profile_id", profileIDs)
		}).
		Delete(ctx); err != nil {
		return fmt.Errorf("delete verification reviews: %w", err)
	}

	if _, err := db.Table("sessions").
		WhereIn("user_id", userIDs).
		Delete(ctx); err != nil {
		return fmt.Errorf("delete sessions: %w", err)
	}

	return nil
}

func loadOrBuildCredentials(path string) (E2ECredentialsFile, error) {
	existingPasswords := make(map[string]string)

	raw, err := os.ReadFile(path)
	if err == nil {
		var existing E2ECredentialsFile
		if json.Unmarshal(raw, &existing) == nil {
			for _, acct := range existing.Workers {
				if acct.Email != "" && acct.Password != "" {
					existingPasswords[strings.ToLower(acct.Email)] = acct.Password
				}
			}
			for _, acct := range existing.Enjoyers {
				if acct.Email != "" && acct.Password != "" {
					existingPasswords[strings.ToLower(acct.Email)] = acct.Password
				}
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return E2ECredentialsFile{}, fmt.Errorf("read existing credentials file: %w", err)
	}

	overridePassword := strings.TrimSpace(os.Getenv("E2E_TEST_PASSWORD"))

	resolvePassword := func(email string) (string, error) {
		if overridePassword != "" {
			return overridePassword, nil
		}
		if existing, ok := existingPasswords[strings.ToLower(email)]; ok && existing != "" {
			return existing, nil
		}

		return generateRandomPassword()
	}

	creds := E2ECredentialsFile{
		Workers:  make([]E2EAccountCredential, 0, len(defaultE2EWorkers)),
		Enjoyers: make([]E2EAccountCredential, 0, len(defaultE2EEnjoyers)),
	}

	for _, spec := range defaultE2EWorkers {
		password, err := resolvePassword(spec.email)
		if err != nil {
			return E2ECredentialsFile{}, err
		}

		lat := spec.latitude
		lng := spec.longitude
		creds.Workers = append(creds.Workers, E2EAccountCredential{
			Slot:         spec.slot,
			DisplayName:  spec.displayName,
			Email:        spec.email,
			Password:     password,
			Role:         models.RoleSexWorker,
			DateOfBirth:  spec.dob,
			Verified:     true,
			LocationName: spec.locationName,
			Latitude:     &lat,
			Longitude:    &lng,
		})
	}

	for _, spec := range defaultE2EEnjoyers {
		password, err := resolvePassword(spec.email)
		if err != nil {
			return E2ECredentialsFile{}, err
		}

		creds.Enjoyers = append(creds.Enjoyers, E2EAccountCredential{
			Slot:        spec.slot,
			DisplayName: spec.displayName,
			Email:       spec.email,
			Password:    password,
			Role:        models.RoleSexEnjoyer,
			DateOfBirth: spec.dob,
		})
	}

	return creds, nil
}

func writeCredentialsFile(path string, creds E2ECredentialsFile) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create credentials directory: %w", err)
	}

	encoded, err := json.MarshalIndent(creds, "", "    ")
	if err != nil {
		return fmt.Errorf("marshal credentials json: %w", err)
	}
	encoded = append(encoded, '\n')

	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		return fmt.Errorf("write credentials file: %w", err)
	}

	return nil
}

func ensureDefaultServices(ctx context.Context) error {
	now := date.Now(ctx).UTC()
	_, err := db.Table("services").InsertOrIgnore(ctx,
		db.Values{"name": "Short Time", "slug": "short-time", "active": true, "sort_order": 1, "created_at": now, "updated_at": now},
		db.Values{"name": "1 Hour", "slug": "1-hour", "active": true, "sort_order": 2, "created_at": now, "updated_at": now},
		db.Values{"name": "2 Hours", "slug": "2-hours", "active": true, "sort_order": 3, "created_at": now, "updated_at": now},
		db.Values{"name": "Overnight", "slug": "overnight", "active": true, "sort_order": 4, "created_at": now, "updated_at": now},
		db.Values{"name": "Massage", "slug": "massage", "active": true, "sort_order": 5, "created_at": now, "updated_at": now},
		db.Values{"name": "Companionship", "slug": "companionship", "active": true, "sort_order": 6, "created_at": now, "updated_at": now},
	)
	if err != nil {
		return fmt.Errorf("ensure default services: %w", err)
	}

	return nil
}

func syncReusableE2EAccounts(ctx context.Context, creds E2ECredentialsFile) error {
	now := date.Now(ctx).UTC()

	services, err := model.Query[models.Service]().
		WhereEq("active", true).
		OrderBy("sort_order").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return fmt.Errorf("load active services: %w", err)
	}

	serviceBySlug := make(map[string]models.Service, len(services))
	for _, svc := range services {
		serviceBySlug[svc.Slug] = svc
	}

	defaultServiceItems := buildDefaultServiceItems(serviceBySlug)

	poolUserIDs := make([]int64, 0, len(creds.Workers)+len(creds.Enjoyers))
	poolProfileIDs := make([]int64, 0, len(creds.Workers))
	workerUsers := make([]models.User, 0, len(creds.Workers))
	workerProfiles := make([]models.SexWorkerProfile, 0, len(creds.Workers))

	for idx, acct := range creds.Workers {
		spec := defaultE2EWorkers[idx]
		user, profile, err := upsertVerifiedWorker(ctx, acct, spec, now)
		if err != nil {
			return err
		}

		poolUserIDs = append(poolUserIDs, user.ID)
		poolProfileIDs = append(poolProfileIDs, profile.ID)
		workerUsers = append(workerUsers, user)
		workerProfiles = append(workerProfiles, profile)
	}

	for _, acct := range creds.Enjoyers {
		user, err := upsertEnjoyer(ctx, acct)
		if err != nil {
			return err
		}

		poolUserIDs = append(poolUserIDs, user.ID)
	}

	if err := db.Transaction(ctx, func(ctx context.Context) error {
		return clearTransientRecordsInTx(ctx, poolUserIDs, poolProfileIDs)
	}); err != nil {
		return err
	}

	for idx := range workerProfiles {
		user := &workerUsers[idx]
		profile := &workerProfiles[idx]
		spec := defaultE2EWorkers[idx]

		if len(defaultServiceItems) > 0 {
			if err := actions.SyncWorkerServices(ctx, profile, defaultServiceItems); err != nil {
				return fmt.Errorf("sync default services for %s: %w", spec.email, err)
			}
		}

		if err := ensureWorkerCoverPhoto(ctx, profile, spec.accent); err != nil {
			return fmt.Errorf("ensure cover photo for %s: %w", spec.email, err)
		}

		if _, err := actions.GoOnline(ctx, user, spec.latitude, spec.longitude); err != nil {
			return fmt.Errorf("set %s online at %s: %w", spec.email, spec.locationName, err)
		}
	}

	return nil
}

func upsertVerifiedWorker(
	ctx context.Context,
	acct E2EAccountCredential,
	spec workerSeedSpec,
	now time.Time,
) (models.User, models.SexWorkerProfile, error) {
	dob, err := time.Parse("2006-01-02", acct.DateOfBirth)
	if err != nil {
		return models.User{}, models.SexWorkerProfile{}, fmt.Errorf("parse dob for %s: %w", acct.Email, err)
	}

	hashed, err := hash.Make(ctx, acct.Password)
	if err != nil {
		return models.User{}, models.SexWorkerProfile{}, fmt.Errorf("hash password for %s: %w", acct.Email, err)
	}

	providerRef := fmt.Sprintf("e2e-seeded-worker-%02d", spec.slot)
	birthYear := dob.Year()

	type pair struct {
		user    models.User
		profile models.SexWorkerProfile
	}

	res, err := db.TransactionValue(ctx, func(ctx context.Context) (pair, error) {
		user, err := model.Query[models.User]().WhereEq("email", acct.Email).First(ctx)
		if err != nil && !db.IsNotFound(err) {
			return pair{}, fmt.Errorf("find worker %s: %w", acct.Email, err)
		}

		if db.IsNotFound(err) {
			user = models.User{
				Name:        acct.DisplayName,
				DisplayName: acct.DisplayName,
				Email:       acct.Email,
				Password:    hashed,
				Role:        models.RoleSexWorker,
				DateOfBirth: &dob,
			}
			if err := model.Create(ctx, &user); err != nil {
				return pair{}, fmt.Errorf("create worker %s: %w", acct.Email, err)
			}
		} else {
			if err := model.Update(ctx, &user, db.Values{
				"name":          acct.DisplayName,
				"display_name":  acct.DisplayName,
				"password":      hashed,
				"role":          models.RoleSexWorker,
				"date_of_birth": &dob,
				"suspended_at":  nil,
			}); err != nil {
				return pair{}, fmt.Errorf("update worker %s: %w", acct.Email, err)
			}
		}

		profile, err := model.Query[models.SexWorkerProfile]().WhereEq("user_id", user.ID).First(ctx)
		if err != nil && !db.IsNotFound(err) {
			return pair{}, fmt.Errorf("find profile for %s: %w", acct.Email, err)
		}

		if db.IsNotFound(err) {
			profile = models.SexWorkerProfile{
				UserID:                     user.ID,
				Bio:                        spec.bio,
				VerificationStatus:         models.VerificationVerified,
				VerificationProviderRef:    &providerRef,
				VerificationLockedUnderage: false,
				VerifiedAt:                 &now,
				VerifiedBirthYear:          &birthYear,
				Availability:               models.AvailabilityOffline,
			}
			if err := model.Create(ctx, &profile); err != nil {
				return pair{}, fmt.Errorf("create profile for %s: %w", acct.Email, err)
			}
		} else {
			if err := model.Update(ctx, &profile, db.Values{
				"bio":                          spec.bio,
				"verification_status":          models.VerificationVerified,
				"verification_provider_ref":    &providerRef,
				"verification_locked_underage": false,
				"verified_at":                  &now,
				"verified_birth_year":          &birthYear,
				"availability":                 models.AvailabilityOffline,
				"presence_lat":                 nil,
				"presence_lng":                 nil,
				"last_seen_at":                 nil,
			}); err != nil {
				return pair{}, fmt.Errorf("update profile for %s: %w", acct.Email, err)
			}
		}

		return pair{user: user, profile: profile}, nil
	})
	if err != nil {
		return models.User{}, models.SexWorkerProfile{}, err
	}

	return res.user, res.profile, nil
}

func upsertEnjoyer(ctx context.Context, acct E2EAccountCredential) (models.User, error) {
	dob, err := time.Parse("2006-01-02", acct.DateOfBirth)
	if err != nil {
		return models.User{}, fmt.Errorf("parse dob for %s: %w", acct.Email, err)
	}

	hashed, err := hash.Make(ctx, acct.Password)
	if err != nil {
		return models.User{}, fmt.Errorf("hash password for %s: %w", acct.Email, err)
	}

	user, err := model.Query[models.User]().WhereEq("email", acct.Email).First(ctx)
	if err != nil && !db.IsNotFound(err) {
		return models.User{}, fmt.Errorf("find enjoyer %s: %w", acct.Email, err)
	}

	if db.IsNotFound(err) {
		user = models.User{
			Name:        acct.DisplayName,
			DisplayName: acct.DisplayName,
			Email:       acct.Email,
			Password:    hashed,
			Role:        models.RoleSexEnjoyer,
			DateOfBirth: &dob,
		}
		if err := model.Create(ctx, &user); err != nil {
			return models.User{}, fmt.Errorf("create enjoyer %s: %w", acct.Email, err)
		}

		return user, nil
	}

	if err := model.Update(ctx, &user, db.Values{
		"name":          acct.DisplayName,
		"display_name":  acct.DisplayName,
		"password":      hashed,
		"role":          models.RoleSexEnjoyer,
		"date_of_birth": &dob,
		"suspended_at":  nil,
	}); err != nil {
		return models.User{}, fmt.Errorf("update enjoyer %s: %w", acct.Email, err)
	}

	return user, nil
}

func buildDefaultServiceItems(serviceBySlug map[string]models.Service) []actions.WorkerServiceItem {
	defaults := []struct {
		slug string
		rate int
	}{
		{"short-time", 3500},
		{"massage", 2500},
		{"1-hour", 5000},
	}

	items := make([]actions.WorkerServiceItem, 0, len(defaults))
	for _, item := range defaults {
		svc, ok := serviceBySlug[item.slug]
		if !ok {
			continue
		}
		items = append(items, actions.WorkerServiceItem{
			ServiceID: svc.ID,
			Enabled:   true,
			RateKES:   item.rate,
		})
	}

	return items
}

func ensureWorkerCoverPhoto(ctx context.Context, profile *models.SexWorkerProfile, accent color.RGBA) error {
	photos, err := model.Query[models.GalleryPhoto]().
		WhereEq("sex_worker_profile_id", profile.ID).
		OrderBy("sort_order").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return fmt.Errorf("load gallery photos: %w", err)
	}

	if len(photos) == 1 && photos[0].IsCover {
		exists, err := storage.Exists(ctx, photos[0].StoragePath)
		if err == nil && exists {
			return nil
		}
	}

	for _, photo := range photos {
		_ = storage.Delete(ctx, photo.StoragePath)
	}
	if _, err := db.Table("gallery_photos").
		WhereEq("sex_worker_profile_id", profile.ID).
		Delete(ctx); err != nil {
		return fmt.Errorf("clear stale gallery photos: %w", err)
	}

	pngBytes, err := renderSeedAvatarPNG(accent)
	if err != nil {
		return err
	}

	if _, err := actions.UploadGalleryPhoto(ctx, profile, pngBytes, actions.DefaultMaxGalleryPhotos); err != nil {
		return fmt.Errorf("upload default cover photo: %w", err)
	}

	return nil
}

func renderSeedAvatarPNG(accent color.RGBA) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	bg := color.RGBA{R: 24, G: 24, B: 27, A: 255}
	for y := range 64 {
		for x := range 64 {
			dx := x - 32
			dy := y - 32
			if dx*dx+dy*dy <= 24*24 {
				img.Set(x, y, accent)
			} else {
				img.Set(x, y, bg)
			}
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("encode avatar png: %w", err)
	}

	return buf.Bytes(), nil
}

func generateRandomPassword() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate random password: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(buf) + "!A1", nil
}
