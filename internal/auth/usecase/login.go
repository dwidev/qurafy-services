package usecase

import (
	"context"
	"fmt"

	"qurafy-services/internal/auth/entity"

	"github.com/google/uuid"
)

func (s *Service) GoogleLogin(ctx context.Context, idToken string) (entity.AuthResponse, error) {
	identity, err := s.identity.Verify(ctx, idToken)
	if err != nil {
		return entity.AuthResponse{}, err
	}

	user, err := s.users.FindByFirebaseUID(ctx, identity.FirebaseUID)
	if err != nil {
		user, err = s.users.Create(ctx, entity.User{
			ID:          uuid.NewString(),
			FirebaseUID: identity.FirebaseUID,
			Name:        identity.Name,
			Email:       identity.Email,
			Image:       stringPtr(identity.Image),
		})
		if err != nil {
			return entity.AuthResponse{}, fmt.Errorf("create user: %w", err)
		}
	}

	pair, err := s.issue(ctx, user)
	if err != nil {
		return entity.AuthResponse{}, err
	}

	return entity.AuthResponse{
		AccessToken:  pair.AccessToken,
		RefreshToken: pair.RefreshToken,
		ExpiresIn:    pair.ExpiresIn,
		User:         user,
	}, nil
}
