package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"qurafy-services/internal/savedverse/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/pagination"
	"qurafy-services/pkg/quran"
)

var (
	ErrSavedVerseNotFound = apperror.New("SAVED_VERSE_NOT_FOUND", "saved verse not found", 404)
	ErrOutOfBoundsVerse   = apperror.New("OUT_OF_BOUNDS_VERSE", "surah or verse number is out of bounds", 422)
)

type ListSavedVersesInput struct {
	UserID string
	Type   *entity.SavedVerseType
	Page   int
	Limit  int
}

type ListSavedVersesOutput struct {
	Items      []entity.SavedVerse
	Pagination pagination.Meta
}

func (s *Service) List(ctx context.Context, input ListSavedVersesInput) (ListSavedVersesOutput, error) {
	if strings.TrimSpace(input.UserID) == "" {
		return ListSavedVersesOutput{}, apperror.ErrUnauthorized
	}

	page := input.Page
	if page < 1 {
		page = pagination.DefaultPage
	}

	limit := input.Limit
	if limit < 1 {
		limit = pagination.DefaultLimit
	}
	if limit > pagination.MaxLimit {
		limit = pagination.MaxLimit
	}

	if input.Type != nil && !input.Type.IsValid() {
		return ListSavedVersesOutput{}, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid type filter: must be favorite or bookmark")
	}

	params := pagination.Params{
		Page:  page,
		Limit: limit,
	}
	offset := params.Offset()

	totalItems, err := s.repo.Count(ctx, input.UserID, input.Type)
	if err != nil {
		return ListSavedVersesOutput{}, apperror.Wrap(apperror.ErrInternal, err)
	}

	items, err := s.repo.List(ctx, input.UserID, input.Type, limit, offset)
	if err != nil {
		return ListSavedVersesOutput{}, apperror.Wrap(apperror.ErrInternal, err)
	}

	meta := pagination.NewMeta(params, totalItems)
	return ListSavedVersesOutput{
		Items:      items,
		Pagination: meta,
	}, nil
}

type ToggleFavoriteInput struct {
	UserID      string
	SurahNumber int
	VerseNumber int
}

func (s *Service) ToggleFavorite(ctx context.Context, input ToggleFavoriteInput) (entity.ToggleFavoriteResult, error) {
	if strings.TrimSpace(input.UserID) == "" {
		return entity.ToggleFavoriteResult{}, apperror.ErrUnauthorized
	}

	surahMeta := quran.SurahByNumber(input.SurahNumber)
	if surahMeta.Number == 0 || input.VerseNumber < 1 || input.VerseNumber > surahMeta.Verses {
		return entity.ToggleFavoriteResult{}, ErrOutOfBoundsVerse
	}

	_, ok, err := s.repo.FindByTypeAndVerse(ctx, input.UserID, input.SurahNumber, input.VerseNumber, entity.SavedVerseTypeFavorite)
	if err != nil {
		return entity.ToggleFavoriteResult{}, apperror.Wrap(apperror.ErrInternal, err)
	}

	defer s.invalidateStatusCache(ctx, input.UserID, input.SurahNumber)

	if ok {
		favType := entity.SavedVerseTypeFavorite
		if err := s.repo.DeleteByVerse(ctx, input.UserID, input.SurahNumber, input.VerseNumber, &favType); err != nil {
			return entity.ToggleFavoriteResult{}, apperror.Wrap(apperror.ErrInternal, err)
		}

		return entity.ToggleFavoriteResult{
			ID:          nil,
			IsFavorite:  false,
			SurahNumber: input.SurahNumber,
			VerseNumber: input.VerseNumber,
		}, nil
	}

	globalIdx, err := quran.GlobalVerseIndex(input.SurahNumber, input.VerseNumber)
	if err != nil {
		return entity.ToggleFavoriteResult{}, ErrOutOfBoundsVerse
	}
	page := quran.PageForGlobalIndex(globalIdx)
	juz := quran.JuzForGlobalIndex(globalIdx)
	verseKey := fmt.Sprintf("%d:%d", input.SurahNumber, input.VerseNumber)

	created, err := s.repo.InsertFavorite(ctx, entity.SavedVerse{
		UserID:      input.UserID,
		SurahNumber: input.SurahNumber,
		VerseNumber: input.VerseNumber,
		VerseKey:    verseKey,
		PageNumber:  page,
		JuzNumber:   juz,
		SurahName:   surahMeta.NameEn,
		Type:        entity.SavedVerseTypeFavorite,
	})
	if err != nil {
		return entity.ToggleFavoriteResult{}, apperror.Wrap(apperror.ErrInternal, err)
	}

	id := created.ID
	return entity.ToggleFavoriteResult{
		ID:          &id,
		IsFavorite:  true,
		SurahNumber: input.SurahNumber,
		VerseNumber: input.VerseNumber,
	}, nil
}

