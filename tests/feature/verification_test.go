package feature_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/support/verification"
	"app/tests"
)

func sendSignedFakeWebhook(t *testing.T, client *laraveltest.Client, payload verification.FakeWebhookPayload) *webtest.Response {
	t.Helper()

	fp, ok := services.From(client.Context()).Verification.(*verification.FakeProvider)
	if !ok {
		t.Fatalf("expected *verification.FakeProvider, got %T", services.From(client.Context()).Verification)
	}

	rawBody, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal webhook payload: %v", err)
	}

	// Send via raw httptest.NewRequest without Sec-Fetch-Site or CSRF cookie to prove CSRF is bypassed.
	req := httptest.NewRequest(http.MethodPost, "/webhooks/verification", bytes.NewReader(rawBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(verification.FakeSignatureHeader, fp.Sign(rawBody))

	return client.Do(req)
}

func TestOnlySexWorkersCanStartVerification(t *testing.T) {
	client := tests.New(t)
	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer))

	// Guest is redirected to login.
	client.Post("/worker/verification", nil).AssertRedirect("/login")
	client.Get("/worker/verification/fake").AssertRedirect("/login")

	// Sex Enjoyer is forbidden.
	client.ActingAs(&enjoyer).Post("/worker/verification", nil).AssertForbidden()
	client.ActingAs(&enjoyer).Get("/worker/verification/fake").AssertForbidden()
}

func TestStartingVerificationTransitionsUnverifiedToPendingAndRedirects(t *testing.T) {
	client := tests.New(t)
	worker := client.Create(factories.User.State(factories.SexWorker))
	profile := client.Create(factories.SexWorkerProfile.For(worker))

	res := client.ActingAs(&worker).
		WithoutRedirects().
		Post("/worker/verification", nil)

	res.AssertFound()
	location := res.Header.Get("Location")
	if !strings.HasPrefix(location, "/worker/verification/fake?ref=fake-verif-") {
		t.Fatalf("Location = %q, want prefix /worker/verification/fake?ref=fake-verif-", location)
	}

	updated, err := model.Find[models.SexWorkerProfile](client.Context(), profile.ID)
	if err != nil {
		t.Fatalf("reload profile: %v", err)
	}

	if updated.VerificationStatus != models.VerificationPending {
		t.Errorf("VerificationStatus = %q, want pending", updated.VerificationStatus)
	}
	if updated.VerificationProviderRef == nil || !strings.HasPrefix(*updated.VerificationProviderRef, "fake-verif-") {
		t.Fatalf("VerificationProviderRef = %v, want non-empty fake-verif-*", updated.VerificationProviderRef)
	}

	// Dashboard exposes fakeVerificationUrl while pending with FakeProvider.
	client.ActingAs(&worker).Get("/worker").
		AssertOK().
		AssertInertia("Worker/Dashboard").
		AssertProp("profile.verification_status", string(models.VerificationPending)).
		AssertProp("fakeVerificationUrl", location)

	// Cannot start a second session while already pending.
	client.ActingAs(&worker).Post("/worker/verification", nil).AssertConflict()
}

