package usecase

import (
	"context"
	"strings"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/quiethours"
	"qurafy-services/pkg/timeutil"
)

// PreferencesView is the switch panel as the app reads it. EffectiveSendTime is
// the clock time the daily verse will actually arrive at today, which differs
// from the fixed hour when quiet hours pushed it; Shifted says so, so the app can
// explain the difference instead of guessing.
type PreferencesView struct {
	HikmahEnabled     bool
	EffectiveSendTime string
	Shifted           bool
	PencapaianEnabled bool
	GroupEnabled      bool
	QuietHours        quiethours.QuietHours
}

// UpdatePreferencesInput patches the switches. Every field is optional: absent
// means do not touch, so changing one never disturbs the other. There is no send
// hour to set: the daily verse is fixed at entity.HikmahSendHour in the reader's
// local timezone.
type UpdatePreferencesInput struct {
	UserID            string
	HikmahEnabled     *bool
	PencapaianEnabled *bool
	GroupEnabled      *bool
}

// GetPreferences returns the reader's switches, creating nothing. A reader who
// has never touched them gets the defaults back, which is where the deliberate
// exception lives: the daily verse is on without being asked for (BR-NOTIF-10).
func (s *Service) GetPreferences(ctx context.Context, userID string) (PreferencesView, error) {
	if strings.TrimSpace(userID) == "" {
		return PreferencesView{}, apperror.ErrInvalidRequest
	}

	preferences, err := s.preferencesOrDefaults(ctx, userID)
	if err != nil {
		return PreferencesView{}, err
	}

	schedule, err := s.scheduleFor(ctx, userID)
	if err != nil {
		return PreferencesView{}, err
	}

	return buildPreferencesView(preferences, schedule), nil
}

// UpdatePreferences applies a patch. It is the only path that creates a
// preferences row, and the one the notification's own "switch off" action calls.
func (s *Service) UpdatePreferences(ctx context.Context, input UpdatePreferencesInput) (PreferencesView, error) {
	if strings.TrimSpace(input.UserID) == "" {
		return PreferencesView{}, apperror.ErrInvalidRequest
	}

	preferences, err := s.preferencesOrDefaults(ctx, input.UserID)
	if err != nil {
		return PreferencesView{}, err
	}

	if input.HikmahEnabled != nil {
		preferences.HikmahEnabled = *input.HikmahEnabled
	}

	if input.PencapaianEnabled != nil {
		preferences.PencapaianEnabled = *input.PencapaianEnabled
	}

	if input.GroupEnabled != nil {
		preferences.GroupEnabled = *input.GroupEnabled
	}

	schedule, err := s.scheduleFor(ctx, input.UserID)
	if err != nil {
		return PreferencesView{}, err
	}

	persisted, err := s.preferences.Upsert(ctx, preferences)
	if err != nil {
		return PreferencesView{}, err
	}

	return buildPreferencesView(persisted, schedule), nil
}

// scheduleFor reads the schedule a reader's pushes are placed against, falling
// back to the documented defaults when the reminder side has no row yet.
func (s *Service) scheduleFor(ctx context.Context, userID string) (entity.Schedule, error) {
	if s.schedule == nil {
		return defaultSchedule(), nil
	}

	return s.schedule.Schedule(ctx, userID)
}

func defaultSchedule() entity.Schedule {
	return entity.Schedule{
		Timezone: entity.DefaultTimezone,
		QuietHours: quiethours.QuietHours{
			Enabled:      true,
			StartMinutes: 22 * 60,
			EndMinutes:   4*60 + 30,
		},
	}
}

func buildPreferencesView(preferences entity.Preferences, schedule entity.Schedule) PreferencesView {
	sendHour := entity.HikmahSendHour
	loc := locationFor(schedule.Timezone)

	view := PreferencesView{
		HikmahEnabled:     preferences.HikmahEnabled,
		PencapaianEnabled: preferences.PencapaianEnabled,
		GroupEnabled:      preferences.GroupEnabled,
		QuietHours:        schedule.QuietHours,
	}

	if slot, ok := quiethours.ResolveSendSlot(timeutil.TodayIn(loc), sendHour, schedule.QuietHours, loc); ok {
		view.EffectiveSendTime = quiethours.FormatClock(slot, loc)
		view.Shifted = view.EffectiveSendTime != quiethours.FormatMinuteOfDay(sendHour*60)
	}

	return view
}
