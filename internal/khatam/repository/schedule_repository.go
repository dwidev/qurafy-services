package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	"qurafy-services/internal/khatam/entity"
)

type scheduleRepository struct{ pool *pgxpool.Pool }

func NewScheduleRepository(pool *pgxpool.Pool) ScheduleRepository {
	return &scheduleRepository{pool: pool}
}

func createManySchedules(ctx context.Context, db generated.DBTX, schedules []entity.PlanSchedule) error {
	queries := generated.New(db)
	for _, schedule := range schedules {
		id, err := parseUUID(schedule.ID)
		if err != nil {
			return err
		}

		planID, err := parseUUID(schedule.PlanID)
		if err != nil {
			return err
		}

		_, err = queries.CreateKhatamSchedule(ctx, generated.CreateKhatamScheduleParams{
			ID:            id,
			PlanID:        planID,
			DayNumber:     int32(schedule.DayNumber),
			ScheduledDate: date(schedule.ScheduledDate),
			StartPosition: marshalPosition(schedule.StartPosition),
			EndPosition:   marshalPosition(schedule.EndPosition),
			Status:        pgtype.Text{},
		})
		if err != nil {
			return err
		}
	}

	return nil
}

func (r *scheduleRepository) CreateMany(ctx context.Context, schedules []entity.PlanSchedule) error {
	return createManySchedules(ctx, r.pool, schedules)
}

func (r *scheduleRepository) FindByPlanID(ctx context.Context, id string) ([]entity.PlanSchedule, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindKhatamSchedulesByPlanID(ctx, parsed)
	if err != nil {
		return nil, err
	}

	ranges, err := r.pauseRangesByPlanID(ctx, parsed)
	if err != nil {
		return nil, err
	}
	haidStart, err := r.activeHaidStartByPlanID(ctx, parsed)
	if err != nil {
		return nil, err
	}

	items := make([]entity.PlanSchedule, 0, len(rows))
	for _, row := range rows {
		item, mapErr := mapSchedule(ctx, row, ranges, haidStart, nil)
		if mapErr != nil {
			return nil, mapErr
		}
		items = append(items, item)
	}

	return items, nil
}

func (r *scheduleRepository) FindByPlanIDPaginated(ctx context.Context, id string, limit, offset int, status string, fromDate *time.Time) ([]entity.PlanSchedule, int, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return nil, 0, err
	}

	if status == "" {
		status = "all"
	}

	// A nil fromDate keeps the filter off, so callers that want the whole plan
	// are unaffected by the "start from today" view.
	from := optionalDate(fromDate)

	total, err := generated.New(r.pool).CountKhatamSchedulesByPlanID(ctx, generated.CountKhatamSchedulesByPlanIDParams{
		PlanID:   parsed,
		Status:   status,
		FromDate: from,
	})
	if err != nil {
		return nil, 0, err
	}

	rows, err := generated.New(r.pool).FindKhatamSchedulesByPlanIDPaginated(ctx, generated.FindKhatamSchedulesByPlanIDPaginatedParams{
		PlanID:   parsed,
		Limit:    int32(limit),
		Offset:   int32(offset),
		Status:   status,
		FromDate: from,
	})
	if err != nil {
		return nil, 0, err
	}

	ranges, err := r.pauseRangesByPlanID(ctx, parsed)
	if err != nil {
		return nil, 0, err
	}
	haidStart, err := r.activeHaidStartByPlanID(ctx, parsed)
	if err != nil {
		return nil, 0, err
	}

	items := make([]entity.PlanSchedule, 0, len(rows))
	for _, row := range rows {
		item, mapErr := mapSchedule(ctx, row, ranges, haidStart, nil)
		if mapErr != nil {
			return nil, 0, mapErr
		}
		items = append(items, item)
	}

	return items, int(total), nil
}

func (r *scheduleRepository) GetProgressStats(ctx context.Context, id string) (int, int, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return 0, 0, err
	}

	row, err := generated.New(r.pool).GetKhatamPlanProgressStats(ctx, parsed)
	if err != nil {
		return 0, 0, err
	}

	return int(row.TotalDays), int(row.CompletedDays), nil
}

func (r *scheduleRepository) GetSchedulesSummary(ctx context.Context, id string) (entity.PlanSchedulesSummary, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return entity.PlanSchedulesSummary{}, err
	}

	row, err := generated.New(r.pool).GetKhatamPlanSchedulesSummary(ctx, parsed)
	if err != nil {
		return entity.PlanSchedulesSummary{}, err
	}

	return entity.PlanSchedulesSummary{
		Total:     int(row.Total),
		Upcoming:  int(row.Upcoming),
		Completed: int(row.Completed),
	}, nil
}

