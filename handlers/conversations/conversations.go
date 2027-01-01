package conversations

import (
	"net/http"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type ConversationListItem struct {
	ID                           int64                        `json:"id"`
	Status                       models.ConversationStatus    `json:"status"`
	CounterpartID                int64                        `json:"counterpart_id"`
	CounterpartDisplayName       string                       `json:"counterpart_display_name"`
	CounterpartRole              models.UserRole              `json:"counterpart_role"`
	ServiceBundle                *models.ServiceBundleSummary `json:"service_bundle"`
	LastMessageBody              *string                      `json:"last_message_body"`
	LastMessageSenderDisplayName *string                      `json:"last_message_sender_display_name"`
	LastMessageAt                *time.Time                   `json:"last_message_at"`
	ClosedAt                     *time.Time                   `json:"closed_at"`
	UpdatedAt                    time.Time                    `json:"updated_at"`
}

type CounterpartSummary struct {
	ID          int64           `json:"id"`
	DisplayName string          `json:"display_name"`
	Role        models.UserRole `json:"role"`
}

type PokeContext struct {
	ID            int64                        `json:"id"`
	ServiceBundle *models.ServiceBundleSummary `json:"service_bundle"`
	Note          string                       `json:"note"`
	CreatedAt     time.Time                    `json:"created_at"`
}

type ConversationDetail struct {
	ID            int64                     `json:"id"`
	WorkerID      int64                     `json:"worker_id"`
	EnjoyerID     int64                     `json:"enjoyer_id"`
	Status        models.ConversationStatus `json:"status"`
	ClosedByID    *int64                    `json:"closed_by_id"`
	ClosedAt      *time.Time                `json:"closed_at"`
	GraceClosesAt *time.Time                `json:"grace_closes_at"`
	CreatedAt     time.Time                 `json:"created_at"`
	UpdatedAt     time.Time                 `json:"updated_at"`
	Counterpart   CounterpartSummary        `json:"counterpart"`
	Poke          PokeContext               `json:"poke"`
}

type MyRatingSummary struct {
	ID        int64     `json:"id"`
	Score     int       `json:"score"`
	Comment   string    `json:"comment"`
	CreatedAt time.Time `json:"created_at"`
}

type LinkUpItem struct {
	ID                       int64                       `json:"id"`
	ConversationID           int64                       `json:"conversation_id"`
	ProposerID               int64                       `json:"proposer_id"`
	WorkerID                 int64                       `json:"worker_id"`
	EnjoyerID                int64                       `json:"enjoyer_id"`
	ServiceBundle            models.ServiceBundleSummary `json:"service_bundle"`
	AgreedRateKES            int                         `json:"agreed_rate_kes"`
	MeetingNote              string                      `json:"meeting_note"`
	Status                   models.LinkUpStatus         `json:"status"`
	CancelledByID            *int64                      `json:"cancelled_by_id"`
	CancelledWhileEnRoute    bool                        `json:"cancelled_while_en_route"`
	ConfirmedAt              *time.Time                  `json:"confirmed_at"`
	EnRouteAt                *time.Time                  `json:"en_route_at"`
	ArrivedAt                *time.Time                  `json:"arrived_at"`
	CompletedAt              *time.Time                  `json:"completed_at"`
	CancelledAt              *time.Time                  `json:"cancelled_at"`
	LocationSharingActive    bool                        `json:"location_sharing_active"`
	LocationSharingStartedAt *time.Time                  `json:"location_sharing_started_at"`
	CanRate                  bool                        `json:"can_rate"`
	MyRating                 *MyRatingSummary            `json:"my_rating"`
	CreatedAt                time.Time                   `json:"created_at"`
	UpdatedAt                time.Time                   `json:"updated_at"`
}

type LinkUpServiceOption struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Slug          string `json:"slug"`
	ListedRateKES int    `json:"listed_rate_kes"`
}

type MessageItem struct {
	ID                int64     `json:"id"`
	ConversationID    int64     `json:"conversation_id"`
	SenderID          int64     `json:"sender_id"`
	SenderDisplayName string    `json:"sender_display_name"`
	Body              string    `json:"body"`
	CreatedAt         time.Time `json:"created_at"`
}

