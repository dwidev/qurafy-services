package usecase_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"qurafy-services/internal/quran/usecase"
)

type mockQuranClient struct {
	chaptersFn          func(ctx context.Context) (json.RawMessage, error)
	versesByChapterFn   func(ctx context.Context, chapter, page, perPage, audioRecitationID int) (json.RawMessage, error)
	versesByJuzFn       func(ctx context.Context, juz, audioRecitationID int) (json.RawMessage, error)
	versesByRangeFn     func(ctx context.Context, fromKey, toKey string, audioRecitationID int) (json.RawMessage, error)
	recitationsFn       func(ctx context.Context, language string) (json.RawMessage, error)
	chapterRecitationFn func(ctx context.Context, recitationID, chapter int) (json.RawMessage, error)
	ayahRecitationFn    func(ctx context.Context, recitationID int, verseKey string) (json.RawMessage, error)
}

func (m *mockQuranClient) Chapters(ctx context.Context) (json.RawMessage, error) {
	if m.chaptersFn != nil {
		return m.chaptersFn(ctx)
	}
	return json.RawMessage(`[]`), nil
}

func (m *mockQuranClient) VersesByChapter(ctx context.Context, chapter, page, perPage, audioRecitationID int) (json.RawMessage, error) {
	if m.versesByChapterFn != nil {
		return m.versesByChapterFn(ctx, chapter, page, perPage, audioRecitationID)
	}
	return json.RawMessage(`{"verses":[]}`), nil
}

func (m *mockQuranClient) VersesByJuz(ctx context.Context, juz, audioRecitationID int) (json.RawMessage, error) {
	if m.versesByJuzFn != nil {
		return m.versesByJuzFn(ctx, juz, audioRecitationID)
	}
	return json.RawMessage(`{"verses":[]}`), nil
}

func (m *mockQuranClient) VersesByRange(ctx context.Context, fromKey, toKey string, audioRecitationID int) (json.RawMessage, error) {
	if m.versesByRangeFn != nil {
		return m.versesByRangeFn(ctx, fromKey, toKey, audioRecitationID)
	}
	return json.RawMessage(`{"verses":[]}`), nil
}

func (m *mockQuranClient) Recitations(ctx context.Context, language string) (json.RawMessage, error) {
	if m.recitationsFn != nil {
		return m.recitationsFn(ctx, language)
	}
	return json.RawMessage(`{"recitations":[]}`), nil
}

func (m *mockQuranClient) ChapterRecitation(ctx context.Context, recitationID, chapter int) (json.RawMessage, error) {
	if m.chapterRecitationFn != nil {
		return m.chapterRecitationFn(ctx, recitationID, chapter)
	}
	return json.RawMessage(`{"audio_file":{}}`), nil
}

func (m *mockQuranClient) AyahRecitation(ctx context.Context, recitationID int, verseKey string) (json.RawMessage, error) {
	if m.ayahRecitationFn != nil {
		return m.ayahRecitationFn(ctx, recitationID, verseKey)
	}
	return json.RawMessage(`{"audio_files":[]}`), nil
}

type mockScheduleReader struct {
	findScheduleFn func(ctx context.Context, scheduleID string) (usecase.ScheduleInfo, bool, error)
}

func (m *mockScheduleReader) FindSchedule(ctx context.Context, scheduleID string) (usecase.ScheduleInfo, bool, error) {
	if m.findScheduleFn != nil {
		return m.findScheduleFn(ctx, scheduleID)
	}
	return usecase.ScheduleInfo{}, false, nil
}

type mockVerseItem struct {
	VerseKey    string `json:"verse_key"`
	VerseNumber int    `json:"verse_number"`
	ChapterID   int    `json:"chapter_id"`
	TextUthmani string `json:"text_uthmani"`
}

func generateMockRangeVersesJSON(items []mockVerseItem) json.RawMessage {
	b, _ := json.Marshal(map[string]any{
		"verses": items,
	})
	return json.RawMessage(b)
}

