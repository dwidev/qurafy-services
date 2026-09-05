package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	"qurafy-services/internal/auth/entity"
)

type authRepository struct{ pool *pgxpool.Pool }

func NewAuthRepository(pool *pgxpool.Pool) AuthRepository {
	return &authRepository{pool: pool}
}
func (r *authRepository) Create(ctx context.Context, token entity.RefreshToken) error {
	id, err := parseUUID(token.ID)
	if err != nil {
		return err
	}
	userID, err := parseUUID(token.UserID)
	if err != nil {
		return err
	}
	return generated.New(r.pool).CreateRefreshToken(ctx, generated.CreateRefreshTokenParams{ID: id, UserID: userID, TokenHash: token.Hash, ExpiresAt: pgtype.Timestamptz{Time: token.ExpiresAt, Valid: true}})
}
func (r *authRepository) FindForUpdate(ctx context.Context, hash string) (entity.RefreshToken, error) {
	row, err := generated.New(r.pool).FindRefreshTokenForUpdate(ctx, hash)
	if err != nil {
		return entity.RefreshToken{}, err
	}
	return mapRefresh(row), nil
}
func (r *authRepository) Rotate(ctx context.Context, oldID string, next entity.RefreshToken) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	queries := generated.New(tx)
	id, err := parseUUID(oldID)
	if err != nil {
		return err
	}
	old, err := queries.FindRefreshTokenByIDForUpdate(ctx, id)
	if err != nil {
		return err
	}
	if old.RevokedAt.Valid || !old.ExpiresAt.Valid || !old.ExpiresAt.Time.After(time.Now()) {
		return fmt.Errorf("refresh token already used or expired")
	}
	if err := queries.RevokeRefreshToken(ctx, id); err != nil {
		return err
	}
	nextID, err := parseUUID(next.ID)
	if err != nil {
		return err
	}
	userID, err := parseUUID(next.UserID)
	if err != nil {
		return err
	}
	if err := queries.CreateRefreshToken(ctx, generated.CreateRefreshTokenParams{ID: nextID, UserID: userID, TokenHash: next.Hash, ExpiresAt: pgtype.Timestamptz{Time: next.ExpiresAt, Valid: true}}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (r *authRepository) Revoke(ctx context.Context, hash string) error {
	row, err := generated.New(r.pool).FindRefreshTokenForUpdate(ctx, hash)
	if err != nil {
		return err
	}
	return generated.New(r.pool).RevokeRefreshToken(ctx, row.ID)
}
