package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	"qurafy-services/internal/auth/entity"
)

type userRepository struct{ pool *pgxpool.Pool }

func NewUserRepository(pool *pgxpool.Pool) UserRepository {
	return &userRepository{pool: pool}
}

func (r *userRepository) FindByFirebaseUID(ctx context.Context, id string) (entity.User, error) {
	return mapUser(generated.New(r.pool).FindUserByFirebaseUID(ctx, id))
}

func (r *userRepository) FindByID(ctx context.Context, id string) (entity.User, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return entity.User{}, err
	}
	return mapUser(generated.New(r.pool).FindUserByID(ctx, parsed))
}

func (r *userRepository) DeleteByID(ctx context.Context, id string) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}
	deleted, err := generated.New(r.pool).DeleteUserByID(ctx, parsed)
	if err != nil {
		return err
	}
	if deleted == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (r *userRepository) Create(ctx context.Context, user entity.User) (entity.User, error) {
	id, err := parseUUID(user.ID)
	if err != nil {
		return entity.User{}, err
	}
	created, err := generated.New(r.pool).CreateUser(ctx, generated.CreateUserParams{ID: id, FirebaseUid: user.FirebaseUID, Name: user.Name, Email: user.Email, Image: text(user.Image)})
	return mapUser(created, err)
}
