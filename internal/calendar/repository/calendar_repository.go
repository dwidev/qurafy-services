package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	"qurafy-services/internal/calendar/entity"
	quranpkg "qurafy-services/pkg/quran"
	"qurafy-services/pkg/timeutil"
)

type Repository struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) FindActivePlan(ctx context.Context, userID string) (*entity.ActivePlan, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return nil, nil
	}

	q := generated.New(r.db)
	row, err := q.CalendarFindActivePlanByUser(ctx, uid)
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("calendar find active plan: %w", err)
	}

	var pausedUntil *time.Time
	if row.PausedUntil.Valid {
		t := row.PausedUntil.Time
		pausedUntil = &t
	}

	return &entity.ActivePlan{
		ID:          uuid.UUID(row.ID.Bytes).String(),
		UserID:      uuid.UUID(row.UserID.Bytes).String(),
		Name:        row.Name.String,
		StartDate:   row.StartDate.Time,
		TargetDate:  row.TargetDate.Time,
		PausedUntil: pausedUntil,
	}, nil
}

func (r *Repository) ListPersonalSchedules(ctx context.Context, userID string, from, to time.Time) ([]entity.PersonalSchedule, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return nil, nil
	}

	q := generated.New(r.db)
	rows, err := q.CalendarListPersonalSchedules(ctx, generated.CalendarListPersonalSchedulesParams{
		UserID:          uid,
		ScheduledDate:   date(from),
		ScheduledDate_2: date(to),
	})
	if err != nil {
		return nil, fmt.Errorf("calendar list personal schedules: %w", err)
	}

	result := make([]entity.PersonalSchedule, 0, len(rows))
	for _, row := range rows {
		var status *string
		if row.Status.Valid {
			s := row.Status.String
			status = &s
		}

		var firstStartedAt, lastEndedAt *time.Time
		if ts, ok := row.FirstStartedAt.(time.Time); ok {
			firstStartedAt = &ts
		}
		if ts, ok := row.LastEndedAt.(time.Time); ok {
			lastEndedAt = &ts
		}

		result = append(result, entity.PersonalSchedule{
			ID:                   uuid.UUID(row.ID.Bytes).String(),
			PlanID:               uuid.UUID(row.PlanID.Bytes).String(),
			DayNumber:            int(row.DayNumber),
			ScheduledDate:        row.ScheduledDate.Time,
			StartPosition:        unmarshalPosition(row.StartPosition),
			EndPosition:          unmarshalPosition(row.EndPosition),
			Status:               status,
			FirstStartedAt:       firstStartedAt,
			LastEndedAt:          lastEndedAt,
			TotalDurationSeconds: int(row.TotalDurationSeconds),
		})
	}

	return result, nil
}

func (r *Repository) ListGroupSlots(ctx context.Context, userID string, from, to time.Time) ([]entity.GroupSlot, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return nil, nil
	}

	q := generated.New(r.db)
	rows, err := q.CalendarListGroupSlots(ctx, generated.CalendarListGroupSlotsParams{
		AssigneeID:      uid,
		ScheduledDate:   date(from),
		ScheduledDate_2: date(to),
	})
	if err != nil {
		return nil, fmt.Errorf("calendar list group slots: %w", err)
	}

	result := make([]entity.GroupSlot, 0, len(rows))
	for _, row := range rows {
		var assigneeID *string
		if row.AssigneeID.Valid {
			s := uuid.UUID(row.AssigneeID.Bytes).String()
			assigneeID = &s
		}

		var slotStart, slotEnd *string
		if row.SlotStart.Valid {
			s := row.SlotStart.Microseconds / 1e6
			h := s / 3600
			m := (s % 3600) / 60
			str := fmt.Sprintf("%02d:%02d", h, m)
			slotStart = &str
		}
		if row.SlotEnd.Valid {
			s := row.SlotEnd.Microseconds / 1e6
			h := s / 3600
			m := (s % 3600) / 60
			str := fmt.Sprintf("%02d:%02d", h, m)
			slotEnd = &str
		}

		var completedAt *time.Time
		if row.CompletedAt.Valid {
			t := row.CompletedAt.Time
			completedAt = &t
		}

		result = append(result, entity.GroupSlot{
			ID:            uuid.UUID(row.ID.Bytes).String(),
			GroupID:       uuid.UUID(row.GroupID.Bytes).String(),
			AssigneeID:    assigneeID,
			DayNumber:     int(row.DayNumber),
			ScheduledDate: row.ScheduledDate.Time,
			SlotStart:     slotStart,
			SlotEnd:       slotEnd,
			StartSurah:    int(row.StartSurah),
			StartAyah:     int(row.StartAyah),
			EndSurah:      int(row.EndSurah),
			EndAyah:       int(row.EndAyah),
			Status:        row.Status,
			OpenForRelay:  row.OpenForRelay,
			CompletedAt:   completedAt,
		})
	}

	return result, nil
}

