package actions

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

const (
	MinRatingScore        = 1
	MaxRatingScore        = 5
	MaxRatingCommentRunes = 500
)

var (
	ErrForbidden              = errors.New("ratings: not authorized for this link-up")
	ErrLinkUpNotCompleted     = errors.New("ratings: ratings can only be submitted after a completed link-up")
	ErrInvalidRatingScore     = errors.New("ratings: score must be between 1 and 5")
	ErrRatingCommentTooLong   = errors.New("ratings: comment exceeds 500 characters")
	ErrRatingAlreadySubmitted = errors.New("ratings: rating already submitted for this link-up")
)

type RatingAggregate struct {
	Average *float64 `json:"average"`
	Count   int      `json:"count"`
}

type RatingView struct {
	ID               int64     `json:"id"`
	RaterDisplayName string    `json:"rater_display_name"`
	Score            int       `json:"score"`
	Comment          string    `json:"comment"`
	CreatedAt        time.Time `json:"created_at"`
}

type ratingAggregateRow struct {
	RateeID      int64   `db:"ratee_id"`
	AverageScore float64 `db:"average_score"`
	RatingCount  int     `db:"rating_count"`
}

type recentRatingRow struct {
	ID               int64     `db:"id"`
	RaterDisplayName string    `db:"rater_display_name"`
	Score            int       `db:"score"`
	Comment          string    `db:"comment"`
	CreatedAt        time.Time `db:"created_at"`
}

func SubmitRating(
	ctx context.Context,
	rater *models.User,
	linkUpID int64,
	score int,
	comment string,
) (*models.Rating, error) {
	if rater == nil || rater.IsSuspended() {
		return nil, ErrForbidden
	}

	linkUp, err := model.Find[models.LinkUp](ctx, linkUpID)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, ErrLinkUpNotFound
		}

		return nil, fmt.Errorf("load link-up for rating: %w", err)
	}

	if !linkUp.IsParticipant(rater.ID) {
		return nil, ErrForbidden
	}

	blocked, err := IsBlockedBetween(ctx, linkUp.WorkerID, linkUp.EnjoyerID)
	if err != nil {
		return nil, err
	}
	if blocked {
		return nil, ErrUserBlocked
	}

	if linkUp.Status != models.LinkUpCompleted {
		return nil, ErrLinkUpNotCompleted
	}

	if score < MinRatingScore || score > MaxRatingScore {
		return nil, ErrInvalidRatingScore
	}

	trimmedComment := strings.TrimSpace(comment)
	if utf8.RuneCountInString(trimmedComment) > MaxRatingCommentRunes {
		return nil, ErrRatingCommentTooLong
	}

	rateeID := linkUp.WorkerID
	if rater.ID == linkUp.WorkerID {
		rateeID = linkUp.EnjoyerID
	}

	alreadySubmitted, err := model.Query[models.Rating]().
		WhereEq("link_up_id", linkUp.ID).
		WhereEq("rater_id", rater.ID).
		Exists(ctx)
	if err != nil {
		return nil, fmt.Errorf("check existing rating: %w", err)
	}
	if alreadySubmitted {
		return nil, ErrRatingAlreadySubmitted
	}

	rating := models.Rating{
		LinkUpID: linkUp.ID,
		RaterID:  rater.ID,
		RateeID:  rateeID,
		Score:    score,
		Comment:  trimmedComment,
	}
	if err := model.Create(ctx, &rating); err != nil {
		if db.IsUniqueViolation(err) {
			return nil, ErrRatingAlreadySubmitted
		}

		return nil, fmt.Errorf("create rating: %w", err)
	}

	return &rating, nil
}

func RatingAggregatesForUsers(ctx context.Context, userIDs []int64) (map[int64]RatingAggregate, error) {
	result := make(map[int64]RatingAggregate, len(userIDs))
	if len(userIDs) == 0 {
		return result, nil
	}

	uniqueIDs := make([]int64, 0, len(userIDs))
	seen := make(map[int64]struct{}, len(userIDs))
	for _, id := range userIDs {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniqueIDs = append(uniqueIDs, id)
	}

	rows, err := db.Select[ratingAggregateRow](ctx, `
		select
			ratee_id,
			cast(avg(score) as double precision) as average_score,
			count(*) as rating_count
		from ratings
		where ratee_id in (?)
		group by ratee_id
	`, db.In(uniqueIDs))
	if err != nil {
		return nil, fmt.Errorf("load rating aggregates: %w", err)
	}

	for _, row := range rows {
		if row.RatingCount == 0 {
			continue
		}
		rounded := math.Round(row.AverageScore*10) / 10
		result[row.RateeID] = RatingAggregate{
			Average: &rounded,
			Count:   row.RatingCount,
		}
	}

	return result, nil
}

func RecentRatingsForUser(ctx context.Context, userID int64, limit int) ([]RatingView, error) {
	if limit <= 0 {
		limit = 10
	}

	rows, err := db.Table("ratings as r").
		Join("users as u", "u.id", "=", "r.rater_id").
		Select(
			"r.id as id",
			"u.display_name as rater_display_name",
			"r.score as score",
			"r.comment as comment",
			"r.created_at as created_at",
		).
		WhereEq("r.ratee_id", userID).
		OrderByDesc("r.created_at").
		OrderByDesc("r.id").
		Limit(limit).
		Get[recentRatingRow](ctx)
	if err != nil {
		return nil, fmt.Errorf("load recent ratings: %w", err)
	}

	views := make([]RatingView, 0, len(rows))
	for _, row := range rows {
		views = append(views, RatingView{
			ID:               row.ID,
			RaterDisplayName: row.RaterDisplayName,
			Score:            row.Score,
			Comment:          row.Comment,
			CreatedAt:        row.CreatedAt,
		})
	}

	return views, nil
}
