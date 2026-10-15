package usecase

import (
	"context"
	"strings"

	"qurafy-services/internal/reminder/entity"
	"qurafy-services/pkg/apperror"
)

// DisableReminders switches reminders off in one step, which is what the action
// inside the notification itself calls (BR-REM-6). A nil kind switches every
// kind off; a named kind switches only that one.
//
// It is idempotent by design. Disabling something already off is a no-op rather
// than a 404 or a 409: the caller is a notification action button that may be
// tapped twice, or after the setting was already changed on another device, and
// it has no useful way to handle either error.
func (s *Service) DisableReminders(ctx context.Context, userID string, rawKind *string) error {
	if strings.TrimSpace(userID) == "" {
		return apperror.ErrInvalidRequest
	}

	kinds := entity.ToggleableKinds()

	if rawKind != nil && strings.TrimSpace(*rawKind) != "" {
		kind, err := parseToggleableKind(*rawKind)
		if err != nil {
			return err
		}

		kinds = []entity.ReminderKind{kind}
	}

	if _, err := s.reminders.DeactivateKinds(ctx, userID, kinds); err != nil {
		return err
	}

	return nil
}
