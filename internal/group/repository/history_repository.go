package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	grouventity "qurafy-services/internal/group/entity"
)

type historyRepository struct {
	pool *pgxpool.Pool
}

// NewHistoryRepository builds the history read store.
func NewHistoryRepository(pool *pgxpool.Pool) HistoryRepository {
	return &historyRepository{pool: pool}
}

// ListHistoryForUser mengembalikan grup yang pernah/sedang diikuti pemanggil
// selain grup aktif (§6.15), urut paling baru dulu.
func (r *historyRepository) ListHistoryForUser(ctx context.Context, userID string) ([]HistoryRow, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListGroupHistoryForUser(ctx, parsed)
	if err != nil {
		return nil, err
	}

	out := make([]HistoryRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, HistoryRow{
			GroupID:          formatUUID(row.ID),
			Group:            mapHistoryGroup(row.ID, row.HostUserID, row.Name, row.Mode, row.HostTimezone, row.StartDate.Time, row.TargetDate.Time, row.IsStarted, row.Status, row.LastActivityAt.Time),
			MembershipStatus: grouventity.MembershipStatus(row.MembershipStatus),
			MemberRole:       grouventity.MemberRole(row.MemberRole),
		})
	}

	return out, nil
}

// FindHistoryForUser mengembalikan satu grup riwayat bila pemanggil pesertanya.
func (r *historyRepository) FindHistoryForUser(ctx context.Context, groupID, userID string) (HistoryRow, bool, error) {
	user, err := parseUUID(userID)
	if err != nil {
		return HistoryRow{}, false, err
	}
	group, err := parseUUID(groupID)
	if err != nil {
		return HistoryRow{}, false, err
	}

	row, err := generated.New(r.pool).FindGroupHistoryForUser(ctx, generated.FindGroupHistoryForUserParams{
		UserID: user,
		ID:     group,
	})
	if err != nil {
		if err == pgx.ErrNoRows {
			return HistoryRow{}, false, nil
		}
		return HistoryRow{}, false, err
	}

	return HistoryRow{
		GroupID:          formatUUID(row.ID),
		Group:            mapHistoryGroup(row.ID, row.HostUserID, row.Name, row.Mode, row.HostTimezone, row.StartDate.Time, row.TargetDate.Time, row.IsStarted, row.Status, row.LastActivityAt.Time),
		MembershipStatus: grouventity.MembershipStatus(row.MembershipStatus),
		MemberRole:       grouventity.MemberRole(row.MemberRole),
	}, true, nil
}

// ListHistoryMembers mengembalikan semua anggota yang pernah ikut grup (§6.16).
func (r *historyRepository) ListHistoryMembers(ctx context.Context, groupID string) ([]MemberRow, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListGroupMembersAll(ctx, parsed)
	if err != nil {
		return nil, err
	}

	out := make([]MemberRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, memberRow{
			UserID:           formatUUID(row.UserID),
			Role:             grouventity.MemberRole(row.Role),
			ProgressVisible:  row.ProgressVisible,
			MembershipStatus: grouventity.MembershipStatus(row.MembershipStatus),
			JoinedAt:         row.JoinedAt.Time,
			Name:             row.Name,
		})
	}

	return out, nil
}

// ListHistoryMembersByGroupIDs mengembalikan semua anggota (aktif + keluar) untuk
// BANYAK grup sekaligus, dikelompokkan per group_id. Kartu riwayat membutuhkannya
// untuk memberCount, dan versi per-grupnya membuat satu query per baris (N+1).
func (r *historyRepository) ListHistoryMembersByGroupIDs(ctx context.Context, groupIDs []string) (map[string][]MemberRow, error) {
	out := make(map[string][]MemberRow, len(groupIDs))
	if len(groupIDs) == 0 {
		return out, nil
	}

	parsed, err := parseUUIDs(groupIDs)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListGroupMembersAllByGroupIDs(ctx, parsed)
	if err != nil {
		return nil, err
	}

	return groupHistoryMemberRows(rows), nil
}
