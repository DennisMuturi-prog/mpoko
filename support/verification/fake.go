package verification

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"

	"go.laravel.com/date"
)

const (
	DefaultFakeWebhookSecret = "fake-webhook-secret"
	FakeSignatureHeader      = "X-Verification-Signature"
)

type FakeWebhookPayload struct {
	ProviderRef string         `json:"provider_ref"`
	Outcome     DecisionStatus `json:"outcome"`
	BirthYear   *int           `json:"birth_year,omitempty"`
	Underage    bool           `json:"underage,omitempty"`
	Reason      string         `json:"reason,omitempty"`
}

type FakeProvider struct {
	secret string
	seq    atomic.Int64
}

func NewFakeProvider(secret string) *FakeProvider {
	return &FakeProvider{
		secret: cmp.Or(strings.TrimSpace(secret), DefaultFakeWebhookSecret),
	}
}

func (p *FakeProvider) CreateSession(_ context.Context, req SessionRequest) (SessionResult, error) {
	seq := p.seq.Add(1)
	ref := fmt.Sprintf("fake-verif-%d-%d", req.UserID, seq)

	return SessionResult{
		ProviderRef: ref,
		HostedURL:   "/worker/verification/fake?ref=" + url.QueryEscape(ref),
	}, nil
}

func (p *FakeProvider) Sign(body []byte) string {
	return signHMACSHA256(p.secret, body)
}

func (p *FakeProvider) ParseWebhook(ctx context.Context, rawBody []byte, headers http.Header) (WebhookDecision, error) {
	if !verifyHMACSHA256(p.secret, rawBody, headers.Get(FakeSignatureHeader)) {
		return WebhookDecision{}, ErrInvalidSignature
	}

	var payload FakeWebhookPayload
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return WebhookDecision{}, fmt.Errorf("%w: %w", ErrInvalidPayload, err)
	}

	ref := strings.TrimSpace(payload.ProviderRef)
	if ref == "" {
		return WebhookDecision{}, fmt.Errorf("%w: missing provider_ref", ErrInvalidPayload)
	}

	switch payload.Outcome {
	case DecisionVerified, DecisionNeedsReview, DecisionRejected:
	default:
		return WebhookDecision{}, fmt.Errorf("%w: unsupported outcome %q", ErrInvalidPayload, payload.Outcome)
	}

	decision := WebhookDecision{
		ProviderRef: ref,
		Status:      payload.Outcome,
		Underage:    payload.Underage,
		Reason:      strings.TrimSpace(payload.Reason),
	}

	if payload.BirthYear != nil {
		if date.Now(ctx).UTC().Year()-*payload.BirthYear < 18 {
			decision.Underage = true
		} else if !decision.Underage {
			year := *payload.BirthYear
			decision.VerifiedBirthYear = &year
		}
	}

	if decision.Underage {
		decision.Status = DecisionRejected
		decision.VerifiedBirthYear = nil
	}

	return decision, nil
}
