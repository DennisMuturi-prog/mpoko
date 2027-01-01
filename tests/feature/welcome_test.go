package feature_test

import (
	"testing"

	laravel "go.laravel.com"

	"app/database/factories"
	"app/tests"
)

func TestTheWelcomePageRenders(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertOK().AssertInertia("Welcome").AssertProp("laravelVersion", laravel.Version)
}

func TestAuthenticatedSexEnjoyerVisitingWelcomeRedirectsToScan(t *testing.T) {
	client := tests.New(t)
	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer))

	client.ActingAs(&enjoyer).
		Get("/").
		AssertRedirect("/scan").
		AssertOK().
		AssertInertia("Enjoyer/Scan")
}

func TestAuthenticatedSexWorkerVisitingWelcomeRedirectsToWorkerDashboard(t *testing.T) {
	client := tests.New(t)
	worker := client.Create(factories.User.State(factories.SexWorker))
	client.Create(factories.SexWorkerProfile.For(worker))

	client.ActingAs(&worker).
		Get("/").
		AssertRedirect("/worker").
		AssertOK().
		AssertInertia("Worker/Dashboard")
}
