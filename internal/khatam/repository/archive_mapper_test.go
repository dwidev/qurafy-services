package repository

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"qurafy-services/db/generated"
	"qurafy-services/internal/khatam/entity"
)

func TestMapArchiveDetailRows_GroupsSessionsAndKeepsEmptyDays(t *testing.T) {
	archiveID := pgUUID(t, "00000000-0000-4000-8000-000000000001")
	schedule1 := pgUUID(t, "00000000-0000-4000-8000-000000000002")
	schedule2 := pgUUID(t, "00000000-0000-4000-8000-000000000003")
	session1 := pgUUID(t, "00000000-0000-4000-8000-000000000004")
	session2 := pgUUID(t, "00000000-0000-4000-8000-000000000005")
	archivePosition := mustJSON(t, entity.ReadingPosition{Page: 1, Surah: 1, Verse: 1, Juz: 1})
	scheduleStart := mustJSON(t, entity.ReadingPosition{Page: 1, Surah: 1, Verse: 1, Juz: 1})
	scheduleEnd := mustJSON(t, entity.ReadingPosition{Page: 21, Surah: 2, Verse: 141, Juz: 1})
	sessionStart := mustJSON(t, entity.ReadingPosition{Page: 1, Surah: 1, Verse: 1, Juz: 1})
	sessionEnd := mustJSON(t, entity.ReadingPosition{Page: 4, Surah: 2, Verse: 25, Juz: 1})
	startedAt1 := pgtype.Timestamptz{Time: time.Date(2026, 9, 6, 8, 0, 0, 0, time.UTC), Valid: true}
	startedAt2 := pgtype.Timestamptz{Time: time.Date(2026, 9, 6, 9, 0, 0, 0, time.UTC), Valid: true}
	completedStatus := pgtype.Text{String: "completed", Valid: true}

	base := generated.GetKhatamArchiveDetailRowsByUserIDRow{
		ArchiveID:                  archiveID,
		ArchiveName:                pgtype.Text{String: "Khatam", Valid: true},
		ArchiveStartPosition:       archivePosition,
		ArchiveStartSource:         "manual",
		ArchiveStartDate:           pgtype.Date{Time: time.Date(2026, 9, 6, 0, 0, 0, 0, time.UTC), Valid: true},
		ArchiveCompletedAt:         pgtype.Timestamptz{Time: time.Date(2026, 10, 6, 12, 0, 0, 0, time.UTC), Valid: true},
		ArchiveTotalDays:           30,
		ArchiveTotalReadingSeconds: 1200,
		ArchiveStartingSurahName:   "Al-Fatihah",
		ArchivePagesRead:           604,
	}
	rows := []generated.GetKhatamArchiveDetailRowsByUserIDRow{
		{
			ArchiveID: archiveID, ArchiveName: base.ArchiveName, ArchiveStartPosition: archivePosition,
			ArchiveStartSource: "manual", ArchiveStartDate: base.ArchiveStartDate, ArchiveCompletedAt: base.ArchiveCompletedAt,
			ArchiveTotalDays: 30, ArchiveTotalReadingSeconds: 1200, ArchiveStartingSurahName: "Al-Fatihah", ArchivePagesRead: 604,
			ScheduleID: schedule1, DayNumber: pgtype.Int4{Int32: 1, Valid: true}, ScheduledDate: base.ArchiveStartDate,
			ScheduleStartPosition: scheduleStart, ScheduleEndPosition: scheduleEnd, ScheduleStatus: completedStatus,
			SessionID: session1, SessionStartPosition: sessionStart, SessionEndPosition: sessionEnd,
			SessionStartedAt: startedAt1, SessionDurationSeconds: pgtype.Int4{Int32: 600, Valid: true},
		},
		{
			ArchiveID: archiveID, ArchiveName: base.ArchiveName, ArchiveStartPosition: archivePosition,
			ArchiveStartSource: "manual", ArchiveStartDate: base.ArchiveStartDate, ArchiveCompletedAt: base.ArchiveCompletedAt,
			ArchiveTotalDays: 30, ArchiveTotalReadingSeconds: 1200, ArchiveStartingSurahName: "Al-Fatihah", ArchivePagesRead: 604,
			ScheduleID: schedule1, DayNumber: pgtype.Int4{Int32: 1, Valid: true}, ScheduledDate: base.ArchiveStartDate,
			ScheduleStartPosition: scheduleStart, ScheduleEndPosition: scheduleEnd, ScheduleStatus: completedStatus,
			SessionID: session2, SessionStartPosition: sessionStart, SessionEndPosition: sessionEnd,
			SessionStartedAt: startedAt2,
		},
		{
			ArchiveID: archiveID, ArchiveName: base.ArchiveName, ArchiveStartPosition: archivePosition,
			ArchiveStartSource: "manual", ArchiveStartDate: base.ArchiveStartDate, ArchiveCompletedAt: base.ArchiveCompletedAt,
			ArchiveTotalDays: 30, ArchiveTotalReadingSeconds: 1200, ArchiveStartingSurahName: "Al-Fatihah", ArchivePagesRead: 604,
			ScheduleID: schedule2, DayNumber: pgtype.Int4{Int32: 2, Valid: true}, ScheduledDate: pgtype.Date{Time: time.Date(2026, 9, 7, 0, 0, 0, 0, time.UTC), Valid: true},
			ScheduleStartPosition: scheduleStart, ScheduleEndPosition: scheduleEnd,
		},
	}

	detail := mapArchiveDetailRows(rows)
	if detail.Archive.PlanID != uuid.UUID(archiveID.Bytes).String() {
		t.Fatalf("unexpected plan ID: %s", detail.Archive.PlanID)
	}
	if len(detail.ReadingHistory.Days) != 2 {
		t.Fatalf("expected two days, got %d", len(detail.ReadingHistory.Days))
	}
	firstDay := detail.ReadingHistory.Days[0]
	if firstDay.Status == nil || *firstDay.Status != entity.ScheduleStatusCompleted || len(firstDay.Sessions) != 2 {
		t.Fatalf("unexpected first day: %+v", firstDay)
	}
	if firstDay.Sessions[0].SessionNumber != 1 || firstDay.Sessions[1].SessionNumber != 2 {
		t.Fatalf("sessions not numbered in order: %+v", firstDay.Sessions)
	}
	if firstDay.Sessions[1].EndedAt != nil || firstDay.Sessions[1].DurationSeconds != nil {
		t.Fatalf("nullable session values were not preserved: %+v", firstDay.Sessions[1])
	}
	if detail.ReadingHistory.Days[1].Status != nil || detail.ReadingHistory.Days[1].Sessions == nil || len(detail.ReadingHistory.Days[1].Sessions) != 0 {
		t.Fatalf("empty day or null persisted status was lost: %+v", detail.ReadingHistory.Days[1])
	}
}

func pgUUID(t *testing.T, value string) pgtype.UUID {
	t.Helper()
	parsed, err := uuid.Parse(value)
	if err != nil {
		t.Fatal(err)
	}
	return pgtype.UUID{Bytes: parsed, Valid: true}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}
