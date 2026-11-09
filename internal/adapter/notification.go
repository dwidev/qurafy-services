package adapter

import (
	"context"
	"time"

	analyticsrepo "qurafy-services/internal/analytics/repository"
	khatamentity "qurafy-services/internal/khatam/entity"
	khatamrepo "qurafy-services/internal/khatam/repository"
	notificationentity "qurafy-services/internal/notification/entity"
	notificationusecase "qurafy-services/internal/notification/usecase"
	quranentity "qurafy-services/internal/quran/entity"
	quranrepo "qurafy-services/internal/quran/repository"
	reminderentity "qurafy-services/internal/reminder/entity"
	reminderjob "qurafy-services/internal/reminder/job"
	reminderrepo "qurafy-services/internal/reminder/repository"
	"qurafy-services/pkg/quiethours"
)

// The  notificationdomain answers its own questions and never reaches into
// another domain's tables. Everything below is the seam: each adapter lives here
// so the domains stay ignorant of one another, the same shape used by the other
// domain adapters in this package.

// NotificationDevice exposes the reminder domain's push tokens.
type NotificationDevice struct {
	devices reminderrepo.DeviceRepository
}

// NewNotificationDevice builds a NotificationDevice adapter.
func NewNotificationDevice(devices reminderrepo.DeviceRepository) *NotificationDevice {
	return &NotificationDevice{devices: devices}
}

func (a *NotificationDevice) ActiveTokensForUsers(ctx context.Context, userIDs []string) (map[string][]string, error) {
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

func (a *NotificationDevice) InvalidateTokens(ctx context.Context, tokens []string) error {
	if len(tokens) == 0 {
		return nil
	}

	_, err := a.devices.MarkInvalid(ctx, tokens)

	return err
}

// NotificationSchedule reads the timezone and quiet window from the reminder
// settings, which is their only home. A quiet window copied into a second table
// is a quiet window guaranteed to drift.
type NotificationSchedule struct {
	reminders reminderrepo.ReminderRepository
}

// NewNotificationSchedule builds a NotificationSchedule adapter.
func NewNotificationSchedule(reminders reminderrepo.ReminderRepository) *NotificationSchedule {
	return &NotificationSchedule{reminders: reminders}
}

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

func (a *NotificationSchedule) Schedule(ctx context.Context, userID string) (notificationentity.Schedule, error) {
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

func (a *NotificationSchedule) Schedules(ctx context.Context, userIDs []string) (map[string]notificationentity.Schedule, error) {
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

// NotificationProgress exposes the reading counters achievement detection reads.
// It is narrowed to a three-day window around the caller's date, because the
// stored date is the reader's local one while the job reasons in UTC.
type NotificationProgress struct {
	analytics analyticsrepo.AnalyticsRepository
}

// NewNotificationProgress builds a NotificationProgress adapter.
func NewNotificationProgress(analytics analyticsrepo.AnalyticsRepository) *NotificationProgress {
	return &NotificationProgress{analytics: analytics}
}

func (a *NotificationProgress) ListMilestoneCandidates(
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

// NotificationVersePool exposes the verse corpus to the notification domain,
// which must not read the verses table itself.
type NotificationVersePool struct {
	quran quranrepo.QuranRepository
}

// NewNotificationVersePool builds a NotificationVersePool adapter.
func NewNotificationVersePool(quran quranrepo.QuranRepository) *NotificationVersePool {
	return &NotificationVersePool{quran: quran}
}

func (a *NotificationVersePool) PoolSize(ctx context.Context) (int, error) {
	return a.quran.CountHikmahVersePool(
		ctx,
		notificationentity.HikmahMinTranslationChars,
		notificationentity.HikmahMaxTranslationChars,
	)
}

func (a *NotificationVersePool) PoolEntry(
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

// NotificationAchievement satisfies the khatam domain's recorder, so a finished
// khatam or a first plan lands in the notification list.
type NotificationAchievement struct {
	notifications *notificationusecase.Service
}

// NewNotificationAchievement builds a NotificationAchievement adapter.
func NewNotificationAchievement(notifications *notificationusecase.Service) *NotificationAchievement {
	return &NotificationAchievement{notifications: notifications}
}

func (a *NotificationAchievement) RecordKhatamCompleted(ctx context.Context, userID string, planID string, start khatamentity.ReadingPosition) error {
	return a.notifications.RecordKhatamCompleted(ctx, userID, planID, notificationentity.KhatamStart{
		Surah:     start.Surah,
		Verse:     start.Verse,
		SurahName: start.SurahNameID,
	})
}

// RecordFirstPlan reports the first-plan celebration as the khatam domain's own
// type, so the handler can return it in the create-plan response. It is nil when
// this was not the reader's first plan, when the recorder is unwired, or when
// the write failed: the celebration is a side effect and never blocks the plan.
func (a *NotificationAchievement) RecordFirstPlan(ctx context.Context, userID string) (*khatamentity.Notification, error) {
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

// NotificationReminderProjection satisfies the reminder job's projector, so a
// delivered reminder lands in the notification list.
type NotificationReminderProjection struct {
	notifications *notificationusecase.Service
}

// NewNotificationReminderProjection builds a NotificationReminderProjection adapter.
func NewNotificationReminderProjection(notifications *notificationusecase.Service) *NotificationReminderProjection {
	return &NotificationReminderProjection{notifications: notifications}
}

func (a *NotificationReminderProjection) ProjectReminder(ctx context.Context, projection reminderjob.Projection) error {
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

// NotificationPlan resolves active plan progress for achievement milestones.
type NotificationPlan struct {
	plans khatamrepo.PlanRepository
}

// NewNotificationPlan builds a NotificationPlan adapter.
func NewNotificationPlan(plans khatamrepo.PlanRepository) *NotificationPlan {
	return &NotificationPlan{plans: plans}
}

func (a *NotificationPlan) ActivePlanLastPageByUserID(ctx context.Context, userID string) (notificationentity.ActivePlanProgress, bool, error) {
	plan, found, err := a.plans.FindActivePlanLastPageByUserID(ctx, userID)
	if err != nil || !found {
		return notificationentity.ActivePlanProgress{}, found, err
	}

	return notificationentity.ActivePlanProgress{
		PlanID:   plan.PlanID,
		LastPage: plan.LastPage,
	}, true, nil
}

func (a *NotificationPlan) ActivePlanLastPagesByUserIDs(ctx context.Context, userIDs []string) (map[string]notificationentity.ActivePlanProgress, error) {
	plans, err := a.plans.FindActivePlanLastPagesByUserIDs(ctx, userIDs)
	if err != nil {
		return nil, err
	}

	results := make(map[string]notificationentity.ActivePlanProgress, len(plans))
	for userID, plan := range plans {
		results[userID] = notificationentity.ActivePlanProgress{
			PlanID:   plan.PlanID,
			LastPage: plan.LastPage,
		}
	}

	return results, nil
}
