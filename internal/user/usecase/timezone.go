package usecase

import (
	"context"
	"errors"
	"strings"
	"time"

	"qurafy-services/internal/user/entity"
	"qurafy-services/internal/user/repository"
	"qurafy-services/pkg/apperror"
)

// GetTimezone returns the user's stored timezone, defaulting to Asia/Jakarta
// when none has been set yet.
func (s *Service) GetTimezone(ctx context.Context, userID string) (entity.Timezone, error) {
	if strings.TrimSpace(userID) == "" {
		return entity.Timezone{}, apperror.ErrInvalidRequest
	}

	tz, err := s.repo.GetTimezone(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return entity.Timezone{UserID: userID, Timezone: entity.DefaultTimezone}, nil
		}
		return entity.Timezone{}, err
	}

	return entity.Timezone{UserID: userID, Timezone: tz}, nil
}

// UpdateTimezone validates and stores the user's IANA timezone.
func (s *Service) UpdateTimezone(ctx context.Context, userID, timezone string) (entity.Timezone, error) {
	if strings.TrimSpace(userID) == "" {
		return entity.Timezone{}, apperror.ErrInvalidRequest
	}

	trimmed := strings.TrimSpace(timezone)
	if trimmed == "" {
		return entity.Timezone{}, apperror.WithMessage(apperror.ErrInvalidRequest, "timezone must not be empty")
	}

	if _, err := time.LoadLocation(trimmed); err != nil {
		return entity.Timezone{}, apperror.WithMessage(apperror.ErrInvalidRequest, "timezone \""+trimmed+"\" is not a valid IANA name")
	}

	stored, err := s.repo.UpdateTimezone(ctx, userID, trimmed)
	if err != nil {
		return entity.Timezone{}, err
	}

	return entity.Timezone{UserID: userID, Timezone: stored}, nil
}
