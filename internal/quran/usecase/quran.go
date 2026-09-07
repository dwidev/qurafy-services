package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/quran"
	redispkg "qurafy-services/pkg/redis"
)

type ScheduleInfo struct {
	ID         string
	StartPage  int
	EndPage    int
	StartSurah int
	StartVerse int
	EndSurah   int
	EndVerse   int
}

type ScheduleReader interface {
	FindSchedule(ctx context.Context, scheduleID string) (ScheduleInfo, bool, error)
}

type Service struct {
	client    quran.Client
	cache     redispkg.Store
	schedules ScheduleReader
}

const cacheTTL = 24 * time.Hour

func New(client quran.Client, cache redispkg.Store, schedules ScheduleReader) *Service {
	return &Service{client: client, cache: cache, schedules: schedules}
}

func (s *Service) Chapters(ctx context.Context) (json.RawMessage, error) {
	return s.cached(ctx, "quran:chapters", func() (json.RawMessage, error) {
		return s.client.Chapters(ctx)
	})
}

func (s *Service) VersesByChapter(ctx context.Context, chapter int) (json.RawMessage, error) {
	if chapter < 1 || chapter > 114 {
		return nil, fmt.Errorf("chapter must be between 1 and 114")
	}
	return s.cached(ctx, fmt.Sprintf("quran:chapter:%d", chapter), func() (json.RawMessage, error) {
		return s.client.VersesByChapter(ctx, chapter)
	})
}

func (s *Service) VersesByJuz(ctx context.Context, juz int) (json.RawMessage, error) {
	if juz < 1 || juz > 30 {
		return nil, fmt.Errorf("juz must be between 1 and 30")
	}
	return s.cached(ctx, fmt.Sprintf("quran:juz:%d", juz), func() (json.RawMessage, error) {
		return s.client.VersesByJuz(ctx, juz)
	})
}

type ScheduleReadingPosition struct {
	Page      int    `json:"page"`
	Surah     int    `json:"surah"`
	Verse     int    `json:"verse"`
	Juz       int    `json:"juz"`
	SurahName string `json:"surahName"`
}

type ScheduleVersesResponse struct {
	ScheduleID    string                  `json:"scheduleId"`
	StartPosition ScheduleReadingPosition `json:"startPosition"`
	EndPosition   ScheduleReadingPosition `json:"endPosition"`
	TotalVerses   int                     `json:"totalVerses"`
	Verses        []json.RawMessage       `json:"verses"`
}

func (s *Service) VersesBySchedule(ctx context.Context, scheduleID string) (any, error) {
	if strings.TrimSpace(scheduleID) == "" {
		return nil, apperror.WithMessage(apperror.ErrInvalidRequest, "schedule id is required")
	}

	if s.schedules == nil {
		return nil, apperror.New("SCHEDULE_NOT_FOUND", "schedule provider not configured", 500)
	}

	schedule, ok, err := s.schedules.FindSchedule(ctx, scheduleID)
	if err != nil {
		return nil, fmt.Errorf("find schedule: %w", err)
	}
	if !ok {
		return nil, apperror.New("SCHEDULE_NOT_FOUND", "schedule not found", 404)
	}

	startVerse, err := quran.GlobalVerseIndex(schedule.StartSurah, schedule.StartVerse)
	if err != nil {
		return nil, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid start position in schedule")
	}

	endVerse, err := quran.GlobalVerseIndex(schedule.EndSurah, schedule.EndVerse)
	if err != nil {
		return nil, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid end position in schedule")
	}

	startPage := schedule.StartPage
	if startPage <= 0 {
		startPage = quran.PageForGlobalIndex(startVerse)
	}

	endPage := schedule.EndPage
	if endPage <= 0 {
		endPage = quran.PageForGlobalIndex(endVerse)
	}

	surahCount := schedule.EndSurah - schedule.StartSurah + 1
	surahVerses := make([][]json.RawMessage, surahCount)

	var wg sync.WaitGroup
	errChan := make(chan error, surahCount)
	sem := make(chan struct{}, 10)

	for i := range surahCount {
		surahNum := schedule.StartSurah + i
		idx := i

		wg.Add(1)
		go func(surahNum, idx int) {
			defer wg.Done()

			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				errChan <- ctx.Err()
				return
			}

			raw, err := s.VersesByChapter(ctx, surahNum)
			if err != nil {
				errChan <- fmt.Errorf("fetch chapter %d verses: %w", surahNum, err)
				return
			}

			filtered, err := filterVersesByGlobalRange(raw, startVerse, endVerse)
			if err != nil {
				errChan <- fmt.Errorf("filter chapter %d verses: %w", surahNum, err)
				return
			}

			surahVerses[idx] = filtered
		}(surahNum, idx)
	}

	wg.Wait()
	close(errChan)

	var firstErr error
	for err := range errChan {
		if firstErr == nil && err != nil && !errors.Is(err, context.Canceled) {
			firstErr = err
		}
	}

	if firstErr != nil {
		return nil, firstErr
	}

	var allVerses []json.RawMessage
	for _, list := range surahVerses {
		allVerses = append(allVerses, list...)
	}

	startSurahMeta := quran.SurahByNumber(schedule.StartSurah)
	endSurahMeta := quran.SurahByNumber(schedule.EndSurah)

	return ScheduleVersesResponse{
		ScheduleID: scheduleID,
		StartPosition: ScheduleReadingPosition{
			Page:      startPage,
			Surah:     schedule.StartSurah,
			Verse:     schedule.StartVerse,
			Juz:       quran.JuzForGlobalIndex(startVerse),
			SurahName: startSurahMeta.NameEn,
		},
		EndPosition: ScheduleReadingPosition{
			Page:      endPage,
			Surah:     schedule.EndSurah,
			Verse:     schedule.EndVerse,
			Juz:       quran.JuzForGlobalIndex(endVerse),
			SurahName: endSurahMeta.NameEn,
		},
		TotalVerses: len(allVerses),
		Verses:      allVerses,
	}, nil
}

