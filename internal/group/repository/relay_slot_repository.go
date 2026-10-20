package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	grouventity "qurafy-services/internal/group/entity"
)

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

	// Satu INSERT untuk seluruh porsi; query sqlc membacanya lewat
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

// ListByGroupIDs mengambil porsi BANYAK grup dalam satu query lalu
// mengelompokkannya per group_id. Tab riwayat memakainya untuk menghitung
// progres per-anggota tanpa satu query per grup (N+1).
func (r *relaySlotRepository) ListByGroupIDs(ctx context.Context, groupIDs []string) (map[string][]RelaySlotRecord, error) {
	out := make(map[string][]RelaySlotRecord, len(groupIDs))
	if len(groupIDs) == 0 {
		return out, nil
	}

	parsed, err := parseUUIDs(groupIDs)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListRelaySlotsByGroupIDs(ctx, parsed)
	if err != nil {
		return nil, err
	}

	return groupRelaySlots(rows), nil
}

// CountsByStatusForGroupIDs menghitung sebaran status porsi untuk BANYAK grup
// dalam satu query, dikelompokkan per group_id. Melayani sekaligus total porsi
// dan porsi tuntas pada kartu riwayat.
func (r *relaySlotRepository) CountsByStatusForGroupIDs(ctx context.Context, groupIDs []string) (map[string]map[grouventity.RelaySlotStatus]int, error) {
	out := make(map[string]map[grouventity.RelaySlotStatus]int, len(groupIDs))
	if len(groupIDs) == 0 {
		return out, nil
	}

	parsed, err := parseUUIDs(groupIDs)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).CountRelaySlotsByStatusForGroupIDs(ctx, parsed)
	if err != nil {
		return nil, err
	}

	return groupRelaySlotCounts(rows), nil
}

func (r *relaySlotRepository) ListPaged(ctx context.Context, groupID string, filter RelaySlotListFilter, limit, offset int) ([]RelaySlotRecord, int, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return nil, 0, err
	}

	var dateParam pgtype.Date
	if filter.OnDate != nil {
		dateParam = date(*filter.OnDate)
	}

	var mineParam pgtype.UUID
	if filter.MineUserID != "" {
		mineParam, err = parseUUID(filter.MineUserID)
		if err != nil {
			return nil, 0, err
		}
	}

	// ViewerID hanya bermakna bersama cut-off lampau: keduanya diset oleh
	// pemanggil papan "terbuka" (§3.20.4). Bila salah satu kosong, predikat
	// pengecualian tak aktif (narg NULL) sehingga perilaku lama utuh.
	var viewerParam pgtype.UUID
	if filter.ViewerID != "" {
		viewerParam, err = parseUUID(filter.ViewerID)
		if err != nil {
			return nil, 0, err
		}
	}

	var excludePastParam pgtype.Date
	if filter.ExcludePastMineBefore != nil {
		excludePastParam = date(*filter.ExcludePastMineBefore)
	}

	rows, err := generated.New(r.pool).ListRelaySlotsPaged(ctx, generated.ListRelaySlotsPagedParams{
		GroupID:               parsed,
		Status:                text(filter.Status),
		Date:                  dateParam,
		OpenOnly:              filter.OpenOnly,
		MineUserID:            mineParam,
		NewestFirst:           filter.NewestFirst,
		Limit:                 int32(limit),
		Offset:                int32(offset),
		ViewerID:              viewerParam,
		ExcludePastMineBefore: excludePastParam,
	})
	if err != nil {
		return nil, 0, err
	}

	total, err := generated.New(r.pool).CountRelaySlots(ctx, generated.CountRelaySlotsParams{
		GroupID:               parsed,
		Status:                text(filter.Status),
		Date:                  dateParam,
		OpenOnly:              filter.OpenOnly,
		MineUserID:            mineParam,
		ViewerID:              viewerParam,
		ExcludePastMineBefore: excludePastParam,
	})
	if err != nil {
		return nil, 0, err
	}

	// Baris halaman sudah membawa identitas pemegang (JOIN users), jadi tak ada
	// query susulan per porsi (N+1) maupun tarikan roster penuh.
	out := make([]RelaySlotRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapRelaySlotPagedRow(row))
	}

	return out, int(total), nil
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

