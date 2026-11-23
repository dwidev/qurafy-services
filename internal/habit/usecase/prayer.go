package usecase

import (
	"context"
	"strings"
	"time"

	"qurafy-services/internal/habit/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/timeutil"
)

// ListPrayers returns the fixed 5-item checklist for a date (default today).
func (s *Service) ListPrayers(ctx context.Context, input ListPrayersInput) (entity.PrayerChecklist, error) {
	if strings.TrimSpace(input.UserID) == "" {
		return entity.PrayerChecklist{}, apperror.ErrUnauthorized
	}

	today := s.resolveToday(ctx, input.UserID, input.Timezone, input.Today)

	date := today
	if input.Date != nil {
		date = *input.Date
	}
	if date.After(today) {
		return entity.PrayerChecklist{}, apperror.WithMessage(apperror.ErrInvalidRequest, "date must not be in the future")
	}

	return s.prayerChecklist(ctx, input.UserID, date)
}

type SetPrayerDoneInput struct {
	UserID    string
	PrayerKey string
	Date      string
	Done      bool
	Timezone  string
	Today     time.Time // optional override (tests)
}

func (s *Service) SetPrayerDone(ctx context.Context, input SetPrayerDoneInput) (entity.PrayerToggleResult, error) {
	if strings.TrimSpace(input.UserID) == "" {
		return entity.PrayerToggleResult{}, apperror.ErrUnauthorized
	}

	if !entity.ValidPrayerKey(input.PrayerKey) {
		return entity.PrayerToggleResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "prayerKey is not recognised")
	}

	today := s.resolveToday(ctx, input.UserID, input.Timezone, input.Today)

	date, err := timeutil.ParseDate(input.Date)
	if err != nil {
		return entity.PrayerToggleResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "date must be YYYY-MM-DD")
	}
	if date.After(today) {
		return entity.PrayerToggleResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "date must not be in the future")
	}

	if input.Done {
		err = s.repo.InsertPrayerLog(ctx, input.UserID, date, input.PrayerKey)
	} else {
		err = s.repo.DeletePrayerLog(ctx, input.UserID, date, input.PrayerKey)
	}
	if err != nil {
		return entity.PrayerToggleResult{}, apperror.Wrap(apperror.ErrInternal, err)
	}

	doneCount, err := s.repo.CountPrayerKeys(ctx, input.UserID, date)
	if err != nil {
		return entity.PrayerToggleResult{}, apperror.Wrap(apperror.ErrInternal, err)
	}

	return entity.PrayerToggleResult{
		Date:      date.Format(timeutil.DateFormat),
		PrayerKey: entity.PrayerKey(input.PrayerKey),
		Done:      input.Done,
		DoneCount: doneCount,
		Total:     len(entity.PrayerCatalog),
	}, nil
}

// prayerChecklist joins the fixed catalogue with the logged prayers for a date.
func (s *Service) prayerChecklist(ctx context.Context, userID string, date time.Time) (entity.PrayerChecklist, error) {
	logged, err := s.repo.ListPrayerKeys(ctx, userID, date)
	if err != nil {
		return entity.PrayerChecklist{}, apperror.Wrap(apperror.ErrInternal, err)
	}

	doneSet := make(map[string]bool, len(logged))
	for _, key := range logged {
		doneSet[key] = true
	}

	items := make([]entity.PrayerItem, 0, len(entity.PrayerCatalog))
	doneCount := 0
	for _, prayer := range entity.PrayerCatalog {
		done := doneSet[string(prayer.Key)]
		if done {
			doneCount++
		}

		items = append(items, entity.PrayerItem{
			PrayerKey: prayer.Key,
			Title:     prayer.Title,
			IconKey:   prayer.IconKey,
			Done:      done,
		})
	}

	return entity.PrayerChecklist{
		Date:      date.Format(timeutil.DateFormat),
		Total:     len(entity.PrayerCatalog),
		DoneCount: doneCount,
		Items:     items,
	}, nil
}
