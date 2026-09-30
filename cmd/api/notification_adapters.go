package main

import (
	"context"
	"time"

	analyticsrepo "qurafy-services/internal/analytics/repository"
	khatamentity "qurafy-services/internal/khatam/entity"
	notificationentity "qurafy-services/internal/notification/entity"
	notificationusecase "qurafy-services/internal/notification/usecase"
	quranentity "qurafy-services/internal/quran/entity"
	quranrepo "qurafy-services/internal/quran/repository"
	reminderentity "qurafy-services/internal/reminder/entity"
	reminderjob "qurafy-services/internal/reminder/job"
	reminderrepo "qurafy-services/internal/reminder/repository"
	"qurafy-services/pkg/quiethours"
)

// The notification domain answers its own questions and never reaches into
// another domain's tables. Everything below is the seam: each adapter lives here
// so the domains stay ignorant of one another, the same shape already used by
// reminderPlanAdapter, scheduleAdapter, and pauseRangeAdapter.

// notificationDeviceAdapter exposes the reminder domain's push tokens.
type notificationDeviceAdapter struct {
	devices reminderrepo.DeviceRepository
}

func (a *notificationDeviceAdapter) ActiveTokensForUsers(ctx context.Context, userIDs []string) (map[string][]string, error) {
	if len(userIDs) == 0 {
		return map[string][]string{}, nil
	}

	devices, err := a.devices.FindActiveByUserIDs(ctx, userIDs)
	if err != nil {
		return nil, err
	}

	tokens := make(map[string][]string, len(devices))

	for userID, userDevices := range devices {
		userTokens := make([]string, 0, len(userDevices))

		for _, device := range userDevices {
			userTokens = append(userTokens, device.Token)
		}

		tokens[userID] = userTokens
	}

	return tokens, nil
}

func (a *notificationDeviceAdapter) InvalidateTokens(ctx context.Context, tokens []string) error {
	if len(tokens) == 0 {
		return nil
	}

	_, err := a.devices.MarkInvalid(ctx, tokens)

	return err
}

// notificationScheduleAdapter reads the timezone and quiet window from the
// reminder settings, which is their only home. A quiet window copied into a
// second table is a quiet window guaranteed to drift.
type notificationScheduleAdapter struct {
	reminders reminderrepo.ReminderRepository
}

// defaultNotificationSchedule is the schedule a reader with no reminder settings
// row is placed against. The single and batched readers share it so the two
// cannot drift.
func defaultNotificationSchedule() notificationentity.Schedule {
	return notificationentity.Schedule{
		Timezone: reminderentity.DefaultTimezone,
		QuietHours: quiethours.QuietHours{
			Enabled:      reminderentity.DefaultQuietHoursEnabled,
			StartMinutes: reminderentity.DefaultQuietStartMinutes,
			EndMinutes:   reminderentity.DefaultQuietEndMinutes,
		},
	}
}

func (a *notificationScheduleAdapter) Schedule(ctx context.Context, userID string) (notificationentity.Schedule, error) {
	shared, found, err := a.reminders.FindSettingsByUserID(ctx, userID)
	if err != nil {
		return notificationentity.Schedule{}, err
	}

	if !found {
		return defaultNotificationSchedule(), nil
	}

	return notificationentity.Schedule{
		Timezone:   shared.Timezone,
		QuietHours: shared.QuietHours,
	}, nil
}

func (a *notificationScheduleAdapter) Schedules(ctx context.Context, userIDs []string) (map[string]notificationentity.Schedule, error) {
	schedules := make(map[string]notificationentity.Schedule, len(userIDs))

	if len(userIDs) == 0 {
		return schedules, nil
	}

	settings, err := a.reminders.FindSettingsByUserIDs(ctx, userIDs)
	if err != nil {
		return nil, err
	}

	for _, userID := range userIDs {
		shared, found := settings[userID]

		if !found {
			schedules[userID] = defaultNotificationSchedule()
			continue
		}

		schedules[userID] = notificationentity.Schedule{
			Timezone:   shared.Timezone,
			QuietHours: shared.QuietHours,
		}
	}

	return schedules, nil
}

