package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	"qurafy-services/internal/reminder/entity"
)

type logRepository struct {
	pool *pgxpool.Pool
}

// NewLogRepository builds the reminder log store over the connection pool.
func NewLogRepository(pool *pgxpool.Pool) LogRepository {
	return &logRepository{pool: pool}
}

func (r *logRepository) ClaimSlot(ctx context.Context, log entity.ReminderLog) (entity.ReminderLog, bool, error) {
	parsedUser, err := parseUUID(log.UserID)
	if err != nil {
		return entity.ReminderLog{}, false, err
	}

	var parsedPlan pgtype.UUID

	if log.PlanID != nil {
		parsedPlan, err = parseUUID(*log.PlanID)
		if err != nil {
			return entity.ReminderLog{}, false, err
		}
	}

	row, err := generated.New(r.pool).ClaimReminderLogSlot(ctx, generated.ClaimReminderLogSlotParams{
		UserID:       parsedUser,
		PlanID:       parsedPlan,
		Kind:         string(log.Kind),
		LocalDate:    date(log.LocalDate),
		PauseEndedOn: optionalDate(log.PauseEndedOn),
		ScheduledAt:  optionalTimestamptz(log.ScheduledAt),
		Status:       string(log.Status),
		SkipReason:   text(skipReasonValue(log.SkipReason)),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.ReminderLog{}, false, nil
		}

		return entity.ReminderLog{}, false, err
	}

	return mapLog(row), true, nil
}

func (r *logRepository) MarkSent(ctx context.Context, id string, providerMessageID string, deviceCount int, at time.Time) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}

	var messageID *string
	if providerMessageID != "" {
		messageID = &providerMessageID
	}

	return generated.New(r.pool).MarkReminderLogSent(ctx, generated.MarkReminderLogSentParams{
		ID:                parsed,
		SentAt:            timestamptz(at),
		ProviderMessageID: text(messageID),
		DeviceCount:       int32(deviceCount),
	})
}

func (r *logRepository) MarkFailed(ctx context.Context, id string) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}

	return generated.New(r.pool).MarkReminderLogFailed(ctx, parsed)
}

func (r *logRepository) MarkTerminal(ctx context.Context, id string, status entity.ReminderStatus, reason *entity.SkipReason) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}

	return generated.New(r.pool).MarkReminderLogTerminal(ctx, generated.MarkReminderLogTerminalParams{
		ID:         parsed,
		Status:     string(status),
		SkipReason: text(skipReasonValue(reason)),
	})
}

func (r *logRepository) RecordOpen(ctx context.Context, id string, userID string, at time.Time, source entity.OpenSource, window time.Duration) (bool, error) {
	parsedID, err := parseUUID(id)
	if err != nil {
		return false, err
	}

	parsedUser, err := parseUUID(userID)
	if err != nil {
		return false, err
	}

	affected, err := generated.New(r.pool).RecordReminderLogOpen(ctx, generated.RecordReminderLogOpenParams{
		ID:         parsedID,
		UserID:     parsedUser,
		OpenedAt:   timestamptz(at),
		OpenSource: text(openSourceValue(&source)),
		Column5:    int32(window.Seconds()),
	})
	if err != nil {
		return false, err
	}

	return affected > 0, nil
}

func (r *logRepository) CountSentOnDate(ctx context.Context, userID string, localDate time.Time) (int, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return 0, err
	}

	count, err := generated.New(r.pool).CountSentReminderLogsOnDate(ctx, generated.CountSentReminderLogsOnDateParams{
		UserID:    parsed,
		LocalDate: date(localDate),
	})
	if err != nil {
		return 0, err
	}

	return int(count), nil
}

func (r *logRepository) HasResumeLogForPause(ctx context.Context, userID string, pauseEndedOn time.Time) (bool, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return false, err
	}

	exists, err := generated.New(r.pool).HasResumeReminderLogForPause(ctx, generated.HasResumeReminderLogForPauseParams{
		UserID:       parsed,
		PauseEndedOn: date(pauseEndedOn),
	})
	if err != nil {
		return false, err
	}

	return exists, nil
}

func (r *logRepository) ReclaimStalePending(ctx context.Context, olderThan time.Time) (int, error) {
	affected, err := generated.New(r.pool).ReclaimStalePendingReminderLogs(ctx, timestamptz(olderThan))
	if err != nil {
		return 0, err
	}

	return int(affected), nil
}

func skipReasonValue(reason *entity.SkipReason) *string {
	if reason == nil {
		return nil
	}

	value := string(*reason)
	return &value
}

func openSourceValue(source *entity.OpenSource) *string {
	if source == nil {
		return nil
	}

	value := string(*source)
	return &value
}
