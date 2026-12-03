package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"qurafy-services/internal/quran/cacheversion"
	"qurafy-services/internal/quran/entity"
	"qurafy-services/pkg/pagination"
	"qurafy-services/pkg/quran"
)

const (
	defaultVersePage    = 1
	defaultVersePerPage = 20
	maxVersePerPage     = 50
)

func (s *Service) Chapters(ctx context.Context) (json.RawMessage, error) {
	return s.cached(ctx, "quran:chapters", func() (json.RawMessage, error) {
		if s.repo == nil {
			return nil, fmt.Errorf("quran repository not configured")
		}

		surahs, err := s.repo.ListSurahs(ctx)
		if err != nil {
			return nil, fmt.Errorf("list surahs: %w", err)
		}

		type ChapterTranslatedName struct {
			En string `json:"en"`
			ID string `json:"id"`
		}
		type ChapterItem struct {
			ID              int                   `json:"id"`
			RevelationPlace string                `json:"revelationPlace"`
			RevelationOrder int                   `json:"revelationOrder"`
			BismillahPre    bool                  `json:"bismillahPre"`
			NameSimple      string                `json:"nameSimple"`
			NameArabic      string                `json:"nameArabic"`
			NameEn          string                `json:"nameEn"`
			NameId          string                `json:"nameId"`
			VersesCount     int                   `json:"versesCount"`
			Pages           [2]int                `json:"pages"`
			TranslatedName  ChapterTranslatedName `json:"translatedName"`
		}

		items := make([]ChapterItem, len(surahs))
		for i, surah := range surahs {
			items[i] = ChapterItem{
				ID:              surah.ID,
				RevelationPlace: surah.RevelationPlace,
				RevelationOrder: surah.RevelationOrder,
				BismillahPre:    surah.BismillahPre,
				NameSimple:      surah.NameSimple,
				NameArabic:      surah.NameArabic,
				NameEn:          surah.NameEn,
				NameId:          surah.NameId,
				VersesCount:     surah.VersesCount,
				Pages:           [2]int{surah.StartPage, surah.EndPage},
				TranslatedName: ChapterTranslatedName{
					En: surah.NameEn,
					ID: surah.NameId,
				},
			}
		}

		bytes, err := json.Marshal(items)
		if err != nil {
			return nil, fmt.Errorf("marshal chapters: %w", err)
		}

		return json.RawMessage(bytes), nil
	})
}

func (s *Service) VersesByChapter(ctx context.Context, chapter, page, perPage, audioRecitationID int) (json.RawMessage, pagination.Meta, error) {
	if chapter < 1 || chapter > 114 {
		return nil, pagination.Meta{}, fmt.Errorf("chapter must be between 1 and 114")
	}

	if page < defaultVersePage {
		return nil, pagination.Meta{}, fmt.Errorf("page must be a positive integer")
	}

	if perPage < 1 || perPage > maxVersePerPage {
		return nil, pagination.Meta{}, fmt.Errorf("per_page must be between 1 and %d", maxVersePerPage)
	}

	if audioRecitationID <= 0 {
		audioRecitationID = quran.DefaultRecitationID
	}

	type chapterResult struct {
		Items json.RawMessage `json:"items"`
		Meta  pagination.Meta `json:"meta"`
	}

	version := cacheversion.Current(ctx, s.cache)
	cacheKey := fmt.Sprintf("quran:v%s:chapter:%d:page:%d:per_page:%d:audio:%d", version, chapter, page, perPage, audioRecitationID)
	raw, err := s.cached(ctx, cacheKey, func() (json.RawMessage, error) {
		if s.repo == nil {
			return nil, fmt.Errorf("quran repository not configured")
		}

		verses, err := s.repo.ListVersesBySurah(ctx, chapter)
		if err != nil {
			return nil, fmt.Errorf("list verses by surah: %w", err)
		}

		totalRecords := len(verses)
		params := pagination.Params{Page: page, Limit: perPage}
		meta := pagination.NewMeta(params, totalRecords)

		startIndex := params.Offset()
		if startIndex >= totalRecords {
			verses = []entity.Verse{}
		} else {
			endIndex := startIndex + params.Limit
			if endIndex > totalRecords {
				endIndex = totalRecords
			}
			verses = verses[startIndex:endIndex]
		}

		timingMap := s.getSurahTimingMap(ctx, audioRecitationID, chapter)
		resources := s.translationResources(ctx)

		items := make([]map[string]any, len(verses))
		for i, v := range verses {
			items[i] = formatVerseMap(v, audioRecitationID, timingMap[v.VerseKey], resources)
		}

		itemsBytes, err := json.Marshal(items)
		if err != nil {
			return nil, fmt.Errorf("marshal items: %w", err)
		}

		resBytes, err := json.Marshal(chapterResult{Items: itemsBytes, Meta: meta})
		if err != nil {
			return nil, fmt.Errorf("marshal chapter result: %w", err)
		}

		return json.RawMessage(resBytes), nil
	})

	if err != nil {
		return nil, pagination.Meta{}, err
	}

	var res chapterResult
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, pagination.Meta{}, fmt.Errorf("unmarshal cached chapter result: %w", err)
	}

	return res.Items, res.Meta, nil
}

