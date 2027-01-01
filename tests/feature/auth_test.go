package feature_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestGuestAuthPagesRender(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(time.Date(2026, time.June, 15, 12, 0, 0, 0, time.UTC))

	client.Get("/register").
		AssertOK().
		AssertInertia("Auth/Register").
		AssertProp("auth.user", nil).
		AssertProp("today", "2026-06-15").
		AssertProp("max_date_of_birth", "2008-06-15")
	client.Get("/login").AssertOK().AssertInertia("Auth/Login").AssertProp("auth.user", nil)
}

func TestSexWorkerCanRegisterAndGetsUnverifiedOfflineProfile(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(time.Date(2026, time.June, 15, 12, 0, 0, 0, time.UTC))

	response := client.Post("/register", url.Values{
		"email":                 {"Zuri@Example.com"},
		"password":              {"secret123"},
		"password_confirmation": {"secret123"},
		"role":                  {string(models.RoleSexWorker)},
		"display_name":          {"Zuri"},
		"date_of_birth":         {"2000-03-10"},
	})

	response.AssertRedirect("/worker").
		AssertOK().
		AssertInertia("Worker/Dashboard").
		AssertProp("auth.user.display_name", "Zuri").
		AssertProp("auth.user.role", string(models.RoleSexWorker)).
		AssertProp("auth.user.is_admin", false).
		AssertProp("auth.user.age", 26).
		AssertProp("profile.verification_status", string(models.VerificationUnverified)).
		AssertProp("profile.availability", string(models.AvailabilityOffline))

	user, err := model.Query[models.User]().WhereEq("email", "zuri@example.com").First(client.Context())
	if err != nil {
		t.Fatalf("expected registered user to exist: %v", err)
	}

	response.AssertAuthenticatedAs(&user)

	client.AssertDatabaseHas("users", db.Values{
		"id":           user.ID,
		"name":         "Zuri",
		"display_name": "Zuri",
		"email":        "zuri@example.com",
		"role":         string(models.RoleSexWorker),
		"is_admin":     false,
	})

	client.AssertDatabaseHas("sex_worker_profiles", db.Values{
		"user_id":                      user.ID,
		"verification_status":          string(models.VerificationUnverified),
		"availability":                 string(models.AvailabilityOffline),
		"verification_locked_underage": false,
	})
}

func TestSexEnjoyerCanRegisterWithoutWorkerProfile(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(time.Date(2026, time.June, 15, 12, 0, 0, 0, time.UTC))

	response := client.Post("/register", url.Values{
		"email":                 {"kofi@example.com"},
		"password":              {"secret123"},
		"password_confirmation": {"secret123"},
		"role":                  {string(models.RoleSexEnjoyer)},
		"display_name":          {"Kofi"},
		"date_of_birth":         {"1995-08-20"},
	})

	response.AssertRedirect("/scan").
		AssertOK().
		AssertInertia("Enjoyer/Scan").
		AssertProp("auth.user.display_name", "Kofi").
		AssertProp("auth.user.role", string(models.RoleSexEnjoyer)).
		AssertProp("auth.user.age", 30)

	user, err := model.Query[models.User]().WhereEq("email", "kofi@example.com").First(client.Context())
	if err != nil {
		t.Fatalf("expected registered user to exist: %v", err)
	}

	response.AssertAuthenticatedAs(&user)
	client.AssertDatabaseEmpty("sex_worker_profiles")
}

func TestRegistrationRejectsUnderageAndAcceptsExact18thBirthday(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(time.Date(2026, time.June, 15, 12, 0, 0, 0, time.UTC))

	// 17 years and 364 days old (turns 18 tomorrow).
	client.From("/register").Post("/register", url.Values{
		"email":                 {"underage@example.com"},
		"password":              {"secret123"},
		"password_confirmation": {"secret123"},
		"role":                  {string(models.RoleSexEnjoyer)},
		"display_name":          {"TooYoung"},
		"date_of_birth":         {"2008-06-16"},
	}).AssertRedirectBackWithErrors("date_of_birth").
		AssertInvalidMessage("date_of_birth", "18 years old").
		AssertGuest()

	client.AssertDatabaseMissing("users", db.Values{"email": "underage@example.com"})

	// Exact 18th birthday today.
	client.Post("/register", url.Values{
		"email":                 {"just18@example.com"},
		"password":              {"secret123"},
		"password_confirmation": {"secret123"},
		"role":                  {string(models.RoleSexEnjoyer)},
		"display_name":          {"JustAdult"},
		"date_of_birth":         {"2008-06-15"},
	}).AssertRedirect("/scan").
		AssertOK().
		AssertProp("auth.user.age", 18)

	client.AssertDatabaseHas("users", db.Values{"email": "just18@example.com"})
}

