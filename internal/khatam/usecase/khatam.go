package usecase

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/internal/khatam/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/database"
	quranpkg "qurafy-services/pkg/quran"

	"github.com/google/uuid"
)

type Service struct {
	plans     repository.PlanRepository
	schedules repository.ScheduleRepository
	sessions  repository.SessionRepository
	tx        database.TxBeginner
}

func New(
	plans repository.PlanRepository,
	schedules repository.ScheduleRepository,
	sessions repository.SessionRepository,
	tx database.TxBeginner,
) *Service {
	return &Service{plans: plans, schedules: schedules, sessions: sessions, tx: tx}
}

type CreatePlanInput struct {
	UserID        string
	Name          *string
	StartDate     time.Time
	TargetDate    time.Time
	StartPosition entity.ReadingPosition
	StartSource   entity.StartSource
}

func (s *Service) CreatePlan(ctx context.Context, input CreatePlanInput) (entity.KhatamPlan, []entity.PlanSchedule, error) {
	if input.UserID == "" {
		return entity.KhatamPlan{}, nil, apperror.ErrInvalidRequest
	}

	if input.TargetDate.Before(input.StartDate) {
		return entity.KhatamPlan{}, nil, apperror.WithMessage(apperror.ErrInvalidRequest, "target date must be on or after start date")
	}

	if active, ok, err := s.plans.FindActiveByUserID(ctx, input.UserID); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return entity.KhatamPlan{}, nil, fmt.Errorf("check active plan: %w", err)
		}
	} else if ok && active.ID != "" {
		return entity.KhatamPlan{}, nil, apperror.New("KHATAM_PLAN_ALREADY_ACTIVE", "user already has an active khatam plan", 409)
	}

	enriched := EnrichPosition(input.StartPosition)

	plan := entity.KhatamPlan{
		ID:            uuid.NewString(),
		UserID:        input.UserID,
		Name:          input.Name,
		StartPosition: enriched,
		StartSource:   input.StartSource,
		StartDate:     normalizeDate(input.StartDate),
		TargetDate:    normalizeDate(input.TargetDate),
		Status:        entity.PlanStatusActive,
	}

	if plan.StartPosition.Page <= 0 {
		return entity.KhatamPlan{}, nil, apperror.WithMessage(apperror.ErrInvalidRequest, "start position page must be provided")
	}

	schedules, err := GenerateSchedules(plan.StartPosition, plan.StartDate, plan.TargetDate)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	created, err := s.plans.Create(ctx, plan)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	for i := range schedules {
		schedules[i].ID = uuid.NewString()
		schedules[i].PlanID = created.ID
	}

	if err := s.schedules.CreateMany(ctx, schedules); err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	return created, schedules, nil
}

func (s *Service) ActivePlan(ctx context.Context, userID string) (entity.KhatamPlan, error) {
	plan, ok, err := s.plans.FindActiveByUserID(ctx, userID)
	if err != nil {
		return entity.KhatamPlan{}, err
	}

	if !ok {
		return entity.KhatamPlan{}, apperror.ErrInvalidRequest
	}

	today := normalizeDate(time.Now())
	err = s.schedules.MarkPastMissed(ctx, plan.ID, today)
	if err != nil {
		return entity.KhatamPlan{}, err
	}

	plan.StartPosition = EnrichPosition(plan.StartPosition)
	return plan, nil
}

func (s *Service) Detail(ctx context.Context, id string) (entity.KhatamPlan, error) {
	plan, ok, err := s.plans.FindByID(ctx, id)
	if err != nil {
		return entity.KhatamPlan{}, err
	}

	if !ok {
		return entity.KhatamPlan{}, apperror.ErrInvalidRequest
	}

	plan.StartPosition = EnrichPosition(plan.StartPosition)
	return plan, nil
}

func (s *Service) Schedules(ctx context.Context, planID string) ([]entity.PlanSchedule, error) {
	today := normalizeDate(time.Now())
	err := s.schedules.MarkPastMissed(ctx, planID, today)
	if err != nil {
		return []entity.PlanSchedule{}, err
	}

	schedules, err := s.schedules.FindByPlanID(ctx, planID)
	if err != nil {
		return nil, err
	}

	for i := range schedules {
		schedules[i].StartPosition = EnrichPosition(schedules[i].StartPosition)
		schedules[i].EndPosition = EnrichPosition(schedules[i].EndPosition)
	}

	return schedules, nil
}

