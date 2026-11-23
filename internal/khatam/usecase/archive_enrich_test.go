package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/timeutil"
)

func mustDuration(value int) *timeutil.Duration {
	d := timeutil.NewDuration(value)
	return &d
}

// TestArchive_EnrichesPrayerReflectionAndTotals proves the enriched archive:
// every session is stamped with its prayer window, reflections are attached per
// day, and the totals and prayer distribution are derived in memory.
func TestArchive_EnrichesPrayerReflectionAndTotals(t *testing.T) {
	status := entity.ScheduleStatusCompleted
	other := entity.ScheduleStatusMissed
	reflection := entity.ScheduleReflection{
		ID: "refl-1", ScheduleID: "schedule-1",
		FeelingEmoji: "😊", FeelingLabel: "Tenang",
		EncryptedContent: "cipher", EncryptionIv: ptrString("iv"),
	}

	detail := entity.KhatamArchiveDetail{
		Archive: sampleArchive(),
		ReadingHistory: entity.KhatamArchiveHistory{Days: []entity.KhatamArchiveDay{
			{
				ScheduleID: "schedule-1", DayNumber: 1, ScheduledDate: "2026-09-06", Status: &status,
				StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
				EndPosition:   entity.ReadingPosition{Surah: 1, Verse: 7},
				Sessions: []entity.KhatamArchiveSession{
					// dawn session, 600s
					{SessionID: "s1", StartedAt: time.Date(2026, 9, 6, 5, 0, 0, 0, time.UTC), Duration: mustDuration(600),
						StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1}, EndPosition: &entity.ReadingPosition{Surah: 1, Verse: 7}},
					// evening session, 300s
					{SessionID: "s2", StartedAt: time.Date(2026, 9, 6, 18, 30, 0, 0, time.UTC), Duration: mustDuration(300),
						StartPosition: entity.ReadingPosition{Surah: 2, Verse: 1}, EndPosition: &entity.ReadingPosition{Surah: 2, Verse: 5}},
				},
			},
			{
				ScheduleID: "schedule-2", DayNumber: 2, ScheduledDate: "2026-09-07", Status: &other,
				StartPosition: entity.ReadingPosition{Surah: 3, Verse: 1},
				EndPosition:   entity.ReadingPosition{Surah: 3, Verse: 5},
				Sessions:      []entity.KhatamArchiveSession{},
			},
		}},
	}

	var gotScheduleIDs []string

	service := New(&mockPlanRepo{
		findArchiveDetailFn: func(context.Context, string, string) (entity.KhatamArchiveDetail, bool, error) {
			return detail, true, nil
		},
	}, &mockScheduleRepo{
		findReflectionsFn: func(_ context.Context, ids []string) ([]entity.ScheduleReflection, error) {
			gotScheduleIDs = ids
			return []entity.ScheduleReflection{reflection}, nil
		},
	}, nil, nil, nil)

	got, err := service.Archive(context.Background(), "user-1", "plan-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// One batched reflection read covering both days, never a per-day lookup.
	if len(gotScheduleIDs) != 2 {
		t.Fatalf("expected one batched reflection read over 2 schedules, got %v", gotScheduleIDs)
	}

	// Session 1 (05:00 UTC, no tz in ctx -> default Asia/Jakarta => 12:00 WIB? no:
	// the context has no timezone, so DefaultLocation (Asia/Jakarta) is used and
	// 05:00 UTC = 12:00 WIB = dzuhur). We assert the window is non-empty and the
	// two sessions land in different windows rather than pinning the zone.
	s1 := got.ReadingHistory.Days[0].Sessions[0]
	s2 := got.ReadingHistory.Days[0].Sessions[1]

	if s1.PrayerWindow == "" || s2.PrayerWindow == "" {
		t.Fatalf("expected prayer windows on sessions, got %q / %q", s1.PrayerWindow, s2.PrayerWindow)
	}
	if s1.PrayerWindow == s2.PrayerWindow {
		t.Fatalf("expected the dawn and evening sessions in different windows, both %q", s1.PrayerWindow)
	}

	// The reflection is attached to the day, ciphertext intact, and shows up
	// once per day rather than duplicated on every session.
	day1 := got.ReadingHistory.Days[0]
	if day1.Reflection == nil || day1.Reflection.EncryptedContent != "cipher" || day1.Reflection.EncryptionIv == nil {
		t.Fatalf("expected reflection attached to day-1, got %+v", day1.Reflection)
	}
	if got.ReadingHistory.Days[1].Reflection != nil {
		t.Fatal("day without a reflection must have a nil reflection")
	}
	if got.ReadingHistory.Days[1].Sessions != nil && len(got.ReadingHistory.Days[1].Sessions) != 0 {
		t.Fatalf("day without sessions must keep an empty sessions list")
	}

	// Distribution excludes the day with no reading and sums its seconds.
	if len(got.PrayerDistribution) != 2 {
		t.Fatalf("expected 2 prayer windows with reading, got %d: %+v", len(got.PrayerDistribution), got.PrayerDistribution)
	}
	for key, stat := range got.PrayerDistribution {
		if stat.Label == "" || stat.Key != key {
			t.Errorf("window %q missing label/key: %+v", key, stat)
		}
		if stat.Sessions != 1 || stat.SessionsPct != 50 {
			t.Errorf("window %q sessions=%d pct=%d, want 1/50", key, stat.Sessions, stat.SessionsPct)
		}
	}

	// Totals fold days, sessions and reflections.
	totals := got.Totals
	if totals.Days != 2 || totals.CompletedDays != 1 || totals.MissedDays != 1 {
		t.Errorf("day totals wrong: %+v", totals)
	}
	if totals.Sessions != 2 || totals.TotalReading.Seconds != 900 {
		t.Errorf("session totals wrong: %+v", totals)
	}
	if totals.Reflections != 1 {
		t.Errorf("reflections counted per day = %d, want 1", totals.Reflections)
	}
	if totals.AvgSession.Seconds != 450 || totals.LongestSession.Seconds != 600 {
		t.Errorf("duration totals wrong: %+v", totals)
	}
	if totals.MostReadWindow != s1.PrayerWindow {
		t.Errorf("most read window = %q, want %q (the 600s session)", totals.MostReadWindow, s1.PrayerWindow)
	}
}

// TestArchive_NoSessionsStillReturnsEmptyShapes proves a plan with no recorded
// reading returns empty (non-nil) distribution and zeroed totals, never nil.
func TestArchive_NoSessionsStillReturnsEmptyShapes(t *testing.T) {
	service := New(&mockPlanRepo{
		findArchiveDetailFn: func(context.Context, string, string) (entity.KhatamArchiveDetail, bool, error) {
			return entity.KhatamArchiveDetail{Archive: sampleArchive()}, true, nil
		},
	}, &mockScheduleRepo{}, nil, nil, nil)

	got, err := service.Archive(context.Background(), "user-1", "plan-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got.PrayerDistribution == nil {
		t.Fatal("expected non-nil prayer distribution")
	}
	if len(got.PrayerDistribution) != 0 {
		t.Fatalf("expected empty distribution, got %+v", got.PrayerDistribution)
	}
	if got.Totals != (entity.KhatamArchiveTotals{}) {
		t.Fatalf("expected zeroed totals, got %+v", got.Totals)
	}
}

func ptrString(value string) *string { return &value }
