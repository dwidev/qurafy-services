package usecase

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/apperror"

	"github.com/google/uuid"
)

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

	// Resolve starting position ke (surah, ayah) kanonik, apapun bentuk input
	// dari klien: Surah+Ayat (paling presisi), Juz (presisi), atau Page
	// (approximate — lihat pkg/quran ApproxVerseForPage). §5.2 PRD.
	surah, ayah, err := resolveStartPosition(input.StartPosition)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	startPosition := EnrichPosition(entity.ReadingPosition{Surah: surah, Verse: ayah})

	plan := entity.KhatamPlan{
		ID:            uuid.NewString(),
		UserID:        input.UserID,
		Name:          input.Name,
		StartPosition: startPosition,
		StartSource:   input.StartSource,
		StartDate:     normalizeDate(input.StartDate),
		TargetDate:    normalizeDate(input.TargetDate),
		Status:        entity.PlanStatusActive,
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
