package usecase

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/pagination"
	"qurafy-services/pkg/timeutil"
)

type failingTierProvider struct{}

func (failingTierProvider) Tier(context.Context, string) (entitlement.Tier, error) {
	return "", errors.New("tier provider should not be called")
}

func TestListArchives_UsesUserScopeAndReturnsEmptySlice(t *testing.T) {
	var gotUserID string
	var gotLimit, gotOffset int
	service := New(&mockPlanRepo{
		listArchivesFn: func(_ context.Context, userID string, limit, offset int) ([]entity.KhatamArchive, int, error) {
			gotUserID = userID
			gotLimit = limit
			gotOffset = offset
			return []entity.KhatamArchive{}, 0, nil
		},
	}, nil, nil, nil, nil).WithTierProvider(failingTierProvider{})

	archives, meta, err := service.ListArchives(context.Background(), "user-1", pagination.Params{Page: 2, Limit: 10})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if archives == nil || len(archives) != 0 {
		t.Fatalf("expected non-nil empty slice, got %#v", archives)
	}
	if gotUserID != "user-1" || gotLimit != 10 || gotOffset != 10 {
		t.Fatalf("unexpected repository arguments: user=%q limit=%d offset=%d", gotUserID, gotLimit, gotOffset)
	}
	if meta.TotalItems != 0 || meta.Page != 2 {
		t.Fatalf("unexpected pagination metadata: %+v", meta)
	}
}

func TestArchive_MapsMissingOrUnownedToNotFound(t *testing.T) {
	service := New(&mockPlanRepo{}, nil, nil, nil, nil)

	_, err := service.Archive(context.Background(), "user-1", "plan-other")
	if err == nil {
		t.Fatal("expected not found error")
	}
	if got := errKhatamArchiveNotFound.Code; got != "KHATAM_ARCHIVE_NOT_FOUND" {
		t.Fatalf("unexpected error code: %s", got)
	}
}

func TestExportArchives_EscapesCSVAndPreservesUnknownAdjustmentCount(t *testing.T) {
	archive := sampleArchive()
	archive.Title = "=HYPERLINK(\"https://example.invalid\")"
	archive.AdjustmentCount = nil
	service := New(&mockPlanRepo{
		exportArchiveHistoryFn: func(_ context.Context, userID string) ([]entity.KhatamArchiveExportRow, error) {
			if userID != "user-1" {
				t.Fatalf("unexpected user ID: %s", userID)
			}
			return []entity.KhatamArchiveExportRow{{Archive: archive}}, nil
		},
	}, nil, nil, nil, nil).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	content, err := service.ExportArchives(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("unexpected export error: %v", err)
	}
	rows, err := csv.NewReader(strings.NewReader(string(content))).ReadAll()
	if err != nil {
		t.Fatalf("invalid CSV: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected header and one archive-only data row, got %d rows", len(rows))
	}
	if rows[1][1] != "'=HYPERLINK(\"https://example.invalid\")" {
		t.Fatalf("expected formula-neutralized title, got %q", rows[1][1])
	}
	if rows[1][14] != "" {
		t.Fatalf("expected unknown adjustment count to be blank, got %q", rows[1][14])
	}
	if len(rows[1]) != 39 || rows[1][15] != "" || rows[1][26] != "" {
		t.Fatalf("expected archive-only row with empty schedule/session columns, got %d columns", len(rows[1]))
	}
}

func TestArchive_ReturnsSummaryAndReadingHistoryInOneLookup(t *testing.T) {
	archive := sampleArchive()
	status := entity.ScheduleStatusCompleted
	var gotUserID, gotPlanID string
	service := New(&mockPlanRepo{
		findArchiveDetailFn: func(_ context.Context, userID, planID string) (entity.KhatamArchiveDetail, bool, error) {
			gotUserID, gotPlanID = userID, planID
			return entity.KhatamArchiveDetail{
				Archive: archive,
				ReadingHistory: entity.KhatamArchiveHistory{Days: []entity.KhatamArchiveDay{
					{ScheduleID: "schedule-1", DayNumber: 1, ScheduledDate: "2026-09-06", Status: &status, Sessions: []entity.KhatamArchiveSession{{SessionID: "session-1", SessionNumber: 1}}},
					{ScheduleID: "schedule-2", DayNumber: 2, ScheduledDate: "2026-09-07", Sessions: []entity.KhatamArchiveSession{}},
				}},
			}, true, nil
		},
	}, nil, nil, nil, nil)

	detail, err := service.Archive(context.Background(), "user-1", "plan-1")
	if err != nil {
		t.Fatalf("unexpected detail error: %v", err)
	}
	if gotUserID != "user-1" || gotPlanID != "plan-1" {
		t.Fatalf("unexpected repository scope: user=%s plan=%s", gotUserID, gotPlanID)
	}
	if detail.Archive.PlanID != "plan-1" || len(detail.ReadingHistory.Days) != 2 {
		t.Fatalf("unexpected archive detail: %+v", detail)
	}
	if detail.ReadingHistory.Days[1].Sessions == nil || len(detail.ReadingHistory.Days[1].Sessions) != 0 {
		t.Fatalf("expected empty day to retain a non-nil empty sessions list, got %+v", detail.ReadingHistory.Days[1])
	}
}