func (s *Service) TodaySchedule(ctx context.Context, userID string) (entity.PlanSchedule, error) {
	plan, ok, err := s.plans.FindActiveByUserID(ctx, userID)
	if err != nil {
		return entity.PlanSchedule{}, err
	}

	today := normalizeDate(time.Now())
	err = s.schedules.MarkPastMissed(ctx, plan.ID, today)
	if err != nil {
		return entity.PlanSchedule{}, err
	}

	if !ok {
		return entity.PlanSchedule{}, apperror.New("KHATAM_NO_ACTIVE_PLAN", "no active khatam plan found", 404)
	}

	schedule, ok, err := s.schedules.FindTodayByPlanID(ctx, plan.ID, today)
	if err != nil {
		return entity.PlanSchedule{}, err
	}

	if !ok {
		return entity.PlanSchedule{}, apperror.New("KHATAM_NO_SCHEDULE_TODAY", "no schedule found for today", 404)
	}

	schedule.StartPosition = EnrichPosition(schedule.StartPosition)
	schedule.EndPosition = EnrichPosition(schedule.EndPosition)
	return schedule, nil
}

type CreateSessionInput struct {
	ScheduleID      string
	StartPosition   entity.ReadingPosition
	EndPosition     *entity.ReadingPosition
	StartedAt       time.Time
	EndedAt         *time.Time
	DurationSeconds *int
	RequestID       *string
}

func (s *Service) CreateSession(ctx context.Context, input CreateSessionInput) (entity.ReadingSession, error) {
	if input.ScheduleID == "" {
		return entity.ReadingSession{}, apperror.ErrInvalidRequest
	}

	if input.StartPosition.Page <= 0 {
		return entity.ReadingSession{}, apperror.WithMessage(apperror.ErrInvalidRequest, "start_position.page is required")
	}

	session := entity.ReadingSession{
		ID:              uuid.NewString(),
		ScheduleID:      input.ScheduleID,
		StartPosition:   EnrichPosition(input.StartPosition),
		EndPosition:     enrichPositionPtr(input.EndPosition),
		StartedAt:       input.StartedAt,
		EndedAt:         input.EndedAt,
		DurationSeconds: input.DurationSeconds,
		RequestID:       input.RequestID,
	}

	return s.sessions.Create(ctx, session)
}

type CompleteScheduleInput struct {
	ScheduleID      string
	EndPosition     entity.ReadingPosition
	EndedAt         time.Time
	DurationSeconds int
	RequestID       *string
}

func (s *Service) CompleteSchedule(ctx context.Context, input CompleteScheduleInput) (entity.ReadingSession, error) {
	schedule, ok, err := s.schedules.FindByID(ctx, input.ScheduleID)
	if err != nil {
		return entity.ReadingSession{}, err
	}

	if !ok {
		return entity.ReadingSession{}, apperror.ErrInvalidRequest
	}

	if !withinBoundary(input.EndPosition, schedule.StartPosition, schedule.EndPosition) {
		return entity.ReadingSession{}, apperror.WithMessage(apperror.ErrInvalidRequest, "reading position is outside schedule boundary")
	}

	if input.DurationSeconds <= 0 {
		return entity.ReadingSession{}, apperror.WithMessage(apperror.ErrInvalidRequest, "duration_seconds must be greater than zero")
	}

	startedAt := input.EndedAt.Add(-time.Duration(input.DurationSeconds) * time.Second)
	endPos := EnrichPosition(input.EndPosition)

	txn, err := s.tx.BeginTx(ctx)
	if err != nil {
		return entity.ReadingSession{}, fmt.Errorf("begin tx: %w", err)
	}
	defer txn.Rollback(ctx)

	ktx := repository.NewKhatamTx(txn.PgxTx())

	session, err := ktx.CreateSession(ctx, entity.ReadingSession{
		ID:              uuid.NewString(),
		ScheduleID:      input.ScheduleID,
		StartPosition:   schedule.StartPosition,
		EndPosition:     &endPos,
		StartedAt:       startedAt,
		EndedAt:         &input.EndedAt,
		DurationSeconds: &input.DurationSeconds,
		RequestID:       input.RequestID,
	})
	if err != nil {
		return entity.ReadingSession{}, err
	}

	if err := ktx.UpdateScheduleStatus(ctx, input.ScheduleID, entity.ScheduleStatusCompleted); err != nil {
		return entity.ReadingSession{}, err
	}

	if err := txn.Commit(ctx); err != nil {
		return entity.ReadingSession{}, fmt.Errorf("commit tx: %w", err)
	}

	return session, nil
}

