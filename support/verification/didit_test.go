package verification_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"app/support/verification"
)

func newTestApp(t *testing.T) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{}, laraveltest.Env(map[string]string{
		"APP_ENV":              "testing",
		"BROADCAST_CONNECTION": "discard",
		"CACHE_STORE":          "memory",
		"DATABASE_URL":         "",
		"FEATURE_STORE":        "memory",
		"MAIL_MAILER":          "log",
		"OTEL_SDK_DISABLED":    "true",
		"QUEUE_CONNECTION":     "sync",
		"SESSION_DRIVER":       "memory",
		"SMS_SENDER":           "log",
		"WORKFLOW_STORE":       "memory",
	}))
}

func signDidit(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func TestDiditProviderCreateSession(t *testing.T) {
	client := newTestApp(t)
	httpFake := httpclienttest.New(client).Respond(
		"verification.didit.me/v2/session/",
		httpclienttest.JSON(map[string]any{
			"session_id": "didit-sess-987",
			"url":        "https://verify.didit.me/session/didit-sess-987",
		}),
	)

	provider := verification.NewDiditProvider(verification.DiditConfig{
		APIKey:        "didit-api-secret",
		WebhookSecret: "didit-wh-secret",
		WorkflowID:    "wf-18-plus",
		BaseURL:       "https://verification.didit.me",
	})

	result, err := provider.CreateSession(client.Context(), verification.SessionRequest{
		UserID:      42,
		CallbackURL: "https://mpoko.example/worker",
	})
	if err != nil {
		t.Fatalf("CreateSession returned unexpected error: %v", err)
	}

	if result.ProviderRef != "didit-sess-987" {
		t.Errorf("ProviderRef = %q, want %q", result.ProviderRef, "didit-sess-987")
	}
	if result.HostedURL != "https://verify.didit.me/session/didit-sess-987" {
		t.Errorf("HostedURL = %q, want %q", result.HostedURL, "https://verify.didit.me/session/didit-sess-987")
	}

	httpFake.AssertSentCount(1)
	httpFake.AssertSent(func(req *httpclienttest.Request) bool {
		data := req.Data()
		return req.Method == http.MethodPost &&
			req.URL == "https://verification.didit.me/v2/session/" &&
			req.HasHeader("x-api-key", "didit-api-secret") &&
			data["workflow_id"] == "wf-18-plus" &&
			data["vendor_data"] == "42" &&
			data["callback"] == "https://mpoko.example/worker"
	})
}

func TestDiditProviderCreateSessionRequiresConfiguration(t *testing.T) {
	client := newTestApp(t)
	provider := verification.NewDiditProvider(verification.DiditConfig{})

	_, err := provider.CreateSession(client.Context(), verification.SessionRequest{
		UserID:      1,
		CallbackURL: "https://mpoko.example/worker",
	})
	if !errors.Is(err, verification.ErrProviderNotConfigured) {
		t.Fatalf("got error %v, want ErrProviderNotConfigured", err)
	}
}

func TestDiditProviderParseWebhookStatusesAndAgeCheck(t *testing.T) {
	const secret = "didit-wh-secret"

	provider := verification.NewDiditProvider(verification.DiditConfig{
		APIKey:        "didit-api-secret",
		WebhookSecret: secret,
		WorkflowID:    "wf-18-plus",
	})

	t.Run("approved adult extracts birth year only", func(t *testing.T) {
		client := newTestApp(t)
		client.TravelTo(time.Date(2026, time.June, 15, 12, 0, 0, 0, time.UTC))

		body := []byte(`{
			"session_id": "didit-sess-1",
			"status": "Approved",
			"decision": {
				"status": "Approved",
				"id_verification": {
					"status": "Approved",
					"date_of_birth": "1998-04-12",
					"document_number": "12345678",
					"portrait_image": "https://didit.example/secret-selfie.jpg"
				}
			}
		}`)

		headers := http.Header{}
		headers.Set(verification.DiditSignatureHeader, signDidit(secret, body))

		decision, err := provider.ParseWebhook(client.Context(), body, headers)
		if err != nil {
			t.Fatalf("ParseWebhook error: %v", err)
		}

		if decision.ProviderRef != "didit-sess-1" {
			t.Errorf("ProviderRef = %q, want didit-sess-1", decision.ProviderRef)
		}
		if decision.Status != verification.DecisionVerified {
			t.Errorf("Status = %q, want verified", decision.Status)
		}
		if decision.Underage {
			t.Errorf("Underage = true, want false")
		}
		if decision.VerifiedBirthYear == nil || *decision.VerifiedBirthYear != 1998 {
			t.Errorf("VerifiedBirthYear = %v, want 1998", decision.VerifiedBirthYear)
		}
	})

	t.Run("in review maps to needs_review", func(t *testing.T) {
		client := newTestApp(t)
		body := []byte(`{
			"session_id": "didit-sess-2",
			"status": "In Review",
			"decision": {
				"status": "In Review"
			}
		}`)

		headers := http.Header{}
		headers.Set(verification.DiditSignatureHeader, signDidit(secret, body))

		decision, err := provider.ParseWebhook(client.Context(), body, headers)
		if err != nil {
			t.Fatalf("ParseWebhook error: %v", err)
		}

		if decision.Status != verification.DecisionNeedsReview {
			t.Errorf("Status = %q, want needs_review", decision.Status)
		}
		if decision.Underage {
			t.Errorf("Underage = true, want false")
		}
	})

	t.Run("declined blurry ID maps to retryable rejected", func(t *testing.T) {
		client := newTestApp(t)
		body := []byte(`{
			"session_id": "didit-sess-3",
			"status": "Declined",
			"decision": {
				"status": "Declined",
				"id_verification": {
					"status": "Declined",
					"warnings": [
						{"risk": "BLURRY_DOCUMENT", "short_description": "Document image is blurry"}
					]
				}
			}
		}`)

		headers := http.Header{}
		headers.Set(verification.DiditSignatureHeader, signDidit(secret, body))

		decision, err := provider.ParseWebhook(client.Context(), body, headers)
		if err != nil {
			t.Fatalf("ParseWebhook error: %v", err)
		}

		if decision.Status != verification.DecisionRejected {
			t.Errorf("Status = %q, want rejected", decision.Status)
		}
		if decision.Underage {
			t.Errorf("Underage = true, want false")
		}
		if decision.Reason != "Document image is blurry" {
			t.Errorf("Reason = %q, want %q", decision.Reason, "Document image is blurry")
		}
	})

	t.Run("underage DOB forces rejected and Underage true even if Approved", func(t *testing.T) {
		client := newTestApp(t)
		client.TravelTo(time.Date(2026, time.June, 15, 12, 0, 0, 0, time.UTC))

		// Turns 18 tomorrow (17 years 364 days old).
		body := []byte(`{
			"session_id": "didit-sess-4",
			"status": "Approved",
			"decision": {
				"status": "Approved",
				"id_verification": {
					"status": "Approved",
					"date_of_birth": "2008-06-16"
				}
			}
		}`)

		headers := http.Header{}
		headers.Set(verification.DiditSignatureHeader, signDidit(secret, body))

		decision, err := provider.ParseWebhook(client.Context(), body, headers)
		if err != nil {
			t.Fatalf("ParseWebhook error: %v", err)
		}

		if decision.Status != verification.DecisionRejected {
			t.Errorf("Status = %q, want rejected", decision.Status)
		}
		if !decision.Underage {
			t.Errorf("Underage = false, want true")
		}
		if decision.VerifiedBirthYear != nil {
			t.Errorf("VerifiedBirthYear = %v, want nil", *decision.VerifiedBirthYear)
		}
	})

	t.Run("underage decline warning sets Underage true", func(t *testing.T) {
		client := newTestApp(t)
		body := []byte(`{
			"session_id": "didit-sess-5",
			"status": "Declined",
			"decision": {
				"status": "Declined",
				"id_verification": {
					"status": "Declined",
					"warnings": [
						{"risk": "MINIMUM_AGE_NOT_MET", "short_description": "Applicant is underage"}
					]
				}
			}
		}`)

		headers := http.Header{}
		headers.Set(verification.DiditSignatureHeader, signDidit(secret, body))

		decision, err := provider.ParseWebhook(client.Context(), body, headers)
		if err != nil {
			t.Fatalf("ParseWebhook error: %v", err)
		}

		if decision.Status != verification.DecisionRejected {
			t.Errorf("Status = %q, want rejected", decision.Status)
		}
		if !decision.Underage {
			t.Errorf("Underage = false, want true")
		}
	})

	t.Run("expired and abandoned map to retryable rejected with session_expired reason", func(t *testing.T) {
		client := newTestApp(t)
		for _, rawStatus := range []string{"Expired", "Abandoned"} {
			body := []byte(`{"session_id":"didit-sess-exp","status":"` + rawStatus + `"}`)
			headers := http.Header{}
			headers.Set(verification.DiditSignatureHeader, signDidit(secret, body))

			decision, err := provider.ParseWebhook(client.Context(), body, headers)
			if err != nil {
				t.Fatalf("ParseWebhook(%q) error: %v", rawStatus, err)
			}
			if decision.Status != verification.DecisionRejected {
				t.Errorf("ParseWebhook(%q) Status = %q, want rejected", rawStatus, decision.Status)
			}
			if decision.Underage {
				t.Errorf("ParseWebhook(%q) Underage = true, want false", rawStatus)
			}
			if decision.Reason != "session_expired" {
				t.Errorf("ParseWebhook(%q) Reason = %q, want session_expired", rawStatus, decision.Reason)
			}
		}
	})

	t.Run("not started and in progress map to non-terminal pending", func(t *testing.T) {
		client := newTestApp(t)
		for _, rawStatus := range []string{"Not Started", "In Progress"} {
			body := []byte(`{"session_id":"didit-sess-prog","status":"` + rawStatus + `"}`)
			headers := http.Header{}
			headers.Set(verification.DiditSignatureHeader, signDidit(secret, body))

			decision, err := provider.ParseWebhook(client.Context(), body, headers)
			if err != nil {
				t.Fatalf("ParseWebhook(%q) error: %v", rawStatus, err)
			}
			if decision.Status != verification.DecisionPending {
				t.Errorf("ParseWebhook(%q) Status = %q, want pending", rawStatus, decision.Status)
			}
			if decision.Underage {
				t.Errorf("ParseWebhook(%q) Underage = true, want false", rawStatus)
			}
		}
	})
}

func TestDiditProviderRejectsInvalidAndMissingSignatures(t *testing.T) {
	const secret = "didit-wh-secret"

	provider := verification.NewDiditProvider(verification.DiditConfig{
		APIKey:        "didit-api-secret",
		WebhookSecret: secret,
		WorkflowID:    "wf-18-plus",
	})

	client := newTestApp(t)
	body := []byte(`{"session_id":"didit-sess-1","status":"Approved"}`)

	t.Run("missing signature", func(t *testing.T) {
		_, err := provider.ParseWebhook(client.Context(), body, http.Header{})
		if !errors.Is(err, verification.ErrInvalidSignature) {
			t.Fatalf("got error %v, want ErrInvalidSignature", err)
		}
	})

	t.Run("invalid signature", func(t *testing.T) {
		headers := http.Header{}
		headers.Set(verification.DiditSignatureHeader, "deadbeef")

		_, err := provider.ParseWebhook(client.Context(), body, headers)
		if !errors.Is(err, verification.ErrInvalidSignature) {
			t.Fatalf("got error %v, want ErrInvalidSignature", err)
		}
	})

	t.Run("tampered body", func(t *testing.T) {
		headers := http.Header{}
		headers.Set(verification.DiditSignatureHeader, signDidit(secret, body))
		tampered := []byte(`{"session_id":"didit-sess-999","status":"Approved"}`)

		_, err := provider.ParseWebhook(client.Context(), tampered, headers)
		if !errors.Is(err, verification.ErrInvalidSignature) {
			t.Fatalf("got error %v, want ErrInvalidSignature", err)
		}
	})
}