func (r *scheduleRepository) FindConsistencyByPlanID(ctx context.Context, id string) ([]entity.ScheduleConsistency, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindKhatamConsistencyByPlanID(ctx, parsed)
	if err != nil {
		return nil, err
	}

	ranges, err := r.pauseRangesByPlanID(ctx, parsed)
	if err != nil {
		return nil, err
	}
	haidStart, err := r.activeHaidStartByPlanID(ctx, parsed)
	if err != nil {
		return nil, err
	}

	items := make([]entity.ScheduleConsistency, 0, len(rows))
	for _, row := range rows {
		items = append(items, mapScheduleConsistency(ctx, row, ranges, haidStart))
	}

	return items, nil
}

func (r *scheduleRepository) FindByID(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return entity.PlanSchedule{}, false, err
	}

	row, err := generated.New(r.pool).FindKhatamScheduleByID(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.PlanSchedule{}, false, nil
		}
		return entity.PlanSchedule{}, false, err
	}

	ranges, err := r.pauseRangesByPlanID(ctx, parsed)
	if err != nil {
		return entity.PlanSchedule{}, false, err
	}
	haidStart, err := r.activeHaidStartByPlanID(ctx, parsed)
	if err != nil {
		return entity.PlanSchedule{}, false, err
	}

	item, mapErr := mapSchedule(ctx, row, ranges, haidStart, nil)
	return item, true, mapErr
}

// FindByIDForUser returns the schedule only when userID owns the plan it
// belongs to. Ownership lives on the plan, so the generated query joins to it
// and a schedule id that belongs to another reader reads as not found
// (SEC-AC-1).
func (r *scheduleRepository) FindByIDForUser(ctx context.Context, id, userID string) (entity.PlanSchedule, bool, error) {
	parsedID, err := parseUUID(id)
	if err != nil {
		return entity.PlanSchedule{}, false, err
	}

	parsedUserID, err := parseUUID(userID)
	if err != nil {
		return entity.PlanSchedule{}, false, err
	}

	row, err := generated.New(r.pool).FindKhatamScheduleByIDForUser(ctx, generated.FindKhatamScheduleByIDForUserParams{
		ID:     parsedID,
		UserID: parsedUserID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.PlanSchedule{}, false, nil
		}
		return entity.PlanSchedule{}, false, err
	}

	planID := row.PlanID

	ranges, err := r.pauseRangesByPlanID(ctx, planID)
	if err != nil {
		return entity.PlanSchedule{}, false, err
	}
	haidStart, err := r.activeHaidStartByPlanID(ctx, planID)
	if err != nil {
		return entity.PlanSchedule{}, false, err
	}

	item, mapErr := mapSchedule(ctx, row, ranges, haidStart, nil)
	return item, true, mapErr
}

func (r *scheduleRepository) FindTodayByPlanID(ctx context.Context, planID string, d time.Time) (entity.PlanSchedule, bool, error) {
	parsed, err := parseUUID(planID)
	if err != nil {
		return entity.PlanSchedule{}, false, err
	}

	row, err := generated.New(r.pool).FindTodayScheduleByPlanID(ctx, generated.FindTodayScheduleByPlanIDParams{
		PlanID:        parsed,
		ScheduledDate: date(d),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.PlanSchedule{}, false, nil
		}
		return entity.PlanSchedule{}, false, err
	}

	ranges, err := r.pauseRangesByPlanID(ctx, parsed)
	if err != nil {
		return entity.PlanSchedule{}, false, err
	}
	haidStart, err := r.activeHaidStartByPlanID(ctx, parsed)
	if err != nil {
		return entity.PlanSchedule{}, false, err
	}

	item, mapErr := mapSchedule(ctx, row, ranges, haidStart, nil)
	return item, true, mapErr
}

func (r *scheduleRepository) FindNextUpcomingByPlanID(ctx context.Context, planID string, afterDate time.Time) (entity.PlanSchedule, bool, error) {
	parsed, err := parseUUID(planID)
	if err != nil {
		return entity.PlanSchedule{}, false, err
	}

	row, err := generated.New(r.pool).FindNextUpcomingScheduleByPlanID(ctx, generated.FindNextUpcomingScheduleByPlanIDParams{
		PlanID:        parsed,
		ScheduledDate: date(afterDate),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.PlanSchedule{}, false, nil
		}
		return entity.PlanSchedule{}, false, err
	}

	ranges, err := r.pauseRangesByPlanID(ctx, parsed)
	if err != nil {
		return entity.PlanSchedule{}, false, err
	}
	haidStart, err := r.activeHaidStartByPlanID(ctx, parsed)
	if err != nil {
		return entity.PlanSchedule{}, false, err
	}

	item, mapErr := mapSchedule(ctx, row, ranges, haidStart, nil)
	return item, true, mapErr
}