func TestExportArchives_FlattensSessionsAndKeepsEmptyScheduleRows(t *testing.T) {
	archive := sampleArchive()
	day := &entity.KhatamArchiveDay{ScheduleID: "schedule-1", DayNumber: 3, ScheduledDate: "2026-09-08", StartPosition: entity.ReadingPosition{Page: 3}, EndPosition: entity.ReadingPosition{Page: 5}}
	dur := timeutil.NewDuration(90)
	rows := []entity.KhatamArchiveExportRow{
		{Archive: archive, Day: day, Session: &entity.KhatamArchiveSession{SessionID: "session-1", SessionNumber: 1, StartedAt: time.Date(2026, 9, 8, 8, 0, 0, 0, time.UTC), Duration: &dur}},
		{Archive: archive, Day: day, Session: &entity.KhatamArchiveSession{SessionID: "session-2", SessionNumber: 2, StartedAt: time.Date(2026, 9, 8, 9, 0, 0, 0, time.UTC), Duration: &dur}},
		{Archive: archive, Day: &entity.KhatamArchiveDay{ScheduleID: "schedule-2", DayNumber: 4, ScheduledDate: "2026-09-09"}},
	}
	service := New(&mockPlanRepo{
		exportArchiveHistoryFn: func(context.Context, string) ([]entity.KhatamArchiveExportRow, error) {
			return rows, nil
		},
	}, nil, nil, nil, nil).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	content, err := service.ExportArchives(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("unexpected export error: %v", err)
	}
	records, err := csv.NewReader(strings.NewReader(string(content))).ReadAll()
	if err != nil {
		t.Fatalf("invalid CSV: %v", err)
	}
	if len(records) != 4 {
		t.Fatalf("expected header, two session rows, and one empty-schedule row; got %d rows", len(records))
	}
	if records[1][0] != records[2][0] || records[1][15] != records[2][15] || records[1][26] == records[2][26] {
		t.Fatalf("expected repeated archive/day columns and distinct session IDs: %v %v", records[1], records[2])
	}
	if records[3][15] != "2026-09-09" || records[3][26] != "" {
		t.Fatalf("expected empty-session schedule row, got %v", records[3])
	}
}

func TestArchiveShareSummary_RequiresProAndReturnsSafePayload(t *testing.T) {
	freeService := New(&mockPlanRepo{}, nil, nil, nil, nil)
	if _, err := freeService.ArchiveShareSummary(context.Background(), "user-1", "plan-1"); err == nil || errArchiveShareProRequired.Code != "ARCHIVE_SHARE_PRO_REQUIRED" {
		t.Fatalf("expected Pro requirement error, got %v", err)
	}

	archive := sampleArchive()
	proService := New(&mockPlanRepo{
		findArchiveDetailFn: func(_ context.Context, userID, planID string) (entity.KhatamArchiveDetail, bool, error) {
			if userID != "user-1" || planID != "plan-1" {
				t.Fatalf("unexpected archive lookup: user=%s plan=%s", userID, planID)
			}
			return entity.KhatamArchiveDetail{Archive: archive}, true, nil
		},
	}, nil, nil, nil, nil).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	payload, err := proService.ArchiveShareSummary(context.Background(), "user-1", "plan-1")
	if err != nil {
		t.Fatalf("unexpected share error: %v", err)
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("could not encode share summary: %v", err)
	}
	body := string(encoded)
	for _, forbidden := range []string{"title", "adjustmentCount", "reflection", "reasonNote"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("share payload unexpectedly contains %q: %s", forbidden, body)
		}
	}
	if payload.StartingSurah.Name != "Al-Fatihah" {
		t.Fatalf("expected canonical surah name, got %q", payload.StartingSurah.Name)
	}
}

func TestExportArchives_FreeTierRejected(t *testing.T) {
	service := New(&mockPlanRepo{}, nil, nil, nil, nil)
	if _, err := service.ExportArchives(context.Background(), "user-1"); !errors.Is(err, apperror.ErrArchiveExportProRequired) {
		t.Fatalf("expected ErrArchiveExportProRequired, got %v", err)
	}
}

func sampleArchive() entity.KhatamArchive {
	adjustments := 0
	return entity.KhatamArchive{
		PlanID:              "plan-1",
		Title:               "Khatam Ramadhan",
		StartPosition:       entity.ReadingPosition{Page: 1, Surah: 1, Verse: 1, Juz: 1},
		StartSource:         entity.StartSourceManual,
		StartDate:           "2026-09-06",
		CompletedAt:         time.Date(2026, 10, 6, 12, 30, 0, 0, time.UTC),
		TotalDays:           30,
		TotalReadingSeconds: 45000,
		PagesRead:           604,
		StartingSurah:       entity.StartingSurah{Number: 1},
		AdjustmentCount:     &adjustments,
	}
}
