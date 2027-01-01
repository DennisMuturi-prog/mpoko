package verification

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"
)

type DecisionStatus string

const (
	DecisionPending     DecisionStatus = "pending"
	DecisionVerified    DecisionStatus = "verified"
	DecisionNeedsReview DecisionStatus = "needs_review"
	DecisionRejected    DecisionStatus = "rejected"
)

var (
	ErrInvalidSignature      = errors.New("verification: invalid webhook signature")
	ErrInvalidPayload        = errors.New("verification: invalid webhook payload")
	ErrProviderNotConfigured = errors.New("verification: provider is not configured")
)

type SessionRequest struct {
	UserID      int64
	CallbackURL string
}

type SessionResult struct {
	ProviderRef string
	HostedURL   string
}

type WebhookDecision struct {
	ProviderRef       string
	Status            DecisionStatus
	VerifiedBirthYear *int
	Underage          bool
	Reason            string
}

type Provider interface {
	CreateSession(ctx context.Context, req SessionRequest) (SessionResult, error)
	ParseWebhook(ctx context.Context, rawBody []byte, headers http.Header) (WebhookDecision, error)
}

func computeHMACSHA256(secret string, body []byte) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return mac.Sum(nil)
}

func signHMACSHA256(secret string, body []byte) string {
	return hex.EncodeToString(computeHMACSHA256(secret, body))
}

func verifyHMACSHA256(secret string, body []byte, signature string) bool {
	if secret == "" {
		return false
	}

	cleaned := strings.TrimSpace(signature)
	cleaned = strings.TrimPrefix(cleaned, "sha256=")
	if cleaned == "" {
		return false
	}

	provided, err := hex.DecodeString(cleaned)
	if err != nil {
		return false
	}

	expected := computeHMACSHA256(secret, body)
	return hmac.Equal(provided, expected)
}

func ageAt(dob, now time.Time) int {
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