func (r *scheduleRepository) FindLastCompletedByPlanID(ctx context.Context, planID string) (entity.PlanSchedule, bool, error) {
	parsed, err := parseUUID(planID)
	if err != nil {
		return entity.PlanSchedule{}, false, err
	}

	row, err := generated.New(r.pool).FindLastCompletedScheduleByPlanID(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.PlanSchedule{}, false, nil
		}
		return entity.PlanSchedule{}, false, err
	}

	item, mapErr := mapSchedule(ctx, row, nil, nil, nil)
	return item, true, mapErr
}

func (r *scheduleRepository) UpdateStatus(ctx context.Context, id string, status entity.ScheduleStatus) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}

	return generated.New(r.pool).UpdateKhatamScheduleStatus(ctx, generated.UpdateKhatamScheduleStatusParams{
		ID:     parsed,
		Status: pgtype.Text{String: string(status), Valid: true},
	})
}

func (r *scheduleRepository) DeleteFutureByPlanID(ctx context.Context, id string, scheduledDate time.Time) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}

	return generated.New(r.pool).DeleteFutureKhatamSchedules(ctx, generated.DeleteFutureKhatamSchedulesParams{
		PlanID:        parsed,
		ScheduledDate: date(scheduledDate),
	})
}

func (r *scheduleRepository) MarkPastMissed(ctx context.Context, planID string, today time.Time) error {
	parsed, err := parseUUID(planID)
	if err != nil {
		return err
	}

	params := generated.MarkPastSchedulesAsMissedParams{
		PlanID:        parsed,
		ScheduledDate: date(today),
	}

	return generated.New(r.pool).MarkPastSchedulesAsMissed(ctx, params)
}

func (r *scheduleRepository) DeleteUntouchedInPauseRanges(ctx context.Context, planID string) error {
	parsed, err := parseUUID(planID)
	if err != nil {
		return err
	}

	return generated.New(r.pool).DeleteUntouchedSchedulesInPauseRanges(ctx, parsed)
}

