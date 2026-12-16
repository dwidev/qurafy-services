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
	"qurafy-services/pkg/timeutil"
)

type planRepository struct{ pool *pgxpool.Pool }

func NewPlanRepository(pool *pgxpool.Pool) PlanRepository {
	return &planRepository{pool: pool}
}

func (r *planRepository) ListArchives(ctx context.Context, userID string, limit, offset int) ([]entity.KhatamArchive, int, error) {
	parsedUserID, err := parseUUID(userID)
	if err != nil {
		return nil, 0, err
	}

	queries := generated.New(r.pool)
	rows, err := queries.ListKhatamArchivesByUserID(ctx, generated.ListKhatamArchivesByUserIDParams{
		UserID: parsedUserID,
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		return nil, 0, err
	}

	total, err := queries.CountKhatamArchivesByUserID(ctx, parsedUserID)
	if err != nil {
		return nil, 0, err
	}

	archives := make([]entity.KhatamArchive, 0, len(rows))
	for _, row := range rows {
		archives = append(archives, mapArchive(row.ID, row.Name, row.StartPosition, row.StartSource, row.StartDate, row.CompletedAt, row.TotalDays, row.TotalReadingSeconds, row.AdjustmentCount, row.PagesRead))
	}

	return archives, int(total), nil
}

func (r *planRepository) FindArchiveDetail(ctx context.Context, userID, planID string) (entity.KhatamArchiveDetail, bool, error) {
	parsedUserID, err := parseUUID(userID)
	if err != nil {
		return entity.KhatamArchiveDetail{}, false, err
	}
	parsedPlanID, err := parseUUID(planID)
	if err != nil {
		return entity.KhatamArchiveDetail{}, false, err
	}

	rows, err := generated.New(r.pool).GetKhatamArchiveDetailRowsByUserID(ctx, generated.GetKhatamArchiveDetailRowsByUserIDParams{
		ID:     parsedPlanID,
		UserID: parsedUserID,
	})
	if err != nil {
		return entity.KhatamArchiveDetail{}, false, err
	}
	if len(rows) == 0 {
		return entity.KhatamArchiveDetail{}, false, nil
	}

	return mapArchiveDetailRows(rows), true, nil
}

func (r *planRepository) ExportArchiveHistory(ctx context.Context, userID string) ([]entity.KhatamArchiveExportRow, error) {
	parsedUserID, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ExportKhatamArchiveHistoryByUserID(ctx, parsedUserID)
	if err != nil {
		return nil, err
	}

	return mapArchiveExportRows(rows), nil
}

func mapArchiveDetailRows(rows []generated.GetKhatamArchiveDetailRowsByUserIDRow) entity.KhatamArchiveDetail {
	first := rows[0]
	archive := mapArchive(first.ArchiveID, first.ArchiveName, first.ArchiveStartPosition, first.ArchiveStartSource, first.ArchiveStartDate, first.ArchiveCompletedAt, first.ArchiveTotalDays, first.ArchiveTotalReadingSeconds, first.ArchiveAdjustmentCount, first.ArchivePagesRead)
	archive.StartingSurah.Name = first.ArchiveStartingSurahName

	days := make([]entity.KhatamArchiveDay, 0)
	dayIndex := make(map[string]int)
	for _, row := range rows {
		if !row.ScheduleID.Valid {
			continue
		}
		scheduleID := uuid.UUID(row.ScheduleID.Bytes).String()
		index, exists := dayIndex[scheduleID]
		if !exists {
			var status *entity.ScheduleStatus
			if row.ScheduleStatus.Valid {
				value := entity.ScheduleStatus(row.ScheduleStatus.String)
				status = &value
			}
			index = len(days)
			dayIndex[scheduleID] = index
			days = append(days, entity.KhatamArchiveDay{
				ScheduleID:    scheduleID,
				DayNumber:     int(row.DayNumber.Int32),
				ScheduledDate: row.ScheduledDate.Time.Format("2006-01-02"),
				StartPosition: unmarshalPosition(row.ScheduleStartPosition),
				EndPosition:   unmarshalPosition(row.ScheduleEndPosition),
				Status:        status,
				Sessions:      []entity.KhatamArchiveSession{},
			})
		}

		if row.SessionID.Valid {
			days[index].Sessions = append(days[index].Sessions, mapArchiveSession(row.SessionID, row.SessionStartPosition, row.SessionEndPosition, row.SessionStartedAt, row.SessionEndedAt, row.SessionDurationSeconds, len(days[index].Sessions)+1))
		}
	}

	return entity.KhatamArchiveDetail{
		Archive:        archive,
		ReadingHistory: entity.KhatamArchiveHistory{Days: days},
	}
}

func mapArchiveExportRows(rows []generated.ExportKhatamArchiveHistoryByUserIDRow) []entity.KhatamArchiveExportRow {
	result := make([]entity.KhatamArchiveExportRow, 0, len(rows))
	currentPlanID := ""
	currentScheduleID := ""
	sessionNumbers := make(map[string]int)
	var archive entity.KhatamArchive
	for _, row := range rows {
		planID := uuid.UUID(row.ArchiveID.Bytes).String()
		if planID != currentPlanID {
			archive = mapArchive(row.ArchiveID, row.ArchiveName, row.ArchiveStartPosition, row.ArchiveStartSource, row.ArchiveStartDate, row.ArchiveCompletedAt, row.ArchiveTotalDays, row.ArchiveTotalReadingSeconds, row.ArchiveAdjustmentCount, row.ArchivePagesRead)
			archive.StartingSurah.Name = row.ArchiveStartingSurahName
			currentPlanID = planID
			currentScheduleID = ""
			sessionNumbers = make(map[string]int)
		}

		var day *entity.KhatamArchiveDay
		if row.ScheduleID.Valid {
			scheduleID := uuid.UUID(row.ScheduleID.Bytes).String()
			currentScheduleID = scheduleID
			var status *entity.ScheduleStatus
			if row.ScheduleStatus.Valid {
				value := entity.ScheduleStatus(row.ScheduleStatus.String)
				status = &value
			}
			day = &entity.KhatamArchiveDay{
				ScheduleID:    scheduleID,
				DayNumber:     int(row.DayNumber.Int32),
				ScheduledDate: row.ScheduledDate.Time.Format("2006-01-02"),
				StartPosition: unmarshalPosition(row.ScheduleStartPosition),
				EndPosition:   unmarshalPosition(row.ScheduleEndPosition),
				Status:        status,
			}
		}

		var session *entity.KhatamArchiveSession
		if row.SessionID.Valid {
			sessionNumbers[currentScheduleID]++
			mapped := mapArchiveSession(row.SessionID, row.SessionStartPosition, row.SessionEndPosition, row.SessionStartedAt, row.SessionEndedAt, row.SessionDurationSeconds, sessionNumbers[currentScheduleID])
			session = &mapped
		}
		result = append(result, entity.KhatamArchiveExportRow{Archive: archive, Day: day, Session: session})
	}
	return result
}

func mapArchiveSession(id pgtype.UUID, startPosition, endPosition []byte, startedAt, endedAt pgtype.Timestamptz, duration pgtype.Int4, sessionNumber int) entity.KhatamArchiveSession {
	var end *entity.ReadingPosition
	if len(endPosition) > 0 {
		value := unmarshalPosition(endPosition)
		end = &value
	}
	var ended *time.Time
	if endedAt.Valid {
		value := endedAt.Time
		ended = &value
	}
	var sessionDuration *timeutil.Duration
	if duration.Valid {
		converted := timeutil.NewDuration(int(duration.Int32))
		sessionDuration = &converted
	}
	return entity.KhatamArchiveSession{
		SessionID:     uuid.UUID(id.Bytes).String(),
		SessionNumber: sessionNumber,
		StartPosition: unmarshalPosition(startPosition),
		EndPosition:   end,
		StartedAt:     startedAt.Time,
		EndedAt:       ended,
		Duration:      sessionDuration,
	}
}

func mapArchive(id pgtype.UUID, name pgtype.Text, startPosition []byte, startSource string, startDate pgtype.Date, completedAt pgtype.Timestamptz, totalDays, totalReadingSeconds int32, adjustmentCount pgtype.Int4, pagesRead int32) entity.KhatamArchive {
	title := "Target Khatam"
	if name.Valid && name.String != "" {
		title = name.String
	}

	position := unmarshalPosition(startPosition)
	var adjustments *int
	if adjustmentCount.Valid {
		value := int(adjustmentCount.Int32)
		adjustments = &value
	}

	return entity.KhatamArchive{
		PlanID:          uuid.UUID(id.Bytes).String(),
		Title:           title,
		StartPosition:   position,
		StartSource:     entity.StartSource(startSource),
		StartDate:       startDate.Time.Format("2006-01-02"),
		CompletedAt:     completedAt.Time,
		TotalDays:       int(totalDays),
		TotalReading:    timeutil.NewDuration(int(totalReadingSeconds)),
		PagesRead:       int(pagesRead),
		StartingSurah:   entity.StartingSurah{Number: position.Surah},
		AdjustmentCount: adjustments,
	}
}

func withDerivedStatus(ctx context.Context, plan entity.KhatamPlan) entity.KhatamPlan {
	if plan.Status == entity.PlanStatusActive && timeutil.IsFuture(plan.StartDate, ctx) {
		plan.Status = entity.PlanStatusUpcoming
	}

	return plan
}

func (r *planRepository) FindActiveByUserID(ctx context.Context, userID string) (entity.KhatamPlan, bool, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return entity.KhatamPlan{}, false, err
	}

	row, err := generated.New(r.pool).FindActiveKhatamPlanByUserID(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.KhatamPlan{}, false, nil
		}
		return entity.KhatamPlan{}, false, err
	}

	plan := mapPlan(row.ID, row.UserID, row.Name, row.StartPosition, row.StartSource, row.StartDate, row.TargetDate, row.Status, row.LastRegeneratedAt, row.PausedUntil, row.SmartRecoveryCount, row.LastSmartRecoveryAt)

	return withDerivedStatus(ctx, plan), true, nil
}

