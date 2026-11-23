package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"qurafy-services/db/generated"
	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/pkg/database"
)

// txManager membungkus database.TxBeginner agar usecase cukup tahu RunInTx.
type txManager struct {
	beginner database.TxBeginner
}

// NewTxManager builds the group transaction runner.
func NewTxManager(beginner database.TxBeginner) TxManager {
	return &txManager{beginner: beginner}
}

func (m *txManager) RunInTx(ctx context.Context, fn func(GroupTx) error) error {
	txn, err := m.beginner.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("begin group tx: %w", err)
	}

	defer func() {
		_ = txn.Rollback(ctx)
	}()

	if err := fn(newGroupTx(txn.PgxTx())); err != nil {
		return err
	}

	return txn.Commit(ctx)
}

// groupTx menjalankan operasi grup di dalam satu transaksi.
type groupTx struct {
	q *generated.Queries
}

func newGroupTx(conn pgx.Tx) GroupTx {
	return &groupTx{q: generated.New(conn)}
}

func (t *groupTx) CreateGroup(ctx context.Context, hostUserID, name string, mode grouventity.GroupMode, timezone string, startDate, targetDate time.Time, isScheduled bool, rangeStartSurah, rangeStartAyah int) (GroupRecord, error) {
	host, err := parseUUID(hostUserID)
	if err != nil {
		return GroupRecord{}, err
	}

	row, err := t.q.CreateKhatamGroup(ctx, generated.CreateKhatamGroupParams{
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

func (t *groupTx) CreateMember(ctx context.Context, groupID, userID string, role grouventity.MemberRole, progressVisible bool) (MemberRecord, error) {
	group, err := parseUUID(groupID)
	if err != nil {
		return MemberRecord{}, err
	}
	user, err := parseUUID(userID)
	if err != nil {
		return MemberRecord{}, err
	}

	row, err := t.q.CreateGroupMember(ctx, generated.CreateGroupMemberParams{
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

func (t *groupTx) CreateRelaySlots(ctx context.Context, groupID string, slots []RelaySlotRecord) error {
	if len(slots) == 0 {
		return nil
	}

	parsed, err := parseUUID(groupID)
	if err != nil {
		return err
	}

	payload, err := marshalSlots(slots)
	if err != nil {
		return err
	}

	return t.q.CreateRelaySlots(ctx, generated.CreateRelaySlotsParams{
		GroupID: parsed,
		Slots:   payload,
	})
}

func (t *groupTx) LockGroup(ctx context.Context, id string) (GroupRecord, bool, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return GroupRecord{}, false, err
	}

	row, err := t.q.FindKhatamGroupByIDForUpdate(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return GroupRecord{}, false, nil
		}
		return GroupRecord{}, false, err
	}

	return mapGroupRecord(row), true, nil
}

func (t *groupTx) StartGroup(ctx context.Context, id string, startDate time.Time) (GroupRecord, bool, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return GroupRecord{}, false, err
	}

	row, err := t.q.StartKhatamGroupAt(ctx, generated.StartKhatamGroupAtParams{
		StartDate: date(startDate),
		ID:        parsed,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return GroupRecord{}, false, nil
		}
		return GroupRecord{}, false, err
	}

	return mapGroupRecord(row), true, nil
}

func (t *groupTx) CountActiveTx(ctx context.Context, groupID string) (int, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return 0, err
	}

	count, err := t.q.CountActiveMembers(ctx, parsed)
	if err != nil {
		return 0, err
	}

	return int(count), nil
}

func (t *groupTx) FindMembershipTx(ctx context.Context, groupID, userID string) (MemberRecord, bool, error) {
	group, err := parseUUID(groupID)
	if err != nil {
		return MemberRecord{}, false, err
	}
	user, err := parseUUID(userID)
	if err != nil {
		return MemberRecord{}, false, err
	}

	row, err := t.q.FindMembership(ctx, generated.FindMembershipParams{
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

func (t *groupTx) AcceptPendingTx(ctx context.Context, groupID, userID string) (MemberRecord, bool, error) {
	group, err := parseUUID(groupID)
	if err != nil {
		return MemberRecord{}, false, err
	}
	user, err := parseUUID(userID)
	if err != nil {
		return MemberRecord{}, false, err
	}

	row, err := t.q.AcceptMembership(ctx, generated.AcceptMembershipParams{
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

// ReactivateLeftTx mengangkat keanggotaan 'left' kembali jadi 'active' memakai
// baris yang sama. Dipakai join via kode saat pengguna pernah keluar, agar
// tidak menabrak UNIQUE(group_id, user_id).
func (t *groupTx) ReactivateLeftTx(ctx context.Context, groupID, userID string) (MemberRecord, bool, error) {
	group, err := parseUUID(groupID)
	if err != nil {
		return MemberRecord{}, false, err
	}
	user, err := parseUUID(userID)
	if err != nil {
		return MemberRecord{}, false, err
	}

	row, err := t.q.ReactivateMembership(ctx, generated.ReactivateMembershipParams{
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

// DeletePendingTx menghapus permanen baris pending (belum ACC) sebuah grup di
// dalam transaksi. Dipakai force start: mereka yang tak menyatakan terima.
func (t *groupTx) DeletePendingTx(ctx context.Context, groupID string) (int, error) {
	group, err := parseUUID(groupID)
	if err != nil {
		return 0, err
	}

	affected, err := t.q.DeletePendingMembers(ctx, group)
	if err != nil {
		return 0, err
	}
	return int(affected), nil
}

// slotJSON adalah bentuk JSON per porsi yang dibaca CreateRelaySlots.
type slotJSON struct {
	AssigneeID    string `json:"assignee_id"`
	DayNumber     int    `json:"day_number"`
	ScheduledDate string `json:"scheduled_date"`
	SlotStart     string `json:"slot_start"`
	SlotEnd       string `json:"slot_end"`
	StartSurah    int    `json:"start_surah"`
	StartAyah     int    `json:"start_ayah"`
	EndSurah      int    `json:"end_surah"`
	EndAyah       int    `json:"end_ayah"`
	Status        string `json:"status"`
	OpenForRelay  bool   `json:"open_for_relay"`
}

func marshalSlots(slots []RelaySlotRecord) ([]byte, error) {
	items := make([]slotJSON, 0, len(slots))
	for _, slot := range slots {
		item := slotJSON{
			DayNumber:     slot.DayNumber,
			ScheduledDate: slot.ScheduledDate.Format("2006-01-02"),
			StartSurah:    slot.StartSurah,
			StartAyah:     slot.StartAyah,
			EndSurah:      slot.EndSurah,
			EndAyah:       slot.EndAyah,
			Status:        string(slot.Status),
			OpenForRelay:  slot.OpenForRelay,
		}
		if slot.AssigneeID != nil {
			item.AssigneeID = *slot.AssigneeID
		}
		if slot.SlotStart != nil {
			item.SlotStart = slot.SlotStart.Format("15:04:05")
		}
		if slot.SlotEnd != nil {
			item.SlotEnd = slot.SlotEnd.Format("15:04:05")
		}
		items = append(items, item)
	}
	return json.Marshal(items)
}