func (r *relaySlotRepository) FindByIDForUpdate(ctx context.Context, groupID, slotID string) (RelaySlotRecord, bool, error) {
	group, err := parseUUID(groupID)
	if err != nil {
		return RelaySlotRecord{}, false, err
	}
	slot, err := parseUUID(slotID)
	if err != nil {
		return RelaySlotRecord{}, false, err
	}

	row, err := generated.New(r.pool).FindRelaySlotByIDForUpdate(ctx, generated.FindRelaySlotByIDForUpdateParams{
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

func (r *relaySlotRepository) MarkDone(ctx context.Context, groupID, slotID string) (RelaySlotRecord, bool, error) {
	group, err := parseUUID(groupID)
	if err != nil {
		return RelaySlotRecord{}, false, err
	}
	slot, err := parseUUID(slotID)
	if err != nil {
		return RelaySlotRecord{}, false, err
	}

	row, err := generated.New(r.pool).MarkRelaySlotDone(ctx, generated.MarkRelaySlotDoneParams{
		ID:      slot,
		GroupID: group,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Tak berstatus scheduled|taken|missed: sudah done atau tak ada.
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

func (r *relaySlotRepository) ListSlotHoldersByGroup(ctx context.Context, groupID string) (map[string]string, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListRelaySlotHoldersByGroup(ctx, parsed)
	if err != nil {
		return nil, err
	}

	out := make(map[string]string, len(rows))
	for _, row := range rows {
		out[formatUUID(row.ID)] = formatUUID(row.AssigneeID)
	}

	return out, nil
}

func (r *relaySlotRepository) ListSlotsScheduledOnDate(ctx context.Context, groupID string, onDate time.Time) ([]RelaySlotRecord, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListSlotsScheduledOnDate(ctx, generated.ListSlotsScheduledOnDateParams{
		GroupID: parsed,
		Column2: date(onDate),
	})
	if err != nil {
		return nil, err
	}

	return mapRelaySlots(rows), nil
}

func (r *relaySlotRepository) ListOverdueSlotsBefore(ctx context.Context, groupID string, before time.Time) ([]RelaySlotRecord, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListOverdueSlotsBefore(ctx, generated.ListOverdueSlotsBeforeParams{
		GroupID: parsed,
		Column2: date(before),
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

// CountOpenForViewer menghitung porsi terbuka "yang bisa dibantu" viewer: porsi
// terbuka, kecuali lampau (scheduled_date < before) yang masih dipegang viewer
// sendiri. Cermin persis papan ?status=open — lihat query-nya.
func (r *relaySlotRepository) CountOpenForViewer(ctx context.Context, groupID, viewerID string, before time.Time) (int, error) {
	parsedGroup, err := parseUUID(groupID)
	if err != nil {
		return 0, err
	}

	parsedViewer, err := parseUUID(viewerID)
	if err != nil {
		return 0, err
	}

	count, err := generated.New(r.pool).CountOpenRelaySlotsForViewer(ctx, generated.CountOpenRelaySlotsForViewerParams{
		GroupID:               parsedGroup,
		ExcludePastMineBefore: date(before),
		ViewerID:              parsedViewer,
	})
	if err != nil {
		return 0, err
	}

	return int(count), nil
}

// ExistsOpenAfter melaporkan apakah ada porsi terbuka pada tanggal > after —
// cermin hasOpenFutureSlot (§6.6b). Satu boolean lewat EXISTS.
func (r *relaySlotRepository) ExistsOpenAfter(ctx context.Context, groupID string, after time.Time) (bool, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return false, err
	}

	exists, err := generated.New(r.pool).ExistsOpenRelaySlotAfter(ctx, generated.ExistsOpenRelaySlotAfterParams{
		GroupID: parsed,
		After:   date(after),
	})
	if err != nil {
		return false, err
	}

	return exists, nil
}

// CountSummary menghitung agregat SELURUH grup dalam satu query (total porsi,
// yang 'done', yang terbuka) — sumber header papan giliran. Bukan turunan dari
// satu halaman, dan sengaja tak mengikuti filter papan.
func (r *relaySlotRepository) CountSummary(ctx context.Context, groupID string) (grouventity.RelaySlotsSummary, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return grouventity.RelaySlotsSummary{}, err
	}

	row, err := generated.New(r.pool).CountRelaySlotsSummary(ctx, parsed)
	if err != nil {
		return grouventity.RelaySlotsSummary{}, err
	}

	return grouventity.RelaySlotsSummary{
		TotalSlots: int(row.Total),
		DoneSlots:  int(row.Done),
		OpenSlots:  int(row.Open),
	}, nil
}

func (r *relaySlotRepository) ProgressByAssignee(ctx context.Context, groupID string) (map[string]int, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).CountRelaySlotsByAssignee(ctx, parsed)
	if err != nil {
		return nil, err
	}

	out := make(map[string]int, len(rows))
	for _, row := range rows {
		if !row.AssigneeID.Valid || row.Total <= 0 {
			continue
		}
		out[formatUUID(row.AssigneeID)] = int(row.Done) * 100 / int(row.Total)
	}

	return out, nil
}

func (r *relaySlotRepository) ProgressByAssigneeForGroupIDs(ctx context.Context, groupIDs []string) (map[string]map[string]int, error) {
	out := make(map[string]map[string]int, len(groupIDs))
	if len(groupIDs) == 0 {
		return out, nil
	}

	parsedGroupIDs, err := parseUUIDs(groupIDs)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).CountRelaySlotsByAssigneeForGroupIDs(ctx, parsedGroupIDs)
	if err != nil {
		return nil, err
	}

	for _, row := range rows {
		if !row.GroupID.Valid || !row.AssigneeID.Valid || row.Total <= 0 {
			continue
		}
		groupID := formatUUID(row.GroupID)
		userID := formatUUID(row.AssigneeID)
		if out[groupID] == nil {
			out[groupID] = map[string]int{}
		}
		out[groupID][userID] = int(row.Done) * 100 / int(row.Total)
	}

	return out, nil
}

func (r *relaySlotRepository) MemberReadingStats(ctx context.Context, groupID string) (map[string]MemberReadingStats, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).SumMemberReadingStatsByAssignee(ctx, parsed)
	if err != nil {
		return nil, err
	}

	out := make(map[string]MemberReadingStats, len(rows))
	for _, row := range rows {
		if !row.AssigneeID.Valid {
			continue
		}
		out[formatUUID(row.AssigneeID)] = MemberReadingStats{
			AssigneeID: formatUUID(row.AssigneeID),
			Taken:      int(row.Taken),
			Done:       int(row.Done),
			VersesRead: int(row.VersesRead),
		}
	}

	return out, nil
}

func (r *relaySlotRepository) ListDoneDates(ctx context.Context, groupID string) ([]time.Time, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListDoneDatesByGroup(ctx, parsed)
	if err != nil {
		return nil, err
	}

	out := make([]time.Time, 0, len(rows))
	for _, d := range rows {
		if d.Valid {
			out = append(out, d.Time)
		}
	}
	return out, nil
}

func (r *relaySlotRepository) CountDoneAndEarliest(ctx context.Context, groupID string) (done int, earliest time.Time, err error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return 0, time.Time{}, err
	}

	row, err := generated.New(r.pool).CountDoneAndEarliestByGroup(ctx, parsed)
	if err != nil {
		return 0, time.Time{}, err
	}

	earliest = time.Time{}
	if row.Earliest.Valid {
		earliest = row.Earliest.Time
	}
	return int(row.Done), earliest, nil
}

func (r *relaySlotRepository) ListMyPendingOnOrBefore(ctx context.Context, groupID, assigneeID string, before time.Time) ([]RelaySlotRecord, error) {
	parsedGroup, err := parseUUID(groupID)
	if err != nil {
		return nil, err
	}
	parsedAssignee, err := parseUUID(assigneeID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListMyPendingRelaySlots(ctx, generated.ListMyPendingRelaySlotsParams{
		GroupID:       parsedGroup,
		AssigneeID:    parsedAssignee,
		ScheduledDate: date(before),
	})
	if err != nil {
		return nil, err
	}

	return mapRelaySlots(rows), nil
}

func (r *relaySlotRepository) ListBoardOnOrAfter(ctx context.Context, groupID, viewerID string, onOrAfter time.Time, limit int) ([]RelaySlotRecord, error) {
	parsedGroup, err := parseUUID(groupID)
	if err != nil {
		return nil, err
	}
	parsedViewer, err := parseUUID(viewerID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListBoardRelaySlotsOnOrAfter(ctx, generated.ListBoardRelaySlotsOnOrAfterParams{
		GroupID:       parsedGroup,
		AssigneeID:    parsedViewer,
		ScheduledDate: date(onOrAfter),
		Limit:         int32(limit),
	})
	if err != nil {
		return nil, err
	}

	out := make([]RelaySlotRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapRelaySlotBoardRow(row))
	}
	return out, nil
}

func (r *relaySlotRepository) ListMyUpcomingAfter(ctx context.Context, groupID, assigneeID string, after time.Time, limit int) ([]RelaySlotRecord, error) {
	parsedGroup, err := parseUUID(groupID)
	if err != nil {
		return nil, err
	}
	parsedAssignee, err := parseUUID(assigneeID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListMyUpcomingRelaySlots(ctx, generated.ListMyUpcomingRelaySlotsParams{
		GroupID:       parsedGroup,
		AssigneeID:    parsedAssignee,
		ScheduledDate: date(after),
		Limit:         int32(limit),
	})
	if err != nil {
		return nil, err
	}

	out := make([]RelaySlotRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapRelaySlotUpcomingRow(row))
	}
	return out, nil
}

func (r *relaySlotRepository) SettleRelayDeadlines(ctx context.Context, groupID string, before time.Time) error {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return err
	}

	return generated.New(r.pool).SettleRelayDeadlines(ctx, generated.SettleRelayDeadlinesParams{
		GroupID:       parsed,
		ScheduledDate: date(before),
	})
}

func (r *relaySlotRepository) OpenSlotsByAssignee(ctx context.Context, groupID, assigneeID string) error {
	parsedGroup, err := parseUUID(groupID)
	if err != nil {
		return err
	}
	parsedAssignee, err := parseUUID(assigneeID)
	if err != nil {
		return err
	}

	return generated.New(r.pool).OpenSlotsByAssignee(ctx, generated.OpenSlotsByAssigneeParams{
		GroupID:    parsedGroup,
		AssigneeID: parsedAssignee,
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

func (r *relaySlotRepository) CountHeldByStatus(ctx context.Context, groupID, assigneeID string) (int, int, error) {
	parsedGroup, err := parseUUID(groupID)
	if err != nil {
		return 0, 0, err
	}
	parsedAssignee, err := parseUUID(assigneeID)
	if err != nil {
		return 0, 0, err
	}

	row, err := generated.New(r.pool).CountMyRelaySlots(ctx, generated.CountMyRelaySlotsParams{
		GroupID:    parsedGroup,
		AssigneeID: parsedAssignee,
	})
	if err != nil {
		return 0, 0, err
	}

	return int(row.Total), int(row.Done), nil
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

// mapRelaySlots memetakan sekumpulan baris porsi.
func mapRelaySlots(rows []generated.GroupRelaySlot) []RelaySlotRecord {
	out := make([]RelaySlotRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapRelaySlotRecord(row))
	}
	return out
}

func (r *relaySlotRepository) ReassignRemaining(ctx context.Context, groupID string, updates []RelaySlotUpdate) error {
	if len(updates) == 0 {
		return nil
	}

	parsed, err := parseUUID(groupID)
	if err != nil {
		return err
	}

	payload, err := marshalSlotUpdates(updates)
	if err != nil {
		return err
	}

	return generated.New(r.pool).ReassignRelaySlots(ctx, generated.ReassignRelaySlotsParams{
		GroupID: parsed,
		Slots:   payload,
	})
}

// ReplaceFutureSlots membangun ulang grid porsi setelah afterDate: menghapus
// porsi belum-selesai di rentang itu, lalu menyisipkan newSlots. Dijalankan
// dalam SATU transaksi agar papan tidak pernah memperlihatkan grid kosong
// separuh jalan (bila INSERT gagal, DELETE ikut di-rollback).
//
// Porsi 'done' dan porsi pada/sebelum afterDate tidak disentuh — DELETE-nya
// sudah membatasi scheduled_date > after_date AND status <> 'done'. Porsi
// 'scheduled' dan 'taken' masa depan ikut dihapus (belum ada bacaan berjalan).
//
// newSlots kosong berarti hanya menghapus (grid masa depan dikosongkan).
func (r *relaySlotRepository) ReplaceFutureSlots(ctx context.Context, groupID string, afterDate time.Time, newSlots []RelaySlotRecord) error {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return err
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	q := generated.New(tx)

	if _, err := q.DeleteFutureRelaySlots(ctx, generated.DeleteFutureRelaySlotsParams{
		GroupID:   parsed,
		AfterDate: date(afterDate),
	}); err != nil {
		return err
	}

	if len(newSlots) > 0 {
		payload, err := marshalSlots(newSlots)
		if err != nil {
			return err
		}
		if err := q.CreateRelaySlots(ctx, generated.CreateRelaySlotsParams{
			GroupID: parsed,
			Slots:   payload,
		}); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

// slotUpdateJSON adalah bentuk JSON per porsi yang dibaca ReassignRelaySlots.
type slotUpdateJSON struct {
	ID           string `json:"id"`
	AssigneeID   string `json:"assignee_id"`
	StartSurah   int    `json:"start_surah"`
	StartAyah    int    `json:"start_ayah"`
	EndSurah     int    `json:"end_surah"`
	EndAyah      int    `json:"end_ayah"`
	Status       string `json:"status"`
	OpenForRelay bool   `json:"open_for_relay"`
}

func marshalSlotUpdates(updates []RelaySlotUpdate) ([]byte, error) {
	items := make([]slotUpdateJSON, 0, len(updates))
	for _, update := range updates {
		item := slotUpdateJSON{
			ID:           update.ID,
			StartSurah:   update.StartSurah,
			StartAyah:    update.StartAyah,
			EndSurah:     update.EndSurah,
			EndAyah:      update.EndAyah,
			Status:       string(update.Status),
			OpenForRelay: update.OpenForRelay,
		}
		if update.AssigneeID != nil {
			item.AssigneeID = *update.AssigneeID
		}
		items = append(items, item)
	}

	return json.Marshal(items)
}
