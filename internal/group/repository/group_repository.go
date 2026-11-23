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

type groupRepository struct {
	pool *pgxpool.Pool
}

// NewGroupRepository builds the group store.
func NewGroupRepository(pool *pgxpool.Pool) GroupRepository {
	return &groupRepository{pool: pool}
}

func (r *groupRepository) Create(ctx context.Context, hostUserID, name string, mode grouventity.GroupMode, timezone string, startDate, targetDate time.Time, isScheduled bool, rangeStartSurah, rangeStartAyah int) (GroupRecord, error) {
	host, err := parseUUID(hostUserID)
	if err != nil {
		return GroupRecord{}, err
	}

	row, err := generated.New(r.pool).CreateKhatamGroup(ctx, generated.CreateKhatamGroupParams{
		HostUserID:      host,
		Name:            name,
		Mode:            string(mode),
		HostTimezone:    timezone,
		StartDate:       date(startDate),
		TargetDate:      date(targetDate),
		IsScheduled:     isScheduled,
		RangeStartSurah: int32(rangeStartSurah),
		RangeStartAyah:  int32(rangeStartAyah),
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

func (r *groupRepository) ListActiveStartedGroups(ctx context.Context, limit int) ([]GroupRecord, error) {
	rows, err := generated.New(r.pool).ListActiveStartedGroups(ctx, int32(limit))
	if err != nil {
		return nil, err
	}

	out := make([]GroupRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapGroupRecord(row))
	}

	return out, nil
}

func (r *groupRepository) CompleteIfFinished(ctx context.Context, id string) (bool, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return false, err
	}

	completed, err := generated.New(r.pool).CompleteKhatamGroupIfFinished(ctx, parsed)
	if err != nil {
		return false, err
	}

	// true berarti transisi active → completed benar-benar terjadi sekarang;
	// false berarti grup bukan 'active' lagi atau masih ada porsi belum 'done'.
	return completed, nil
}

func (r *groupRepository) CompleteIfTargetDatePassed(ctx context.Context, id string, today time.Time) (bool, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return false, err
	}

	completed, err := generated.New(r.pool).CompleteKhatamGroupAtTargetDate(ctx, generated.CompleteKhatamGroupAtTargetDateParams{
		ID:    parsed,
		Today: date(today),
	})
	if err != nil {
		return false, err
	}

	return completed, nil
}

func (r *groupRepository) Delete(ctx context.Context, id string) (bool, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return false, err
	}

	rows, err := generated.New(r.pool).DeleteKhatamGroup(ctx, parsed)
	if err != nil {
		return false, err
	}

	return rows > 0, nil
}
