package repository

import (
	"context"
	"errors"

	"qurafy-services/internal/auth/entity"
)

type UserRepository interface {
	FindByFirebaseUID(context.Context, string) (entity.User, error)
	FindByID(context.Context, string) (entity.User, error)
	Create(context.Context, entity.User) (entity.User, error)
	DeleteByID(context.Context, string) error
}

// ErrRefreshTokenInactive means the token was already revoked or expired when
// the transaction tried to rotate it. Callers map it to INVALID_REFRESH_TOKEN
// (401) rather than a generic 500.
var ErrRefreshTokenInactive = errors.New("refresh token is no longer active")

type AuthRepository interface {
	Create(context.Context, entity.RefreshToken) error
	FindForUpdate(context.Context, string) (entity.RefreshToken, error)
	Rotate(context.Context, string, entity.RefreshToken) error
	Revoke(ctx context.Context, userID, hash string) error
	RevokeAllForUser(ctx context.Context, userID string) error
	RevokeFamily(ctx context.Context, familyID string) error
}
