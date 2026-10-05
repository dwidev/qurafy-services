package usecase_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"qurafy-services/internal/quran/entity"
	"qurafy-services/internal/quran/usecase"
)

type mockScheduleReader struct {
	findScheduleForUserFn func(ctx context.Context, scheduleID, userID string) (usecase.ScheduleInfo, bool, error)
}

func (m *mockScheduleReader) FindScheduleForUser(ctx context.Context, scheduleID, userID string) (usecase.ScheduleInfo, bool, error) {
	if m.findScheduleForUserFn != nil {
		return m.findScheduleForUserFn(ctx, scheduleID, userID)
	}
	return usecase.ScheduleInfo{}, false, nil
}

func TestVersesBySchedule_SuccessWithNextVerse(t *testing.T) {
	reader := &mockScheduleReader{
		findScheduleForUserFn: func(ctx context.Context, scheduleID, userID string) (usecase.ScheduleInfo, bool, error) {
			return usecase.ScheduleInfo{
				ID:         "sch-1",
				StartPage:  1,
				EndPage:    8,
				StartSurah: 1,
				StartVerse: 1,
				EndSurah:   2,
				EndVerse:   56,
			}, true, nil
		},
	}

	repo := &mockQuranRepository{
		listVersesByGlobalRangeFn: func(ctx context.Context, fromID, toID int) ([]entity.Verse, error) {
			var items []entity.Verse
			// Surah 1: 1-7 (IDs 1-7)
			for i := 1; i <= 7; i++ {
				items = append(items, entity.Verse{
					ID:          i,
					SurahID:     1,
					VerseNumber: i,
					VerseKey:    fmt.Sprintf("1:%d", i),
					TextUthmani: fmt.Sprintf("آية 1:%d", i),
				})
			}
			// Surah 2: 1-57 (IDs 8-64)
			for i := 1; i <= 57; i++ {
				items = append(items, entity.Verse{
					ID:          7 + i,
					SurahID:     2,
					VerseNumber: i,
					VerseKey:    fmt.Sprintf("2:%d", i),
					TextUthmani: fmt.Sprintf("آية 2:%d", i),
				})
			}
			return items, nil
		},
	}

	svc := usecase.New(repo, nil, reader)
	res, err := svc.VersesBySchedule(context.Background(), "sch-1", "user-1", 7)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.ScheduleID != "sch-1" {
		t.Errorf("expected schedule ID 'sch-1', got '%s'", res.ScheduleID)
	}

	if res.TotalVerses != 63 {
		t.Errorf("expected total verses 63, got %d", res.TotalVerses)
	}

	if res.NextVerse == nil {
		t.Fatal("expected NextVerse to be non-nil")
	}

	var nextVerse struct {
		VerseKey    string `json:"verseKey"`
		VerseNumber int    `json:"verseNumber"`
		ChapterID   int    `json:"chapterId"`
		SurahName   string `json:"surahName"`
		TextUthmani string `json:"textUthmani"`
	}

	if err := json.Unmarshal(*res.NextVerse, &nextVerse); err != nil {
		t.Fatalf("failed to unmarshal nextVerse: %v", err)
	}

	if nextVerse.ChapterID != 2 || nextVerse.VerseNumber != 57 {
		t.Errorf("expected NextVerse to be Surah 2 Verse 57, got Surah %d Verse %d", nextVerse.ChapterID, nextVerse.VerseNumber)
	}

	if nextVerse.SurahName != "Al-Baqarah" {
		t.Errorf("expected NextVerse SurahName 'Al-Baqarah', got '%s'", nextVerse.SurahName)
	}

	if nextVerse.TextUthmani != "آية 2:57" {
		t.Errorf("expected NextVerse TextUthmani 'آية 2:57', got '%s'", nextVerse.TextUthmani)
	}
}

func TestVersesBySchedule_LastSchedule_NextVerseNil(t *testing.T) {
	reader := &mockScheduleReader{
		findScheduleForUserFn: func(ctx context.Context, scheduleID, userID string) (usecase.ScheduleInfo, bool, error) {
			return usecase.ScheduleInfo{
				ID:         "sch-last",
				StartPage:  604,
				EndPage:    604,
				StartSurah: 114,
				StartVerse: 1,
				EndSurah:   114,
				EndVerse:   6,
			}, true, nil
		},
	}

	repo := &mockQuranRepository{
		listVersesByGlobalRangeFn: func(ctx context.Context, fromID, toID int) ([]entity.Verse, error) {
			var items []entity.Verse
			for i := 1; i <= 6; i++ {
				items = append(items, entity.Verse{
					ID:          6230 + i,
					SurahID:     114,
					VerseNumber: i,
					VerseKey:    fmt.Sprintf("114:%d", i),
					TextUthmani: fmt.Sprintf("آية 114:%d", i),
				})
			}
			return items, nil
		},
	}

	svc := usecase.New(repo, nil, reader)
	res, err := svc.VersesBySchedule(context.Background(), "sch-last", "user-1", 7)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.NextVerse != nil {
		t.Errorf("expected NextVerse to be nil for final Quran verse, got %+v", res.NextVerse)
	}

	if res.TotalVerses != 6 {
		t.Errorf("expected total verses 6, got %d", res.TotalVerses)
	}
}

