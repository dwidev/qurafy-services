package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	grouventity "qurafy-services/internal/group/entity"
)

// ---------------------------------------------------------------------------
// Groups
// ---------------------------------------------------------------------------

type groupRepository struct {
	pool *pgxpool.Pool
}

// NewGroupRepository builds the group store.
func NewGroupRepository(pool *pgxpool.Pool) GroupRepository {
	return &groupRepository{pool: pool}
}

func (r *groupRepository) Create(ctx context.Context, hostUserID, name string, mode grouventity.GroupMode, timezone string, startDate, targetDate time.Time) (GroupRecord, error) {
	host, err := parseUUID(hostUserID)
	if err != nil {
		return GroupRecord{}, err
	}

	row, err := generated.New(r.pool).CreateKhatamGroup(ctx, generated.CreateKhatamGroupParams{
		HostUserID:   host,
		Name:         name,
		Mode:         string(mode),
		HostTimezone: timezone,
		StartDate:    date(startDate),
		TargetDate:   date(targetDate),
	})
	if err != nil {
		return GroupRecord{}, err
	}

	return mapGroupRecord(row), nil
}

func (r *groupRepository) FindByID(ctx context.Context, id string) (GroupRecord, bool, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return GroupRecord{}, false, err
	}

	row, err := generated.New(r.pool).FindKhatamGroupByID(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return GroupRecord{}, false, nil
		}
		return GroupRecord{}, false, err
	}

	return mapGroupRecord(row), true, nil
}

func (r *groupRepository) LockForUpdate(ctx context.Context, id string) (GroupRecord, bool, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return GroupRecord{}, false, err
	}

	row, err := generated.New(r.pool).FindKhatamGroupByIDForUpdate(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return GroupRecord{}, false, nil
		}
		return GroupRecord{}, false, err
	}

	return mapGroupRecord(row), true, nil
}

func (r *groupRepository) CountActiveHostedBy(ctx context.Context, userID string) (int, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return 0, err
	}

	count, err := generated.New(r.pool).CountActiveGroupsHostedByUser(ctx, parsed)
	if err != nil {
		return 0, err
	}

	return int(count), nil
}

func (r *groupRepository) Start(ctx context.Context, id string) (GroupRecord, bool, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return GroupRecord{}, false, err
	}

	row, err := generated.New(r.pool).StartKhatamGroup(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return GroupRecord{}, false, nil
		}
		return GroupRecord{}, false, err
	}

	return mapGroupRecord(row), true, nil
}

func (r *groupRepository) UpdateIdentity(ctx context.Context, id string, name *string, targetDate *time.Time) (GroupRecord, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return GroupRecord{}, err
	}

	var target pgtype.Date
	if targetDate != nil {
		target = date(*targetDate)
	}

	row, err := generated.New(r.pool).UpdateKhatamGroupIdentity(ctx, generated.UpdateKhatamGroupIdentityParams{
		Name:       text(name),
		TargetDate: target,
		ID:         parsed,
	})
	if err != nil {
		return GroupRecord{}, err
	}

	return mapGroupRecord(row), nil
}

func (r *groupRepository) SetStatus(ctx context.Context, id string, status grouventity.GroupStatus) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}

	return generated.New(r.pool).SetKhatamGroupStatus(ctx, generated.SetKhatamGroupStatusParams{
		ID:     parsed,
		Status: string(status),
	})
}

func (r *groupRepository) TouchActivity(ctx context.Context, id string) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}

	return generated.New(r.pool).TouchKhatamGroupActivity(ctx, parsed)
}

func (r *groupRepository) ListIdleActive(ctx context.Context, before time.Time, limit int) ([]GroupRecord, error) {
	rows, err := generated.New(r.pool).ListIdleActiveGroups(ctx, generated.ListIdleActiveGroupsParams{
		LastActivityAt: timestamptz(before),
		Limit:          int32(limit),
	})
	if err != nil {
		return nil, err
	}

	out := make([]GroupRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapGroupRecord(row))
	}

	return out, nil
}

