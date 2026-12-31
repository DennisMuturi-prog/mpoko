package actions

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/models"
)

type RegisterUserInput struct {
	Email       string
	Password    string
	Role        models.UserRole
	DisplayName string
	DateOfBirth time.Time
}

func RegisterUser(ctx context.Context, input RegisterUserInput) (models.User, error) {
	hashed, err := hash.Make(ctx, input.Password)
	if err != nil {
		return models.User{}, fmt.Errorf("hash password: %w", err)
	}

	dob := time.Date(
		input.DateOfBirth.Year(),
		input.DateOfBirth.Month(),
		input.DateOfBirth.Day(),
		0, 0, 0, 0,
		time.UTC,
	)

	return db.TransactionValue(ctx, func(ctx context.Context) (models.User, error) {
		user := models.User{
			// Store display_name in name so the base schema's NOT NULL column never holds a legal name.
			Name:        input.DisplayName,
			DisplayName: input.DisplayName,
			Email:       input.Email,
			Password:    hashed,
			Role:        input.Role,
			DateOfBirth: &dob,
		}
		if err := model.Create(ctx, &user); err != nil {
			return models.User{}, fmt.Errorf("create user: %w", err)
		}

		if user.IsSexWorker() {
			profile := models.SexWorkerProfile{
				UserID:             user.ID,
				VerificationStatus: models.VerificationUnverified,
				Availability:       models.AvailabilityOffline,
			}
			if err := model.Create(ctx, &profile); err != nil {
				return models.User{}, fmt.Errorf("create sex worker profile: %w", err)
			}
			user.SexWorkerProfile = &profile
		}

		return user, nil
	})
}
