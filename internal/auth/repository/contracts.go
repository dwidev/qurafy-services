package repository

import (
	"context"

	"qurafy-services/internal/auth/entity"
)

type UserRepository interface {
	FindByFirebaseUID(context.Context, string) (entity.User, error)
	FindByID(context.Context, string) (entity.User, error)
	Create(context.Context, entity.User) (entity.User, error)
	DeleteByID(context.Context, string) error
}

type AuthRepository interface {
	Create(context.Context, entity.RefreshToken) error
	FindForUpdate(context.Context, string) (entity.RefreshToken, error)
	Rotate(context.Context, string, entity.RefreshToken) error
	Revoke(context.Context, string) error
}
