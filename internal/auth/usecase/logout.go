package usecase

import (
	"context"
	"time"

	"qurafy-services/pkg/apperror"
)

func (s *Service) Logout(ctx context.Context, userID, refreshRaw, accessRaw string) error {
	claims, err := s.parse(ctx, accessRaw)
	if err != nil {
		return err
	}

	if claims.UserID != userID {
		return apperror.ErrUserMismatch
	}

	if refreshRaw != "" {
		if err := s.refresh.Revoke(ctx, userID, hashToken(refreshRaw)); err != nil {
			return apperror.Wrap(apperror.ErrLogoutFailed, err)
		}
	} else if err := s.refresh.RevokeAllForUser(ctx, userID); err != nil {
		return apperror.Wrap(apperror.ErrLogoutFailed, err)
	}

	remaining := time.Until(claims.ExpiresAt.Time)
	if remaining > 0 {
		if err := s.blacklist.Set(ctx, "auth:blacklist:"+claims.ID, "1", remaining); err != nil {
			return apperror.Wrap(apperror.ErrLogoutFailed, err)
		}
	}

	return nil
}
