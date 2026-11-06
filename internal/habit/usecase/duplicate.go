package usecase

import (
	"context"

	"qurafy-services/pkg/apperror"
)

// ensureTitleAvailable rejects a second active habit with the same title for
// the same user. A title freed by archiving or deleting can be reused.
// shortcut: service-level check is not atomic; add a partial unique index if
// concurrent create/rename requests matter.
func (s *Service) ensureTitleAvailable(ctx context.Context, userID, title, excludeID, requestID string) error {
	exists, err := s.repo.HabitTitleExists(ctx, userID, title, excludeID, requestID)
	if err != nil {
		return apperror.Wrap(apperror.ErrInternal, err)
	}
	if exists {
		return apperror.ErrHabitDuplicate
	}

	return nil
}
