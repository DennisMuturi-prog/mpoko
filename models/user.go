package models

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/model"
)

type UserRole string

const (
	RoleSexWorker  UserRole = "sex_worker"
	RoleSexEnjoyer UserRole = "sex_enjoyer"
)

type User struct {
	model.Model

	ID              int64      `json:"id"`
	Name            string     `json:"-"`
	Email           string     `json:"-"`
	EmailVerifiedAt *time.Time `json:"-"`
	Password        string     `json:"-"`
	RememberToken   *string    `json:"-"`
	Role            UserRole   `json:"role" db:",default"`
	DisplayName     string     `json:"display_name" db:",default"`
	DateOfBirth     *time.Time `json:"-"`
	IsAdmin         bool       `json:"is_admin" db:",default"`
	SuspendedAt     *time.Time `json:"suspended_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`

	SexWorkerProfile *SexWorkerProfile `json:"sex_worker_profile,omitzero" model:"has_one"`
}

type AuthUser struct {
	ID          int64    `json:"id"`
	DisplayName string   `json:"display_name"`
	Role        UserRole `json:"role"`
	IsAdmin     bool     `json:"is_admin"`
	Age         int      `json:"age"`
}

var _ auth.Authenticatable = User{}

func (u User) AuthIdentifier() string {
	return strconv.FormatInt(u.ID, 10)
}

func (u User) AuthPassword() string {
	return u.Password
}

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}

func (u User) IsSexWorker() bool {
	return u.Role == RoleSexWorker
}

func (u User) IsSexEnjoyer() bool {
	return u.Role == RoleSexEnjoyer
}

func (u User) IsSuspended() bool {
	return u.SuspendedAt != nil
}

func (u User) Age(now time.Time) int {
	if u.DateOfBirth == nil {
		return 0
	}

	return AgeAt(*u.DateOfBirth, now)
}

func (u User) HomePath() string {
	if u.IsSexWorker() {
		return "/worker"
	}

	return "/scan"
}

func (u User) AuthUser(now time.Time) AuthUser {
	return AuthUser{
		ID:          u.ID,
		DisplayName: u.DisplayName,
		Role:        u.Role,
		IsAdmin:     u.IsAdmin,
		Age:         u.Age(now),
	}
}

func AgeAt(dob, now time.Time) int {
	birth := dob.UTC()
	today := now.UTC()

	years := today.Year() - birth.Year()
	if today.Month() < birth.Month() || (today.Month() == birth.Month() && today.Day() < birth.Day()) {
		years--
	}
	if years < 0 {
		return 0
	}

	return years
}

func LatestAdultDOB(now time.Time) time.Time {
	today := now.UTC()
	targetYear := today.Year() - 18
	day := today.Day()
	if today.Month() == time.February && day == 29 {
		feb29 := time.Date(targetYear, time.February, 29, 0, 0, 0, 0, time.UTC)
		if feb29.Month() != time.February {
			day = 28
		}
	}

	return time.Date(targetYear, today.Month(), day, 0, 0, 0, 0, time.UTC)
}

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}
