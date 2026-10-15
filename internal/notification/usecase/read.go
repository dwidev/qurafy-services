package usecase

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/pkg/apperror"
)

// MarkReadResult reports what a mark-all call actually changed, so the app can
// set its badge without a follow-up request and can tell an honest zero from a
// failure.
type MarkReadResult struct {
	UpdatedCount int
	UnreadCount  int
}

// MarkRead marks one notification read or unread. It reports whether a row
// changed, for logging only: callers must not surface the difference, so the
// endpoint cannot be used to probe for notification ids.
//
// An id that is not even a UUID is treated as "nothing to record" rather than as
// an error. The endpoint promises an unconditional 204, and a rejection here
// would both break that promise and let malformed input produce server errors —
// a 400 would leak that the id could not exist, and an unmapped parser error
// would surface as a 500.
func (s *Service) MarkRead(ctx context.Context, id string, userID string, read bool) (bool, error) {
	if strings.TrimSpace(userID) == "" {
		return false, apperror.ErrInvalidRequest
	}

	if _, err := uuid.Parse(strings.TrimSpace(id)); err != nil {
		return false, nil
	}

	if read {
		affected, err := s.items.MarkRead(ctx, id, userID, s.now().UTC())
		if err != nil {
			return false, err
		}

		return affected > 0, nil
	}

	affected, err := s.items.MarkUnread(ctx, id, userID)
	if err != nil {
		return false, err
	}

	return affected > 0, nil
}

// MarkAllRead marks every unread notification read, optionally narrowed to one
// category, and returns the remaining unread count for the badge.
func (s *Service) MarkAllRead(ctx context.Context, userID string, rawCategory *string) (MarkReadResult, error) {
	if strings.TrimSpace(userID) == "" {
		return MarkReadResult{}, apperror.ErrInvalidRequest
	}

	category, err := parseOptionalCategory(rawCategory)
	if err != nil {
		return MarkReadResult{}, err
	}

	updated, err := s.items.MarkAllRead(ctx, userID, s.now().UTC(), category)
	if err != nil {
		return MarkReadResult{}, err
	}

	remaining, err := s.items.CountUnread(ctx, userID)
	if err != nil {
		return MarkReadResult{}, err
	}

	return MarkReadResult{UpdatedCount: updated, UnreadCount: remaining}, nil
}

// parseOptionalCategory validates a category filter that may be absent or
// empty, which the app sends when the reader has not narrowed anything.
func parseOptionalCategory(raw *string) (*entity.Category, error) {
	if raw == nil {
		return nil, nil
	}

	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, nil
	}

	if !entity.IsValidCategory(trimmed) {
		return nil, apperror.WithMessage(
			apperror.ErrNotificationCategoryInvalid,
			"category must be one of reminder, pencapaian, hikmah, recap",
		)
	}

	category := entity.Category(trimmed)
	return &category, nil
}

// nowUTC is the clock in UTC, which is how every instant this package stores is
// written.
func (s *Service) nowUTC() time.Time {
	return s.now().UTC()
}
