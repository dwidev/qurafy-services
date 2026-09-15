package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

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

func (s *Service) VersesBySchedule(ctx context.Context, scheduleID string, audioRecitationID int) (ScheduleVersesResponse, error) {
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

	fromKey := fmt.Sprintf("%d:%d", schedule.StartSurah, schedule.StartVerse)
	nextVerseIdx := endVerse + 1
	fetchEndSurah, fetchEndAyah := schedule.EndSurah, schedule.EndVerse
	includesNextVerse := false
	if nextVerseIdx <= quran.TotalVerses {
		ns, na, nErr := quran.VerseFromGlobalIndex(nextVerseIdx)
		if nErr == nil {
			fetchEndSurah = ns
			fetchEndAyah = na
			includesNextVerse = true
		}
	}
	toKey := fmt.Sprintf("%d:%d", fetchEndSurah, fetchEndAyah)

	raw, err := s.VersesByRange(ctx, fromKey, toKey, audioRecitationID)
	if err != nil {
		return ScheduleVersesResponse{}, fmt.Errorf("fetch verses by range: %w", err)
	}

	allVersesRaw := unwrapVerses(raw)

	startSurahMeta := quran.SurahByNumber(schedule.StartSurah)
	endSurahMeta := quran.SurahByNumber(schedule.EndSurah)

	var scheduleVerses []json.RawMessage
	var nextVersePos *ScheduleNextVerse

	for _, v := range allVersesRaw {
		surah, ayah := extractVerseIdentity(v)
		if surah <= 0 || ayah <= 0 {
			scheduleVerses = append(scheduleVerses, v)
			continue
		}

		idx, gErr := quran.GlobalVerseIndex(surah, ayah)
		if gErr != nil {
			continue
		}

		if idx >= startVerse && idx <= endVerse {
			scheduleVerses = append(scheduleVerses, v)
		} else if includesNextVerse && idx == nextVerseIdx {
			nextSurahMeta := quran.SurahByNumber(surah)
			var textUthmani string
			var meta struct {
				TextUthmani string `json:"text_uthmani"`
			}
			if json.Unmarshal(v, &meta) == nil {
				textUthmani = meta.TextUthmani
			}
			rawCopy := make(json.RawMessage, len(v))
			copy(rawCopy, v)
			nextVersePos = &ScheduleNextVerse{
				Page:        quran.PageForGlobalIndex(idx),
				Surah:       surah,
				Verse:       ayah,
				Juz:         quran.JuzForGlobalIndex(idx),
				SurahName:   nextSurahMeta.NameEn,
				TextUthmani: textUthmani,
				Data:        &rawCopy,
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
		TotalVerses: len(scheduleVerses),
		Verses:      scheduleVerses,
	}, nil
}

func unwrapVerses(raw json.RawMessage) []json.RawMessage {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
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
		return nil
	}

	return verses
}

func extractVerseIdentity(v json.RawMessage) (int, int) {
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
		return 0, 0
	}

	return extractSurahAndAyah(
		meta.VerseKey,
		meta.Key,
		meta.ChapterID,
		meta.Surah,
		meta.VerseNumber,
		meta.Verse,
		meta.N,
	)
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
