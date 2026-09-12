package usecase_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"qurafy-services/internal/quran/usecase"
)

type mockQuranClient struct {
	chaptersFn        func(ctx context.Context) (json.RawMessage, error)
	versesByChapterFn func(ctx context.Context, chapter int) (json.RawMessage, error)
	versesByJuzFn     func(ctx context.Context, juz int) (json.RawMessage, error)
}

func (m *mockQuranClient) Chapters(ctx context.Context) (json.RawMessage, error) {
	if m.chaptersFn != nil {
		return m.chaptersFn(ctx)
	}
	return json.RawMessage(`[]`), nil
}

func (m *mockQuranClient) VersesByChapter(ctx context.Context, chapter int) (json.RawMessage, error) {
	if m.versesByChapterFn != nil {
		return m.versesByChapterFn(ctx, chapter)
	}
	return json.RawMessage(`{"verses":[]}`), nil
}

func (m *mockQuranClient) VersesByJuz(ctx context.Context, juz int) (json.RawMessage, error) {
	if m.versesByJuzFn != nil {
		return m.versesByJuzFn(ctx, juz)
	}
	return json.RawMessage(`{"verses":[]}`), nil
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

func generateMockVersesJSON(chapter, count int) json.RawMessage {
	type verseItem struct {
		VerseKey    string `json:"verse_key"`
		VerseNumber int    `json:"verse_number"`
		ChapterID   int    `json:"chapter_id"`
		TextUthmani string `json:"text_uthmani"`
	}

	items := make([]verseItem, count)
	for i := 1; i <= count; i++ {
		items[i-1] = verseItem{
			VerseKey:    fmt.Sprintf("%d:%d", chapter, i),
			VerseNumber: i,
			ChapterID:   chapter,
			TextUthmani: fmt.Sprintf("آية %d:%d", chapter, i),
		}
	}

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
		versesByChapterFn: func(ctx context.Context, chapter int) (json.RawMessage, error) {
			if chapter == 1 {
				return generateMockVersesJSON(1, 7), nil
			}
			if chapter == 2 {
				return generateMockVersesJSON(2, 60), nil
			}
			return json.RawMessage(`{"verses":[]}`), nil
		},
	}

	svc := usecase.New(client, nil, reader)
	res, err := svc.VersesBySchedule(context.Background(), "sch-1")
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
		versesByChapterFn: func(ctx context.Context, chapter int) (json.RawMessage, error) {
			return generateMockVersesJSON(114, 6), nil
		},
	}

	svc := usecase.New(client, nil, reader)
	res, err := svc.VersesBySchedule(context.Background(), "sch-last")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.NextVerse != nil {
		t.Errorf("expected NextVerse to be nil for final Quran verse, got %+v", res.NextVerse)
	}
}

func TestVersesBySchedule_NotFound(t *testing.T) {
	reader := &mockScheduleReader{
		findScheduleFn: func(ctx context.Context, scheduleID string) (usecase.ScheduleInfo, bool, error) {
			return usecase.ScheduleInfo{}, false, nil
		},
	}

	svc := usecase.New(&mockQuranClient{}, nil, reader)
	_, err := svc.VersesBySchedule(context.Background(), "sch-notfound")
	if err == nil {
		t.Fatal("expected error for non-existent schedule, got nil")
	}
}

func TestVersesBySchedule_EmptyScheduleID(t *testing.T) {
	svc := usecase.New(&mockQuranClient{}, nil, &mockScheduleReader{})
	_, err := svc.VersesBySchedule(context.Background(), "")
	if err == nil {
		t.Fatal("expected error for empty schedule ID, got nil")
	}
}
