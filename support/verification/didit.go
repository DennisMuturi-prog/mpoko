package verification

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/httpclient"
)

const (
	DefaultDiditBaseURL  = "https://verification.didit.me"
	DiditSignatureHeader = "X-Signature"
)

type DiditConfig struct {
	APIKey        string
	WebhookSecret string
	WorkflowID    string
	BaseURL       string
}

type DiditProvider struct {
	apiKey        string
	webhookSecret string
	workflowID    string
	baseURL       string
	client        *httpclient.Client
}

func NewDiditProvider(cfg DiditConfig) *DiditProvider {
	baseURL := strings.TrimRight(cmp.Or(strings.TrimSpace(cfg.BaseURL), DefaultDiditBaseURL), "/")

	return &DiditProvider{
		apiKey:        strings.TrimSpace(cfg.APIKey),
		webhookSecret: strings.TrimSpace(cfg.WebhookSecret),
		workflowID:    strings.TrimSpace(cfg.WorkflowID),
		baseURL:       baseURL,
		client: httpclient.BaseURL(baseURL).
			AcceptJSON().
			EnsureSuccessful(),
	}
}

type diditCreateSessionBody struct {
	WorkflowID string `json:"workflow_id"`
	VendorData string `json:"vendor_data"`
	Callback   string `json:"callback"`
}

type diditCreateSessionResponse struct {
	SessionID string `json:"session_id"`
	URL       string `json:"url"`
}

func (p *DiditProvider) CreateSession(ctx context.Context, req SessionRequest) (SessionResult, error) {
	if p.apiKey == "" || p.workflowID == "" {
		return SessionResult{}, fmt.Errorf("%w: DIDIT_API_KEY and DIDIT_WORKFLOW_ID are required", ErrProviderNotConfigured)
	}

	body := diditCreateSessionBody{
		WorkflowID: p.workflowID,
		VendorData: strconv.FormatInt(req.UserID, 10),
		Callback:   req.CallbackURL,
	}

	res, err := p.client.
		Header("x-api-key", p.apiKey).
		JSON(body).
		PostJSON[diditCreateSessionResponse](ctx, "/v2/session/")
	if err != nil {
		return SessionResult{}, fmt.Errorf("didit create session: %w", err)
	}

	if strings.TrimSpace(res.SessionID) == "" || strings.TrimSpace(res.URL) == "" {
		return SessionResult{}, fmt.Errorf("%w: didit response missing session_id or url", ErrInvalidPayload)
	}

	return SessionResult{
		ProviderRef: res.SessionID,
		HostedURL:   res.URL,
	}, nil
}

type diditWebhookPayload struct {
	SessionID     string `json:"session_id"`
	Status        string `json:"status"`
	Reason        string `json:"reason"`
	DeclineReason string `json:"decline_reason"`
	Decision      *struct {
		Status         string `json:"status"`
		IDVerification *struct {
			Status      string `json:"status"`
			DateOfBirth string `json:"date_of_birth"`
			Warnings    []struct {
				Risk             string `json:"risk"`
				ShortDescription string `json:"short_description"`
				LongDescription  string `json:"long_description"`
			} `json:"warnings"`
		} `json:"id_verification"`
	} `json:"decision"`
}

func (p *DiditProvider) ParseWebhook(ctx context.Context, rawBody []byte, headers http.Header) (WebhookDecision, error) {
	if p.webhookSecret == "" {
		return WebhookDecision{}, fmt.Errorf("%w: DIDIT_WEBHOOK_SECRET is required", ErrProviderNotConfigured)
	}

	if !verifyHMACSHA256(p.webhookSecret, rawBody, headers.Get(DiditSignatureHeader)) {
		return WebhookDecision{}, ErrInvalidSignature
	}

	var payload diditWebhookPayload
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return WebhookDecision{}, fmt.Errorf("%w: %w", ErrInvalidPayload, err)
	}

	ref := strings.TrimSpace(payload.SessionID)
	if ref == "" {
		return WebhookDecision{}, fmt.Errorf("%w: missing session_id", ErrInvalidPayload)
	}

	rawStatus := strings.TrimSpace(payload.Status)
	if rawStatus == "" && payload.Decision != nil {
		rawStatus = strings.TrimSpace(payload.Decision.Status)
	}

	status, defaultReason, ok := mapDiditStatus(rawStatus)
	if !ok {
		return WebhookDecision{}, fmt.Errorf("%w: unsupported status %q", ErrInvalidPayload, rawStatus)
	}

	decision := WebhookDecision{
		ProviderRef: ref,
		Status:      status,
		Reason:      cmp.Or(strings.TrimSpace(payload.DeclineReason), strings.TrimSpace(payload.Reason), defaultReason),
	}

	if status == DecisionPending {
		return decision, nil
	}

	if isUnderageReason(decision.Reason) {
		decision.Underage = true
	}

	if payload.Decision != nil && payload.Decision.IDVerification != nil {
		idv := payload.Decision.IDVerification

		for _, w := range idv.Warnings {
			summary := cmp.Or(strings.TrimSpace(w.ShortDescription), strings.TrimSpace(w.Risk), strings.TrimSpace(w.LongDescription))
			if decision.Reason == "" && summary != "" {
				decision.Reason = summary
			}
			if isUnderageReason(w.Risk) || isUnderageReason(w.ShortDescription) || isUnderageReason(w.LongDescription) {
				decision.Underage = true
			}
		}

		// Extract only the adult birth year and age check — never retain full DOB, ID numbers, or images.
		if dobText := strings.TrimSpace(idv.DateOfBirth); dobText != "" {
			dob, err := time.Parse(time.DateOnly, dobText)
			if err != nil {
				return WebhookDecision{}, fmt.Errorf("%w: invalid date_of_birth", ErrInvalidPayload)
			}

			if ageAt(dob, date.Now(ctx)) < 18 {
				decision.Underage = true
				decision.VerifiedBirthYear = nil
			} else if !decision.Underage {
				birthYear := dob.Year()
				decision.VerifiedBirthYear = &birthYear
			}
		}
	}

	if decision.Underage {
		decision.Status = DecisionRejected
		decision.VerifiedBirthYear = nil
	}

	return decision, nil
}

func mapDiditStatus(raw string) (DecisionStatus, string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "not started", "in progress":
		return DecisionPending, "", true
	case "approved":
		return DecisionVerified, "", true
	case "in review":
		return DecisionNeedsReview, "", true
	case "declined":
		return DecisionRejected, "", true
	case "expired", "abandoned":
		return DecisionRejected, "session_expired", true
	default:
		return "", "", false
	}
}

func isUnderageReason(text string) bool {
	lower := strings.ToLower(text)
	if lower == "" {
		return false
	}

	for _, keyword := range []string{"underage", "under 18", "under_18", "below 18", "minimum_age", "age_below", "minor"} {
		if strings.Contains(lower, keyword) {
			return true
		}
	}

	return false
}