type conversationRow struct {
	ID                 int64                     `db:"id"`
	WorkerID           int64                     `db:"worker_id"`
	EnjoyerID          int64                     `db:"enjoyer_id"`
	WorkerDisplayName  string                    `db:"worker_display_name"`
	EnjoyerDisplayName string                    `db:"enjoyer_display_name"`
	ServiceBundleID    *int64                    `db:"service_bundle_id"`
	Status             models.ConversationStatus `db:"status"`
	ClosedAt           *time.Time                `db:"closed_at"`
	UpdatedAt          time.Time                 `db:"updated_at"`
}

type messageRow struct {
	ID                int64     `db:"id"`
	ConversationID    int64     `db:"conversation_id"`
	SenderID          int64     `db:"sender_id"`
	SenderDisplayName string    `db:"sender_display_name"`
	Body              string    `db:"body"`
	CreatedAt         time.Time `db:"created_at"`
}

type pokeContextRow struct {
	ID              int64     `db:"id"`
	ServiceBundleID *int64    `db:"service_bundle_id"`
	Note            string    `db:"note"`
	CreatedAt       time.Time `db:"created_at"`
}

type linkUpRow struct {
	ID                       int64               `db:"id"`
	ConversationID           int64               `db:"conversation_id"`
	ProposerID               int64               `db:"proposer_id"`
	WorkerID                 int64               `db:"worker_id"`
	EnjoyerID                int64               `db:"enjoyer_id"`
	ServiceBundleID          int64               `db:"service_bundle_id"`
	AgreedRateKES            int                 `db:"agreed_rate_kes"`
	MeetingNote              string              `db:"meeting_note"`
	Status                   models.LinkUpStatus `db:"status"`
	CancelledByID            *int64              `db:"cancelled_by_id"`
	CancelledWhileEnRoute    bool                `db:"cancelled_while_en_route"`
	ConfirmedAt              *time.Time          `db:"confirmed_at"`
	EnRouteAt                *time.Time          `db:"en_route_at"`
	ArrivedAt                *time.Time          `db:"arrived_at"`
	CompletedAt              *time.Time          `db:"completed_at"`
	CancelledAt              *time.Time          `db:"cancelled_at"`
	LocationSharingActive    bool                `db:"location_sharing_active"`
	LocationSharingStartedAt *time.Time          `db:"location_sharing_started_at"`
	CreatedAt                time.Time           `db:"created_at"`
	UpdatedAt                time.Time           `db:"updated_at"`
}