// TestVersesBySchedule_NamesEverySurahInRange covers a range that spans three
// surahs. The middle surah (Ali 'Imran) is invisible in startPosition and
// endPosition, so the only way the reader can label it is a name carried on the
// verses themselves.
func TestVersesBySchedule_NamesEverySurahInRange(t *testing.T) {
	reader := &mockScheduleReader{
		findScheduleForUserFn: func(_ context.Context, _, _ string) (usecase.ScheduleInfo, bool, error) {
			return usecase.ScheduleInfo{
				ID:         "sch-3surah",
				StartPage:  46,
				EndPage:    77,
				StartSurah: 2,
				StartVerse: 284,
				EndSurah:   4,
				EndVerse:   2,
			}, true, nil
		},
	}

	repo := &mockQuranRepository{
		listVersesByGlobalRangeFn: func(_ context.Context, _, _ int) ([]entity.Verse, error) {
			return []entity.Verse{
				{ID: 290, SurahID: 2, VerseNumber: 284, VerseKey: "2:284", TextUthmani: "آية 2:284"},
				{ID: 291, SurahID: 2, VerseNumber: 285, VerseKey: "2:285", TextUthmani: "آية 2:285"},
				{ID: 292, SurahID: 2, VerseNumber: 286, VerseKey: "2:286", TextUthmani: "آية 2:286"},
				{ID: 293, SurahID: 3, VerseNumber: 1, VerseKey: "3:1", TextUthmani: "آية 3:1"},
				{ID: 294, SurahID: 3, VerseNumber: 2, VerseKey: "3:2", TextUthmani: "آية 3:2"},
				{ID: 495, SurahID: 4, VerseNumber: 1, VerseKey: "4:1", TextUthmani: "آية 4:1"},
				{ID: 496, SurahID: 4, VerseNumber: 2, VerseKey: "4:2", TextUthmani: "آية 4:2"},
				// Outside the range, fetched only to become nextVerse.
				{ID: 497, SurahID: 4, VerseNumber: 3, VerseKey: "4:3", TextUthmani: "آية 4:3"},
			}, nil
		},
	}

	svc := usecase.New(repo, nil, reader)
	res, err := svc.VersesBySchedule(context.Background(), "sch-3surah", "user-1", 7)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// startPosition/endPosition can only ever name two surahs; the range has three.
	if res.StartPosition.Surah != 2 || res.EndPosition.Surah != 4 {
		t.Fatalf("unexpected boundary positions: start=%d end=%d", res.StartPosition.Surah, res.EndPosition.Surah)
	}

	type namedVerse struct {
		VerseKey        string `json:"verseKey"`
		SurahName       string `json:"surahName"`
		SurahNameArabic string `json:"surahNameArabic"`
	}

	byKey := make(map[string]namedVerse, len(res.Verses))
	for _, raw := range res.Verses {
		var v namedVerse
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatalf("failed to unmarshal verse: %v", err)
		}
		byKey[v.VerseKey] = v
	}

	if len(res.Verses) != 7 {
		t.Fatalf("expected 7 verses in range, got %d", len(res.Verses))
	}

	wantNames := map[string]string{
		"2:284": "Al-Baqarah",
		"2:286": "Al-Baqarah",
		"3:1":   "Ali 'Imran", // the surah startPosition/endPosition cannot name
		"3:2":   "Ali 'Imran",
		"4:1":   "An-Nisa",
		"4:2":   "An-Nisa",
	}
	for key, want := range wantNames {
		got := byKey[key]
		if got.SurahName != want {
			t.Errorf("verse %s surahName = %q, want %q", key, got.SurahName, want)
		}
		if got.SurahNameArabic == "" {
			t.Errorf("verse %s is missing surahNameArabic", key)
		}
	}

	if byKey["3:1"].SurahNameArabic != "آل عمران" {
		t.Errorf("verse 3:1 surahNameArabic = %q, want %q", byKey["3:1"].SurahNameArabic, "آل عمران")
	}

	if res.NextVerse == nil {
		t.Fatal("expected nextVerse to be present")
	}

	var next namedVerse
	if err := json.Unmarshal(*res.NextVerse, &next); err != nil {
		t.Fatalf("failed to unmarshal nextVerse: %v", err)
	}
	if next.VerseKey != "4:3" || next.SurahName != "An-Nisa" {
		t.Errorf("nextVerse = %+v, want 4:3 named An-Nisa", next)
	}
}

func TestVersesBySchedule_NotFound(t *testing.T) {
	reader := &mockScheduleReader{
		findScheduleForUserFn: func(ctx context.Context, scheduleID, userID string) (usecase.ScheduleInfo, bool, error) {
			return usecase.ScheduleInfo{}, false, nil
		},
	}

	svc := usecase.New(nil, nil, reader)
	_, err := svc.VersesBySchedule(context.Background(), "sch-notfound", "user-1", 7)
	if err == nil {
		t.Fatal("expected error for non-existent schedule, got nil")
	}
}

func TestVersesBySchedule_EmptyScheduleID(t *testing.T) {
	svc := usecase.New(nil, nil, &mockScheduleReader{})
	_, err := svc.VersesBySchedule(context.Background(), "", "user-1", 7)
	if err == nil {
		t.Fatal("expected error for empty schedule ID, got nil")
	}
}
