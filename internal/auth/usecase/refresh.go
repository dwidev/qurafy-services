package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"qurafy-services/internal/auth/entity"
	"qurafy-services/internal/auth/repository"
	"qurafy-services/pkg/apperror"
)

func (s *Service) Refresh(ctx context.Context, raw string) (entity.TokenPair, error) {
	hash := hashToken(raw)

	stored, err := s.refresh.FindForUpdate(ctx, hash)
	if err != nil {
		return entity.TokenPair{}, apperror.ErrInvalidRefreshToken
	}
	familyID := stored.FamilyID
	if familyID == "" {
		familyID = stored.ID
	}
	if stored.RevokedAt != nil {
		// Reuse of an already rotated/revoked token: revoke every active token
		// in this family so a stolen copy cannot keep rotating.
		if revokeErr := s.refresh.RevokeFamily(ctx, familyID); revokeErr != nil {
			s.logger.WarnContext(ctx, "revoke refresh token family after reuse failed", "user_id", stored.UserID, "error", revokeErr)
		}
		return entity.TokenPair{}, apperror.ErrInvalidRefreshToken
	}
	if !stored.ExpiresAt.After(time.Now()) {
		return entity.TokenPair{}, apperror.ErrInvalidRefreshToken
	}

	user, err := s.users.FindByID(ctx, stored.UserID)
	if err != nil {
		return entity.TokenPair{}, apperror.ErrInvalidRefreshToken
	}

	pair, next, err := s.issueWithRefresh(ctx, user)
	if err != nil {
		return entity.TokenPair{}, err
	}
	next.FamilyID = familyID

	if err := s.refresh.Rotate(ctx, stored.ID, next); err != nil {
		if errors.Is(err, repository.ErrRefreshTokenInactive) {
			// A concurrent refresh raced this one and consumed the token. Revoke
			// the family and answer 401 consistently instead of leaking a 500.
			if revokeErr := s.refresh.RevokeFamily(ctx, familyID); revokeErr != nil {
				s.logger.WarnContext(ctx, "revoke refresh token family after race failed", "user_id", stored.UserID, "error", revokeErr)
			}
			return entity.TokenPair{}, apperror.ErrInvalidRefreshToken
		}
		return entity.TokenPair{}, fmt.Errorf("rotate refresh token: %w", err)
	}

	return pair, nil
}
