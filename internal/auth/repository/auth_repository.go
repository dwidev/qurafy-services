package repository

import (
	"context"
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
	familyID, err := parseUUID(refreshFamilyID(token))
	if err != nil {
		return err
	}
	return generated.New(r.pool).CreateRefreshToken(ctx, generated.CreateRefreshTokenParams{ID: id, UserID: userID, TokenHash: token.Hash, ExpiresAt: pgtype.Timestamptz{Time: token.ExpiresAt, Valid: true}, FamilyID: familyID})
}

func refreshFamilyID(token entity.RefreshToken) string {
	if token.FamilyID != "" {
		return token.FamilyID
	}
	return token.ID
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
		return ErrRefreshTokenInactive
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
	familyID := old.FamilyID
	if !familyID.Valid {
		familyID = old.ID
	}
	if err := queries.CreateRefreshToken(ctx, generated.CreateRefreshTokenParams{ID: nextID, UserID: userID, TokenHash: next.Hash, ExpiresAt: pgtype.Timestamptz{Time: next.ExpiresAt, Valid: true}, FamilyID: familyID}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *authRepository) Revoke(ctx context.Context, userID, hash string) error {
	parsedUser, err := parseUUID(userID)
	if err != nil {
		return err
	}
	return generated.New(r.pool).RevokeRefreshTokenByUserAndHash(ctx, generated.RevokeRefreshTokenByUserAndHashParams{TokenHash: hash, UserID: parsedUser})
}

func (r *authRepository) RevokeAllForUser(ctx context.Context, userID string) error {
	parsedUser, err := parseUUID(userID)
	if err != nil {
		return err
	}
	return generated.New(r.pool).RevokeRefreshTokensByUserID(ctx, parsedUser)
}

func (r *authRepository) RevokeFamily(ctx context.Context, familyID string) error {
	parsedFamily, err := parseUUID(familyID)
	if err != nil {
		return err
	}
	return generated.New(r.pool).RevokeRefreshTokenFamily(ctx, parsedFamily)
}