func (r *scheduleRepository) FindPauseRangesByPlanID(ctx context.Context, planID string) ([]entity.PauseRange, error) {
	parsed, err := parseUUID(planID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindPauseRangesByPlanID(ctx, parsed)
	if err != nil {
		return nil, err
	}

	return mapPauseRangesByPlanID(rows), nil
}

func (r *scheduleRepository) FindMaxDayNumber(ctx context.Context, planID string) (int, error) {
	parsed, err := parseUUID(planID)
	if err != nil {
		return 0, err
	}

	maxDay, err := generated.New(r.pool).FindMaxScheduleDayNumber(ctx, parsed)
	if err != nil {
		return 0, err
	}

	return int(maxDay), nil
}

func (r *scheduleRepository) FindLastKeptScheduleDate(ctx context.Context, planID string) (time.Time, bool, error) {
	parsed, err := parseUUID(planID)
	if err != nil {
		return time.Time{}, false, err
	}

	row, err := generated.New(r.pool).FindLastKeptScheduleDate(ctx, parsed)
	if err != nil {
		return time.Time{}, false, err
	}

	if !row.Valid {
		return time.Time{}, false, nil
	}

	return row.Time, true, nil
}

// activeHaidStartByPlanID returns the open period's started_on, so schedule
// statuses from that date on derive paused instead of missed while haid runs.
func (r *scheduleRepository) activeHaidStartByPlanID(ctx context.Context, planID pgtype.UUID) (*time.Time, error) {
	startedOn, err := generated.New(r.pool).FindOpenMenstrualCycleStartByPlanID(ctx, planID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if !startedOn.Valid {
		return nil, nil
	}
	value := startedOn.Time
	return &value, nil
}

func (r *scheduleRepository) pauseRangesByPlanID(ctx context.Context, planID pgtype.UUID) ([]entity.PauseRange, error) {
	rows, err := generated.New(r.pool).FindPauseRangesByPlanID(ctx, planID)
	if err != nil {
		return nil, err
	}

	return mapPauseRangesByPlanID(rows), nil
}

func (r *scheduleRepository) FindReflectionByScheduleID(ctx context.Context, scheduleID string) (entity.ScheduleReflection, bool, error) {
	schUUID, err := parseUUID(scheduleID)
	if err != nil {
		return entity.ScheduleReflection{}, false, err
	}

	row, err := generated.New(r.pool).FindReflectionByScheduleID(ctx, schUUID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.ScheduleReflection{}, false, nil
		}
		return entity.ScheduleReflection{}, false, err
	}

	reflection, err := mapScheduleReflection(row, nil)
	if err != nil {
		return entity.ScheduleReflection{}, false, err
	}

	return reflection, true, nil
}

func (r *scheduleRepository) FindReflectionsByScheduleIDs(ctx context.Context, scheduleIDs []string) ([]entity.ScheduleReflection, error) {
	if len(scheduleIDs) == 0 {
		return []entity.ScheduleReflection{}, nil
	}

	uuids := make([]pgtype.UUID, 0, len(scheduleIDs))
	for _, id := range scheduleIDs {
		parsed, err := parseUUID(id)
		if err != nil {
			return nil, err
		}
		uuids = append(uuids, parsed)
	}

	rows, err := generated.New(r.pool).FindReflectionsByScheduleIDs(ctx, uuids)
	if err != nil {
		return nil, err
	}

	reflections := make([]entity.ScheduleReflection, 0, len(rows))
	for _, row := range rows {
		ref, err := mapScheduleReflection(row, nil)
		if err != nil {
			return nil, err
		}
		reflections = append(reflections, ref)
	}

	return reflections, nil
}

func (r *scheduleRepository) FindSchedulesForRecap(ctx context.Context, userID string, startDate, endDate time.Time) ([]entity.RecapScheduleRow, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindKhatamSchedulesForRecap(ctx, generated.FindKhatamSchedulesForRecapParams{
		UserID:          parsed,
		ScheduledDate:   date(startDate),
		ScheduledDate_2: date(endDate),
	})
	if err != nil {
		return nil, err
	}

	items := make([]entity.RecapScheduleRow, 0, len(rows))
	for _, row := range rows {
		item := entity.RecapScheduleRow{
			ScheduleID:    uuid.UUID(row.ScheduleID.Bytes).String(),
			PlanID:        uuid.UUID(row.PlanID.Bytes).String(),
			PlanName:      row.PlanName.String,
			PlanTotalDays: int(row.PlanTotalDays),
			PlanStartDate: row.PlanStartDate.Time,
			DayNumber:     int(row.DayNumber),
			ScheduledDate: row.ScheduledDate.Time,
			StartPosition: unmarshalPosition(row.StartPosition),
		}

		if row.EncryptedContent.Valid {
			content := row.EncryptedContent.String
			item.EncryptedContent = &content
		}
		if row.EncryptionIv.Valid {
			iv := row.EncryptionIv.String
			item.EncryptionIv = &iv
		}
		if row.FeelingEmoji.Valid {
			emoji := row.FeelingEmoji.String
			item.FeelingEmoji = &emoji
		}
		if row.FeelingLabel.Valid {
			label := row.FeelingLabel.String
			item.FeelingLabel = &label
		}

		items = append(items, item)
	}

	return items, nil
}

func (r *scheduleRepository) FindSessionsForRecap(ctx context.Context, userID string, startDate, endDate time.Time) ([]entity.RecapSessionRow, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindKhatamSessionsForRecap(ctx, generated.FindKhatamSessionsForRecapParams{
		UserID:          parsed,
		ScheduledDate:   date(startDate),
		ScheduledDate_2: date(endDate),
	})
	if err != nil {
		return nil, err
	}

	items := make([]entity.RecapSessionRow, 0, len(rows))
	for _, row := range rows {
		item := entity.RecapSessionRow{
			SessionID:         uuid.UUID(row.SessionID.Bytes).String(),
			Scope:             row.Scope,
			ScheduledDate:     row.ScheduledDate.Time,
			StartPosition:     unmarshalPosition(row.StartPosition),
			StartedAt:         row.StartedAt.Time,
			ScheduleDayNumber: int(row.ScheduleDayNumber),
		}

		// The union returns the plan schedule for personal rows and the relay
		// slot for group rows, so only one of the two is ever present.
		if row.ScheduleID.Valid {
			item.ScheduleID = uuid.UUID(row.ScheduleID.Bytes).String()
		}
		if row.GroupName.Valid {
			item.GroupName = row.GroupName.String
		}
		item.SlotStartSurah, item.SlotStartAyah = intPtr(row.SlotStartSurah), intPtr(row.SlotStartAyah)
		item.SlotEndSurah, item.SlotEndAyah = intPtr(row.SlotEndSurah), intPtr(row.SlotEndAyah)

		if len(row.EndPosition) > 0 {
			end := unmarshalPosition(row.EndPosition)
			item.EndPosition = &end
		}
		if row.EndedAt.Valid {
			endedAt := row.EndedAt.Time
			item.EndedAt = &endedAt
		}
		if row.DurationSeconds.Valid {
			seconds := int(row.DurationSeconds.Int32)
			item.DurationSeconds = &seconds
		}

		items = append(items, item)
	}

	return items, nil
}

// intPtr widens a nullable pgtype.Int4 into *int, nil when the column is NULL.
func intPtr(value pgtype.Int4) *int {
	if !value.Valid {
		return nil
	}

	converted := int(value.Int32)

	return &converted
}