type serviceOptionRow struct {
	ID            int64  `db:"id"`
	Name          string `db:"name"`
	Slug          string `db:"slug"`
	ListedRateKES int    `db:"listed_rate_kes"`
}

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	rows, err := db.Table("conversations as c").
		Join("users as w", "w.id", "=", "c.worker_id").
		Join("users as e", "e.id", "=", "c.enjoyer_id").
		Join("pokes as p", "p.id", "=", "c.poke_id").
		Select(
			"c.id as id",
			"c.worker_id as worker_id",
			"c.enjoyer_id as enjoyer_id",
			"w.display_name as worker_display_name",
			"e.display_name as enjoyer_display_name",
			"p.service_bundle_id as service_bundle_id",
			"c.status as status",
			"c.closed_at as closed_at",
			"c.updated_at as updated_at",
		).
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereEq("c.worker_id", user.ID).OrWhereEq("c.enjoyer_id", user.ID)
		}).
		OrderByDesc("c.updated_at").
		OrderByDesc("c.id").
		Get[conversationRow](r)
	if err != nil {
		return web.Fail(err)
	}

	lastMessages := make(map[int64]messageRow, len(rows))
	bundleIDs := make([]int64, 0, len(rows))
	if len(rows) > 0 {
		convIDs := make([]int64, 0, len(rows))
		for _, row := range rows {
			convIDs = append(convIDs, row.ID)
			if row.ServiceBundleID != nil {
				bundleIDs = append(bundleIDs, *row.ServiceBundleID)
			}
		}

		msgRows, err := db.Select[messageRow](r, `
			select distinct on (m.conversation_id)
				m.id as id,
				m.conversation_id as conversation_id,
				m.sender_id as sender_id,
				u.display_name as sender_display_name,
				m.body as body,
				m.created_at as created_at
			from messages as m
			join users as u on u.id = m.sender_id
			where m.conversation_id in (?)
			order by m.conversation_id asc, m.id desc
		`, db.In(convIDs))
		if err != nil {
			return web.Fail(err)
		}

		for _, msg := range msgRows {
			lastMessages[msg.ConversationID] = msg
		}
	}

	bundlesMap, err := actions.LoadServiceBundlesByID(r, bundleIDs)
	if err != nil {
		return web.Fail(err)
	}

	items := make([]ConversationListItem, 0, len(rows))
	for _, row := range rows {
		counterpartID := row.EnjoyerID
		counterpartName := row.EnjoyerDisplayName
		counterpartRole := models.RoleSexEnjoyer
		if user.ID == row.EnjoyerID {
			counterpartID = row.WorkerID
			counterpartName = row.WorkerDisplayName
			counterpartRole = models.RoleSexWorker
		}

		var bundle *models.ServiceBundleSummary
		if row.ServiceBundleID != nil {
			if loaded, ok := bundlesMap[*row.ServiceBundleID]; ok {
				copyBundle := loaded
				bundle = &copyBundle
			}
		}

		item := ConversationListItem{
			ID:                     row.ID,
			Status:                 row.Status,
			CounterpartID:          counterpartID,
			CounterpartDisplayName: counterpartName,
			CounterpartRole:        counterpartRole,
			ServiceBundle:          bundle,
			ClosedAt:               row.ClosedAt,
			UpdatedAt:              row.UpdatedAt,
		}

		if last, ok := lastMessages[row.ID]; ok {
			body := last.Body
			senderName := last.SenderDisplayName
			createdAt := last.CreatedAt
			item.LastMessageBody = &body
			item.LastMessageSenderDisplayName = &senderName
			item.LastMessageAt = &createdAt
		}

		items = append(items, item)
	}

	return inertia.Render("Conversations/Index", inertia.Props{
		"conversations": items,
	})
}