func (r *planRepository) FindActiveByUserIDs(ctx context.Context, userIDs []string) (map[string]entity.KhatamPlan, error) {
	if len(userIDs) == 0 {
		return map[string]entity.KhatamPlan{}, nil
	}

	parsed, err := parseUUIDs(userIDs)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindActiveKhatamPlansByUserIDs(ctx, parsed)
	if err != nil {
		return nil, err
	}

	plans := make(map[string]entity.KhatamPlan, len(rows))

	for _, row := range rows {
		userID := uuid.UUID(row.UserID.Bytes).String()
		plan := mapPlan(row.ID, row.UserID, row.Name, row.StartPosition, row.StartSource, row.StartDate, row.TargetDate, row.Status, row.LastRegeneratedAt, row.PausedUntil, row.SmartRecoveryCount, row.LastSmartRecoveryAt)

		plans[userID] = withDerivedStatus(ctx, plan)
	}

	return plans, nil
}

func (r *planRepository) FindActivePlanLastPageByUserID(ctx context.Context, userID string) (entity.ActivePlanLastPage, bool, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return entity.ActivePlanLastPage{}, false, err
	}

	row, err := generated.New(r.pool).FindActivePlanLastPageByUserID(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.ActivePlanLastPage{}, false, nil
		}
		return entity.ActivePlanLastPage{}, false, err
	}

	return entity.ActivePlanLastPage{
		PlanID:   uuid.UUID(row.PlanID.Bytes).String(),
		LastPage: int(row.LastPage),
	}, true, nil
}