func TestVersesBySchedule_SuccessWithNextVerse(t *testing.T) {
	reader := &mockScheduleReader{
		findScheduleFn: func(ctx context.Context, scheduleID string) (usecase.ScheduleInfo, bool, error) {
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

	client := &mockQuranClient{
		versesByRangeFn: func(ctx context.Context, fromKey, toKey string, audioRecitationID int) (json.RawMessage, error) {
			if fromKey != "1:1" || toKey != "2:57" {
				t.Errorf("unexpected range request: from %s to %s", fromKey, toKey)
			}
			var items []mockVerseItem
			// Surah 1: 1-7
			for i := 1; i <= 7; i++ {
				items = append(items, mockVerseItem{
					VerseKey:    fmt.Sprintf("1:%d", i),
					VerseNumber: i,
					ChapterID:   1,
					TextUthmani: fmt.Sprintf("آية 1:%d", i),
				})
			}
			// Surah 2: 1-57 (includes next verse 2:57)
			for i := 1; i <= 57; i++ {
				items = append(items, mockVerseItem{
					VerseKey:    fmt.Sprintf("2:%d", i),
					VerseNumber: i,
					ChapterID:   2,
					TextUthmani: fmt.Sprintf("آية 2:%d", i),
				})
			}
			return generateMockRangeVersesJSON(items), nil
		},
	}

	svc := usecase.New(client, nil, reader)
	res, err := svc.VersesBySchedule(context.Background(), "sch-1", 7)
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

	if res.NextVerse.Surah != 2 || res.NextVerse.Verse != 57 {
		t.Errorf("expected NextVerse to be Surah 2 Verse 57, got Surah %d Verse %d", res.NextVerse.Surah, res.NextVerse.Verse)
	}

	if res.NextVerse.SurahName != "Al-Baqarah" {
		t.Errorf("expected NextVerse SurahName 'Al-Baqarah', got '%s'", res.NextVerse.SurahName)
	}

	if res.NextVerse.TextUthmani != "آية 2:57" {
		t.Errorf("expected NextVerse TextUthmani 'آية 2:57', got '%s'", res.NextVerse.TextUthmani)
	}

	if res.NextVerse.Data == nil {
		t.Error("expected NextVerse Data to be non-nil")
	}
}

func TestVersesBySchedule_LastSchedule_NextVerseNil(t *testing.T) {
	reader := &mockScheduleReader{
		findScheduleFn: func(ctx context.Context, scheduleID string) (usecase.ScheduleInfo, bool, error) {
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

	client := &mockQuranClient{
		versesByRangeFn: func(ctx context.Context, fromKey, toKey string, audioRecitationID int) (json.RawMessage, error) {
			if fromKey != "114:1" || toKey != "114:6" {
				t.Errorf("unexpected range request: from %s to %s", fromKey, toKey)
			}
			var items []mockVerseItem
			for i := 1; i <= 6; i++ {
				items = append(items, mockVerseItem{
					VerseKey:    fmt.Sprintf("114:%d", i),
					VerseNumber: i,
					ChapterID:   114,
					TextUthmani: fmt.Sprintf("آية 114:%d", i),
				})
			}
			return generateMockRangeVersesJSON(items), nil
		},
	}

	svc := usecase.New(client, nil, reader)
	res, err := svc.VersesBySchedule(context.Background(), "sch-last", 7)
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

func TestVersesBySchedule_NotFound(t *testing.T) {
	reader := &mockScheduleReader{
		findScheduleFn: func(ctx context.Context, scheduleID string) (usecase.ScheduleInfo, bool, error) {
			return usecase.ScheduleInfo{}, false, nil
		},
	}

	svc := usecase.New(&mockQuranClient{}, nil, reader)
	_, err := svc.VersesBySchedule(context.Background(), "sch-notfound", 7)
	if err == nil {
		t.Fatal("expected error for non-existent schedule, got nil")
	}
}

func TestVersesBySchedule_EmptyScheduleID(t *testing.T) {
	svc := usecase.New(&mockQuranClient{}, nil, &mockScheduleReader{})
	_, err := svc.VersesBySchedule(context.Background(), "", 7)
	if err == nil {
		t.Fatal("expected error for empty schedule ID, got nil")
	}
}
