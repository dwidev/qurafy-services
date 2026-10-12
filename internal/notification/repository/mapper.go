package repository

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"qurafy-services/db/generated"
	"qurafy-services/internal/notification/entity"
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

func intPtr(value pgtype.Int2) *int {
	if !value.Valid {
		return nil
	}

	result := int(value.Int16)
	return &result
}

// encodePayload stores the push data map. A nil map becomes an empty object so
// the column never holds the JSON literal null, which would decode as a nil map
// and surprise the handler.
func encodePayload(payload map[string]string) []byte {
	if len(payload) == 0 {
		return []byte("{}")
	}

	encoded, err := json.Marshal(payload)
	if err != nil {
		return []byte("{}")
	}

	return encoded
}

func decodePayload(raw []byte) map[string]string {
	if len(raw) == 0 {
		return map[string]string{}
	}

	decoded := map[string]string{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return map[string]string{}
	}

	return decoded
}

func mapItem(row generated.NotificationItem) entity.Item {
	return entity.Item{
		ID:         formatUUID(row.ID),
		UserID:     formatUUID(row.UserID),
		Category:   entity.Category(row.Category),
		Kind:       entity.Kind(row.Kind),
		LocalDate:  row.LocalDate.Time,
		Title:      row.Title,
		Body:       row.Body,
		Payload:    decodePayload(row.Payload),
		SourceID:   uuidPtr(row.SourceID),
		DedupKey:   row.DedupKey,
		ReadAt:     timePtr(row.ReadAt),
		PushStatus: entity.PushStatus(row.PushStatus),
		PushedAt:   timePtr(row.PushedAt),
		CreatedAt:  row.CreatedAt.Time,
	}
}

func uuidPtr(value pgtype.UUID) *string {
	if !value.Valid {
		return nil
	}

	result := formatUUID(value)
	return &result
}

func mapPreferences(row generated.NotificationPreference) entity.Preferences {
	return entity.Preferences{
		UserID:            formatUUID(row.UserID),
		HikmahEnabled:     row.HikmahEnabled,
		PencapaianEnabled: row.PencapaianEnabled,
		GroupEnabled:      row.GroupEnabled,
		HikmahNextSendAt:  timePtr(row.HikmahNextSendAt),
		RecapNextSendAt:   timePtr(row.RecapNextSendAt),
		LastReconciledAt:  timePtr(row.LastReconciledAt),
	}
}

func mapDailyVerse(row generated.DailyVerse) entity.DailyVerse {
	return entity.DailyVerse{
		VerseDate:     row.VerseDate.Time,
		VerseID:       int(row.VerseID),
		SelectionAlgo: row.SelectionAlgo,
		PushTitle:     row.PushTitle,
		PushBody:      row.PushBody,
	}
}

// mapScheduledPreference joins the preference row with the reminder settings it
// is scheduled against. The join is a LEFT JOIN, so a reader with no reminder
// settings row still gets a schedule: the quiet window falls back to the
// reminder defaults rather than to "no quiet hours", because silently dropping
// the window would let a push arrive at three in the morning.
func mapScheduledPreference(
	preferences entity.Preferences,
	timezone *string,
	quietHoursEnabled *bool,
	quietStart *int,
	quietEnd *int,
) entity.ScheduledPreference {
	schedule := entity.Schedule{
		Timezone: entity.DefaultTimezone,
		QuietHours: quiethours.QuietHours{
			Enabled:      true,
			StartMinutes: 22 * 60,
			EndMinutes:   4*60 + 30,
		},
	}

	if timezone != nil && *timezone != "" {
		schedule.Timezone = *timezone
	}

	if quietHoursEnabled != nil {
		schedule.QuietHours.Enabled = *quietHoursEnabled
	}

	if quietStart != nil {
		schedule.QuietHours.StartMinutes = *quietStart
	}

	if quietEnd != nil {
		schedule.QuietHours.EndMinutes = *quietEnd
	}

	return entity.ScheduledPreference{
		Preferences: preferences,
		Schedule:    schedule,
	}
}

func mapDuePreference(row generated.ListDueHikmahPreferencesRow) entity.ScheduledPreference {
	return mapScheduledPreference(
		entity.Preferences{
			UserID:            formatUUID(row.UserID),
			HikmahEnabled:     row.HikmahEnabled,
			PencapaianEnabled: row.PencapaianEnabled,
			HikmahNextSendAt:  timePtr(row.HikmahNextSendAt),
			LastReconciledAt:  timePtr(row.LastReconciledAt),
		},
		stringPtr(row.Timezone),
		boolPtr(row.QuietHoursEnabled),
		intPtr(row.QuietHoursStartMinutes),
		intPtr(row.QuietHoursEndMinutes),
	)
}

func mapDormantPreference(row generated.ListDormantHikmahPreferencesRow) entity.ScheduledPreference {
	return mapScheduledPreference(
		entity.Preferences{
			UserID:            formatUUID(row.UserID),
			HikmahEnabled:     row.HikmahEnabled,
			PencapaianEnabled: row.PencapaianEnabled,
			HikmahNextSendAt:  timePtr(row.HikmahNextSendAt),
			LastReconciledAt:  timePtr(row.LastReconciledAt),
		},
		stringPtr(row.Timezone),
		boolPtr(row.QuietHoursEnabled),
		intPtr(row.QuietHoursStartMinutes),
		intPtr(row.QuietHoursEndMinutes),
	)
}

func mapDueRecapPreference(row generated.ListDueRecapPreferencesRow) entity.ScheduledPreference {
	return mapScheduledPreference(
		entity.Preferences{
			UserID:            formatUUID(row.UserID),
			HikmahEnabled:     row.HikmahEnabled,
			PencapaianEnabled: row.PencapaianEnabled,
			HikmahNextSendAt:  timePtr(row.HikmahNextSendAt),
			RecapNextSendAt:   timePtr(row.RecapNextSendAt),
			LastReconciledAt:  timePtr(row.LastReconciledAt),
		},
		stringPtr(row.Timezone),
		boolPtr(row.QuietHoursEnabled),
		intPtr(row.QuietHoursStartMinutes),
		intPtr(row.QuietHoursEndMinutes),
	)
}

func mapDormantRecapPreference(row generated.ListDormantRecapPreferencesRow) entity.ScheduledPreference {
	return mapScheduledPreference(
		entity.Preferences{
			UserID:            formatUUID(row.UserID),
			HikmahEnabled:     row.HikmahEnabled,
			PencapaianEnabled: row.PencapaianEnabled,
			HikmahNextSendAt:  timePtr(row.HikmahNextSendAt),
			RecapNextSendAt:   timePtr(row.RecapNextSendAt),
			LastReconciledAt:  timePtr(row.LastReconciledAt),
		},
		stringPtr(row.Timezone),
		boolPtr(row.QuietHoursEnabled),
		intPtr(row.QuietHoursStartMinutes),
		intPtr(row.QuietHoursEndMinutes),
	)
}

func boolPtr(value pgtype.Bool) *bool {
	if !value.Valid {
		return nil
	}

	result := value.Bool
	return &result
}