func Show(r *web.Request) *web.Response {
	convID, err := r.PathInt("conversation")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	user := models.CurrentUser(r)

	conv, err := model.Find[models.Conversation](r, convID)
	if err != nil {
		if db.IsNotFound(err) {
			return web.Abort(http.StatusNotFound)
		}

		return web.Fail(err)
	}

	if !conv.IsParticipant(user.ID) {
		return web.Abort(http.StatusForbidden)
	}

	counterpartID := conv.EnjoyerID
	if user.ID == conv.EnjoyerID {
		counterpartID = conv.WorkerID
	}

	counterpart, err := model.Find[models.User](r, counterpartID)
	if err != nil {
		return web.Fail(err)
	}

	pokeCtx, err := db.Table("pokes as p").
		Select(
			"p.id as id",
			"p.service_bundle_id as service_bundle_id",
			"p.note as note",
			"p.created_at as created_at",
		).
		WhereEq("p.id", conv.PokeID).
		First[pokeContextRow](r)
	if err != nil {
		return web.Fail(err)
	}

	var pokeBundle *models.ServiceBundleSummary
	if pokeCtx.ServiceBundleID != nil {
		loaded, err := actions.LoadServiceBundle(r, *pokeCtx.ServiceBundleID)
		if err != nil {
			return web.Fail(err)
		}
		pokeBundle = &loaded
	}

	msgRows, err := db.Table("messages as m").
		Join("users as u", "u.id", "=", "m.sender_id").
		Select(
			"m.id as id",
			"m.conversation_id as conversation_id",
			"m.sender_id as sender_id",
			"u.display_name as sender_display_name",
			"m.body as body",
			"m.created_at as created_at",
		).
		WhereEq("m.conversation_id", conv.ID).
		OrderBy("m.id").
		Get[messageRow](r)
	if err != nil {
		return web.Fail(err)
	}

	messages := make([]MessageItem, 0, len(msgRows))
	for _, row := range msgRows {
		messages = append(messages, MessageItem{
			ID:                row.ID,
			ConversationID:    row.ConversationID,
			SenderID:          row.SenderID,
			SenderDisplayName: row.SenderDisplayName,
			Body:              row.Body,
			CreatedAt:         row.CreatedAt,
		})
	}

	linkUpRows, err := db.Table("link_ups as l").
		Select(
			"l.id as id",
			"l.conversation_id as conversation_id",
			"l.proposer_id as proposer_id",
			"l.worker_id as worker_id",
			"l.enjoyer_id as enjoyer_id",
			"l.service_bundle_id as service_bundle_id",
			"l.agreed_rate_kes as agreed_rate_kes",
			"l.meeting_note as meeting_note",
			"l.status as status",
			"l.cancelled_by_id as cancelled_by_id",
			"l.cancelled_while_en_route as cancelled_while_en_route",
			"l.confirmed_at as confirmed_at",
			"l.en_route_at as en_route_at",
			"l.arrived_at as arrived_at",
			"l.completed_at as completed_at",
			"l.cancelled_at as cancelled_at",
			"l.location_sharing_active as location_sharing_active",
			"l.location_sharing_started_at as location_sharing_started_at",
			"l.created_at as created_at",
			"l.updated_at as updated_at",
		).
		WhereEq("l.conversation_id", conv.ID).
		OrderByDesc("l.id").
		Get[linkUpRow](r)
	if err != nil {
		return web.Fail(err)
	}

	linkUpBundleIDs := make([]int64, 0, len(linkUpRows))
	completedLinkUpIDs := make([]int64, 0, len(linkUpRows))
	for _, row := range linkUpRows {
		linkUpBundleIDs = append(linkUpBundleIDs, row.ServiceBundleID)
		if row.Status == models.LinkUpCompleted {
			completedLinkUpIDs = append(completedLinkUpIDs, row.ID)
		}
	}

	linkUpBundlesMap, err := actions.LoadServiceBundlesByID(r, linkUpBundleIDs)
	if err != nil {
		return web.Fail(err)
	}

	myRatingsByLinkUp := make(map[int64]MyRatingSummary, len(completedLinkUpIDs))
	if len(completedLinkUpIDs) > 0 {
		myRatings, err := model.Query[models.Rating]().
			WhereIn("link_up_id", completedLinkUpIDs).
			WhereEq("rater_id", user.ID).
			Get(r)
		if err != nil {
			return web.Fail(err)
		}

		for _, rating := range myRatings {
			myRatingsByLinkUp[rating.LinkUpID] = MyRatingSummary{
				ID:        rating.ID,
				Score:     rating.Score,
				Comment:   rating.Comment,
				CreatedAt: rating.CreatedAt,
			}
		}
	}

	blockedBetween, err := actions.IsBlockedBetween(r, conv.WorkerID, conv.EnjoyerID)
	if err != nil {
		return web.Fail(err)
	}
	isBlocked := conv.Status == models.ConversationBlocked || blockedBetween

	linkUps := make([]LinkUpItem, 0, len(linkUpRows))
	var activeOrLatestLinkUp *LinkUpItem
	var unratedCompletedLinkUp *LinkUpItem
	var hasActiveLinkUp bool
	for _, row := range linkUpRows {
		var myRating *MyRatingSummary
		if existing, ok := myRatingsByLinkUp[row.ID]; ok {
			copyRating := existing
			myRating = &copyRating
		}
		canRate := !isBlocked && row.Status == models.LinkUpCompleted && myRating == nil

		item := LinkUpItem{
			ID:                       row.ID,
			ConversationID:           row.ConversationID,
			ProposerID:               row.ProposerID,
			WorkerID:                 row.WorkerID,
			EnjoyerID:                row.EnjoyerID,
			ServiceBundle:            linkUpBundlesMap[row.ServiceBundleID],
			AgreedRateKES:            row.AgreedRateKES,
			MeetingNote:              row.MeetingNote,
			Status:                   row.Status,
			CancelledByID:            row.CancelledByID,
			CancelledWhileEnRoute:    row.CancelledWhileEnRoute,
			ConfirmedAt:              row.ConfirmedAt,
			EnRouteAt:                row.EnRouteAt,
			ArrivedAt:                row.ArrivedAt,
			CompletedAt:              row.CompletedAt,
			CancelledAt:              row.CancelledAt,
			LocationSharingActive:    row.LocationSharingActive,
			LocationSharingStartedAt: row.LocationSharingStartedAt,
			CanRate:                  canRate,
			MyRating:                 myRating,
			CreatedAt:                row.CreatedAt,
			UpdatedAt:                row.UpdatedAt,
		}
		linkUps = append(linkUps, item)

		if unratedCompletedLinkUp == nil && canRate {
			copyItem := item
			unratedCompletedLinkUp = &copyItem
		}

		if item.Status == models.LinkUpConfirmed || item.Status == models.LinkUpEnRoute || item.Status == models.LinkUpArrived {
			hasActiveLinkUp = true
			copyItem := item
			activeOrLatestLinkUp = &copyItem
		}
	}
	if activeOrLatestLinkUp == nil {
		for _, item := range linkUps {
			if item.Status == models.LinkUpProposed {
				copyItem := item
				activeOrLatestLinkUp = &copyItem
				break
			}
		}
	}
	if activeOrLatestLinkUp == nil && len(linkUps) > 0 {
		copyItem := linkUps[0]
		activeOrLatestLinkUp = &copyItem
	}

	serviceRows, err := db.Select[serviceOptionRow](r, `
		select
			s.id as id,
			s.name as name,
			s.slug as slug,
			ws.rate_kes as listed_rate_kes
		from worker_services as ws
		join sex_worker_profiles as swp on swp.id = ws.sex_worker_profile_id
		join services as s on s.id = ws.service_id
		where swp.user_id = ?
			and ws.active = true
			and ws.rate_kes > 0
			and s.active = true
		order by s.sort_order asc, s.name asc, s.id asc
	`, conv.WorkerID)
	if err != nil {
		return web.Fail(err)
	}

	serviceOptions := make([]LinkUpServiceOption, 0, len(serviceRows))
	for _, row := range serviceRows {
		serviceOptions = append(serviceOptions, LinkUpServiceOption{
			ID:            row.ID,
			Name:          row.Name,
			Slug:          row.Slug,
			ListedRateKES: row.ListedRateKES,
		})
	}

	var activeLinkUpLocation *actions.LinkUpLocationSnapshot
	if activeOrLatestLinkUp != nil &&
		user.ID == activeOrLatestLinkUp.WorkerID &&
		(activeOrLatestLinkUp.Status == models.LinkUpConfirmed || activeOrLatestLinkUp.Status == models.LinkUpEnRoute) &&
		activeOrLatestLinkUp.LocationSharingActive {
		snap, err := actions.GetLinkUpLocationForWorker(r, user, activeOrLatestLinkUp.ID)
		if err != nil {
			return web.Fail(err)
		}
		if snap.Active {
			activeLinkUpLocation = &snap
		}
	}

	return inertia.Render("Conversations/Show", inertia.Props{
		"conversation": ConversationDetail{
			ID:            conv.ID,
			WorkerID:      conv.WorkerID,
			EnjoyerID:     conv.EnjoyerID,
			Status:        conv.Status,
			ClosedByID:    conv.ClosedByID,
			ClosedAt:      conv.ClosedAt,
			GraceClosesAt: conv.GraceClosesAt,
			CreatedAt:     conv.CreatedAt,
			UpdatedAt:     conv.UpdatedAt,
			Counterpart: CounterpartSummary{
				ID:          counterpart.ID,
				DisplayName: counterpart.DisplayName,
				Role:        counterpart.Role,
			},
			Poke: PokeContext{
				ID:            pokeCtx.ID,
				ServiceBundle: pokeBundle,
				Note:          pokeCtx.Note,
				CreatedAt:     pokeCtx.CreatedAt,
			},
		},
		"messages":               messages,
		"activeOrLatestLinkUp":   activeOrLatestLinkUp,
		"unratedCompletedLinkUp": unratedCompletedLinkUp,
		"activeLinkUpLocation":   activeLinkUpLocation,
		"linkUps":                linkUps,
		"services":               serviceOptions,
		"hasActiveLinkUp":        hasActiveLinkUp,
		"graceClosesAt":          conv.GraceClosesAt,
	})
}
