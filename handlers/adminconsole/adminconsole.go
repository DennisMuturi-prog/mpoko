package adminconsole

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

type AdminReportItem struct {
	ID                    int64               `json:"id"`
	ReporterID            int64               `json:"reporter_id"`
	ReporterDisplayName   string              `json:"reporter_display_name"`
	ReporterRole          models.UserRole     `json:"reporter_role"`
	ReportedID            int64               `json:"reported_id"`
	ReportedDisplayName   string              `json:"reported_display_name"`
	ReportedRole          models.UserRole     `json:"reported_role"`
	ReportedSuspendedAt   *time.Time          `json:"reported_suspended_at"`
	ConversationID        *int64              `json:"conversation_id"`
	LinkUpID              *int64              `json:"link_up_id"`
	Reason                models.ReportReason `json:"reason"`
	Details               string              `json:"details"`
	Status                models.ReportStatus `json:"status"`
	ReviewedByID          *int64              `json:"reviewed_by_id"`
	ReviewedByDisplayName *string             `json:"reviewed_by_display_name"`
	ReviewedAt            *time.Time          `json:"reviewed_at"`
	ResolutionNote        string              `json:"resolution_note"`
	CreatedAt             time.Time           `json:"created_at"`
}

type AdminPendingVerificationItem struct {
	ProfileID               int64     `json:"profile_id"`
	UserID                  int64     `json:"user_id"`
	DisplayName             string    `json:"display_name"`
	Age                     int       `json:"age"`
	VerificationProviderRef *string   `json:"verification_provider_ref"`
	CreatedAt               time.Time `json:"created_at"`
	UpdatedAt               time.Time `json:"updated_at"`
}

type AdminVerificationReviewItem struct {
	ID                  int64                     `json:"id"`
	SexWorkerProfileID  int64                     `json:"sex_worker_profile_id"`
	WorkerUserID        int64                     `json:"worker_user_id"`
	WorkerDisplayName   string                    `json:"worker_display_name"`
	ReviewerID          int64                     `json:"reviewer_id"`
	ReviewerDisplayName string                    `json:"reviewer_display_name"`
	Decision            models.VerificationStatus `json:"decision"`
	Note                string                    `json:"note"`
	CreatedAt           time.Time                 `json:"created_at"`
}

type AdminSuspendedUserItem struct {
	ID          int64           `json:"id"`
	DisplayName string          `json:"display_name"`
	Role        models.UserRole `json:"role"`
	SuspendedAt time.Time       `json:"suspended_at"`
}

type reportRow struct {
	ID                    int64               `db:"id"`
	ReporterID            int64               `db:"reporter_id"`
	ReporterDisplayName   string              `db:"reporter_display_name"`
	ReporterRole          models.UserRole     `db:"reporter_role"`
	ReportedID            int64               `db:"reported_id"`
	ReportedDisplayName   string              `db:"reported_display_name"`
	ReportedRole          models.UserRole     `db:"reported_role"`
	ReportedSuspendedAt   *time.Time          `db:"reported_suspended_at"`
	ConversationID        *int64              `db:"conversation_id"`
	LinkUpID              *int64              `db:"link_up_id"`
	Reason                models.ReportReason `db:"reason"`
	Details               string              `db:"details"`
	Status                models.ReportStatus `db:"status"`
	ReviewedByID          *int64              `db:"reviewed_by_id"`
	ReviewedByDisplayName *string             `db:"reviewed_by_display_name"`
	ReviewedAt            *time.Time          `db:"reviewed_at"`
	ResolutionNote        string              `db:"resolution_note"`
	CreatedAt             time.Time           `db:"created_at"`
}

type pendingVerificationRow struct {
	ProfileID               int64      `db:"profile_id"`
	UserID                  int64      `db:"user_id"`
	DisplayName             string     `db:"display_name"`
	DateOfBirth             *time.Time `db:"date_of_birth"`
	VerifiedBirthYear       *int       `db:"verified_birth_year"`
	VerificationProviderRef *string    `db:"verification_provider_ref"`
	CreatedAt               time.Time  `db:"created_at"`
	UpdatedAt               time.Time  `db:"updated_at"`
}

