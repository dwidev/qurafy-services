package repository

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"qurafy-services/db/generated"
	"qurafy-services/internal/khatam/entity"
	quranpkg "qurafy-services/pkg/quran"
	"qurafy-services/pkg/readingsource"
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

// optionalDate memetakan tanggal opsional ke pgtype.Date. Nil berarti filter
// tidak aktif, sehingga query mengembalikan seluruh plan; tanggal terisi
// memotong semua baris sebelum hari itu.
func optionalDate(value *time.Time) pgtype.Date {
	if value == nil {
		return pgtype.Date{}
	}

	return pgtype.Date{Time: *value, Valid: true}
}

func marshalPosition(value entity.ReadingPosition) []byte {
	raw, _ := json.Marshal(value)
	return raw
}

// legacyPosition menampung bentuk posisi LAMA yang tersimpan di JSONB sebelum
// rename: `{"surahName":"Al-Baqarah"}`. Dipakai sebagai fallback baca agar data
// historis (termasuk khatam UAT) tetap menampilkan nama surah meski belum
// di-backfill migrasi 0033.
type legacyPosition struct {
	SurahName string `json:"surahName"`
}

func unmarshalPosition(raw []byte) entity.ReadingPosition {
	var position entity.ReadingPosition
	_ = json.Unmarshal(raw, &position)

	// Fallback: posisi lama menyimpan nama di `surahName`, bukan `surahNameId`.
	if position.SurahNameID == "" {
		var legacy legacyPosition
		if err := json.Unmarshal(raw, &legacy); err == nil && legacy.SurahName != "" {
			position.SurahNameID = legacy.SurahName
		}
	}

	// Nama Arab tak ada di data lama → hitung ulang dari metadata (idempoten).
	if position.SurahNameArabic == "" && position.Surah > 0 {
		position = position.WithSurahNames()
	}

	return position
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

func mapPlan(id, userID pgtype.UUID, name pgtype.Text, startPosition []byte, startSource string, startDate, targetDate pgtype.Date, status string, lastRegeneratedAtValue pgtype.Timestamptz, pausedUntilValue pgtype.Date, smartRecoveryCount int32, lastSmartRecoveryAtValue pgtype.Timestamptz) entity.KhatamPlan {
	var planName *string
	if name.Valid {
		planName = &name.String
	}

	var lastRegeneratedAt *time.Time
	if lastRegeneratedAtValue.Valid {
		lastRegeneratedAt = &lastRegeneratedAtValue.Time
	}

	var pausedUntil *time.Time
	if pausedUntilValue.Valid {
		pausedUntil = &pausedUntilValue.Time
	}

	var lastSmartRecoveryAt *time.Time
	if lastSmartRecoveryAtValue.Valid {
		lastSmartRecoveryAt = &lastSmartRecoveryAtValue.Time
	}

	startPositionValue := unmarshalPosition(startPosition)

	return entity.KhatamPlan{
		ID:                  uuid.UUID(id.Bytes).String(),
		UserID:              uuid.UUID(userID.Bytes).String(),
		Name:                planName,
		StartPosition:       startPositionValue,
		StartSource:         entity.StartSource(startSource),
		StartDate:           startDate.Time,
		TargetDate:          targetDate.Time,
		Status:              entity.PlanStatus(status),
		LastRegeneratedAt:   lastRegeneratedAt,
		IsPaused:            pausedUntilValue.Valid,
		PausedUntil:         pausedUntil,
		SmartRecoveryCount:  int(smartRecoveryCount),
		LastSmartRecoveryAt: lastSmartRecoveryAt,
		IsFullKhatam:        IsFullKhatamPosition(startPositionValue),
	}
}

// IsFullKhatamPosition melaporkan apakah sebuah posisi menandai khatam penuh:
// dimulai dari Al-Fatihah (surah 1) ayat 1. Posisi selain itu berarti rencana
// melanjutkan dari surah/ayat tertentu.
func IsFullKhatamPosition(pos entity.ReadingPosition) bool {
	return pos.Surah == 1 && pos.Verse == 1
}

// withinPauseRange reports whether a schedule date falls inside one of the plan's
// pause windows. Used to derive the paused status, which is never persisted.
func withinPauseRange(scheduledDate time.Time, ranges []entity.PauseRange) bool {
	date := timeutil.DateOnly(scheduledDate)

	for _, window := range ranges {
		start := timeutil.DateOnly(window.StartDate)
		end := timeutil.DateOnly(window.EndDate)

		if !date.Before(start) && !date.After(end) {
			return true
		}
	}

	return false
}

func withinExcludedRange(scheduledDate time.Time, ranges []entity.ExcludedRange) bool {
	date := timeutil.DateOnly(scheduledDate)

	for _, window := range ranges {
		start := timeutil.DateOnly(window.StartDate)
		end := timeutil.DateOnly(window.EndDate)

		if !date.Before(start) && !date.After(end) {
			return true
		}
	}

	return false
}

func mapSchedule(ctx context.Context, row generated.PlanSchedule, ranges []entity.PauseRange, excluded []entity.ExcludedRange, err error) (entity.PlanSchedule, error) {
	if err != nil {
		return entity.PlanSchedule{}, err
	}

	isPaused := false
	var status entity.ScheduleStatus
	if row.Status.Valid {
		status = entity.ScheduleStatus(row.Status.String)
		if status == entity.ScheduleStatusMissed && withinExcludedRange(row.ScheduledDate.Time, excluded) {
			status = entity.ScheduleStatusExcluded
		}
	} else if withinPauseRange(row.ScheduledDate.Time, ranges) {
		status = entity.ScheduleStatusPaused
		isPaused = true
	} else if withinExcludedRange(row.ScheduledDate.Time, excluded) {
		status = entity.ScheduleStatusExcluded
	} else {
		sDate := row.ScheduledDate.Time
		if timeutil.IsPast(sDate, ctx) {
			status = entity.ScheduleStatusMissed
		} else if timeutil.IsToday(sDate, ctx) {
			status = entity.ScheduleStatusToday
		} else {
			status = entity.ScheduleStatusUpComing
		}
	}

	startPos := unmarshalPosition(row.StartPosition)
	endPos := unmarshalPosition(row.EndPosition)
	verseCount := quranpkg.VersesBetween(startPos.Surah, startPos.Verse, endPos.Surah, endPos.Verse)

	return entity.PlanSchedule{
		ID:               uuid.UUID(row.ID.Bytes).String(),
		PlanID:           uuid.UUID(row.PlanID.Bytes).String(),
		DayNumber:        int(row.DayNumber),
		ScheduledDate:    row.ScheduledDate.Time,
		StartPosition:    startPos,
		EndPosition:      endPos,
		VerseCount:       verseCount,
		EstimatedReading: quranpkg.EstimatedReading(verseCount),
		Status:           &status,
		IsPaused:         isPaused,
	}, nil
}

func mapScheduleConsistency(ctx context.Context, row generated.FindKhatamConsistencyByPlanIDRow, ranges []entity.PauseRange, excluded []entity.ExcludedRange) entity.ScheduleConsistency {
	var status entity.ScheduleStatus
	if row.Status.Valid && row.Status.String != "" {
		status = entity.ScheduleStatus(row.Status.String)
		if status == entity.ScheduleStatusMissed && withinExcludedRange(row.ScheduledDate.Time, excluded) {
			status = entity.ScheduleStatusExcluded
		}
	} else if withinPauseRange(row.ScheduledDate.Time, ranges) {
		status = entity.ScheduleStatusPaused
	} else if withinExcludedRange(row.ScheduledDate.Time, excluded) {
		status = entity.ScheduleStatusExcluded
	} else {
		sDate := row.ScheduledDate.Time
		if timeutil.IsPast(sDate, ctx) {
			status = entity.ScheduleStatusMissed
		} else if timeutil.IsToday(sDate, ctx) {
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
		ReadingSource:   readingsource.Source(row.ReadingSource),
		RequestID:       requestID,
		CreatedAt:       row.CreatedAt.Time,
	}, nil
}

func mapPlanPause(row generated.PlanPause) entity.PlanPause {
	var reasonCode *entity.PauseReason
	if row.ReasonCode.Valid {
		value := entity.PauseReason(row.ReasonCode.String)
		reasonCode = &value
	}

	var reasonNote *string
	if row.ReasonNote.Valid {
		value := row.ReasonNote.String
		reasonNote = &value
	}

	return entity.PlanPause{
		ID:         uuid.UUID(row.ID.Bytes).String(),
		PlanID:     uuid.UUID(row.PlanID.Bytes).String(),
		Sequence:   int(row.Sequence),
		StartDate:  row.StartDate.Time,
		EndDate:    row.EndDate.Time,
		ShiftDays:  int(row.ShiftDays),
		ReasonCode: reasonCode,
		ReasonNote: reasonNote,
	}
}

func mapPauseRangesByPlanID(rows []generated.FindPauseRangesByPlanIDRow) []entity.PauseRange {
	ranges := make([]entity.PauseRange, 0, len(rows))
	for _, row := range rows {
		ranges = append(ranges, entity.PauseRange{StartDate: row.StartDate.Time, EndDate: row.EndDate.Time})
	}

	return ranges
}

func mapPauseRangesByUserID(rows []generated.FindPauseRangesByUserIDRow) []entity.PauseRange {
	ranges := make([]entity.PauseRange, 0, len(rows))
	for _, row := range rows {
		ranges = append(ranges, entity.PauseRange{StartDate: row.StartDate.Time, EndDate: row.EndDate.Time})
	}

	return ranges
}

func mapScheduleReflection(row generated.ScheduleReflection, err error) (entity.ScheduleReflection, error) {
	if err != nil {
		return entity.ScheduleReflection{}, err
	}

	var encryptionIv *string
	if row.EncryptionIv.Valid {
		val := row.EncryptionIv.String
		encryptionIv = &val
	}

	return entity.ScheduleReflection{
		ID:               uuid.UUID(row.ID.Bytes).String(),
		ScheduleID:       uuid.UUID(row.ScheduleID.Bytes).String(),
		PlanID:           uuid.UUID(row.PlanID.Bytes).String(),
		UserID:           uuid.UUID(row.UserID.Bytes).String(),
		FeelingEmoji:     row.FeelingEmoji,
		FeelingLabel:     row.FeelingLabel,
		EncryptedContent: row.EncryptedContent,
		EncryptionIv:     encryptionIv,
		CreatedAt:        row.CreatedAt.Time,
		UpdatedAt:        row.UpdatedAt.Time,
	}, nil
}

func mapExcludedDayRows(rows []generated.PlanExcludedDay) []entity.ExcludedRange {
	ranges := make([]entity.ExcludedRange, 0, len(rows))
	for _, row := range rows {
		var haidCycleID *string
		if row.HaidCycleID.Valid {
			value := uuid.UUID(row.HaidCycleID.Bytes).String()
			haidCycleID = &value
		}
		ranges = append(ranges, entity.ExcludedRange{
			ID:          uuid.UUID(row.ID.Bytes).String(),
			PlanID:      uuid.UUID(row.PlanID.Bytes).String(),
			StartDate:   row.StartDate.Time,
			EndDate:     row.EndDate.Time,
			HaidCycleID: haidCycleID,
		})
	}
	return ranges
}