func (r *groupRepository) CompleteIfFinished(ctx context.Context, id string) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}

	return generated.New(r.pool).CompleteKhatamGroupIfFinished(ctx, parsed)
}

// ---------------------------------------------------------------------------
// Members
// ---------------------------------------------------------------------------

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

// ---------------------------------------------------------------------------
// Relay slots
// ---------------------------------------------------------------------------

type relaySlotRepository struct {
	pool *pgxpool.Pool
}

// NewRelaySlotRepository builds the relay portion store.
func NewRelaySlotRepository(pool *pgxpool.Pool) RelaySlotRepository {
	return &relaySlotRepository{pool: pool}
}

func (r *relaySlotRepository) CreateMany(ctx context.Context, groupID string, slots []RelaySlotRecord) error {
	if len(slots) == 0 {
		return nil
	}

	parsed, err := parseUUID(groupID)
	if err != nil {
		return err
	}

	// Bangun array JSONB satu per porsi; query sqlc membacanya lewat
	// jsonb_array_elements.
	payload, err := marshalSlots(slots)
	if err != nil {
		return err
	}

	return generated.New(r.pool).CreateRelaySlots(ctx, generated.CreateRelaySlotsParams{
		GroupID: parsed,
		Slots:   payload,
	})
}

func (r *relaySlotRepository) ListByGroup(ctx context.Context, groupID string) ([]RelaySlotRecord, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListRelaySlotsByGroup(ctx, parsed)
	if err != nil {
		return nil, err
	}

	return mapRelaySlots(rows), nil
}

func (r *relaySlotRepository) ListPaged(ctx context.Context, groupID string, status *string, onDate *time.Time, limit, offset int) ([]RelaySlotRecord, int, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return nil, 0, err
	}

	var dateParam pgtype.Date
	if onDate != nil {
		dateParam = date(*onDate)
	}

	rows, err := generated.New(r.pool).ListRelaySlotsPaged(ctx, generated.ListRelaySlotsPagedParams{
		GroupID: parsed,
		Status:  text(status),
		Date:    dateParam,
		Limit:   int32(limit),
		Offset:  int32(offset),
	})
	if err != nil {
		return nil, 0, err
	}

	total, err := generated.New(r.pool).CountRelaySlots(ctx, generated.CountRelaySlotsParams{
		GroupID: parsed,
		Status:  text(status),
		Date:    dateParam,
	})
	if err != nil {
		return nil, 0, err
	}

	return mapRelaySlots(rows), int(total), nil
}

func (r *relaySlotRepository) FindByID(ctx context.Context, groupID, slotID string) (RelaySlotRecord, bool, error) {
	group, err := parseUUID(groupID)
	if err != nil {
		return RelaySlotRecord{}, false, err
	}
	slot, err := parseUUID(slotID)
	if err != nil {
		return RelaySlotRecord{}, false, err
	}

	row, err := generated.New(r.pool).FindRelaySlotByID(ctx, generated.FindRelaySlotByIDParams{
		ID:      slot,
		GroupID: group,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return RelaySlotRecord{}, false, nil
		}
		return RelaySlotRecord{}, false, err
	}

	return mapRelaySlotRecord(row), true, nil
}

func (r *relaySlotRepository) Take(ctx context.Context, groupID, slotID, userID string) (RelaySlotRecord, bool, error) {
	group, err := parseUUID(groupID)
	if err != nil {
		return RelaySlotRecord{}, false, err
	}
	slot, err := parseUUID(slotID)
	if err != nil {
		return RelaySlotRecord{}, false, err
	}
	user, err := parseUUID(userID)
	if err != nil {
		return RelaySlotRecord{}, false, err
	}

	row, err := generated.New(r.pool).TakeRelaySlot(ctx, generated.TakeRelaySlotParams{
		ID:         slot,
		GroupID:    group,
		AssigneeID: user,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Sudah diambil orang lain atau tidak terbuka: 0 baris.
			return RelaySlotRecord{}, false, nil
		}
		return RelaySlotRecord{}, false, err
	}

	return mapRelaySlotRecord(row), true, nil
}

