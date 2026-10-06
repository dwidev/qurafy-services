package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	grouventity "qurafy-services/internal/group/entity"
)

type memberRepository struct {
	pool *pgxpool.Pool
}

// NewMemberRepository builds the membership store.
func NewMemberRepository(pool *pgxpool.Pool) MemberRepository {
	return &memberRepository{pool: pool}
}

func (r *memberRepository) Create(ctx context.Context, groupID, userID string, role grouventity.MemberRole, progressVisible bool) (MemberRecord, error) {
	group, err := parseUUID(groupID)
	if err != nil {
		return MemberRecord{}, err
	}
	user, err := parseUUID(userID)
	if err != nil {
		return MemberRecord{}, err
	}

	row, err := generated.New(r.pool).CreateGroupMember(ctx, generated.CreateGroupMemberParams{
		GroupID:         group,
		UserID:          user,
		Role:            string(role),
		ProgressVisible: progressVisible,
	})
	if err != nil {
		return MemberRecord{}, err
	}

	return mapMemberRecord(row), nil
}

func (r *memberRepository) FindActiveByUser(ctx context.Context, userID string) (MemberRecord, bool, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return MemberRecord{}, false, err
	}

	row, err := generated.New(r.pool).FindActiveMembership(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return MemberRecord{}, false, nil
		}
		return MemberRecord{}, false, err
	}

	return mapMemberRecord(row), true, nil
}

func (r *memberRepository) Find(ctx context.Context, groupID, userID string) (MemberRecord, bool, error) {
	group, err := parseUUID(groupID)
	if err != nil {
		return MemberRecord{}, false, err
	}
	user, err := parseUUID(userID)
	if err != nil {
		return MemberRecord{}, false, err
	}

	row, err := generated.New(r.pool).FindMembership(ctx, generated.FindMembershipParams{
		GroupID: group,
		UserID:  user,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return MemberRecord{}, false, nil
		}
		return MemberRecord{}, false, err
	}

	return mapMemberRecord(row), true, nil
}

func (r *memberRepository) ListActive(ctx context.Context, groupID string) ([]MemberRow, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListActiveMemberRows(ctx, parsed)
	if err != nil {
		return nil, err
	}

	out := make([]MemberRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapMemberRow(row))
	}

	return out, nil
}

func (r *memberRepository) CountActive(ctx context.Context, groupID string) (int, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return 0, err
	}

	count, err := generated.New(r.pool).CountActiveMembers(ctx, parsed)
	if err != nil {
		return 0, err
	}

	return int(count), nil
}

func (r *memberRepository) SetVisibility(ctx context.Context, groupID, userID string, visible bool) error {
	group, err := parseUUID(groupID)
	if err != nil {
		return err
	}
	user, err := parseUUID(userID)
	if err != nil {
		return err
	}

	return generated.New(r.pool).UpdateMemberVisibility(ctx, generated.UpdateMemberVisibilityParams{
		GroupID:         group,
		UserID:          user,
		ProgressVisible: visible,
	})
}

func (r *memberRepository) Leave(ctx context.Context, groupID, userID string) error {
	group, err := parseUUID(groupID)
	if err != nil {
		return err
	}
	user, err := parseUUID(userID)
	if err != nil {
		return err
	}

	return generated.New(r.pool).LeaveGroup(ctx, generated.LeaveGroupParams{
		GroupID: group,
		UserID:  user,
	})
}

func (r *memberRepository) PromoteOldestToHost(ctx context.Context, groupID string) error {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return err
	}

	return generated.New(r.pool).PromoteOldestMemberToHost(ctx, parsed)
}

func (r *memberRepository) ReassignHost(ctx context.Context, groupID, newHostUserID string) error {
	group, err := parseUUID(groupID)
	if err != nil {
		return err
	}
	host, err := parseUUID(newHostUserID)
	if err != nil {
		return err
	}

	return generated.New(r.pool).ReassignGroupHost(ctx, generated.ReassignGroupHostParams{
		ID:         group,
		HostUserID: host,
	})
}

func (r *memberRepository) ListActiveUserIDs(ctx context.Context, groupID string) ([]string, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListUserIDsInGroup(ctx, parsed)
	if err != nil {
		return nil, err
	}

	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, formatUUID(row))
	}

	return ids, nil
}
