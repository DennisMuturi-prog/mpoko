package services

import (
	"context"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/support/verification"
)

const (
	DefaultOnlineHeartbeatTimeoutMinutes  = 30
	DefaultOnlineHeartbeatIntervalSeconds = 60
)

type Services struct {
	Verification            verification.Provider
	OnlineHeartbeatTimeout  time.Duration
	OnlineHeartbeatInterval time.Duration
}

func New(env *config.Env, app *laravel.App) Services {
	timeoutMinutes := env.Int("ONLINE_HEARTBEAT_TIMEOUT_MINUTES", DefaultOnlineHeartbeatTimeoutMinutes)
	if timeoutMinutes <= 0 {
		timeoutMinutes = DefaultOnlineHeartbeatTimeoutMinutes
	}

	intervalSeconds := env.Int("ONLINE_HEARTBEAT_INTERVAL_SECONDS", DefaultOnlineHeartbeatIntervalSeconds)
	if intervalSeconds <= 0 {
		intervalSeconds = DefaultOnlineHeartbeatIntervalSeconds
	}

	return Services{
		Verification:            buildVerificationProvider(env),
		OnlineHeartbeatTimeout:  time.Duration(timeoutMinutes) * time.Minute,
		OnlineHeartbeatInterval: time.Duration(intervalSeconds) * time.Second,
	}
}

func buildVerificationProvider(env *config.Env) verification.Provider {
	switch strings.ToLower(strings.TrimSpace(env.String("VERIFICATION_PROVIDER", "fake"))) {
	case "didit":
		return verification.NewDiditProvider(verification.DiditConfig{
			APIKey:        env.String("DIDIT_API_KEY"),
			WebhookSecret: env.String("DIDIT_WEBHOOK_SECRET"),
			WorkflowID:    env.String("DIDIT_WORKFLOW_ID"),
			BaseURL:       env.String("DIDIT_BASE_URL", verification.DefaultDiditBaseURL),
		})
	default:
		return verification.NewFakeProvider(env.String("VERIFICATION_WEBHOOK_SECRET"))
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
