package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"qurafy-services/pkg/apperror"
)

// tafsirCacheTTL adalah masa simpan tafsir non-QF per ayat. Sumber non-QF
// praktis statis, jadi 24 jam cukup untuk menghilangkan hampir semua request
// ulang tanpa menyimpan data terlalu lama.
const tafsirCacheTTL = 24 * time.Hour

// TafsirFetcher mengambil tafsir satu surah dari sumber non-QF. Satu panggilan
// mengembalikan semua ayat di surah itu, karena API sumbernya memang per surah.
type TafsirFetcher interface {
	FetchSurah(ctx context.Context, kind, slug string, surah int) (map[string]string, error)
}

type tafsirSource struct {
	ID          string
	Kind        string // "equran", "spa5k", atau "" untuk QF
	Slug        string
	Language    string
	Name        string
	Author      string
	Attribution string
}

// tafsirSources menentukan urutan hasil. QF dibaca dari database (hasil sync),
// sisanya diambil on-demand dan di-cache per ayat.
var tafsirSources = []tafsirSource{
	{ID: "qf", Language: "en", Name: "Ibn Kathir (Abridged)", Author: "Hafiz Ibn Kathir",
		Attribution: "Tafsir Ibn Kathir (Abridged), Quran Foundation (resource 169)"},
	{ID: "kemenag", Kind: "equran", Slug: "kemenag", Language: "id", Name: "Tafsir Kemenag",
		Attribution: "Tafsir Kementerian Agama RI, equran.id"},
	{ID: "mukhtasar", Kind: "spa5k", Slug: "indonesian-mokhtasar", Language: "id", Name: "Al-Mukhtasar",
		Attribution: "Al-Mukhtasar, spa5k/tafsir_api"},
	{ID: "saadi", Kind: "spa5k", Slug: "id-tafsir-as-saadi", Language: "id", Name: "Tafsir As-Sa'di",
		Attribution: "Tafsir As-Sa'di, spa5k/tafsir_api"},
}

// TafsirItem adalah satu tafsir untuk sebuah ayat, siap dikirim ke mobile.
type TafsirItem struct {
	Source       string `json:"source"`
	Name         string `json:"name"`
	Language     string `json:"language"`
	Author       string `json:"author,omitempty"`
	Attribution  string `json:"attribution"`
	VerseKey     string `json:"verseKey"`
	VerseKeyFrom string `json:"verseKeyFrom"`
	VerseKeyTo   string `json:"verseKeyTo"`
	VersesCount  int    `json:"versesCount"`
	Text         string `json:"text"`
}

// WithTafsirFetcher memasang pengambil tafsir non-QF. Tanpa ini hanya tafsir QF
// yang tersedia; itu juga kondisi test yang tidak memanggil jaringan.
func (s *Service) WithTafsirFetcher(fetcher TafsirFetcher) *Service {
	s.tafsirFetcher = fetcher
	return s
}

// Tafsir mengembalikan tafsir untuk satu ayat. source kosong berarti semua
// sumber. Sumber non-QF yang gagal diambil dilewati saat meminta semua sumber,
// tapi error dikembalikan bila sumber itu diminta eksplisit.
func (s *Service) Tafsir(ctx context.Context, verseKey, source string) ([]TafsirItem, error) {
	surah, _, ok := parseVerseKey(verseKey)
	if !ok {
		return nil, apperror.WithMessage(apperror.ErrInvalidRequest, "verseKey must be in surah:ayah format")
	}

	if source != "" && !knownTafsirSource(source) {
		return nil, apperror.WithMessage(apperror.ErrTafsirSourceInvalid,
			"source must be one of qf, kemenag, mukhtasar, saadi")
	}

	items := make([]TafsirItem, 0, len(tafsirSources))
	for _, src := range tafsirSources {
		if source != "" && src.ID != source {
			continue
		}

		var (
			item TafsirItem
			ok   bool
			err  error
		)
		if src.ID == "qf" {
			item, ok, err = s.qfTafsir(ctx, verseKey)
		} else {
			item, ok, err = s.externalTafsir(ctx, src, verseKey, surah)
		}

		if err != nil {
			if source != "" {
				return nil, err
			}
			continue
		}
		if ok {
			items = append(items, item)
		}
	}

	if len(items) == 0 {
		return nil, apperror.WithMessage(apperror.ErrTafsirNotFound,
			fmt.Sprintf("no tafsir for %s", verseKey))
	}

	return items, nil
}