func (s *Service) VersesByJuz(ctx context.Context, juz, audioRecitationID int) (json.RawMessage, error) {
	if juz < 1 || juz > 30 {
		return nil, fmt.Errorf("juz must be between 1 and 30")
	}

	if audioRecitationID <= 0 {
		audioRecitationID = quran.DefaultRecitationID
	}

	version := cacheversion.Current(ctx, s.cache)

	return s.cached(ctx, fmt.Sprintf("quran:v%s:juz:%d:audio:%d", version, juz, audioRecitationID), func() (json.RawMessage, error) {
		if s.repo == nil {
			return nil, fmt.Errorf("quran repository not configured")
		}

		verses, err := s.repo.ListVersesByJuz(ctx, juz)
		if err != nil {
			return nil, fmt.Errorf("list verses by juz: %w", err)
		}

		timingCache := make(map[int]map[string][][]any)
		resources := s.translationResources(ctx)
		items := make([]map[string]any, len(verses))
		for i, v := range verses {
			tmap, ok := timingCache[v.SurahID]
			if !ok {
				tmap = s.getSurahTimingMap(ctx, audioRecitationID, v.SurahID)
				timingCache[v.SurahID] = tmap
			}
			items[i] = formatVerseMap(v, audioRecitationID, tmap[v.VerseKey], resources)
		}

		bytes, err := json.Marshal(items)
		if err != nil {
			return nil, fmt.Errorf("marshal verses: %w", err)
		}

		return json.RawMessage(bytes), nil
	})
}

func (s *Service) VersesByRange(ctx context.Context, fromKey, toKey string, audioRecitationID int) (json.RawMessage, error) {
	if audioRecitationID <= 0 {
		audioRecitationID = quran.DefaultRecitationID
	}

	version := cacheversion.Current(ctx, s.cache)

	return s.cachedWithTTL(ctx, fmt.Sprintf("quran:v%s:range:%s:%s:audio:%d", version, fromKey, toKey, audioRecitationID), rangeCacheTTL, func() (json.RawMessage, error) {
		if s.repo == nil {
			return nil, fmt.Errorf("quran repository not configured")
		}

		fromIdx, err1 := parseKeyToGlobalIndex(fromKey)
		toIdx, err2 := parseKeyToGlobalIndex(toKey)
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("invalid verse key range %s to %s", fromKey, toKey)
		}

		verses, err := s.repo.ListVersesByGlobalRange(ctx, fromIdx, toIdx)
		if err != nil {
			return nil, fmt.Errorf("list verses by range: %w", err)
		}

		timingCache := make(map[int]map[string][][]any)
		resources := s.translationResources(ctx)
		items := make([]map[string]any, len(verses))
		for i, v := range verses {
			tmap, ok := timingCache[v.SurahID]
			if !ok {
				tmap = s.getSurahTimingMap(ctx, audioRecitationID, v.SurahID)
				timingCache[v.SurahID] = tmap
			}
			items[i] = formatVerseMap(v, audioRecitationID, tmap[v.VerseKey], resources)
		}

		bytes, err := json.Marshal(items)
		if err != nil {
			return nil, fmt.Errorf("marshal verses: %w", err)
		}

		return json.RawMessage(bytes), nil
	})
}