func (r *Repository) ListPauses(ctx context.Context, userID string, from, to time.Time) ([]entity.PauseRange, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return nil, nil
	}

	q := generated.New(r.db)
	rows, err := q.CalendarListPauses(ctx, generated.CalendarListPausesParams{
		UserID:    uid,
		EndDate:   date(from),
		StartDate: date(to),
	})
	if err != nil {
		return nil, fmt.Errorf("calendar list pauses: %w", err)
	}

	result := make([]entity.PauseRange, 0, len(rows))
	for _, row := range rows {
		result = append(result, entity.PauseRange{
			StartDate: row.StartDate.Time,
			EndDate:   row.EndDate.Time,
		})
	}

	return result, nil
}

func (r *Repository) ListDailyStats(ctx context.Context, userID string, from, to time.Time) ([]entity.DailyStatRow, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return nil, nil
	}

	q := generated.New(r.db)
	rows, err := q.CalendarListDailyStats(ctx, generated.CalendarListDailyStatsParams{
		UserID:         uid,
		ActivityDate:   date(from),
		ActivityDate_2: date(to),
	})
	if err != nil {
		return nil, fmt.Errorf("calendar list daily stats: %w", err)
	}

	result := make([]entity.DailyStatRow, 0, len(rows))
	for _, row := range rows {
		result = append(result, entity.DailyStatRow{
			ActivityDate:         row.ActivityDate.Time,
			Scope:                row.Scope,
			TotalDurationSeconds: int(row.TotalDurationSeconds),
			TotalPagesRead:       int(row.TotalPagesRead),
			TotalVersesRead:      int(row.TotalVersesRead),
			IsTargetMet:          row.IsTargetMet,
		})
	}

	return result, nil
}

func (r *Repository) ListHabitEntries(ctx context.Context, userID string, from, to time.Time, tz string) ([]entity.HabitEntryRow, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return nil, nil
	}

	q := generated.New(r.db)
	rows, err := q.CalendarListHabitEntries(ctx, generated.CalendarListHabitEntriesParams{
		UserID:   uid,
		FromDate: date(from),
		ToDate:   date(to),
		Tz:       tz,
	})
	if err != nil {
		return nil, fmt.Errorf("calendar list habit entries: %w", err)
	}

	result := make([]entity.HabitEntryRow, 0, len(rows))
	for _, row := range rows {
		result = append(result, entity.HabitEntryRow{
			HabitID:   uuid.UUID(row.HabitID.Bytes).String(),
			EntryDate: row.EntryDate.Time,
			Title:     row.Title,
			IconKey:   row.IconKey,
			Mode:      row.Mode,
			Target:    int4(row.Target),
			Value:     int(row.Value),
			IsDone:    row.IsDone,
		})
	}

	return result, nil
}

func (r *Repository) ListGroupInfos(ctx context.Context, userID string) ([]entity.GroupInfoRow, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return nil, nil
	}

	q := generated.New(r.db)
	rows, err := q.CalendarListGroupInfos(ctx, uid)
	if err != nil {
		return nil, fmt.Errorf("calendar list group infos: %w", err)
	}

	result := make([]entity.GroupInfoRow, 0, len(rows))
	for _, row := range rows {
		result = append(result, entity.GroupInfoRow{
			GroupID:          uuid.UUID(row.GroupID.Bytes).String(),
			Name:             row.Name,
			IsStarted:        row.IsStarted,
			HostTimezone:     row.HostTimezone,
			StartDate:        row.StartDate.Time,
			TargetDate:       row.TargetDate.Time,
			TargetStartSurah: int4(row.TargetStartSurah),
			TargetStartAyah:  int4(row.TargetStartAyah),
			TargetEndSurah:   int4(row.TargetEndSurah),
			TargetEndAyah:    int4(row.TargetEndAyah),
			MemberCount:      int(row.MemberCount),
			SlotCount:        int(row.SlotCount),
		})
	}

	return result, nil
}

func int4(value pgtype.Int4) *int {
	if !value.Valid {
		return nil
	}
	v := int(value.Int32)
	return &v
}

func parseUUID(value string) (pgtype.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return pgtype.UUID{}, err
	}
	return pgtype.UUID{Bytes: id, Valid: true}, nil
}

func date(t time.Time) pgtype.Date {
	return pgtype.Date{Time: timeutil.DateOnly(t), Valid: true}
}

func isNotFound(err error) bool {
	return err.Error() == "no rows in result set"
}

type legacyPosition struct {
	SurahName string `json:"surahName"`
}

func unmarshalPosition(raw []byte) entity.Position {
	var pos entity.Position
	_ = json.Unmarshal(raw, &pos)

	if pos.SurahNameID == "" {
		var legacy legacyPosition
		if err := json.Unmarshal(raw, &legacy); err == nil && legacy.SurahName != "" {
			pos.SurahNameID = legacy.SurahName
		}
	}

	if pos.SurahNameArabic == "" && pos.Surah > 0 {
		meta := quranpkg.SurahByNumber(pos.Surah)
		pos.SurahNameID = meta.NameEn
		pos.SurahNameArabic = meta.NameAr
	}

	return pos
}