func (r *relaySlotRepository) ListOpen(ctx context.Context, groupID string, limit int) ([]RelaySlotRecord, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListOpenRelaySlots(ctx, generated.ListOpenRelaySlotsParams{
		GroupID: parsed,
		Limit:   int32(limit),
	})
	if err != nil {
		return nil, err
	}

	return mapRelaySlots(rows), nil
}

func (r *relaySlotRepository) CountOpen(ctx context.Context, groupID string) (int, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return 0, err
	}

	count, err := generated.New(r.pool).CountOpenRelaySlots(ctx, parsed)
	if err != nil {
		return 0, err
	}

	return int(count), nil
}

func (r *relaySlotRepository) MarkPastMissed(ctx context.Context, groupID string, before time.Time) error {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return err
	}

	return generated.New(r.pool).MarkPastRelaySlotsMissed(ctx, generated.MarkPastRelaySlotsMissedParams{
		GroupID:       parsed,
		ScheduledDate: date(before),
	})
}

func (r *relaySlotRepository) OpenMissed(ctx context.Context, groupID string, before time.Time) error {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return err
	}

	return generated.New(r.pool).OpenMissedRelaySlots(ctx, generated.OpenMissedRelaySlotsParams{
		GroupID:       parsed,
		ScheduledDate: date(before),
	})
}

func (r *relaySlotRepository) CountByStatus(ctx context.Context, groupID string) (map[grouventity.RelaySlotStatus]int, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).CountRelaySlotsByStatus(ctx, parsed)
	if err != nil {
		return nil, err
	}

	out := make(map[grouventity.RelaySlotStatus]int, len(rows))
	for _, row := range rows {
		out[grouventity.RelaySlotStatus(row.Status)] = int(row.Total)
	}

	return out, nil
}

func (r *relaySlotRepository) ListReadingsByAssignees(ctx context.Context, groupID string, assignees []string) ([]RelaySlotRecord, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return nil, err
	}
	parsedAssignees, err := parseUUIDs(assignees)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListMemberReadings(ctx, generated.ListMemberReadingsParams{
		GroupID: parsed,
		Column2: parsedAssignees,
	})
	if err != nil {
		return nil, err
	}

	out := make([]RelaySlotRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, relaySlotRecord{
			ID:            formatUUID(row.ID),
			GroupID:       groupID,
			DayNumber:     int(row.DayNumber),
			ScheduledDate: row.ScheduledDate.Time,
			SlotStart:     timeOfDayPtr(row.SlotStart, row.ScheduledDate.Time),
			SlotEnd:       timeOfDayPtr(row.SlotEnd, row.ScheduledDate.Time),
			StartSurah:    int(row.StartSurah),
			StartAyah:     int(row.StartAyah),
			EndSurah:      int(row.EndSurah),
			EndAyah:       int(row.EndAyah),
			Status:        grouventity.RelaySlotStatus(row.Status),
			CompletedAt:   timePtr(row.CompletedAt),
		})
	}

	return out, nil
}

func (r *relaySlotRepository) ListProgressPoints(ctx context.Context, groupID string, from, to time.Time) ([]ProgressPointRecord, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListGroupProgressPoints(ctx, generated.ListGroupProgressPointsParams{
		GroupID:         parsed,
		ScheduledDate:   date(from),
		ScheduledDate_2: date(to),
	})
	if err != nil {
		return nil, err
	}

	out := make([]ProgressPointRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, ProgressPointRecord{
			Date: dateOnlyString(row.ScheduledDate.Time),
			Done: int(row.Done),
		})
	}

	return out, nil
}

// ---------------------------------------------------------------------------
// Invites
// ---------------------------------------------------------------------------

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

// ---------------------------------------------------------------------------
// User search
// ---------------------------------------------------------------------------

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
		out = append(out, UserSearchRecord{ID: formatUUID(row.ID), Name: row.Name})
	}

	return out, nil
}

// mapRelaySlots memetakan sekumpulan baris porsi.
func mapRelaySlots(rows []generated.GroupRelaySlot) []RelaySlotRecord {
	out := make([]RelaySlotRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapRelaySlotRecord(row))
	}
	return out
}