func TestRegistrationRejectsFutureDateOfBirth(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(time.Date(2026, time.June, 15, 12, 0, 0, 0, time.UTC))

	client.From("/register").Post("/register", url.Values{
		"email":                 {"future@example.com"},
		"password":              {"secret123"},
		"password_confirmation": {"secret123"},
		"role":                  {string(models.RoleSexEnjoyer)},
		"display_name":          {"FutureUser"},
		"date_of_birth":         {"2026-06-16"},
	}).AssertRedirectBackWithErrors("date_of_birth").
		AssertInvalidMessage("date_of_birth", "cannot be in the future").
		AssertGuest()

	client.AssertDatabaseMissing("users", db.Values{"email": "future@example.com"})
}

func TestRegistrationRejectsInvalidRoles(t *testing.T) {
	for _, invalidRole := range []string{"admin", "escort", ""} {
		t.Run("role_"+invalidRole, func(t *testing.T) {
			client := tests.New(t)

			client.From("/register").Post("/register", url.Values{
				"email":                 {"rolecheck@example.com"},
				"password":              {"secret123"},
				"password_confirmation": {"secret123"},
				"role":                  {invalidRole},
				"display_name":          {"Nia"},
				"date_of_birth":         {"1998-04-01"},
			}).AssertRedirectBackWithErrors("role").AssertGuest()

			client.AssertDatabaseMissing("users", db.Values{"email": "rolecheck@example.com"})
		})
	}
}

func TestRegistrationRejectsDuplicateEmail(t *testing.T) {
	client := tests.New(t)
	client.Create(factories.User, func(u *models.User) {
		u.Email = "taken@example.com"
	})

	client.From("/register").Post("/register", url.Values{
		"email":                 {"Taken@Example.com"},
		"password":              {"secret123"},
		"password_confirmation": {"secret123"},
		"role":                  {string(models.RoleSexEnjoyer)},
		"display_name":          {"AnotherUser"},
		"date_of_birth":         {"1996-05-12"},
	}).AssertRedirectBackWithErrors("email").AssertGuest()

	client.AssertDatabaseCount("users", 1)
}

func TestSharedInertiaPropsNeverLeakPrivateIdentityFields(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(time.Date(2026, time.June, 15, 12, 0, 0, 0, time.UTC))

	dob := time.Date(1999, time.November, 23, 0, 0, 0, 0, time.UTC)
	worker := client.Create(factories.User.State(factories.SexWorker), func(u *models.User) {
		u.Name = "Secret Legal Name"
		u.DisplayName = "Amani"
		u.Email = "private.amani@example.com"
		u.DateOfBirth = &dob
	})
	lat := -1.2921
	lng := 36.8219
	ref := "veriff-session-secret-123"
	client.Create(factories.SexWorkerProfile.For(worker), func(p *models.SexWorkerProfile) {
		p.PresenceLat = &lat
		p.PresenceLng = &lng
		p.VerificationProviderRef = &ref
	})

	res := client.ActingAs(&worker).Get("/worker").
		AssertOK().
		AssertInertia("Worker/Dashboard").
		AssertProp("auth.user.id", worker.ID).
		AssertProp("auth.user.display_name", "Amani").
		AssertProp("auth.user.role", string(models.RoleSexWorker)).
		AssertProp("auth.user.is_admin", false).
		AssertProp("auth.user.age", 26).
		AssertPropMissing("auth.user.email").
		AssertPropMissing("auth.user.name").
		AssertPropMissing("auth.user.date_of_birth").
		AssertPropMissing("auth.user.password").
		AssertPropMissing("auth.user.remember_token").
		AssertPropMissing("profile.presence_lat").
		AssertPropMissing("profile.presence_lng").
		AssertPropMissing("profile.verification_provider_ref")

	for _, secret := range []string{
		"private.amani@example.com",
		"Secret Legal Name",
		"1999-11-23",
		"veriff-session-secret-123",
	} {
		if strings.Contains(res.Body, secret) {
			t.Errorf("response body leaked private value %q", secret)
		}
	}
}

