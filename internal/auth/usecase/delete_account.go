package usecase

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"qurafy-services/pkg/apperror"
)

// DeleteAccount permanently removes the user row; every owned table cascades.
// The Firebase record is deleted afterwards on a best-effort basis: the data is
// already gone, so a Firebase failure must not turn a successful deletion into
// an error the client would retry.
func (s *Service) DeleteAccount(ctx context.Context, userID, accessRaw string) error {
	claims, err := s.parse(ctx, accessRaw)
	if err != nil {
		return err
	}

	if claims.UserID != userID {
		return apperror.ErrUserMismatch
	}

	user, err := s.users.FindByID(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return apperror.Wrap(apperror.ErrAccountDeleteFailed, err)
	}

	if err := s.users.DeleteByID(ctx, userID); err != nil {
		return apperror.Wrap(apperror.ErrAccountDeleteFailed, err)
	}

	if err := s.identity.DeleteUser(ctx, user.FirebaseUID); err != nil {
		s.logger.WarnContext(ctx, "delete firebase user after account deletion", "userId", userID, "error", err)
	}

	remaining := time.Until(claims.ExpiresAt.Time)
	if remaining <= 0 {
		return nil
	}

	if err := s.blacklist.Set(ctx, "auth:blacklist:"+claims.ID, "1", remaining); err != nil {
		s.logger.WarnContext(ctx, "blacklist access token after account deletion", "userId", userID, "error", err)
	}

	return nil
}
