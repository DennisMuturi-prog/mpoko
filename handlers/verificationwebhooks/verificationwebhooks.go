package verificationwebhooks

import (
	"errors"
	"io"
	"net/http"

	"go.laravel.com/web"

	"app/actions"
	"app/services"
	"app/support/verification"
)

const maxWebhookBodyBytes = 1 << 20

func Store(r *web.Request) *web.Response {
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBodyBytes+1))
	if err != nil {
		return web.Fail(err)
	}
	if len(rawBody) > maxWebhookBodyBytes {
		return web.JSON(map[string]string{"error": "payload too large"}).WithStatus(http.StatusRequestEntityTooLarge)
	}

	decision, err := services.From(r).Verification.ParseWebhook(r, rawBody, r.Header)
	if err != nil {
		switch {
		case errors.Is(err, verification.ErrInvalidSignature):
			return web.JSON(map[string]string{"error": "invalid signature"}).WithStatus(http.StatusUnauthorized)
		case errors.Is(err, verification.ErrInvalidPayload):
			return web.JSON(map[string]string{"error": "invalid payload"}).WithStatus(http.StatusBadRequest)
		default:
			return web.Fail(err)
		}
	}

	if err := actions.ApplyVerificationWebhook(r, decision); err != nil {
		if errors.Is(err, actions.ErrVerificationProfileNotFound) {
			return web.JSON(map[string]string{"error": "verification session not found"}).WithStatus(http.StatusNotFound)
		}

		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"ok":     true,
		"status": decision.Status,
	})
}