type verificationReviewRow struct {
	ID                  int64                     `db:"id"`
	SexWorkerProfileID  int64                     `db:"sex_worker_profile_id"`
	WorkerUserID        int64                     `db:"worker_user_id"`
	WorkerDisplayName   string                    `db:"worker_display_name"`
	ReviewerID          int64                     `db:"reviewer_id"`
	ReviewerDisplayName string                    `db:"reviewer_display_name"`
	Decision            models.VerificationStatus `db:"decision"`
	Note                string                    `db:"note"`
	CreatedAt           time.Time                 `db:"created_at"`
}

type suspendedUserRow struct {
	ID          int64           `db:"id"`
	DisplayName string          `db:"display_name"`
	Role        models.UserRole `db:"role"`
	SuspendedAt time.Time       `db:"suspended_at"`
}

func Index(r *web.Request) *web.Response {
	openReportRows, err := reportQuery().
		WhereEq("r.status", models.ReportStatusOpen).
		OrderByDesc("r.created_at").
		OrderByDesc("r.id").
		Get[reportRow](r)
	if err != nil {
		return web.Fail(err)
	}

	handledReportRows, err := reportQuery().
		WhereIn("r.status", []models.ReportStatus{models.ReportStatusResolved, models.ReportStatusDismissed}).
		OrderByDesc("r.reviewed_at").
		OrderByDesc("r.id").
		Limit(50).
		Get[reportRow](r)
	if err != nil {
		return web.Fail(err)
	}

	pendingRows, err := db.Table("sex_worker_profiles as p").
		Join("users as u", "u.id", "=", "p.user_id").
		Select(
			"p.id as profile_id",
			"u.id as user_id",
			"u.display_name as display_name",
			"u.date_of_birth as date_of_birth",
			"p.verified_birth_year as verified_birth_year",
			"p.verification_provider_ref as verification_provider_ref",
			"p.created_at as created_at",
			"p.updated_at as updated_at",
		).
		WhereEq("p.verification_status", models.VerificationNeedsReview).
		WhereEq("p.verification_locked_underage", false).
		OrderByDesc("p.updated_at").
		OrderByDesc("p.id").
		Get[pendingVerificationRow](r)
	if err != nil {
		return web.Fail(err)
	}

	reviewRows, err := db.Table("verification_reviews as vr").
		Join("sex_worker_profiles as p", "p.id", "=", "vr.sex_worker_profile_id").
		Join("users as w", "w.id", "=", "p.user_id").
		Join("users as rev", "rev.id", "=", "vr.reviewer_id").
		Select(
			"vr.id as id",
			"vr.sex_worker_profile_id as sex_worker_profile_id",
			"w.id as worker_user_id",
			"w.display_name as worker_display_name",
			"vr.reviewer_id as reviewer_id",
			"rev.display_name as reviewer_display_name",
			"vr.decision as decision",
			"vr.note as note",
			"vr.created_at as created_at",
		).
		OrderByDesc("vr.created_at").
		OrderByDesc("vr.id").
		Limit(50).
		Get[verificationReviewRow](r)
	if err != nil {
		return web.Fail(err)
	}

	services, err := model.Query[models.Service]().
		OrderBy("sort_order").
		OrderBy("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	suspendedRows, err := db.Table("users").
		Select("id", "display_name", "role", "suspended_at").
		WhereNotNull("suspended_at").
		OrderByDesc("suspended_at").
		OrderByDesc("id").
		Get[suspendedUserRow](r)
	if err != nil {
		return web.Fail(err)
	}

	suspendedUsers := make([]AdminSuspendedUserItem, 0, len(suspendedRows))
	for _, row := range suspendedRows {
		suspendedUsers = append(suspendedUsers, AdminSuspendedUserItem{
			ID:          row.ID,
			DisplayName: row.DisplayName,
			Role:        row.Role,
			SuspendedAt: row.SuspendedAt,
		})
	}

	now := date.Now(r).UTC()
	pendingVerifications := make([]AdminPendingVerificationItem, 0, len(pendingRows))
	for _, row := range pendingRows {
		age := 0
		if row.DateOfBirth != nil {
			age = models.AgeAt(*row.DateOfBirth, now)
		} else if row.VerifiedBirthYear != nil {
			age = max(0, now.Year()-*row.VerifiedBirthYear)
		}

		pendingVerifications = append(pendingVerifications, AdminPendingVerificationItem{
			ProfileID:               row.ProfileID,
			UserID:                  row.UserID,
			DisplayName:             row.DisplayName,
			Age:                     age,
			VerificationProviderRef: row.VerificationProviderRef,
			CreatedAt:               row.CreatedAt,
			UpdatedAt:               row.UpdatedAt,
		})
	}

	recentVerificationReviews := make([]AdminVerificationReviewItem, 0, len(reviewRows))
	for _, row := range reviewRows {
		recentVerificationReviews = append(recentVerificationReviews, AdminVerificationReviewItem{
			ID:                  row.ID,
			SexWorkerProfileID:  row.SexWorkerProfileID,
			WorkerUserID:        row.WorkerUserID,
			WorkerDisplayName:   row.WorkerDisplayName,
			ReviewerID:          row.ReviewerID,
			ReviewerDisplayName: row.ReviewerDisplayName,
			Decision:            row.Decision,
			Note:                row.Note,
			CreatedAt:           row.CreatedAt,
		})
	}

	return inertia.Render("Admin/Console", inertia.Props{
		"openReports":               mapReportItems(openReportRows),
		"recentHandledReports":      mapReportItems(handledReportRows),
		"suspendedUsers":            suspendedUsers,
		"pendingVerifications":      pendingVerifications,
		"recentVerificationReviews": recentVerificationReviews,
		"services":                  services,
	})
}

func reportQuery() *db.Query {
	return db.Table("reports as r").
		Join("users as reporter", "reporter.id", "=", "r.reporter_id").
		Join("users as reported", "reported.id", "=", "r.reported_id").
		LeftJoin("users as reviewer", "reviewer.id", "=", "r.reviewed_by_id").
		Select(
			"r.id as id",
			"r.reporter_id as reporter_id",
			"reporter.display_name as reporter_display_name",
			"reporter.role as reporter_role",
			"r.reported_id as reported_id",
			"reported.display_name as reported_display_name",
			"reported.role as reported_role",
			"reported.suspended_at as reported_suspended_at",
			"r.conversation_id as conversation_id",
			"r.link_up_id as link_up_id",
			"r.reason as reason",
			"r.details as details",
			"r.status as status",
			"r.reviewed_by_id as reviewed_by_id",
			"reviewer.display_name as reviewed_by_display_name",
			"r.reviewed_at as reviewed_at",
			"r.resolution_note as resolution_note",
			"r.created_at as created_at",
		)
}

func mapReportItems(rows []reportRow) []AdminReportItem {
	items := make([]AdminReportItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, AdminReportItem{
			ID:                    row.ID,
			ReporterID:            row.ReporterID,
			ReporterDisplayName:   row.ReporterDisplayName,
			ReporterRole:          row.ReporterRole,
			ReportedID:            row.ReportedID,
			ReportedDisplayName:   row.ReportedDisplayName,
			ReportedRole:          row.ReportedRole,
			ReportedSuspendedAt:   row.ReportedSuspendedAt,
			ConversationID:        row.ConversationID,
			LinkUpID:              row.LinkUpID,
			Reason:                row.Reason,
			Details:               row.Details,
			Status:                row.Status,
			ReviewedByID:          row.ReviewedByID,
			ReviewedByDisplayName: row.ReviewedByDisplayName,
			ReviewedAt:            row.ReviewedAt,
			ResolutionNote:        row.ResolutionNote,
			CreatedAt:             row.CreatedAt,
		})
	}

	return items
}
