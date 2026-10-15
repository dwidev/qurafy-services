package repository

import (
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"qurafy-services/db/generated"
	"qurafy-services/internal/reminder/entity"
	"qurafy-services/pkg/quiethours"
	"qurafy-services/pkg/timeutil"
)

func parseUUID(value string) (pgtype.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return pgtype.UUID{}, err
	}

	return pgtype.UUID{Bytes: id, Valid: true}, nil
}

func parseUUIDs(values []string) ([]pgtype.UUID, error) {
	parsed := make([]pgtype.UUID, 0, len(values))

	for _, value := range values {
		id, err := parseUUID(value)
		if err != nil {
			return nil, err
		}

		parsed = append(parsed, id)
	}

	return parsed, nil
}

func formatUUID(value pgtype.UUID) string {
	return uuid.UUID(value.Bytes).String()
}

func text(value *string) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}

	return pgtype.Text{String: *value, Valid: true}
}

func date(value time.Time) pgtype.Date {
	return pgtype.Date{Time: timeutil.DateOnly(value), Valid: true}
}

func optionalDate(value *time.Time) pgtype.Date {
	if value == nil {
		return pgtype.Date{}
	}

	return pgtype.Date{Time: timeutil.DateOnly(*value), Valid: true}
}

func timestamptz(value time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: value, Valid: true}
}

func optionalTimestamptz(value *time.Time) pgtype.Timestamptz {
	if value == nil {
		return pgtype.Timestamptz{}
	}

	return pgtype.Timestamptz{Time: *value, Valid: true}
}

func timePtr(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}

	result := value.Time
	return &result
}

func stringPtr(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}

	result := value.String
	return &result
}

func optionalReason(value pgtype.Text) *entity.SkipReason {
	if !value.Valid {
		return nil
	}

	reason := entity.SkipReason(value.String)
	return &reason
}

func int2Ptr(value pgtype.Int2) *int {
	if !value.Valid {
		return nil
	}

	result := int(value.Int16)
	return &result
}

func optionalInt2(value *int) pgtype.Int2 {
	if value == nil {
		return pgtype.Int2{}
	}

	return pgtype.Int2{Int16: int16(*value), Valid: true}
}

func mapSharedSettings(row generated.UserReminderSetting) entity.ReminderSharedSettings {
	return entity.ReminderSharedSettings{
		UserID:         formatUUID(row.UserID),
		Timezone:       row.Timezone,
		SendHour:       int(row.SendHour),
		BehindSendHour: int2Ptr(row.BehindSendHour),
		QuietHours: quiethours.QuietHours{
			Enabled:      row.QuietHoursEnabled,
			StartMinutes: int(row.QuietHoursStartMinutes),
			EndMinutes:   int(row.QuietHoursEndMinutes),
		},
	}
}

func mapReminder(row generated.UserReminder) entity.UserReminder {
	return entity.UserReminder{
		ID:               formatUUID(row.ID),
		UserID:           formatUUID(row.UserID),
		Kind:             entity.ReminderKind(row.Kind),
		IsActive:         row.IsActive,
		NextSendAt:       timePtr(row.NextSendAt),
		LastReconciledAt: timePtr(row.LastReconciledAt),
	}
}

func mapDueReminder(row generated.ListDueUserRemindersRow) entity.ScheduledReminder {
	return entity.ScheduledReminder{
		Reminder: entity.UserReminder{
			ID:               formatUUID(row.ID),
			UserID:           formatUUID(row.UserID),
			Kind:             entity.ReminderKind(row.Kind),
			IsActive:         row.IsActive,
			NextSendAt:       timePtr(row.NextSendAt),
			LastReconciledAt: timePtr(row.LastReconciledAt),
		},
		Shared: entity.ReminderSharedSettings{
			UserID:         formatUUID(row.UserID),
			Timezone:       row.Timezone,
			SendHour:       int(row.SendHour),
			BehindSendHour: int2Ptr(row.BehindSendHour),
			QuietHours: quiethours.QuietHours{
				Enabled:      row.QuietHoursEnabled,
				StartMinutes: int(row.QuietHoursStartMinutes),
				EndMinutes:   int(row.QuietHoursEndMinutes),
			},
		},
	}
}

func mapDormantReminder(row generated.ListDormantUserRemindersRow) entity.ScheduledReminder {
	return entity.ScheduledReminder{
		Reminder: entity.UserReminder{
			ID:               formatUUID(row.ID),
			UserID:           formatUUID(row.UserID),
			Kind:             entity.ReminderKind(row.Kind),
			IsActive:         row.IsActive,
			NextSendAt:       timePtr(row.NextSendAt),
			LastReconciledAt: timePtr(row.LastReconciledAt),
		},
		Shared: entity.ReminderSharedSettings{
			UserID:         formatUUID(row.UserID),
			Timezone:       row.Timezone,
			SendHour:       int(row.SendHour),
			BehindSendHour: int2Ptr(row.BehindSendHour),
			QuietHours: quiethours.QuietHours{
				Enabled:      row.QuietHoursEnabled,
				StartMinutes: int(row.QuietHoursStartMinutes),
				EndMinutes:   int(row.QuietHoursEndMinutes),
			},
		},
	}
}

func mapDevice(row generated.UserDevice) entity.UserDevice {
	var invalidatedAt *time.Time
	if row.InvalidatedAt.Valid {
		value := row.InvalidatedAt.Time
		invalidatedAt = &value
	}

	return entity.UserDevice{
		ID:            formatUUID(row.ID),
		UserID:        formatUUID(row.UserID),
		Token:         row.Token,
		Platform:      entity.DevicePlatform(row.Platform),
		DeviceID:      stringPtr(row.DeviceID),
		IsActive:      row.IsActive,
		LastSeenAt:    row.LastSeenAt.Time,
		InvalidatedAt: invalidatedAt,
	}
}

func mapLog(row generated.ReminderLog) entity.ReminderLog {
	var planID *string
	if row.PlanID.Valid {
		value := formatUUID(row.PlanID)
		planID = &value
	}

	var pauseEndedOn *time.Time
	if row.PauseEndedOn.Valid {
		value := row.PauseEndedOn.Time
		pauseEndedOn = &value
	}

	var openSource *entity.OpenSource
	if row.OpenSource.Valid {
		value := entity.OpenSource(row.OpenSource.String)
		openSource = &value
	}

	return entity.ReminderLog{
		ID:                formatUUID(row.ID),
		UserID:            formatUUID(row.UserID),
		PlanID:            planID,
		Kind:              entity.ReminderKind(row.Kind),
		LocalDate:         row.LocalDate.Time,
		PauseEndedOn:      pauseEndedOn,
		ScheduledAt:       timePtr(row.ScheduledAt),
		SentAt:            timePtr(row.SentAt),
		Status:            entity.ReminderStatus(row.Status),
		SkipReason:        optionalReason(row.SkipReason),
		ProviderMessageID: stringPtr(row.ProviderMessageID),
		DeviceCount:       int(row.DeviceCount),
		AttemptCount:      int(row.AttemptCount),
		OpenedAt:          timePtr(row.OpenedAt),
		OpenSource:        openSource,
	}
}