func TestLoginSessionPersistenceAndLogout(t *testing.T) {
	client := tests.New(t)
	worker := client.Create(factories.User.State(factories.SexWorker), func(u *models.User) {
		u.Email = "worker@example.com"
		u.DisplayName = "Asha"
	})
	client.Create(factories.SexWorkerProfile.For(worker))

	// Wrong password fails and stays guest.
	client.From("/login").Post("/login", url.Values{
		"email":    {"worker@example.com"},
		"password": {"wrong-password"},
	}).AssertRedirectBackWithErrors("email").AssertGuest()

	// Valid login redirects Sex Worker to /worker and persists session.
	client.Post("/login", url.Values{
		"email":    {"Worker@Example.com"},
		"password": {"password"},
	}).AssertRedirect("/worker").
		AssertOK().
		AssertInertia("Worker/Dashboard").
		AssertAuthenticatedAs(&worker)

	// Session persists across subsequent requests.
	client.Get("/worker").AssertOK().AssertInertia("Worker/Dashboard")

	// Logged-in user visiting guest-only pages redirects to their home.
	client.Get("/login").AssertRedirect("/worker")
	client.Get("/register").AssertRedirect("/worker")

	// Logout clears session and blocks subsequent protected requests.
	client.Post("/logout", nil).
		AssertRedirect("/login").
		AssertOK().
		AssertInertia("Auth/Login").
		AssertProp("flash.status", "You have been signed out.").
		AssertGuest()

	client.Get("/worker").AssertRedirect("/login")
}

func TestSexEnjoyerLoginRedirectsToScan(t *testing.T) {
	client := tests.New(t)
	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.Email = "enjoyer@example.com"
		u.DisplayName = "Jabari"
	})

	client.Post("/login", url.Values{
		"email":    {"enjoyer@example.com"},
		"password": {"password"},
	}).AssertRedirect("/scan").
		AssertOK().
		AssertInertia("Enjoyer/Scan").
		AssertAuthenticatedAs(&enjoyer)

	client.Get("/login").AssertRedirect("/scan")
}

func TestCrossRoleAndGuestAccessControl(t *testing.T) {
	client := tests.New(t)
	worker := client.Create(factories.User.State(factories.SexWorker))
	client.Create(factories.SexWorkerProfile.For(worker))
	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer))

	// Guests are redirected to /login.
	client.Get("/worker").AssertRedirect("/login")
	client.Get("/scan").AssertRedirect("/login")
	client.Post("/logout", nil).AssertRedirect("/login")

	// Cross-role requests return 403 Forbidden.
	client.ActingAs(&enjoyer).Get("/worker").AssertForbidden()
	client.ActingAs(&worker).Get("/scan").AssertForbidden()

	// Matching roles succeed.
	client.ActingAs(&worker).Get("/worker").AssertOK().AssertInertia("Worker/Dashboard")
	client.ActingAs(&enjoyer).Get("/scan").AssertOK().AssertInertia("Enjoyer/Scan")
}

func TestSuspendedUserCannotLoginAndActiveSessionIsImmediatelyLockedOut(t *testing.T) {
	client := tests.New(t)

	// Suspended user cannot log in.
	suspended := client.Create(factories.User.State(factories.SexEnjoyer, factories.Suspended), func(u *models.User) {
		u.Email = "blocked@example.com"
	})

	client.From("/login").Post("/login", url.Values{
		"email":    {suspended.Email},
		"password": {"password"},
	}).AssertRedirectBackWithErrors("email").
		AssertInvalidMessage("email", "suspended").
		AssertGuest()

	// Active session user gets suspended and is immediately logged out on next request.
	browser := client.NewBrowser()
	active := client.Create(factories.User.State(factories.SexWorker), func(u *models.User) {
		u.Email = "active.worker@example.com"
	})
	client.Create(factories.SexWorkerProfile.For(active))

	browser.Post("/login", url.Values{
		"email":    {active.Email},
		"password": {"password"},
	}).AssertRedirect("/worker").AssertOK().AssertAuthenticatedAs(&active)

	now := date.Now(client.Context())
	if err := model.Update(client.Context(), &active, db.Values{"suspended_at": &now}); err != nil {
		t.Fatalf("failed to suspend user: %v", err)
	}

	browser.Get("/worker").
		AssertRedirect("/login").
		AssertOK().
		AssertInertia("Auth/Login").
		AssertProp("flash.error", "This account has been suspended.").
		AssertProp("auth.user", nil).
		AssertGuest()

	// Confirm session remains invalidated on subsequent request.
	browser.Get("/worker").AssertRedirect("/login").AssertGuest()
}