func (r *planRepository) FindActivePlanLastPagesByUserIDs(ctx context.Context, userIDs []string) (map[string]entity.ActivePlanLastPage, error) {
	if len(userIDs) == 0 {
		return map[string]entity.ActivePlanLastPage{}, nil
	}

	parsed, err := parseUUIDs(userIDs)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindActivePlanLastPagesByUserIDs(ctx, parsed)
	if err != nil {
		return nil, err
	}

	results := make(map[string]entity.ActivePlanLastPage, len(rows))
	for _, row := range rows {
		results[uuid.UUID(row.UserID.Bytes).String()] = entity.ActivePlanLastPage{
			PlanID:   uuid.UUID(row.PlanID.Bytes).String(),
			LastPage: int(row.LastPage),
		}
	}

	return results, nil
}

func (r *planRepository) FindByID(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return entity.KhatamPlan{}, false, err
	}

	row, err := generated.New(r.pool).FindKhatamPlanByID(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.KhatamPlan{}, false, nil
		}
		return entity.KhatamPlan{}, false, err
	}

	plan := mapPlan(row.ID, row.UserID, row.Name, row.StartPosition, row.StartSource, row.StartDate, row.TargetDate, row.Status, row.LastRegeneratedAt, row.PausedUntil, row.SmartRecoveryCount, row.LastSmartRecoveryAt)

	return withDerivedStatus(ctx, plan), true, nil
}

