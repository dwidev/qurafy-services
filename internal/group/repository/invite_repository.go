package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
)

type inviteRepository struct {
	pool *pgxpool.Pool
}

// NewInviteRepository builds the invite store.
func NewInviteRepository(pool *pgxpool.Pool) InviteRepository {
	return &inviteRepository{pool: pool}
}

func (r *inviteRepository) Create(ctx context.Context, groupID, code, tokenHash string, expiresAt time.Time) (InviteRecord, error) {
	group, err := parseUUID(groupID)
	if err != nil {
		return InviteRecord{}, err
	}

	row, err := generated.New(r.pool).CreateGroupInvite(ctx, generated.CreateGroupInviteParams{
		GroupID:   group,
		Code:      code,
		TokenHash: tokenHash,
		ExpiresAt: timestamptz(expiresAt),
	})
	if err != nil {
		return InviteRecord{}, err
	}

	return mapInviteRecord(row), nil
}

func (r *inviteRepository) FindLatestByGroup(ctx context.Context, groupID string) (InviteRecord, bool, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return InviteRecord{}, false, err
	}

	row, err := generated.New(r.pool).FindActiveInviteByGroup(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return InviteRecord{}, false, nil
		}
		return InviteRecord{}, false, err
	}

	return mapInviteRecord(row), true, nil
}

func (r *inviteRepository) FindByCode(ctx context.Context, code string) (InviteRecord, bool, error) {
	row, err := generated.New(r.pool).FindInviteByCode(ctx, code)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return InviteRecord{}, false, nil
		}
		return InviteRecord{}, false, err
	}

	return mapInviteRecord(row), true, nil
}

func (r *inviteRepository) Close(ctx context.Context, inviteID string) (InviteRecord, bool, error) {
	parsed, err := parseUUID(inviteID)
	if err != nil {
		return InviteRecord{}, false, err
	}

	row, err := generated.New(r.pool).CloseGroupInvite(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return InviteRecord{}, false, nil
		}
		return InviteRecord{}, false, err
	}

	return mapInviteRecord(row), true, nil
}

func (r *inviteRepository) Reopen(ctx context.Context, inviteID string) (InviteRecord, bool, error) {
	parsed, err := parseUUID(inviteID)
	if err != nil {
		return InviteRecord{}, false, err
	}

	row, err := generated.New(r.pool).ReopenGroupInvite(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return InviteRecord{}, false, nil
		}
		return InviteRecord{}, false, err
	}

	return mapInviteRecord(row), true, nil
}

type userSearchRepository struct {
	pool *pgxpool.Pool
}

// NewUserSearchRepository builds the invite user-search store.
func NewUserSearchRepository(pool *pgxpool.Pool) UserSearchRepository {
	return &userSearchRepository{pool: pool}
}

func (r *userSearchRepository) SearchForInvite(ctx context.Context, query string, excludeIDs []string, limit int) ([]UserSearchRecord, error) {
	excluded, err := parseUUIDs(excludeIDs)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).SearchUsersForInvite(ctx, generated.SearchUsersForInviteParams{
		Query:      pgtype.Text{String: query, Valid: true},
		ExcludeIds: excluded,
		Limit:      int32(limit),
	})
	if err != nil {
		return nil, err
	}

	out := make([]UserSearchRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, UserSearchRecord{ID: formatUUID(row.ID), Name: row.Name, Image: textPtr(row.Image)})
	}

	return out, nil
}