// notificationProgressAdapter exposes the reading counters achievement detection
// reads. It is narrowed to a three-day window around the caller's date, because
// the stored date is the reader's local one while the job reasons in UTC.
type notificationProgressAdapter struct {
	analytics analyticsrepo.AnalyticsRepository
}

func (a *notificationProgressAdapter) ListMilestoneCandidates(
	ctx context.Context,
	localDate time.Time,
) ([]notificationentity.Progress, error) {
	candidates, err := a.analytics.ListMilestoneCandidates(ctx, localDate)
	if err != nil {
		return nil, err
	}

	progress := make([]notificationentity.Progress, 0, len(candidates))

	for _, candidate := range candidates {
		lastActive := candidate.LastActiveDate

		progress = append(progress, notificationentity.Progress{
			UserID:          candidate.UserID,
			CurrentStreak:   candidate.CurrentStreak,
			LongestStreak:   candidate.LongestStreak,
			TotalPagesRead:  candidate.TotalPagesRead,
			PagesReadToday:  candidate.PagesReadToday,
			TotalKhatamDone: candidate.TotalKhatamDone,
			LastActiveDate:  &lastActive,
		})
	}

	return progress, nil
}

// notificationVersePoolAdapter exposes the verse corpus to the notification
// domain, which must not read the verses table itself.
type notificationVersePoolAdapter struct {
	quran quranrepo.QuranRepository
}

func (a *notificationVersePoolAdapter) PoolSize(ctx context.Context) (int, error) {
	return a.quran.CountHikmahVersePool(
		ctx,
		notificationentity.HikmahMinTranslationChars,
		notificationentity.HikmahMaxTranslationChars,
	)
}

func (a *notificationVersePoolAdapter) PoolEntry(
	ctx context.Context,
	index int,
) (notificationentity.HikmahVerse, bool, error) {
	verse, found, err := a.quran.GetHikmahVersePoolEntry(
		ctx,
		notificationentity.HikmahMinTranslationChars,
		notificationentity.HikmahMaxTranslationChars,
		index,
	)
	if err != nil || !found {
		return notificationentity.HikmahVerse{}, found, err
	}

	return mapHikmahVerse(verse), true, nil
}

func mapHikmahVerse(verse quranentity.HikmahVerse) notificationentity.HikmahVerse {
	return notificationentity.HikmahVerse{
		ID:            verse.ID,
		VerseKey:      verse.VerseKey,
		SurahID:       verse.SurahID,
		VerseNumber:   verse.VerseNumber,
		TranslationID: verse.TranslationID,
		SurahName:     verse.SurahName,
	}
}

// achievementAdapter satisfies the khatam domain's recorder, so a finished
// khatam or a first plan lands in the notification list.
type achievementAdapter struct {
	notifications *notificationusecase.Service
}

func (a *achievementAdapter) RecordKhatamCompleted(ctx context.Context, userID string, planID string) error {
	return a.notifications.RecordKhatamCompleted(ctx, userID, planID)
}

// RecordFirstPlan reports the first-plan celebration as the khatam domain's own
// type, so the handler can return it in the create-plan response. It is nil when
// this was not the reader's first plan, when the recorder is unwired, or when the
// write failed: the celebration is a side effect and never blocks the plan.
func (a *achievementAdapter) RecordFirstPlan(ctx context.Context, userID string) (*khatamentity.Notification, error) {
	item, created, err := a.notifications.RecordFirstPlan(ctx, userID)
	if err != nil || !created {
		return nil, err
	}

	return &khatamentity.Notification{
		NotificationID: item.ID,
		Category:       string(item.Category),
		Kind:           string(item.Kind),
		Title:          item.Title,
		Body:           item.Body,
	}, nil
}

// reminderProjectionAdapter satisfies the reminder job's projector, so a
// delivered reminder lands in the notification list.
type reminderProjectionAdapter struct {
	notifications *notificationusecase.Service
}

func (a *reminderProjectionAdapter) ProjectReminder(ctx context.Context, projection reminderjob.Projection) error {
	return a.notifications.ProjectReminder(ctx, notificationusecase.ReminderProjection{
		UserID:        projection.UserID,
		ReminderLogID: projection.ReminderLogID,
		PlanID:        projection.PlanID,
		Kind:          projection.Kind,
		Title:         projection.Title,
		Body:          projection.Body,
		LocalDate:     projection.LocalDate,
	})
}