// FindByIDForUser returns the plan only when userID owns it. It is the lookup
// every client-facing entry point must use, so an id that belongs to another
// reader reads as not found instead of leaking or mutating their plan
// (SEC-AC-1). It mirrors FindByID's not-found shape, so callers keep one error
// path.
func (r *planRepository) FindByIDForUser(ctx context.Context, id, userID string) (entity.KhatamPlan, bool, error) {
	parsedID, err := parseUUID(id)
	if err != nil {
		return entity.KhatamPlan{}, false, err
	}

	parsedUserID, err := parseUUID(userID)
	if err != nil {
		return entity.KhatamPlan{}, false, err
	}

	row, err := generated.New(r.pool).FindKhatamPlanByIDForUser(ctx, generated.FindKhatamPlanByIDForUserParams{
		ID:     parsedID,
		UserID: parsedUserID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.KhatamPlan{}, false, nil
		}
		return entity.KhatamPlan{}, false, err
	}

	plan := mapPlan(row.ID, row.UserID, row.Name, row.StartPosition, row.StartSource, row.StartDate, row.TargetDate, row.Status, row.LastRegeneratedAt, row.PausedUntil, row.SmartRecoveryCount, row.LastSmartRecoveryAt)

	return withDerivedStatus(ctx, plan), true, nil
}

func createPlan(ctx context.Context, db generated.DBTX, plan entity.KhatamPlan) (entity.KhatamPlan, error) {
	id, err := parseUUID(plan.ID)
	if err != nil {
		return entity.KhatamPlan{}, err
	}

	userID, err := parseUUID(plan.UserID)
	if err != nil {
		return entity.KhatamPlan{}, err
	}

	created, err := generated.New(db).CreateKhatamPlan(ctx, generated.CreateKhatamPlanParams{
		ID:            id,
		UserID:        userID,
		Name:          text(plan.Name),
		StartPosition: marshalPosition(plan.StartPosition),
		StartSource:   string(plan.StartSource),
		StartDate:     date(plan.StartDate),
		TargetDate:    date(plan.TargetDate),
		Status:        string(plan.Status),
	})

	if err != nil {
		return entity.KhatamPlan{}, err
	}

	// The created plan is read back through the same derived-status rule as every
	// other read path, so a plan that starts tomorrow is returned as "upcoming"
	// here and not only on the next GET.
	createdPlan := mapPlan(created.ID, created.UserID, created.Name, created.StartPosition, created.StartSource, created.StartDate, created.TargetDate, created.Status, created.LastRegeneratedAt, created.PausedUntil, created.SmartRecoveryCount, created.LastSmartRecoveryAt)

	return withDerivedStatus(ctx, createdPlan), nil
}

func (r *planRepository) Create(ctx context.Context, plan entity.KhatamPlan) (entity.KhatamPlan, error) {
	return createPlan(ctx, r.pool, plan)
}

func (r *planRepository) UpdateTargetDate(ctx context.Context, id string, target time.Time) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}

	return generated.New(r.pool).UpdateKhatamPlanTargetDate(ctx, generated.UpdateKhatamPlanTargetDateParams{
		ID:         parsed,
		TargetDate: date(target),
	})
}

func (r *planRepository) UpdateStatus(ctx context.Context, id string, status entity.PlanStatus) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}

	return generated.New(r.pool).UpdateKhatamPlanStatus(ctx, generated.UpdateKhatamPlanStatusParams{
		ID:     parsed,
		Status: string(status),
	})
}

func (r *planRepository) FindPausesByPlanID(ctx context.Context, planID string) ([]entity.PlanPause, error) {
	parsed, err := parseUUID(planID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindPlanPausesByPlanID(ctx, parsed)
	if err != nil {
		return nil, err
	}

	pauses := make([]entity.PlanPause, 0, len(rows))
	for _, row := range rows {
		pauses = append(pauses, mapPlanPause(row))
	}

	return pauses, nil
}

func (r *planRepository) FindLatestPauseByPlanID(ctx context.Context, planID string) (entity.PlanPause, bool, error) {
	parsed, err := parseUUID(planID)
	if err != nil {
		return entity.PlanPause{}, false, err
	}

	row, err := generated.New(r.pool).FindLatestPlanPauseByPlanID(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.PlanPause{}, false, nil
		}

		return entity.PlanPause{}, false, err
	}

	return mapPlanPause(row), true, nil
}