func (s *Service) getSurahTimingMap(ctx context.Context, recitationID, surahID int) map[string][][]any {
	if s.repo == nil {
		return nil
	}
	timing, found, err := s.repo.GetAudioTrackDetail(ctx, recitationID, surahID)
	if err != nil || !found {
		return nil
	}
	return parseSurahVerseTimings(timing.VerseTimings)
}

type rawVerseTiming struct {
	VerseKey      string  `json:"verseKey"`
	TimestampFrom int     `json:"timestampFrom"`
	TimestampTo   int     `json:"timestampTo"`
	Duration      int     `json:"duration"`
	Segments      [][]any `json:"segments"`
}

func parseSurahVerseTimings(raw json.RawMessage) map[string][][]any {
	if len(raw) == 0 {
		return nil
	}
	var timings []rawVerseTiming
	if err := json.Unmarshal(raw, &timings); err != nil {
		return nil
	}

	result := make(map[string][][]any, len(timings))
	for _, t := range timings {
		var relativeSegments [][]any
		offset := t.TimestampFrom
		for _, seg := range t.Segments {
			if len(seg) >= 3 {
				wordPos := seg[0]
				start, ok1 := seg[1].(float64)
				end, ok2 := seg[2].(float64)
				if ok1 && ok2 {
					relStart := max(int(start)-offset, 0)
					relEnd := max(int(end)-offset, relStart)
					relativeSegments = append(relativeSegments, []any{wordPos, relStart, relEnd})
				}
			}
		}

		result[t.VerseKey] = relativeSegments
	}
	return result
}

func parseKeyToGlobalIndex(key string) (int, error) {
	parts := strings.Split(strings.TrimSpace(key), ":")
	if len(parts) != 2 {
		return 0, fmt.Errorf("invalid verse key %s", key)
	}
	s, err1 := strconv.Atoi(parts[0])
	v, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return 0, fmt.Errorf("invalid verse key numbers in %s", key)
	}
	return quran.GlobalVerseIndex(s, v)
}

func formatVerseMap(v entity.Verse, recitationID int, segments [][]any, resources map[int]entity.TranslationResource) map[string]any {
	audioURL := defaultAyahAudioURL(recitationID, v.SurahID, v.VerseNumber)

	var wordsParsed any
	if len(v.Words) > 0 {
		_ = json.Unmarshal(v.Words, &wordsParsed)
		wordsParsed = convertKeysToCamel(wordsParsed)
	}

	audioMap := map[string]any{
		"url":      audioURL,
		"audioUrl": audioURL,
	}
	if len(segments) > 0 {
		audioMap["segments"] = segments
	}

	// Default text is Uthmani. Script khusus (uthmani_simple, imlaei_simple,
	// qpc_hafs) tidak lagi tersedia: ketiganya tidak ada di Content Sync QF dan
	// tidak dirender aplikasi, jadi tidak dibuat di quran.verses.
	// Lihat migrations/0044_quran_schema.sql.

	resMap := map[string]any{
		"id":              v.ID,
		"verseNumber":     v.VerseNumber,
		"verseKey":        v.VerseKey,
		"chapterId":       v.SurahID,
		"pageNumber":      v.PageNumber,
		"juzNumber":       v.JuzNumber,
		"bismillahPre":    v.BismillahPre,
		"textUthmani":     v.TextUthmani,
		"qpcUthmaniHafs":  v.TextUthmani,
		"transliteration": v.Transliteration,
		"words":           wordsParsed,
		"translations": []map[string]any{
			translationEntry(33, "id", "Kemenag RI", v.TranslationId, resources),
			translationEntry(20, "en", "Saheeh International", v.TranslationEn, resources),
		},
		"audio": audioMap,
	}

	if v.TextUthmaniTajweed != "" {
		resMap["textUthmaniTajweed"] = v.TextUthmaniTajweed
	}
	if v.TextIndopak != "" {
		resMap["textIndopak"] = v.TextIndopak
	}
	if v.TextImlaei != "" {
		resMap["textImlaei"] = v.TextImlaei
	}

	return resMap
}

