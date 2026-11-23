package repository

import (
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"qurafy-services/db/generated"
	"qurafy-services/internal/habit/entity"
)

// categoryToDB maps the camelCase wire token to the snake_case column token.
func categoryToDB(category entity.Category) string {
	if category == entity.CategorySelfCare {
		return "self_care"
	}

	return string(category)
}

// categoryFromDB is the inverse of categoryToDB.
func categoryFromDB(category string) entity.Category {
	if category == "self_care" {
		return entity.CategorySelfCare
	}

	return entity.Category(category)
}

func mapHabit(row generated.Habit) entity.Habit {
	habit := entity.Habit{
		ID:              uuidString(row.ID),
		UserID:          uuidString(row.UserID),
		RequestID:       row.RequestID.String,
		Title:           row.Title,
		IconKey:         row.IconKey,
		Category:        categoryFromDB(row.Category),
		Mode:            entity.Mode(row.Mode),
		ScheduleLabel:   row.ScheduleLabel,
		TargetUnit:      row.TargetUnit,
		IsPinned:        row.IsPinned,
		Source:          entity.Source(row.Source),
		Status:          entity.Status(row.Status),
		StartDate:       row.StartDate.Time,
		ReminderEnabled: row.ReminderEnabled,
		ReminderTime:    row.ReminderTime.String,
		CreatedAt:       row.CreatedAt.Time,
		UpdatedAt:       row.UpdatedAt.Time,
	}

	if row.Target.Valid {
		value := int(row.Target.Int32)
		habit.Target = &value
	}

	return habit
}

func textValue(value string) pgtype.Text {
	if value == "" {
		return pgtype.Text{}
	}

	return pgtype.Text{String: value, Valid: true}
}

func uuidString(value pgtype.UUID) string {
	if !value.Valid {
		return ""
	}

	return uuid.UUID(value.Bytes).String()
}

func parseUUID(value string) (pgtype.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return pgtype.UUID{}, err
	}

	return pgtype.UUID{Bytes: id, Valid: true}, nil
}