func (r *planRepository) CountPausesByPlanID(ctx context.Context, planID string) (int, error) {
	parsed, err := parseUUID(planID)
	if err != nil {
		return 0, err
	}

	count, err := generated.New(r.pool).CountPlanPausesByPlanID(ctx, parsed)
	if err != nil {
		return 0, err
	}

	return int(count), nil
}

func (r *planRepository) SumPauseShiftDaysByPlanID(ctx context.Context, planID string) (int, error) {
	parsed, err := parseUUID(planID)
	if err != nil {
		return 0, err
	}

	total, err := generated.New(r.pool).SumPlanPauseShiftDaysByPlanID(ctx, parsed)
	if err != nil {
		return 0, err
	}

	return int(total), nil
}

func (r *planRepository) UpdatePause(ctx context.Context, pauseID string, endDate time.Time, shiftDays int) error {
	parsed, err := parseUUID(pauseID)
	if err != nil {
		return err
	}

	return generated.New(r.pool).UpdatePlanPause(ctx, generated.UpdatePlanPauseParams{
		ID:        parsed,
		EndDate:   date(endDate),
		ShiftDays: int32(shiftDays),
	})
}

func (r *planRepository) DeletePause(ctx context.Context, pauseID string) error {
	parsed, err := parseUUID(pauseID)
	if err != nil {
		return err
	}

	return generated.New(r.pool).DeletePlanPause(ctx, parsed)
}

func (r *planRepository) FindPauseRangesByUserID(ctx context.Context, userID string) ([]entity.PauseRange, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindPauseRangesByUserID(ctx, parsed)
	if err != nil {
		return nil, err
	}

	return mapPauseRangesByUserID(rows), nil
}

func (r *planRepository) FindActivePlanPauseRangesByUserID(ctx context.Context, userID string) ([]entity.PauseRange, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindActivePlanPauseRangesByUserID(ctx, parsed)
	if err != nil {
		return nil, err
	}

	ranges := make([]entity.PauseRange, 0, len(rows))
	for _, row := range rows {
		ranges = append(ranges, entity.PauseRange{StartDate: row.StartDate.Time, EndDate: row.EndDate.Time})
	}

	return ranges, nil
}

func (r *planRepository) HasAnyPlan(ctx context.Context, userID string) (bool, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return false, err
	}

	return generated.New(r.pool).HasAnyKhatamPlan(ctx, parsed)
}

func (r *planRepository) FindExcludedRangesByPlanID(ctx context.Context, planID string) ([]entity.ExcludedRange, error) {
	parsed, err := parseUUID(planID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindPlanExcludedRangesByPlanID(ctx, parsed)
	if err != nil {
		return nil, err
	}

	return mapExcludedDayRows(rows), nil
}

func (r *planRepository) FindExcludedRangesByUserID(ctx context.Context, userID string) ([]entity.ExcludedRange, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindPlanExcludedRangesByUserID(ctx, parsed)
	if err != nil {
		return nil, err
	}

	ranges := make([]entity.ExcludedRange, 0, len(rows))
	for _, row := range rows {
		ranges = append(ranges, entity.ExcludedRange{
			ID:        uuid.UUID(row.ID.Bytes).String(),
			StartDate: row.StartDate.Time,
			EndDate:   row.EndDate.Time,
		})
	}

	return ranges, nil
}

func (r *planRepository) FindActivePlanExcludedRangesByUserID(ctx context.Context, userID string) ([]entity.ExcludedRange, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindActivePlanExcludedRangesByUserID(ctx, parsed)
	if err != nil {
		return nil, err
	}

	ranges := make([]entity.ExcludedRange, 0, len(rows))
	for _, row := range rows {
		ranges = append(ranges, entity.ExcludedRange{
			ID:        uuid.UUID(row.ID.Bytes).String(),
			StartDate: row.StartDate.Time,
			EndDate:   row.EndDate.Time,
		})
	}

	return ranges, nil
}