// Path berkas per ayat mengikuti respons QDC `recitations/{id}/by_ayah`.
// Husary (6, 12) ada di mirrors.quranicaudio.com, bukan verses.quran.com;
// nama folder Minshawi juga tanpa "y". Path yang salah menghasilkan 404 dan
// pemutar audio diam saja.
func defaultAyahAudioURL(recitationID, surah, verse int) string {
	switch recitationID {
	case 1:
		return fmt.Sprintf("https://verses.quran.com/AbdulBaset/Mujawwad/mp3/%03d%03d.mp3", surah, verse)
	case 2:
		return fmt.Sprintf("https://verses.quran.com/AbdulBaset/Murattal/mp3/%03d%03d.mp3", surah, verse)
	case 3:
		return fmt.Sprintf("https://verses.quran.com/Sudais/mp3/%03d%03d.mp3", surah, verse)
	case 4:
		return fmt.Sprintf("https://verses.quran.com/Shatri/mp3/%03d%03d.mp3", surah, verse)
	case 5:
		return fmt.Sprintf("https://verses.quran.com/Rifai/mp3/%03d%03d.mp3", surah, verse)
	case 6:
		return fmt.Sprintf("https://mirrors.quranicaudio.com/everyayah/Husary_64kbps/%03d%03d.mp3", surah, verse)
	case 7:
		return fmt.Sprintf("https://verses.quran.com/Alafasy/mp3/%03d%03d.mp3", surah, verse)
	case 8:
		return fmt.Sprintf("https://verses.quran.com/Minshawi/Mujawwad/mp3/%03d%03d.mp3", surah, verse)
	case 9:
		return fmt.Sprintf("https://verses.quran.com/Minshawi/Murattal/mp3/%03d%03d.mp3", surah, verse)
	case 10:
		return fmt.Sprintf("https://verses.quran.com/Shuraym/mp3/%03d%03d.mp3", surah, verse)
	case 12:
		return fmt.Sprintf("https://mirrors.quranicaudio.com/everyayah/Husary_Muallim_128kbps/%03d%03d.mp3", surah, verse)
	default:
		// Qari tanpa berkas per ayat tidak diberi URL. Sebelumnya fallback ke
		// Alafasy membuat qari yang tidak dikenal memutar suara qari lain tanpa
		// error; pemanggil (AyahRecitation) sudah menolaknya lebih dulu.
		return ""
	}
}

func snakeToCamel(s string) string {
	parts := strings.Split(s, "_")
	for i := 1; i < len(parts); i++ {
		if len(parts[i]) > 0 {
			r := []rune(parts[i])
			r[0] = unicode.ToUpper(r[0])
			parts[i] = string(r)
		}
	}
	return strings.Join(parts, "")
}

func convertKeysToCamel(v any) any {
	switch val := v.(type) {
	case map[string]any:
		res := make(map[string]any, len(val))
		for k, child := range val {
			res[snakeToCamel(k)] = convertKeysToCamel(child)
		}
		return res
	case []any:
		res := make([]any, len(val))
		for i, child := range val {
			res[i] = convertKeysToCamel(child)
		}
		return res
	default:
		return v
	}
}

// translationEntry builds one translations[] item. Author and attribution come
// from quran.translation_resources; an empty column stays an empty string, never
// null. Name and language keep their existing values so the additive fields do
// not change the current shape.
func translationEntry(resourceID int, language, name, text string, resources map[int]entity.TranslationResource) map[string]any {
	author := ""
	attribution := ""

	if resource, ok := resources[resourceID]; ok {
		author = resource.Author
		attribution = resource.Attribution
	}

	return map[string]any{
		"resourceId":  resourceID,
		"language":    language,
		"name":        name,
		"author":      author,
		"attribution": attribution,
		"text":        text,
	}
}

// translationResources loads the attribution metadata for the enabled resources.
// It only runs on a cache miss, together with the verse query. A read failure
// degrades to empty attribution rather than failing the read.
func (s *Service) translationResources(ctx context.Context) map[int]entity.TranslationResource {
	if s.repo == nil {
		return nil
	}

	rows, err := s.repo.ListTranslationResources(ctx)
	if err != nil {
		return nil
	}

	resources := make(map[int]entity.TranslationResource, len(rows))
	for _, row := range rows {
		resources[row.ResourceID] = row
	}

	return resources
}
