package repository

import (
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"qurafy-services/db/generated"
	"qurafy-services/internal/auth/entity"
)

func parseUUID(value string) (pgtype.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return pgtype.UUID{}, err
	}
	return pgtype.UUID{Bytes: id, Valid: true}, nil
}

func mapUser(user generated.User, err error) (entity.User, error) {
	if err != nil {
		return entity.User{}, err
	}
	var image *string
	if user.Image.Valid {
		image = &user.Image.String
	}
	return entity.User{ID: uuid.UUID(user.ID.Bytes).String(), FirebaseUID: user.FirebaseUid, Name: user.Name, Email: user.Email, Image: image}, nil
}

func mapRefresh(row generated.RefreshToken) entity.RefreshToken {
	var revoked *time.Time
	if row.RevokedAt.Valid {
		revoked = &row.RevokedAt.Time
	}
	familyID := ""
	if row.FamilyID.Valid {
		familyID = uuid.UUID(row.FamilyID.Bytes).String()
	}
	return entity.RefreshToken{ID: uuid.UUID(row.ID.Bytes).String(), UserID: uuid.UUID(row.UserID.Bytes).String(), Hash: row.TokenHash, FamilyID: familyID, ExpiresAt: row.ExpiresAt.Time, RevokedAt: revoked}
}

func text(value *string) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *value, Valid: true}
}
