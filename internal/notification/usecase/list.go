package usecase

import (
	"context"
	"strings"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/internal/notification/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/pagination"
)

// ListQuery is one page request from the app.
type ListQuery struct {
	UserID     string
	Category   *string
	UnreadOnly bool
	Page       int
	Limit      int
}

// ListResult is one page of the notification list.
type ListResult struct {
	Items []entity.Item
	Meta  pagination.Meta
}

// UnreadSummary is the bell badge: a total plus a per-tab breakdown, because the
// app renders three tabs and needs each tab's count.
type UnreadSummary struct {
	Total      int
	ByCategory map[entity.Category]int
}

// List returns one page of the reader's notifications, newest first.
func (s *Service) List(ctx context.Context, query ListQuery) (ListResult, error) {
	if strings.TrimSpace(query.UserID) == "" {
		return ListResult{}, apperror.ErrInvalidRequest
	}

	filter, err := buildFilter(query)
	if err != nil {
		return ListResult{}, err
	}

	params := normalisePagination(query.Page, query.Limit)
	filter.Limit = params.Limit
	filter.Offset = params.Offset()

	items, err := s.items.List(ctx, query.UserID, filter)
	if err != nil {
		return ListResult{}, err
	}

	total, err := s.items.Count(ctx, query.UserID, repository.ListFilter{
		Category:   filter.Category,
		UnreadOnly: filter.UnreadOnly,
	})
	if err != nil {
		return ListResult{}, err
	}

	return ListResult{
		Items: items,
		Meta:  pagination.NewMeta(params, total),
	}, nil
}

// UnreadCount returns the bell badge. It is separate from List because the badge
// must render on cold start, before and often without the reader opening the
// notification screen.
func (s *Service) UnreadCount(ctx context.Context, userID string) (UnreadSummary, error) {
	if strings.TrimSpace(userID) == "" {
		return UnreadSummary{}, apperror.ErrInvalidRequest
	}

	total, err := s.items.CountUnread(ctx, userID)
	if err != nil {
		return UnreadSummary{}, err
	}

	byCategory, err := s.items.CountUnreadByCategory(ctx, userID)
	if err != nil {
		return UnreadSummary{}, err
	}

	return UnreadSummary{Total: total, ByCategory: byCategory}, nil
}

// buildFilter validates the optional category and assembles the repository
// filter. An unknown category is refused rather than ignored, because silently
// returning every category would look like a working filter that is not one.
func buildFilter(query ListQuery) (repository.ListFilter, error) {
	filter := repository.ListFilter{UnreadOnly: query.UnreadOnly}

	if query.Category == nil {
		return filter, nil
	}

	trimmed := strings.TrimSpace(*query.Category)
	if trimmed == "" {
		return filter, nil
	}

	if !entity.IsValidCategory(trimmed) {
		return filter, apperror.WithMessage(
			apperror.ErrNotificationCategoryInvalid,
			"category must be one of reminder, pencapaian, hikmah, recap",
		)
	}

	category := entity.Category(trimmed)
	filter.Category = &category

	return filter, nil
}

func normalisePagination(page, limit int) pagination.Params {
	if page < 1 {
		page = pagination.DefaultPage
	}

	if limit < 1 {
		limit = pagination.DefaultLimit
	}

	if limit > pagination.MaxLimit {
		limit = pagination.MaxLimit
	}

	return pagination.Params{Page: page, Limit: limit}
}
