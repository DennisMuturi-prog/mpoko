package services

import (
	"context"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/support/verification"
)

type Services struct {
	Verification verification.Provider
}

func New(env *config.Env, app *laravel.App) Services {
	return Services{
		Verification: buildVerificationProvider(env),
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