type CreateBookmarkInput struct {
	UserID      string
	SurahNumber int
	VerseNumber int
	Note        string
}

func (s *Service) CreateOrUpsertBookmark(ctx context.Context, input CreateBookmarkInput) (entity.SavedVerse, error) {
	if strings.TrimSpace(input.UserID) == "" {
		return entity.SavedVerse{}, apperror.ErrUnauthorized
	}

	surahMeta := quran.SurahByNumber(input.SurahNumber)
	if surahMeta.Number == 0 || input.VerseNumber < 1 || input.VerseNumber > surahMeta.Verses {
		return entity.SavedVerse{}, ErrOutOfBoundsVerse
	}

	cleanNote := strings.TrimSpace(input.Note)
	if cleanNote == "" {
		return entity.SavedVerse{}, apperror.WithMessage(apperror.ErrInvalidRequest, "note is required for bookmark")
	}
	if len([]rune(cleanNote)) > 2000 {
		return entity.SavedVerse{}, apperror.WithMessage(apperror.ErrInvalidRequest, "note cannot exceed 2000 characters")
	}

	globalIdx, err := quran.GlobalVerseIndex(input.SurahNumber, input.VerseNumber)
	if err != nil {
		return entity.SavedVerse{}, ErrOutOfBoundsVerse
	}
	page := quran.PageForGlobalIndex(globalIdx)
	juz := quran.JuzForGlobalIndex(globalIdx)
	verseKey := fmt.Sprintf("%d:%d", input.SurahNumber, input.VerseNumber)

	defer s.invalidateStatusCache(ctx, input.UserID, input.SurahNumber)

	saved, err := s.repo.UpsertBookmark(ctx, entity.SavedVerse{
		UserID:      input.UserID,
		SurahNumber: input.SurahNumber,
		VerseNumber: input.VerseNumber,
		VerseKey:    verseKey,
		PageNumber:  page,
		JuzNumber:   juz,
		SurahName:   surahMeta.NameEn,
		Type:        entity.SavedVerseTypeBookmark,
		Note:        &cleanNote,
	})
	if err != nil {
		return entity.SavedVerse{}, apperror.Wrap(apperror.ErrInternal, err)
	}

	return saved, nil
}

type UpdateBookmarkNoteInput struct {
	UserID string
	ID     string
	Note   string
}

func (s *Service) UpdateBookmarkNote(ctx context.Context, input UpdateBookmarkNoteInput) (entity.SavedVerse, error) {
	if strings.TrimSpace(input.UserID) == "" {
		return entity.SavedVerse{}, apperror.ErrUnauthorized
	}
	if strings.TrimSpace(input.ID) == "" {
		return entity.SavedVerse{}, apperror.WithMessage(apperror.ErrInvalidRequest, "bookmark ID is required")
	}

	cleanNote := strings.TrimSpace(input.Note)
	if cleanNote == "" {
		return entity.SavedVerse{}, apperror.WithMessage(apperror.ErrInvalidRequest, "note cannot be empty")
	}
	if len([]rune(cleanNote)) > 2000 {
		return entity.SavedVerse{}, apperror.WithMessage(apperror.ErrInvalidRequest, "note cannot exceed 2000 characters")
	}

	existing, ok, err := s.repo.FindByID(ctx, input.UserID, input.ID)
	if err != nil {
		return entity.SavedVerse{}, apperror.Wrap(apperror.ErrInternal, err)
	}
	if !ok || existing.Type != entity.SavedVerseTypeBookmark {
		return entity.SavedVerse{}, ErrSavedVerseNotFound
	}

	updated, err := s.repo.UpdateNote(ctx, input.UserID, input.ID, cleanNote)
	if err != nil {
		return entity.SavedVerse{}, apperror.Wrap(apperror.ErrInternal, err)
	}

	return updated, nil
}