func filterVersesByGlobalRange(raw json.RawMessage, startVerse, endVerse int) ([]json.RawMessage, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return []json.RawMessage{}, nil
	}

	var verses []json.RawMessage

	var objectWrapper struct {
		Verses []json.RawMessage `json:"verses"`
	}
	if err := json.Unmarshal(raw, &objectWrapper); err == nil && len(objectWrapper.Verses) > 0 {
		verses = objectWrapper.Verses
	} else {
		var dataWrapper struct {
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(raw, &dataWrapper); err == nil && len(dataWrapper.Data) > 0 {
			var nestedWrapper struct {
				Verses []json.RawMessage `json:"verses"`
			}
			if err := json.Unmarshal(dataWrapper.Data, &nestedWrapper); err == nil && len(nestedWrapper.Verses) > 0 {
				verses = nestedWrapper.Verses
			} else {
				_ = json.Unmarshal(dataWrapper.Data, &verses)
			}
		}

		if len(verses) == 0 {
			_ = json.Unmarshal(raw, &verses)
		}
	}

	if len(verses) == 0 {
		return []json.RawMessage{}, nil
	}

	filtered := make([]json.RawMessage, 0, len(verses))
	for _, v := range verses {
		var meta struct {
			VerseKey    string `json:"verse_key"`
			Key         string `json:"key"`
			VerseNumber int    `json:"verse_number"`
			ChapterID   int    `json:"chapter_id"`
			Surah       int    `json:"surah"`
			Verse       int    `json:"verse"`
			N           int    `json:"n"`
		}

		if err := json.Unmarshal(v, &meta); err != nil {
			continue
		}

		surah, ayah := extractSurahAndAyah(
			meta.VerseKey,
			meta.Key,
			meta.ChapterID,
			meta.Surah,
			meta.VerseNumber,
			meta.Verse,
			meta.N,
		)
		if surah <= 0 || ayah <= 0 {
			continue
		}

		verseIdx, err := quran.GlobalVerseIndex(surah, ayah)
		if err != nil {
			continue
		}

		if verseIdx >= startVerse && verseIdx <= endVerse {
			filtered = append(filtered, v)
		}
	}

	return filtered, nil
}

func extractSurahAndAyah(verseKey, key string, chapterID, surah, verseNumber, verse, n int) (int, int) {
	k := verseKey
	if k == "" {
		k = key
	}

	if k != "" {
		parts := strings.Split(k, ":")
		if len(parts) == 2 {
			s, err1 := strconv.Atoi(parts[0])
			a, err2 := strconv.Atoi(parts[1])
			if err1 == nil && err2 == nil {
				return s, a
			}
		}
	}

	s := chapterID
	if s <= 0 {
		s = surah
	}

	a := verseNumber
	if a <= 0 {
		a = verse
	}
	if a <= 0 {
		a = n
	}

	return s, a
}

func (s *Service) cached(ctx context.Context, key string, load func() (json.RawMessage, error)) (json.RawMessage, error) {
	if s.cache != nil {
		if value, found, err := s.cache.Get(ctx, key); err == nil && found {
			return json.RawMessage(value), nil
		}
	}

	payload, err := load()
	if err != nil {
		return nil, err
	}

	if s.cache != nil {
		_ = s.cache.Set(ctx, key, string(payload), cacheTTL)
	}
	return payload, nil
}
