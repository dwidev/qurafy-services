package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/jsonutil"
	"qurafy-services/pkg/quran"
)

type ScheduleReadingPosition struct {
	Page      int    `json:"page"`
	Surah     int    `json:"surah"`
	Verse     int    `json:"verse"`
	Juz       int    `json:"juz"`
	SurahName string `json:"surahName"`
}

// ScheduleVersesResponse adalah bentuk ayat satu rentang seperti tampil di wire
// shape. Bentuk ini dipakai bersama oleh jalur personal (lewat schedule) dan
// jalur grup (lewat porsi estafet), jadi field identitasnya bersifat opsional:
// scheduleId terisi untuk personal, groupId+slotId terisi untuk grup.
type ScheduleVersesResponse struct {
	ScheduleID    string                  `json:"scheduleId,omitempty"`
	GroupID       string                  `json:"groupId,omitempty"`
	SlotID        string                  `json:"slotId,omitempty"`
	StartPosition ScheduleReadingPosition `json:"startPosition"`
	EndPosition   ScheduleReadingPosition `json:"endPosition"`
	NextVerse     *json.RawMessage        `json:"nextVerse,omitempty"`
	TotalVerses   int                     `json:"totalVerses"`
	Verses        []json.RawMessage       `json:"verses"`
}

// VerseRangeRef menandai asal sebuah rentang ayat, supaya penyaji rentang yang
// sama bisa melayani personal (scheduleId) maupun grup (groupId + slotId).
// Hanya satu konteks yang terisi pada satu waktu.
type VerseRangeRef struct {
	ScheduleID string
	GroupID    string
	SlotID     string
}

// rangePosition adalah boundary rentang ayat yang sudah dinormalisasi, lepas
// dari asalnya (schedule personal atau porsi grup).
type rangePosition struct {
	Page  int
	Surah int
	Verse int
}

// withSurahNames decorates a raw verse with the names of the surah it belongs
// to. A schedule range can span more than two surahs, so the reader is handed
// the surah name on every verse instead of inferring it from the start and end
// positions alone. On a merge failure the verse is returned untouched: a
// missing label must never drop the verse from the response.
func withSurahNames(verse json.RawMessage, surah int) json.RawMessage {
	meta := quran.SurahByNumber(surah)

	merged, err := jsonutil.MergeRaw(verse, map[string]any{
		"surahName":       meta.NameEn,
		"surahNameArabic": meta.NameAr,
	})
	if err != nil {
		return verse
	}

	return merged
}

// VersesBySchedule menyajikan ayat satu jadwal khatam personal. Ia hanya
// bertugas menerjemahkan schedule menjadi boundary rentang, lalu menyerahkan
// penyajiannya ke versesForRange — inti yang juga dipakai jalur grup.
func (s *Service) VersesBySchedule(ctx context.Context, scheduleID, userID string, audioRecitationID int) (ScheduleVersesResponse, error) {
	if strings.TrimSpace(scheduleID) == "" {
		return ScheduleVersesResponse{}, apperror.WithMessage(apperror.ErrInvalidRequest, "schedule id is required")
	}

	if s.schedules == nil {
		return ScheduleVersesResponse{}, apperror.New("SCHEDULE_NOT_FOUND", "schedule provider not configured", 500)
	}

	// Owner-scoped: the verses of a schedule that belongs to another reader must
	// not be readable, so the id reads as not found (SEC-AC-1).
	schedule, ok, err := s.schedules.FindScheduleForUser(ctx, scheduleID, userID)
	if err != nil {
		return ScheduleVersesResponse{}, fmt.Errorf("find schedule: %w", err)
	}

	if !ok {
		return ScheduleVersesResponse{}, apperror.New("SCHEDULE_NOT_FOUND", "schedule not found", 404)
	}

	return s.versesForRange(
		ctx,
		VerseRangeRef{ScheduleID: scheduleID},
		rangePosition{Page: schedule.StartPage, Surah: schedule.StartSurah, Verse: schedule.StartVerse},
		rangePosition{Page: schedule.EndPage, Surah: schedule.EndSurah, Verse: schedule.EndVerse},
		audioRecitationID,
	)
}

// versesForRange adalah inti penyajian ayat: mengubah boundary rentang menjadi
// daftar ayat (plus satu ayat sambungan) lewat VersesByRange yang ter-cache.
// Ia sengaja tidak tahu apa-apa soal schedule maupun grup — hanya soal rentang.
func (s *Service) versesForRange(
	ctx context.Context,
	ref VerseRangeRef,
	startPos, endPos rangePosition,
	audioRecitationID int,
) (ScheduleVersesResponse, error) {
	startVerse, err := quran.GlobalVerseIndex(startPos.Surah, startPos.Verse)
	if err != nil {
		return ScheduleVersesResponse{}, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid start position in schedule")
	}

	endVerse, err := quran.GlobalVerseIndex(endPos.Surah, endPos.Verse)
	if err != nil {
		return ScheduleVersesResponse{}, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid end position in schedule")
	}

	startPage := startPos.Page
	if startPage <= 0 {
		startPage = quran.PageForGlobalIndex(startVerse)
	}

	endPage := endPos.Page
	if endPage <= 0 {
		endPage = quran.PageForGlobalIndex(endVerse)
	}

	fromKey := fmt.Sprintf("%d:%d", startPos.Surah, startPos.Verse)
	nextVerseIdx := endVerse + 1
	fetchEndSurah, fetchEndAyah := endPos.Surah, endPos.Verse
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

	startSurahMeta := quran.SurahByNumber(startPos.Surah)
	endSurahMeta := quran.SurahByNumber(endPos.Surah)

	var scheduleVerses []json.RawMessage
	var nextVerseRaw *json.RawMessage

	for _, v := range allVersesRaw {
		surah, ayah := extractVerseIdentity(v)
		if surah <= 0 || ayah <= 0 {
			// The verse carries no usable identity, so its surah is unknown and
			// no name can be attached. Keep the verse rather than dropping it.
			scheduleVerses = append(scheduleVerses, v)
			continue
		}

		idx, gErr := quran.GlobalVerseIndex(surah, ayah)
		if gErr != nil {
			continue
		}

		if idx >= startVerse && idx <= endVerse {
			scheduleVerses = append(scheduleVerses, withSurahNames(v, surah))
		} else if includesNextVerse && idx == nextVerseIdx {
			merged := withSurahNames(v, surah)
			nextVerseRaw = &merged
		}
	}

	return ScheduleVersesResponse{
		ScheduleID: ref.ScheduleID,
		GroupID:    ref.GroupID,
		SlotID:     ref.SlotID,
		StartPosition: ScheduleReadingPosition{
			Page:      startPage,
			Surah:     startPos.Surah,
			Verse:     startPos.Verse,
			Juz:       quran.JuzForGlobalIndex(startVerse),
			SurahName: startSurahMeta.NameEn,
		},
		EndPosition: ScheduleReadingPosition{
			Page:      endPage,
			Surah:     endPos.Surah,
			Verse:     endPos.Verse,
			Juz:       quran.JuzForGlobalIndex(endVerse),
			SurahName: endSurahMeta.NameEn,
		},
		NextVerse:   nextVerseRaw,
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
		VerseKey    string `json:"verseKey"`
		Key         string `json:"key"`
		VerseNumber int    `json:"verseNumber"`
		ChapterID   int    `json:"chapterId"`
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