func (s *Service) qfTafsir(ctx context.Context, verseKey string) (TafsirItem, bool, error) {
	if s.repo == nil {
		return TafsirItem{}, false, nil
	}

	tafsir, found, err := s.repo.GetTafsirByVerseKey(ctx, verseKey)
	if err != nil {
		return TafsirItem{}, false, fmt.Errorf("get tafsir qf: %w", err)
	}
	if !found || strings.TrimSpace(tafsir.Text) == "" {
		return TafsirItem{}, false, nil
	}

	return TafsirItem{
		Source:       "qf",
		Name:         tafsir.Name,
		Language:     tafsir.Language,
		Author:       tafsir.Author,
		Attribution:  tafsir.Attribution,
		VerseKey:     verseKey,
		VerseKeyFrom: tafsir.VerseKeyFrom,
		VerseKeyTo:   tafsir.VerseKeyTo,
		VersesCount:  tafsir.VersesCount,
		Text:         tafsir.Text,
	}, true, nil
}

// externalTafsir membaca cache per ayat. Kalau meleset, seluruh surah diambil
// sekali lalu setiap ayatnya di-cache dengan TTL yang sama — jadi ayat
// berikutnya di surah yang sama tidak memicu request baru.
func (s *Service) externalTafsir(ctx context.Context, src tafsirSource, verseKey string, surah int) (TafsirItem, bool, error) {
	if s.tafsirFetcher == nil {
		return TafsirItem{}, false, fmt.Errorf("tafsir source %s tidak dikonfigurasi", src.ID)
	}

	key := "quran:tafsir:" + src.ID + ":" + verseKey
	if s.cache != nil {
		if value, found, err := s.cache.Get(ctx, key); err == nil && found {
			var item TafsirItem
			if err := json.Unmarshal([]byte(value), &item); err == nil {
				return item, true, nil
			}
		}
	}

	byVerse, err := s.tafsirFetcher.FetchSurah(ctx, src.Kind, src.Slug, surah)
	if err != nil {
		return TafsirItem{}, false, fmt.Errorf("tafsir %s: %w", src.ID, err)
	}

	if s.cache != nil {
		for k, text := range byVerse {
			if strings.TrimSpace(text) == "" {
				continue
			}

			item := tafsirItemFromText(src, k, text)
			payload, err := json.Marshal(item)
			if err != nil {
				continue
			}
			_ = s.cache.Set(ctx, "quran:tafsir:"+src.ID+":"+k, string(payload), tafsirCacheTTL)
		}
	}

	text, ok := byVerse[verseKey]
	if !ok || strings.TrimSpace(text) == "" {
		return TafsirItem{}, false, nil
	}

	return tafsirItemFromText(src, verseKey, text), true, nil
}

func tafsirItemFromText(src tafsirSource, verseKey, text string) TafsirItem {
	return TafsirItem{
		Source:       src.ID,
		Name:         src.Name,
		Language:     src.Language,
		Author:       src.Author,
		Attribution:  src.Attribution,
		VerseKey:     verseKey,
		VerseKeyFrom: verseKey,
		VerseKeyTo:   verseKey,
		VersesCount:  1,
		Text:         text,
	}
}

func knownTafsirSource(source string) bool {
	for _, src := range tafsirSources {
		if src.ID == source {
			return true
		}
	}

	return false
}

// parseVerseKey memecah "2:255" menjadi surah dan ayah, sekaligus menolak
// bentuk yang tidak masuk akal sebelum menyentuh database atau sumber luar.
func parseVerseKey(verseKey string) (surah, ayah int, ok bool) {
	parts := strings.Split(strings.TrimSpace(verseKey), ":")
	if len(parts) != 2 {
		return 0, 0, false
	}

	surah, err := strconv.Atoi(parts[0])
	if err != nil || surah < 1 || surah > 114 {
		return 0, 0, false
	}

	ayah, err = strconv.Atoi(parts[1])
	if err != nil || ayah < 1 {
		return 0, 0, false
	}

	return surah, ayah, true
}
