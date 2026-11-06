package usecase

import (
	"context"
	"strings"

	"qurafy-services/pkg/apperror"
)

// DeleteHabit permanently removes a habit and its entries. Unlike archiving,
// this frees the derived-tilawah slot and deletes history.
func (s *Service) DeleteHabit(ctx context.Context, userID, habitID string) error {
	if strings.TrimSpace(userID) == "" {
		return apperror.ErrUnauthorized
	}
	if strings.TrimSpace(habitID) == "" {
		return apperror.WithMessage(apperror.ErrInvalidRequest, "habit id is required")
	}

	deleted, err := s.repo.DeleteHabit(ctx, userID, habitID)
	if err != nil {
		return apperror.Wrap(apperror.ErrInternal, err)
	}
	if !deleted {
		return apperror.ErrHabitNotFound
	}

	return nil
}
