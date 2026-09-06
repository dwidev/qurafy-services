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

	"github.com/google/uuid"
)

type Service struct {
	plans     repository.PlanRepository
	schedules repository.ScheduleRepository
	sessions  repository.SessionRepository
}

func New(plans repository.PlanRepository, schedules repository.ScheduleRepository, sessions repository.SessionRepository) *Service {
	return &Service{plans: plans, schedules: schedules, sessions: sessions}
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

	plan := entity.KhatamPlan{
		ID:            uuid.NewString(),
		UserID:        input.UserID,
		Name:          input.Name,
		StartPosition: input.StartPosition,
		StartSource:   input.StartSource,
		StartDate:     normalizeDate(input.StartDate),
		TargetDate:    normalizeDate(input.TargetDate),
		Status:        entity.PlanStatusActive,
	}

	if plan.StartPosition.Page <= 0 {
		return entity.KhatamPlan{}, nil, apperror.WithMessage(apperror.ErrInvalidRequest, "start position page must be provided")
	}

	schedules, err := generateSchedules(plan.StartPosition, plan.StartDate, plan.TargetDate)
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
	return plan, nil
}

func (s *Service) Schedules(ctx context.Context, planID string) ([]entity.PlanSchedule, error) {
	return s.schedules.FindByPlanID(ctx, planID)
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
		StartPosition:   input.StartPosition,
		EndPosition:     input.EndPosition,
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
	if startedAt.After(input.EndedAt) {
		return entity.ReadingSession{}, apperror.WithMessage(apperror.ErrInvalidRequest, "ended_at must be after started_at")
	}

	session, err := s.CreateSession(ctx, CreateSessionInput{
		ScheduleID:      input.ScheduleID,
		StartPosition:   schedule.StartPosition,
		EndPosition:     &input.EndPosition,
		StartedAt:       startedAt,
		EndedAt:         &input.EndedAt,
		DurationSeconds: &input.DurationSeconds,
		RequestID:       input.RequestID,
	})
	if err != nil {
		return entity.ReadingSession{}, err
	}

	if err := s.schedules.UpdateStatus(ctx, input.ScheduleID, entity.ScheduleStatusCompleted); err != nil {
		return entity.ReadingSession{}, err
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

	if targetDate.Before(plan.StartDate) {
		return entity.KhatamPlan{}, nil, apperror.WithMessage(apperror.ErrInvalidRequest, "target date must be on or after start date")
	}

	if err := s.plans.UpdateTargetDate(ctx, planID, targetDate); err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	if err := s.schedules.DeleteFutureByPlanID(ctx, planID, time.Now()); err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	schedules, err := generateSchedules(plan.StartPosition, time.Now(), targetDate)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}
	for i := range schedules {
		schedules[i].ID = uuid.NewString()
		schedules[i].PlanID = planID
	}
	if err := s.schedules.CreateMany(ctx, schedules); err != nil {
		return entity.KhatamPlan{}, nil, err
	}
	return plan, schedules, nil
}

func (s *Service) Cancel(ctx context.Context, planID string) error {
	return s.plans.UpdateStatus(ctx, planID, entity.PlanStatusCancelled)
}

func generateSchedules(start entity.ReadingPosition, startDate, targetDate time.Time) ([]entity.PlanSchedule, error) {
	days := daysInclusive(startDate, targetDate)
	if days <= 0 {
		return nil, apperror.WithMessage(apperror.ErrInvalidRequest, "date range must be at least one day")
	}

	totalPages := 604 - start.Page + 1
	if totalPages <= 0 {
		return nil, apperror.WithMessage(apperror.ErrInvalidRequest, "start page must be within quran range")
	}

	perDay := int(math.Ceil(float64(totalPages) / float64(days)))
	if perDay <= 0 {
		perDay = 1
	}

	schedules := make([]entity.PlanSchedule, 0, days)
	current := start
	currentDate := normalizeDate(startDate)

	for day := 1; day <= days; day++ {
		end := advancePosition(current, perDay)

		if day == days {
			end = entity.ReadingPosition{Page: 604, Surah: current.Surah, Verse: current.Verse, Juz: current.Juz}
		}

		schedules = append(schedules, entity.PlanSchedule{
			DayNumber:     day,
			ScheduledDate: currentDate,
			StartPosition: current,
			EndPosition:   end,
		})

		current = nextPosition(end)
		currentDate = currentDate.Add(24 * time.Hour)
	}

	return schedules, nil
}

func advancePosition(position entity.ReadingPosition, pages int) entity.ReadingPosition {
	next := position
	next.Page += pages

	if next.Page > 604 {
		next.Page = 604
	}

	return next
}

func nextPosition(position entity.ReadingPosition) entity.ReadingPosition {
	next := position

	if next.Page < 604 {
		next.Page++
	}

	return next
}

func daysInclusive(startDate, targetDate time.Time) int {
	start := normalizeDate(startDate)
	target := normalizeDate(targetDate)

	return int(target.Sub(start).Hours()/24) + 1
}

func normalizeDate(v time.Time) time.Time {
	return time.Date(v.Year(), v.Month(), v.Day(), 0, 0, 0, 0, v.Location())
}

func withinBoundary(value, start, end entity.ReadingPosition) bool {
	return value.Page >= start.Page && value.Page <= end.Page
}
