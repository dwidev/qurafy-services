package main

import (
	"context"
	"log/slog"
	"time"

	analyticsrepo "qurafy-services/internal/analytics/repository"
	"qurafy-services/internal/notification/entity"
	notificationentity "qurafy-services/internal/notification/entity"
	notificationusecase "qurafy-services/internal/notification/usecase"
	quranentity "qurafy-services/internal/quran/entity"
	quranrepo "qurafy-services/internal/quran/repository"
	reminderentity "qurafy-services/internal/reminder/entity"
	reminderjob "qurafy-services/internal/reminder/job"
	reminderrepo "qurafy-services/internal/reminder/repository"
	"qurafy-services/pkg/push"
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

func (a *notificationDeviceAdapter) ActiveTokens(ctx context.Context, userID string) ([]string, error) {
	devices, err := a.devices.FindActiveByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	tokens := make([]string, 0, len(devices))

	for _, device := range devices {
		tokens = append(tokens, device.Token)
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

func (a *notificationScheduleAdapter) Schedule(ctx context.Context, userID string) (notificationentity.Schedule, error) {
	shared, found, err := a.reminders.FindSettingsByUserID(ctx, userID)
	if err != nil {
		return notificationentity.Schedule{}, err
	}

	if !found {
		return notificationentity.Schedule{
			Timezone:         reminderentity.DefaultTimezone,
			ReminderSendHour: reminderentity.DefaultSendHour,
			QuietHours: quiethours.QuietHours{
				Enabled:      reminderentity.DefaultQuietHoursEnabled,
				StartMinutes: reminderentity.DefaultQuietStartMinutes,
				EndMinutes:   reminderentity.DefaultQuietEndMinutes,
			},
		}, nil
	}

	return notificationentity.Schedule{
		Timezone:         shared.Timezone,
		ReminderSendHour: shared.SendHour,
		QuietHours:       shared.QuietHours,
	}, nil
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
		SurahNameID:   verse.SurahNameID,
		SurahNameEN:   verse.SurahNameEN,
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

func (a *achievementAdapter) RecordFirstPlan(ctx context.Context, userID string) error {
	return a.notifications.RecordFirstPlan(ctx, userID)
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

// notificationPushAdapter adapts push.Sender to notificationusecase.ImmediateSender,
// handling FCM delivery and updating delivery status immediately.
type notificationPushAdapter struct {
	sender        push.Sender
	notifications *notificationusecase.Service
	logger        *slog.Logger
}

func (a *notificationPushAdapter) Send(ctx context.Context, data entity.ImmediateData) error {
	if a.sender == nil || len(data.Tokens) == 0 {
		return nil
	}

	msg := data.ToPushMessage()
	result, err := a.sender.Send(ctx, msg)
	itemID := data.ItemID

	if err != nil {
		a.logger.Error("direct notification delivery failed", "kind", data.Kind, "item_id", itemID)
		_ = a.notifications.MarkPushFailed(ctx, itemID, nil)
		return err
	}

	if result.SuccessCount == 0 {
		_ = a.notifications.MarkPushFailed(ctx, itemID, result.StaleTokens)
		return nil
	}

	if err := a.notifications.MarkPushed(ctx, itemID, result.MessageID, result.SuccessCount, time.Now()); err != nil {
		a.logger.Error("record direct notification delivery", "item_id", itemID, "error", err)
	}

	if len(result.StaleTokens) > 0 {
		_ = a.notifications.InvalidateTokens(ctx, result.StaleTokens)
	}

	return nil
}