func (s *Service) Regenerate(ctx context.Context, planID string, targetDate time.Time) (entity.KhatamPlan, []entity.PlanSchedule, error) {
	plan, ok, err := s.plans.FindByID(ctx, planID)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	if !ok {
		return entity.KhatamPlan{}, nil, apperror.ErrInvalidRequest
	}

	today := normalizeDate(time.Now())
	targetDate = normalizeDate(targetDate)

	if targetDate.Before(today) {
		return entity.KhatamPlan{}, nil, apperror.WithMessage(apperror.ErrInvalidRequest, "target date must be today or in the future")
	}

	resumePos := plan.StartPosition
	if lastCompleted, found, lookupErr := s.schedules.FindLastCompletedByPlanID(ctx, planID); lookupErr == nil && found {
		resumePos = nextPosition(lastCompleted.EndPosition)
	}

	if err := s.plans.UpdateTargetDate(ctx, planID, targetDate); err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	if err := s.schedules.DeleteFutureByPlanID(ctx, planID, today); err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	schedules, err := GenerateSchedules(resumePos, today, targetDate)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	existingSchedules, err := s.schedules.FindByPlanID(ctx, planID)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	dayOffset := len(existingSchedules)

	for i := range schedules {
		schedules[i].ID = uuid.NewString()
		schedules[i].PlanID = planID
		schedules[i].DayNumber = dayOffset + i + 1
	}

	if err := s.schedules.CreateMany(ctx, schedules); err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	plan.TargetDate = targetDate

	allSchedules, err := s.schedules.FindByPlanID(ctx, planID)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	return plan, allSchedules, nil
}

type UpdatePlanInput struct {
	PlanID     string
	TargetDate time.Time
}

func (s *Service) UpdatePlan(ctx context.Context, input UpdatePlanInput) (entity.KhatamPlan, []entity.PlanSchedule, error) {
	return s.Regenerate(ctx, input.PlanID, input.TargetDate)
}

func (s *Service) Cancel(ctx context.Context, planID string) error {
	return s.plans.UpdateStatus(ctx, planID, entity.PlanStatusCancelled)
}

func EnrichPosition(pos entity.ReadingPosition) entity.ReadingPosition {
	if pos.Page < 1 || pos.Page > quranpkg.TotalPages {
		return pos
	}

	surah := quranpkg.SurahForPage(pos.Page)
	pos.Surah = surah.Number
	pos.Juz = quranpkg.JuzForPage(pos.Page)
	pos.SurahName = surah.NameEn

	return pos
}

func enrichPositionPtr(pos *entity.ReadingPosition) *entity.ReadingPosition {
	if pos == nil {
		return nil
	}

	enriched := EnrichPosition(*pos)
	return &enriched
}

func GenerateSchedules(start entity.ReadingPosition, startDate, targetDate time.Time) ([]entity.PlanSchedule, error) {
	days := daysInclusive(startDate, targetDate)
	if days <= 0 {
		return nil, apperror.WithMessage(apperror.ErrInvalidRequest, "date range must be at least one day")
	}

	totalPages := quranpkg.TotalPages - start.Page + 1
	if totalPages <= 0 {
		return nil, apperror.WithMessage(apperror.ErrInvalidRequest, "start page must be within quran range")
	}

	schedules := make([]entity.PlanSchedule, 0, days)
	currentPage := start.Page
	currentDate := normalizeDate(startDate)

	for day := 1; day <= days; day++ {
		remaining := quranpkg.TotalPages - currentPage + 1
		daysLeft := days - day + 1
		perDay := int(math.Ceil(float64(remaining) / float64(daysLeft)))
		endPage := currentPage + perDay - 1

		if day == days {
			endPage = quranpkg.TotalPages
		}

		if endPage > quranpkg.TotalPages {
			endPage = quranpkg.TotalPages
		}

		startPos := enrichFromPage(currentPage)
		endPos := enrichFromPage(endPage)

		schedules = append(schedules, entity.PlanSchedule{
			DayNumber:     day,
			ScheduledDate: currentDate,
			StartPosition: startPos,
			EndPosition:   endPos,
		})

		currentPage = endPage + 1
		currentDate = currentDate.Add(24 * time.Hour)

		if currentPage > quranpkg.TotalPages {
			break
		}
	}

	return schedules, nil
}

func enrichFromPage(page int) entity.ReadingPosition {
	surah := quranpkg.SurahForPage(page)

	return entity.ReadingPosition{
		Page:      page,
		Surah:     surah.Number,
		Verse:     1,
		Juz:       quranpkg.JuzForPage(page),
		SurahName: surah.NameEn,
	}
}

func nextPosition(position entity.ReadingPosition) entity.ReadingPosition {
	nextPage := min(position.Page+1, quranpkg.TotalPages)

	return enrichFromPage(nextPage)
}

func daysInclusive(startDate, targetDate time.Time) int {
	start := normalizeDate(startDate)
	target := normalizeDate(targetDate)

	return int(target.Sub(start).Hours()/24) + 1
}

func normalizeDate(v time.Time) time.Time {
	y, m, d := v.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func withinBoundary(value, start, end entity.ReadingPosition) bool {
	return value.Page >= start.Page && value.Page <= end.Page
}
