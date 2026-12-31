package conversations

import (
	"net/http"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

type ConversationListItem struct {
	ID                           int64                     `json:"id"`
	Status                       models.ConversationStatus `json:"status"`
	CounterpartID                int64                     `json:"counterpart_id"`
	CounterpartDisplayName       string                    `json:"counterpart_display_name"`
	CounterpartRole              models.UserRole           `json:"counterpart_role"`
	ServiceName                  *string                   `json:"service_name"`
	LastMessageBody              *string                   `json:"last_message_body"`
	LastMessageSenderDisplayName *string                   `json:"last_message_sender_display_name"`
	LastMessageAt                *time.Time                `json:"last_message_at"`
	ClosedAt                     *time.Time                `json:"closed_at"`
	UpdatedAt                    time.Time                 `json:"updated_at"`
}

type CounterpartSummary struct {
	ID          int64           `json:"id"`
	DisplayName string          `json:"display_name"`
	Role        models.UserRole `json:"role"`
}

type PokeContext struct {
	ID          int64     `json:"id"`
	ServiceName *string   `json:"service_name"`
	Note        string    `json:"note"`
	CreatedAt   time.Time `json:"created_at"`
}

type ConversationDetail struct {
	ID          int64                     `json:"id"`
	Status      models.ConversationStatus `json:"status"`
	ClosedByID  *int64                    `json:"closed_by_id"`
	ClosedAt    *time.Time                `json:"closed_at"`
	CreatedAt   time.Time                 `json:"created_at"`
	UpdatedAt   time.Time                 `json:"updated_at"`
	Counterpart CounterpartSummary        `json:"counterpart"`
	Poke        PokeContext               `json:"poke"`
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
	ServiceName        *string                   `db:"service_name"`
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
	ID          int64     `db:"id"`
	ServiceName *string   `db:"service_name"`
	Note        string    `db:"note"`
	CreatedAt   time.Time `db:"created_at"`
}

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	rows, err := db.Table("conversations as c").
		Join("users as w", "w.id", "=", "c.worker_id").
		Join("users as e", "e.id", "=", "c.enjoyer_id").
		Join("pokes as p", "p.id", "=", "c.poke_id").
		LeftJoin("services as s", "s.id", "=", "p.service_id").
		Select(
			"c.id as id",
			"c.worker_id as worker_id",
			"c.enjoyer_id as enjoyer_id",
			"w.display_name as worker_display_name",
			"e.display_name as enjoyer_display_name",
			"s.name as service_name",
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
	if len(rows) > 0 {
		convIDs := make([]int64, 0, len(rows))
		for _, row := range rows {
			convIDs = append(convIDs, row.ID)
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
			WhereIn("m.conversation_id", convIDs).
			OrderByDesc("m.id").
			Get[messageRow](r)
		if err != nil {
			return web.Fail(err)
		}

		for _, msg := range msgRows {
			if _, exists := lastMessages[msg.ConversationID]; !exists {
				lastMessages[msg.ConversationID] = msg
			}
		}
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

		item := ConversationListItem{
			ID:                     row.ID,
			Status:                 row.Status,
			CounterpartID:          counterpartID,
			CounterpartDisplayName: counterpartName,
			CounterpartRole:        counterpartRole,
			ServiceName:            row.ServiceName,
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
		LeftJoin("services as s", "s.id", "=", "p.service_id").
		Select(
			"p.id as id",
			"s.name as service_name",
			"p.note as note",
			"p.created_at as created_at",
		).
		WhereEq("p.id", conv.PokeID).
		First[pokeContextRow](r)
	if err != nil {
		return web.Fail(err)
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

	return inertia.Render("Conversations/Show", inertia.Props{
		"conversation": ConversationDetail{
			ID:         conv.ID,
			Status:     conv.Status,
			ClosedByID: conv.ClosedByID,
			ClosedAt:   conv.ClosedAt,
			CreatedAt:  conv.CreatedAt,
			UpdatedAt:  conv.UpdatedAt,
			Counterpart: CounterpartSummary{
				ID:          counterpart.ID,
				DisplayName: counterpart.DisplayName,
				Role:        counterpart.Role,
			},
			Poke: PokeContext{
				ID:          pokeCtx.ID,
				ServiceName: pokeCtx.ServiceName,
				Note:        pokeCtx.Note,
				CreatedAt:   pokeCtx.CreatedAt,
			},
		},
		"messages": messages,
	})
}
