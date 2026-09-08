package usecase

import (
	"context"
	"fmt"
	"time"

	"qurafy-services/internal/auth/entity"
	"qurafy-services/pkg/apperror"
)

func (s *Service) Refresh(ctx context.Context, raw string) (entity.TokenPair, error) {
	hash := hashToken(raw)

	stored, err := s.refresh.FindForUpdate(ctx, hash)
	if err != nil || stored.RevokedAt != nil || !stored.ExpiresAt.After(time.Now()) {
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

	if err := s.refresh.Rotate(ctx, stored.ID, next); err != nil {
		return entity.TokenPair{}, fmt.Errorf("rotate refresh token: %w", err)
	}

	return pair, nil
}