func (s *Service) DeleteByID(ctx context.Context, userID, id string) error {
	if strings.TrimSpace(userID) == "" {
		return apperror.ErrUnauthorized
	}
	if strings.TrimSpace(id) == "" {
		return apperror.WithMessage(apperror.ErrInvalidRequest, "saved verse ID is required")
	}

	existing, ok, err := s.repo.FindByID(ctx, userID, id)
	if err != nil {
		return apperror.Wrap(apperror.ErrInternal, err)
	}
	if !ok {
		return ErrSavedVerseNotFound
	}

	defer s.invalidateStatusCache(ctx, userID, existing.SurahNumber)

	if err := s.repo.DeleteByID(ctx, userID, id); err != nil {
		return apperror.Wrap(apperror.ErrInternal, err)
	}

	return nil
}

type DeleteByVerseInput struct {
	UserID      string
	SurahNumber int
	VerseNumber int
	Type        *entity.SavedVerseType
}

func (s *Service) DeleteByVerse(ctx context.Context, input DeleteByVerseInput) error {
	if strings.TrimSpace(input.UserID) == "" {
		return apperror.ErrUnauthorized
	}

	surahMeta := quran.SurahByNumber(input.SurahNumber)
	if surahMeta.Number == 0 || input.VerseNumber < 1 || input.VerseNumber > surahMeta.Verses {
		return ErrOutOfBoundsVerse
	}

	if input.Type != nil && !input.Type.IsValid() {
		return apperror.WithMessage(apperror.ErrInvalidRequest, "invalid type: must be favorite or bookmark")
	}

	defer s.invalidateStatusCache(ctx, input.UserID, input.SurahNumber)

	if err := s.repo.DeleteByVerse(ctx, input.UserID, input.SurahNumber, input.VerseNumber, input.Type); err != nil {
		return apperror.Wrap(apperror.ErrInternal, err)
	}

	return nil
}

func (s *Service) GetStatusBySurah(ctx context.Context, userID string, surahNumber int) (entity.VerseStatusResult, error) {
	if strings.TrimSpace(userID) == "" {
		return entity.VerseStatusResult{}, apperror.ErrUnauthorized
	}

	surahMeta := quran.SurahByNumber(surahNumber)
	if surahMeta.Number == 0 {
		return entity.VerseStatusResult{}, ErrOutOfBoundsVerse
	}

	cacheKey := fmt.Sprintf("user:%s:verses_status:%d", userID, surahNumber)
	if s.redis != nil {
		if raw, found, err := s.redis.Get(ctx, cacheKey); err == nil && found {
			var cached entity.VerseStatusResult
			if jsonErr := json.Unmarshal([]byte(raw), &cached); jsonErr == nil {
				return cached, nil
			}
		}
	}

	favs, bms, err := s.repo.ListStatusBySurah(ctx, userID, surahNumber)
	if err != nil {
		return entity.VerseStatusResult{}, apperror.Wrap(apperror.ErrInternal, err)
	}

	result := entity.VerseStatusResult{
		SurahNumber: surahNumber,
		Favorites:   favs,
		Bookmarked:  bms,
	}

	if s.redis != nil {
		if payload, jsonErr := json.Marshal(result); jsonErr == nil {
			_ = s.redis.Set(ctx, cacheKey, string(payload), statusCacheTTL)
		}
	}

	return result, nil
}
