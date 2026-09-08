package repository

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"qurafy-services/db/generated"
	"qurafy-services/internal/khatam/entity"
)

func parseUUID(value string) (pgtype.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return pgtype.UUID{}, err
	}

	return pgtype.UUID{Bytes: id, Valid: true}, nil
}

func marshalPosition(value entity.ReadingPosition) []byte {
	raw, _ := json.Marshal(value)
	return raw
}

func unmarshalPosition(raw []byte) entity.ReadingPosition {
	var position entity.ReadingPosition
	_ = json.Unmarshal(raw, &position)
	return position
}

func text(value *string) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}

	return pgtype.Text{String: *value, Valid: true}
}

func date(value time.Time) pgtype.Date {
	return pgtype.Date{Time: value, Valid: true}
}

func timestamptz(value *time.Time) pgtype.Timestamptz {
	if value == nil {
		return pgtype.Timestamptz{}
	}

	return pgtype.Timestamptz{Time: *value, Valid: true}
}

func marshalPositionValue(value *entity.ReadingPosition) []byte {
	if value == nil {
		return nil
	}
	return marshalPosition(*value)
}

func int4(value *int) pgtype.Int4 {
	if value == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(*value), Valid: true}
}

func normalizeDate(v time.Time) time.Time {
	y, m, d := v.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func mapPlan(row generated.KhatamPlan, err error) (entity.KhatamPlan, error) {
	if err != nil {
		return entity.KhatamPlan{}, err
	}

	var name *string
	if row.Name.Valid {
		name = &row.Name.String
	}

	return entity.KhatamPlan{
		ID:            uuid.UUID(row.ID.Bytes).String(),
		UserID:        uuid.UUID(row.UserID.Bytes).String(),
		Name:          name,
		StartPosition: unmarshalPosition(row.StartPosition),
		StartSource:   entity.StartSource(row.StartSource),
		StartDate:     row.StartDate.Time,
		TargetDate:    row.TargetDate.Time,
		Status:        entity.PlanStatus(row.Status),
	}, nil
}

func mapSchedule(row generated.PlanSchedule, err error) (entity.PlanSchedule, error) {
	if err != nil {
		return entity.PlanSchedule{}, err
	}

	var status entity.ScheduleStatus
	if row.Status.Valid {
		status = entity.ScheduleStatus(row.Status.String)
	} else {
		sDate := normalizeDate(row.ScheduledDate.Time)
		today := normalizeDate(time.Now())
		if sDate.Before(today) {
			status = entity.ScheduleStatusMissed
		} else if sDate.Equal(today) {
			status = entity.ScheduleStatusToday
		} else {
			status = entity.ScheduleStatusUpComing
		}
	}

	return entity.PlanSchedule{
		ID:            uuid.UUID(row.ID.Bytes).String(),
		PlanID:        uuid.UUID(row.PlanID.Bytes).String(),
		DayNumber:     int(row.DayNumber),
		ScheduledDate: row.ScheduledDate.Time,
		StartPosition: unmarshalPosition(row.StartPosition),
		EndPosition:   unmarshalPosition(row.EndPosition),
		Status:        &status,
	}, nil
}

func mapScheduleConsistency(row generated.FindKhatamConsistencyByPlanIDRow) entity.ScheduleConsistency {
	var status entity.ScheduleStatus
	if row.Status.Valid && row.Status.String != "" {
		status = entity.ScheduleStatus(row.Status.String)
	} else {
		sDate := normalizeDate(row.ScheduledDate.Time)
		today := normalizeDate(time.Now())
		if sDate.Before(today) {
			status = entity.ScheduleStatusMissed
		} else if sDate.Equal(today) {
			status = entity.ScheduleStatusToday
		} else {
			status = entity.ScheduleStatusUpComing
		}
	}

	return entity.ScheduleConsistency{
		DayNumber:     int(row.DayNumber),
		ScheduledDate: row.ScheduledDate.Time,
		Status:        &status,
	}
}

func mapSession(row generated.ReadingSession, err error) (entity.ReadingSession, error) {
	if err != nil {
		return entity.ReadingSession{}, err
	}

	var end *entity.ReadingPosition
	if len(row.EndPosition) > 0 {
		position := unmarshalPosition(row.EndPosition)
		end = &position
	}

	var requestID *string
	if row.RequestID.Valid {
		value := uuid.UUID(row.RequestID.Bytes).String()
		requestID = &value
	}

	var endedAt *time.Time
	if row.EndedAt.Valid {
		value := row.EndedAt.Time
		endedAt = &value
	}

	var duration *int
	if row.DurationSeconds.Valid {
		value := int(row.DurationSeconds.Int32)
		duration = &value
	}

	return entity.ReadingSession{
		ID:              uuid.UUID(row.ID.Bytes).String(),
		ScheduleID:      uuid.UUID(row.ScheduleID.Bytes).String(),
		StartPosition:   unmarshalPosition(row.StartPosition),
		EndPosition:     end,
		StartedAt:       row.StartedAt.Time,
		EndedAt:         endedAt,
		DurationSeconds: duration,
		RequestID:       requestID,
	}, nil
}
