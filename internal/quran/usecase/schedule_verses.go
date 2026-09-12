package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/quran"
)

type ScheduleReadingPosition struct {
	Page      int    `json:"page"`
	Surah     int    `json:"surah"`
	Verse     int    `json:"verse"`
	Juz       int    `json:"juz"`
	SurahName string `json:"surahName"`
}

type ScheduleNextVerse struct {
	Page        int              `json:"page"`
	Surah       int              `json:"surah"`
	Verse       int              `json:"verse"`
	Juz         int              `json:"juz"`
	SurahName   string           `json:"surahName"`
	TextUthmani string           `json:"textUthmani,omitempty"`
	Data        *json.RawMessage `json:"data,omitempty"`
}

type ScheduleVersesResponse struct {
	ScheduleID    string                  `json:"scheduleId"`
	StartPosition ScheduleReadingPosition `json:"startPosition"`
	EndPosition   ScheduleReadingPosition `json:"endPosition"`
	NextVerse     *ScheduleNextVerse      `json:"nextVerse,omitempty"`
	TotalVerses   int                     `json:"totalVerses"`
	Verses        []json.RawMessage       `json:"verses"`
}

func (s *Service) VersesBySchedule(ctx context.Context, scheduleID string) (ScheduleVersesResponse, error) {
	if strings.TrimSpace(scheduleID) == "" {
		return ScheduleVersesResponse{}, apperror.WithMessage(apperror.ErrInvalidRequest, "schedule id is required")
	}

	if s.schedules == nil {
		return ScheduleVersesResponse{}, apperror.New("SCHEDULE_NOT_FOUND", "schedule provider not configured", 500)
	}

	schedule, ok, err := s.schedules.FindSchedule(ctx, scheduleID)
	if err != nil {
		return ScheduleVersesResponse{}, fmt.Errorf("find schedule: %w", err)
	}

	if !ok {
		return ScheduleVersesResponse{}, apperror.New("SCHEDULE_NOT_FOUND", "schedule not found", 404)
	}

	startVerse, err := quran.GlobalVerseIndex(schedule.StartSurah, schedule.StartVerse)
	if err != nil {
		return ScheduleVersesResponse{}, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid start position in schedule")
	}

	endVerse, err := quran.GlobalVerseIndex(schedule.EndSurah, schedule.EndVerse)
	if err != nil {
		return ScheduleVersesResponse{}, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid end position in schedule")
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
		return ScheduleVersesResponse{}, firstErr
	}

	var allVerses []json.RawMessage
	for _, list := range surahVerses {
		allVerses = append(allVerses, list...)
	}

	startSurahMeta := quran.SurahByNumber(schedule.StartSurah)
	endSurahMeta := quran.SurahByNumber(schedule.EndSurah)

	var nextVersePos *ScheduleNextVerse
	if endVerse < quran.TotalVerses {
		nextGlobalIdx := endVerse + 1
		nextSurah, nextAyah, err := quran.VerseFromGlobalIndex(nextGlobalIdx)
		if err == nil {
			nextSurahMeta := quran.SurahByNumber(nextSurah)

			var textUthmani string
			var dataPtr *json.RawMessage

			nextChapterRaw, fetchErr := s.VersesByChapter(ctx, nextSurah)
			if fetchErr == nil {
				rawVerse, extractedText := findVerseInRaw(nextChapterRaw, nextSurah, nextAyah)
				textUthmani = extractedText
				if len(rawVerse) > 0 {
					dataPtr = &rawVerse
				}
			}

			nextVersePos = &ScheduleNextVerse{
				Page:        quran.PageForGlobalIndex(nextGlobalIdx),
				Surah:       nextSurah,
				Verse:       nextAyah,
				Juz:         quran.JuzForGlobalIndex(nextGlobalIdx),
				SurahName:   nextSurahMeta.NameEn,
				TextUthmani: textUthmani,
				Data:        dataPtr,
			}
		}
	}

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
		NextVerse:   nextVersePos,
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

func findVerseInRaw(raw json.RawMessage, targetSurah, targetAyah int) (json.RawMessage, string) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, ""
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

	for _, v := range verses {
		var meta struct {
			VerseKey    string `json:"verse_key"`
			Key         string `json:"key"`
			VerseNumber int    `json:"verse_number"`
			ChapterID   int    `json:"chapter_id"`
			Surah       int    `json:"surah"`
			Verse       int    `json:"verse"`
			N           int    `json:"n"`
			TextUthmani string `json:"text_uthmani"`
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
		if surah == targetSurah && ayah == targetAyah {
			return v, meta.TextUthmani
		}
	}

	return nil, ""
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
