package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"qurafy-services/pkg/apperror"
)

const (
	mushafTotalPages   = 604
	mushafPageCacheTTL = 7 * 24 * time.Hour
)

// MushafPageResponse adalah bentuk response untuk GET /api/v1/quran/pages/{page}.
// Lines dan SurahsOnPage diteruskan apa adanya dari JSONB database.
type MushafPageResponse struct {
	PageNumber   int             `json:"pageNumber"`
	TotalPages   int             `json:"totalPages"`
	JuzNumber    int             `json:"juzNumber"`
	SurahsOnPage json.RawMessage `json:"surahsOnPage"`
	Lines        json.RawMessage `json:"lines"`
}

// MushafPage mengambil satu halaman mushaf Madinah (15 baris) berdasarkan
// nomor halaman. Data di-cache di Redis selama 7 hari; cache miss fallback ke
// database (query < 0,1ms berkat pra-kompilasi JSONB).
//
// Hasilnya json.RawMessage supaya cache bisa mengembalikan bytes apa adanya
// tanpa marshal/unmarshal ulang, sama seperti Chapters.
func (s *Service) MushafPage(ctx context.Context, page int) (json.RawMessage, error) {
	if page < 1 || page > mushafTotalPages {
		return nil, apperror.WithMessage(apperror.ErrInvalidRequest,
			fmt.Sprintf("page must be between 1 and %d", mushafTotalPages))
	}

	if s.repo == nil {
		return nil, fmt.Errorf("quran repository not configured")
	}

	cacheKey := fmt.Sprintf("quran:mushaf:page:%d", page)

	// Cache-aside: data mushaf statis (hanya berubah saat Content Sync
	// rebuild), sehingga TTL 7 hari aman.
	return s.cachedWithTTL(ctx, cacheKey, mushafPageCacheTTL, func() (json.RawMessage, error) {
		mp, found, err := s.repo.GetMushafPage(ctx, page)
		if err != nil {
			return nil, fmt.Errorf("get mushaf page: %w", err)
		}
		if !found {
			return nil, apperror.New("MUSHAF_PAGE_NOT_FOUND",
				fmt.Sprintf("mushaf page %d not found", page), 404)
		}

		return json.Marshal(MushafPageResponse{
			PageNumber:   mp.PageNumber,
			TotalPages:   mushafTotalPages,
			JuzNumber:    mp.JuzNumber,
			SurahsOnPage: mp.SurahsOnPage,
			Lines:        mp.Lines,
		})
	})
}
