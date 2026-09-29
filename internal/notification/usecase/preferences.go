package usecase

import (
	"context"
	"strconv"
	"strings"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/quiethours"
	"qurafy-services/pkg/timeutil"
)

// PreferencesView is the switch panel as the app reads it. EffectiveSendTime is
// the clock time the daily verse will actually arrive at today, which differs
// from SendHour when quiet hours pushed it; Shifted says so, so the app can
// explain the difference instead of guessing.
type PreferencesView struct {
	HikmahEnabled     bool
	HikmahSendHour    int
	EffectiveSendTime string
	Shifted           bool
	PencapaianEnabled bool
	QuietHours        quiethours.QuietHours
}

// UpdatePreferencesInput patches the switches. Every field is optional: absent
// means do not touch, so changing one never disturbs the other.
type UpdatePreferencesInput struct {
	UserID            string
	HikmahEnabled     *bool
	PencapaianEnabled *bool
	HikmahSendHour    *int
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

	if input.HikmahSendHour != nil {
		if *input.HikmahSendHour < 0 || *input.HikmahSendHour > entity.MaxSendHour {
			return PreferencesView{}, apperror.WithMessage(
				apperror.ErrNotificationSendHourInvalid,
				"hikmahSendHour must be a whole hour between 0 and 23",
			)
		}

		hour := *input.HikmahSendHour
		preferences.HikmahSendHour = &hour
	}

	schedule, err := s.scheduleFor(ctx, input.UserID)
	if err != nil {
		return PreferencesView{}, err
	}

	// Refuse an hour that cannot be placed, but only when the reader is choosing
	// one or is leaving the verse switched on. A patch that touches neither has
	// nothing to schedule, so it is allowed through.
	if input.HikmahSendHour != nil || preferences.HikmahEnabled {
		if _, ok := quiethours.NextSendSlot(s.now(), preferences.EffectiveSendHour(schedule.ReminderSendHour), schedule.QuietHours, locationFor(schedule.Timezone)); !ok {
			return PreferencesView{}, sendHourConflictError(preferences.EffectiveSendHour(schedule.ReminderSendHour), schedule.QuietHours)
		}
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
		Timezone:         entity.DefaultTimezone,
		ReminderSendHour: entity.DefaultHikmahSendHour,
		QuietHours: quiethours.QuietHours{
			Enabled:      true,
			StartMinutes: 22 * 60,
			EndMinutes:   4*60 + 30,
		},
	}
}

func buildPreferencesView(preferences entity.Preferences, schedule entity.Schedule) PreferencesView {
	sendHour := preferences.EffectiveSendHour(schedule.ReminderSendHour)
	loc := locationFor(schedule.Timezone)

	view := PreferencesView{
		HikmahEnabled:     preferences.HikmahEnabled,
		HikmahSendHour:    sendHour,
		PencapaianEnabled: preferences.PencapaianEnabled,
		QuietHours:        schedule.QuietHours,
	}

	if slot, ok := quiethours.ResolveSendSlot(timeutil.TodayIn(loc), sendHour, schedule.QuietHours, loc); ok {
		view.EffectiveSendTime = quiethours.FormatClock(slot, loc)
		view.Shifted = view.EffectiveSendTime != quiethours.FormatMinuteOfDay(sendHour*60)
	}

	return view
}

// sendHourConflictError builds the rejection for a send hour that cannot be
// placed. The message names the chosen hour, the quiet window, the shift budget,
// and the two clock times that would work, so the app can offer a real
// alternative instead of only reporting that something is wrong.
func sendHourConflictError(sendHour int, quiet quiethours.QuietHours) error {
	forward, backward := quiethours.NearestAllowedClockTimes(quiet)

	return apperror.WithMessage(
		apperror.ErrNotificationSendHourConflict,
		"hikmahSendHour "+quiethours.FormatMinuteOfDay(sendHour*60)+
			" falls inside quietHours "+quiethours.Label(quiet)+
			" and no allowed time is within "+strconv.Itoa(quiethours.MaxShiftMinutes)+" minutes"+
			"; the nearest allowed times are "+forward+" and "+backward,
	)
}