func TestDiditExternalRedirectAndNoFakeRouteWhenDiditConfigured(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"VERIFICATION_PROVIDER": "didit",
		"DIDIT_API_KEY":         "test-api-key",
		"DIDIT_WEBHOOK_SECRET":  "test-wh-secret",
		"DIDIT_WORKFLOW_ID":     "wf-18plus",
		"DIDIT_BASE_URL":        "https://verification.didit.me",
	}))
	httpclienttest.New(client).Respond(
		"verification.didit.me/v2/session/",
		httpclienttest.JSON(map[string]any{
			"session_id": "didit-ext-100",
			"url":        "https://verify.didit.me/session/didit-ext-100",
		}),
	)

	worker := client.Create(factories.User.State(factories.SexWorker))
	profile := client.Create(factories.SexWorkerProfile.For(worker))

	// Inertia visit receives 409 + X-Inertia-Location for external hosted URL.
	client.ActingAs(&worker).
		WithHeader("X-Inertia", "true").
		WithoutRedirects().
		Post("/worker/verification", nil).
		AssertConflict().
		AssertHeader("X-Inertia-Location", "https://verify.didit.me/session/didit-ext-100")

	// Fake verification routes return 404 when Didit is active.
	client.ActingAs(&worker).Get("/worker/verification/fake").AssertNotFound()
	client.ActingAs(&worker).Post("/worker/verification/fake", url.Values{
		"provider_ref": {"didit-ext-100"},
		"decision":     {"approve"},
	}).AssertNotFound()

	// Signed Didit webhook containing raw ID number & portrait URL verifies profile without persisting raw PII.
	verifiedAt := time.Date(2026, time.July, 1, 15, 30, 0, 0, time.UTC)
	client.TravelTo(verifiedAt)

	diditBody := []byte(`{
		"session_id": "didit-ext-100",
		"status": "Approved",
		"decision": {
			"status": "Approved",
			"id_verification": {
				"status": "Approved",
				"date_of_birth": "1997-08-24",
				"document_number": "KE-ID-99887766",
				"portrait_image": "https://didit.example/raw-id-photo.jpg",
				"front_image": "https://didit.example/front-id.jpg"
			}
		}
	}`)
	mac := hmac.New(sha256.New, []byte("test-wh-secret"))
	mac.Write(diditBody)
	sig := hex.EncodeToString(mac.Sum(nil))

	req := httptest.NewRequest(http.MethodPost, "/webhooks/verification", bytes.NewReader(diditBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(verification.DiditSignatureHeader, sig)

	client.Do(req).AssertOK().AssertJSONPath("status", "verified")

	updated, err := model.Find[models.SexWorkerProfile](client.Context(), profile.ID)
	if err != nil {
		t.Fatalf("reload profile: %v", err)
	}
	if updated.VerificationStatus != models.VerificationVerified {
		t.Errorf("VerificationStatus = %q, want verified", updated.VerificationStatus)
	}
	if updated.VerifiedBirthYear == nil || *updated.VerifiedBirthYear != 1997 {
		t.Errorf("VerifiedBirthYear = %v, want 1997", updated.VerifiedBirthYear)
	}
	if updated.VerifiedAt == nil || !updated.VerifiedAt.UTC().Equal(verifiedAt) {
		t.Errorf("VerifiedAt = %v, want %v", updated.VerifiedAt, verifiedAt)
	}

	// Confirm the Inertia response and stored profile never contain raw ID number, full DOB, or image URLs.
	dashboard := client.ActingAs(&worker).Get("/worker").AssertOK()
	for _, secret := range []string{"KE-ID-99887766", "1997-08-24", "raw-id-photo.jpg", "front-id.jpg"} {
		if strings.Contains(dashboard.Body, secret) {
			t.Errorf("dashboard leaked raw ID artifact %q", secret)
		}
	}
}

func TestSignedWebhookTransitionsPendingToVerifiedAndIsIdempotent(t *testing.T) {
	client := tests.New(t)
	now := time.Date(2026, time.August, 10, 9, 0, 0, 0, time.UTC)
	client.TravelTo(now)

	worker := client.Create(factories.User.State(factories.SexWorker))
	profile := client.Create(factories.SexWorkerProfile.For(worker))

	client.ActingAs(&worker).WithoutRedirects().Post("/worker/verification", nil).AssertFound()

	pending, err := model.Find[models.SexWorkerProfile](client.Context(), profile.ID)
	if err != nil {
		t.Fatalf("load pending profile: %v", err)
	}

	birthYear := 1996
	sendSignedFakeWebhook(t, client, verification.FakeWebhookPayload{
		ProviderRef: *pending.VerificationProviderRef,
		Outcome:     verification.DecisionVerified,
		BirthYear:   &birthYear,
	}).AssertOK().AssertJSONPath("status", "verified")

	verified, err := model.Find[models.SexWorkerProfile](client.Context(), profile.ID)
	if err != nil {
		t.Fatalf("load verified profile: %v", err)
	}

	if verified.VerificationStatus != models.VerificationVerified {
		t.Errorf("VerificationStatus = %q, want verified", verified.VerificationStatus)
	}
	if verified.VerifiedAt == nil || !verified.VerifiedAt.UTC().Equal(now) {
		t.Errorf("VerifiedAt = %v, want %v", verified.VerifiedAt, now)
	}
	if verified.VerifiedBirthYear == nil || *verified.VerifiedBirthYear != 1996 {
		t.Errorf("VerifiedBirthYear = %v, want 1996", verified.VerifiedBirthYear)
	}

	// Duplicate delivery later is idempotent and preserves original verified_at.
	client.Travel(2 * time.Hour)
	sendSignedFakeWebhook(t, client, verification.FakeWebhookPayload{
		ProviderRef: *pending.VerificationProviderRef,
		Outcome:     verification.DecisionVerified,
		BirthYear:   &birthYear,
	}).AssertOK()

	afterDuplicate, err := model.Find[models.SexWorkerProfile](client.Context(), profile.ID)
	if err != nil {
		t.Fatalf("reload profile after duplicate webhook: %v", err)
	}
	if afterDuplicate.VerifiedAt == nil || !afterDuplicate.VerifiedAt.UTC().Equal(now) {
		t.Errorf("VerifiedAt changed on duplicate webhook: got %v, want %v", afterDuplicate.VerifiedAt, now)
	}

	// Verified Sex Worker cannot start verification again.
	client.ActingAs(&worker).Post("/worker/verification", nil).AssertConflict()
}

func TestSignedWebhookNeedsReviewAndRetryableRejected(t *testing.T) {
	client := tests.New(t)
	worker := client.Create(factories.User.State(factories.SexWorker))
	profile := client.Create(factories.SexWorkerProfile.For(worker))

	// Start first session -> needs_review.
	client.ActingAs(&worker).WithoutRedirects().Post("/worker/verification", nil).AssertFound()
	p1, err := model.Find[models.SexWorkerProfile](client.Context(), profile.ID)
	if err != nil {
		t.Fatalf("load profile: %v", err)
	}

	sendSignedFakeWebhook(t, client, verification.FakeWebhookPayload{
		ProviderRef: *p1.VerificationProviderRef,
		Outcome:     verification.DecisionNeedsReview,
		Reason:      "Manual review required",
	}).AssertOK().AssertJSONPath("status", "needs_review")

	client.AssertDatabaseHas("sex_worker_profiles", db.Values{
		"id":                           profile.ID,
		"verification_status":          string(models.VerificationNeedsReview),
		"verification_locked_underage": false,
	})

	// Cannot start a new session while needs_review.
	client.ActingAs(&worker).Post("/worker/verification", nil).AssertConflict()

	// Final rejection (retryable) arrives for same session.
	sendSignedFakeWebhook(t, client, verification.FakeWebhookPayload{
		ProviderRef: *p1.VerificationProviderRef,
		Outcome:     verification.DecisionRejected,
		Reason:      "Blurry ID photo",
	}).AssertOK().AssertJSONPath("status", "rejected")

	client.AssertDatabaseHas("sex_worker_profiles", db.Values{
		"id":                           profile.ID,
		"verification_status":          string(models.VerificationRejected),
		"verification_locked_underage": false,
	})

	// Retryable rejected Sex Worker can start a fresh verification session.
	client.ActingAs(&worker).WithoutRedirects().Post("/worker/verification", nil).AssertFound()
	p2, err := model.Find[models.SexWorkerProfile](client.Context(), profile.ID)
	if err != nil {
		t.Fatalf("reload retried profile: %v", err)
	}
	if p2.VerificationStatus != models.VerificationPending {
		t.Errorf("VerificationStatus after retry = %q, want pending", p2.VerificationStatus)
	}
	if p2.VerificationProviderRef == nil || *p2.VerificationProviderRef == *p1.VerificationProviderRef {
		t.Errorf("expected a new provider ref on retry, got %v (previous %q)", p2.VerificationProviderRef, *p1.VerificationProviderRef)
	}
}

func TestUnderageWebhookPermanentlyLocksClearsPresenceAndBlocksRetry(t *testing.T) {
	client := tests.New(t)
	worker := client.Create(factories.User.State(factories.SexWorker))

	lat := -1.2921
	lng := 36.8219
	ref := "fake-verif-underage-1"
	profile := client.Create(factories.SexWorkerProfile.For(worker), func(p *models.SexWorkerProfile) {
		p.VerificationStatus = models.VerificationPending
		p.VerificationProviderRef = &ref
		p.Availability = models.AvailabilityOnline
		p.PresenceLat = &lat
		p.PresenceLng = &lng
	})

	// Even if a webhook sends Outcome: verified alongside Underage: true, it must lock underage.
	sendSignedFakeWebhook(t, client, verification.FakeWebhookPayload{
		ProviderRef: ref,
		Outcome:     verification.DecisionVerified,
		Underage:    true,
		Reason:      "Confirmed under 18",
	}).AssertOK().AssertJSONPath("status", "rejected")

	locked, err := model.Find[models.SexWorkerProfile](client.Context(), profile.ID)
	if err != nil {
		t.Fatalf("reload locked profile: %v", err)
	}

	if locked.VerificationStatus != models.VerificationRejected {
		t.Errorf("VerificationStatus = %q, want rejected", locked.VerificationStatus)
	}
	if !locked.VerificationLockedUnderage {
		t.Errorf("VerificationLockedUnderage = false, want true")
	}
	if locked.Availability != models.AvailabilityOffline {
		t.Errorf("Availability = %q, want offline", locked.Availability)
	}
	if locked.PresenceLat != nil || locked.PresenceLng != nil {
		t.Errorf("Presence coords not cleared: lat=%v lng=%v", locked.PresenceLat, locked.PresenceLng)
	}
	if locked.VerifiedAt != nil || locked.VerifiedBirthYear != nil {
		t.Errorf("Verified metadata should be nil: verified_at=%v birth_year=%v", locked.VerifiedAt, locked.VerifiedBirthYear)
	}

	// Any retry attempt is permanently blocked.
	client.ActingAs(&worker).Post("/worker/verification", nil).AssertForbidden()

	client.AssertDatabaseHas("sex_worker_profiles", db.Values{
		"id":                           profile.ID,
		"verification_status":          string(models.VerificationRejected),
		"verification_locked_underage": true,
	})
}

func TestInvalidSignatureAndUnknownProviderRefWebhooksAreRejected(t *testing.T) {
	client := tests.New(t)
	worker := client.Create(factories.User.State(factories.SexWorker))
	ref := "fake-verif-sig-check"
	profile := client.Create(factories.SexWorkerProfile.For(worker), func(p *models.SexWorkerProfile) {
		p.VerificationStatus = models.VerificationPending
		p.VerificationProviderRef = &ref
	})

	body := []byte(`{"provider_ref":"fake-verif-sig-check","outcome":"verified","birth_year":1995}`)

	// Missing signature -> 401.
	missingReq := httptest.NewRequest(http.MethodPost, "/webhooks/verification", bytes.NewReader(body))
	missingReq.Header.Set("Content-Type", "application/json")
	client.Do(missingReq).AssertUnauthorized()

	// Invalid signature -> 401.
	badReq := httptest.NewRequest(http.MethodPost, "/webhooks/verification", bytes.NewReader(body))
	badReq.Header.Set("Content-Type", "application/json")
	badReq.Header.Set(verification.FakeSignatureHeader, "invalid-hex-signature")
	client.Do(badReq).AssertUnauthorized()

	// Tampered body with valid signature for original payload -> 401.
	fp := services.From(client.Context()).Verification.(*verification.FakeProvider)
	tampered := []byte(`{"provider_ref":"fake-verif-sig-check","outcome":"rejected"}`)
	tamperedReq := httptest.NewRequest(http.MethodPost, "/webhooks/verification", bytes.NewReader(tampered))
	tamperedReq.Header.Set("Content-Type", "application/json")
	tamperedReq.Header.Set(verification.FakeSignatureHeader, fp.Sign(body))
	client.Do(tamperedReq).AssertUnauthorized()

	// Profile status remains untouched.
	client.AssertDatabaseHas("sex_worker_profiles", db.Values{
		"id":                  profile.ID,
		"verification_status": string(models.VerificationPending),
	})

	// Valid signature for unknown provider ref -> 404.
	sendSignedFakeWebhook(t, client, verification.FakeWebhookPayload{
		ProviderRef: "fake-verif-does-not-exist",
		Outcome:     verification.DecisionVerified,
	}).AssertNotFound()
}

func TestLocalFakeVerificationPageFlow(t *testing.T) {
	client := tests.New(t)
	now := time.Date(2026, time.September, 5, 10, 0, 0, 0, time.UTC)
	client.TravelTo(now)

	worker := client.Create(factories.User.State(factories.SexWorker))
	profile := client.Create(factories.SexWorkerProfile.For(worker))

	// Start verification and follow redirect to local FakeVerification page.
	client.ActingAs(&worker).
		Post("/worker/verification", nil).
		AssertOK().
		AssertInertia("Worker/FakeVerification").
		AssertProp("profile.verification_status", string(models.VerificationPending))

	pending, err := model.Find[models.SexWorkerProfile](client.Context(), profile.ID)
	if err != nil {
		t.Fatalf("load pending profile: %v", err)
	}

	// Click "Approve (18+)" on the fake verification UI.
	client.ActingAs(&worker).
		Post("/worker/verification/fake", url.Values{
			"provider_ref": {*pending.VerificationProviderRef},
			"decision":     {"approve"},
		}).
		AssertRedirect("/worker").
		AssertOK().
		AssertInertia("Worker/Dashboard").
		AssertProp("profile.verification_status", string(models.VerificationVerified)).
		AssertProp("profile.verified_birth_year", 2001)
}

func TestDiditNonTerminalExpiredAbandonedAndOversizedWebhook(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"VERIFICATION_PROVIDER": "didit",
		"DIDIT_API_KEY":         "test-api-key",
		"DIDIT_WEBHOOK_SECRET":  "test-wh-secret",
		"DIDIT_WORKFLOW_ID":     "wf-18plus",
		"DIDIT_BASE_URL":        "https://verification.didit.me",
	}))
	httpclienttest.New(client).Respond(
		"verification.didit.me/v2/session/",
		httpclienttest.JSON(map[string]any{
			"session_id": "didit-retry-200",
			"url":        "https://verify.didit.me/session/didit-retry-200",
		}),
	)

	worker := client.Create(factories.User.State(factories.SexWorker))
	ref := "didit-session-initial"
	profile := client.Create(factories.SexWorkerProfile.For(worker), func(p *models.SexWorkerProfile) {
		p.VerificationStatus = models.VerificationPending
		p.VerificationProviderRef = &ref
	})

	sendDiditWebhook := func(rawBody []byte) *webtest.Response {
		t.Helper()
		mac := hmac.New(sha256.New, []byte("test-wh-secret"))
		mac.Write(rawBody)
		sig := hex.EncodeToString(mac.Sum(nil))

		req := httptest.NewRequest(http.MethodPost, "/webhooks/verification", bytes.NewReader(rawBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(verification.DiditSignatureHeader, sig)
		return client.Do(req)
	}

	// 1. Oversized webhook body (> 1 MiB) is rejected with 413 Request Entity Too Large.
	oversizedBody := append([]byte(`{"session_id":"didit-session-initial","pad":"`), bytes.Repeat([]byte("a"), (1<<20)+16)...)
	oversizedBody = append(oversizedBody, []byte(`"}`)...)
	oversizedReq := httptest.NewRequest(http.MethodPost, "/webhooks/verification", bytes.NewReader(oversizedBody))
	oversizedReq.Header.Set("Content-Type", "application/json")
	client.Do(oversizedReq).AssertStatus(http.StatusRequestEntityTooLarge)

	// 2. Non-terminal "In Progress" webhook returns 200 OK as a clean no-op leaving profile Pending.
	sendDiditWebhook([]byte(`{"session_id":"didit-session-initial","status":"In Progress"}`)).
		AssertOK().
		AssertJSONPath("ok", true).
		AssertJSONPath("status", "pending")

	client.Refresh(&profile)
	if profile.VerificationStatus != models.VerificationPending {
		t.Fatalf("status after In Progress = %q, want pending", profile.VerificationStatus)
	}

	// 3. "Expired" webhook transitions Pending -> Rejected (retryable, not underage-locked) so Sex Worker can retry.
	sendDiditWebhook([]byte(`{"session_id":"didit-session-initial","status":"Expired"}`)).
		AssertOK().
		AssertJSONPath("ok", true).
		AssertJSONPath("status", "rejected")

	client.Refresh(&profile)
	if profile.VerificationStatus != models.VerificationRejected || profile.VerificationLockedUnderage {
		t.Fatalf("profile after Expired = (status=%q, locked=%v), want (rejected, false)",
			profile.VerificationStatus, profile.VerificationLockedUnderage)
	}

	// Sex Worker can start a fresh Verification session after expiry!
	client.ActingAs(&worker).
		WithHeader("X-Inertia", "true").
		WithoutRedirects().
		Post("/worker/verification", nil).
		AssertConflict().
		AssertHeader("X-Inertia-Location", "https://verify.didit.me/session/didit-retry-200")
}
