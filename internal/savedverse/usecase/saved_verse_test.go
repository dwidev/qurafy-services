package usecase_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"qurafy-services/internal/savedverse/entity"
	"qurafy-services/internal/savedverse/usecase"
	"qurafy-services/pkg/apperror"
)

type mockSavedVerseRepo struct {
	items map[string]entity.SavedVerse
}

func newMockRepo() *mockSavedVerseRepo {
	return &mockSavedVerseRepo{
		items: make(map[string]entity.SavedVerse),
	}
}

func (m *mockSavedVerseRepo) FindByID(ctx context.Context, userID, id string) (entity.SavedVerse, bool, error) {
	v, ok := m.items[id]
	if !ok || v.UserID != userID {
		return entity.SavedVerse{}, false, nil
	}
	return v, true, nil
}

func (m *mockSavedVerseRepo) FindByTypeAndVerse(ctx context.Context, userID string, surahNumber, verseNumber int, verseType entity.SavedVerseType) (entity.SavedVerse, bool, error) {
	for _, v := range m.items {
		if v.UserID == userID && v.SurahNumber == surahNumber && v.VerseNumber == verseNumber && v.Type == verseType {
			return v, true, nil
		}
	}
	return entity.SavedVerse{}, false, nil
}

func (m *mockSavedVerseRepo) List(ctx context.Context, userID string, verseType *entity.SavedVerseType, limit, offset int) ([]entity.SavedVerse, error) {
	var list []entity.SavedVerse
	for _, v := range m.items {
		if v.UserID == userID {
			if verseType == nil || v.Type == *verseType {
				list = append(list, v)
			}
		}
	}
	if offset >= len(list) {
		return []entity.SavedVerse{}, nil
	}
	end := offset + limit
	if end > len(list) {
		end = len(list)
	}
	return list[offset:end], nil
}

func (m *mockSavedVerseRepo) Count(ctx context.Context, userID string, verseType *entity.SavedVerseType) (int, error) {
	count := 0
	for _, v := range m.items {
		if v.UserID == userID {
			if verseType == nil || v.Type == *verseType {
				count++
			}
		}
	}
	return count, nil
}

func (m *mockSavedVerseRepo) UpsertBookmark(ctx context.Context, verse entity.SavedVerse) (entity.SavedVerse, error) {
	for id, v := range m.items {
		if v.UserID == verse.UserID && v.SurahNumber == verse.SurahNumber && v.VerseNumber == verse.VerseNumber && v.Type == entity.SavedVerseTypeBookmark {
			v.Note = verse.Note
			v.UpdatedAt = time.Now()
			m.items[id] = v
			return v, nil
		}
	}
	verse.ID = "generated-bookmark-id"
	verse.CreatedAt = time.Now()
	verse.UpdatedAt = time.Now()
	m.items[verse.ID] = verse
	return verse, nil
}

func (m *mockSavedVerseRepo) InsertFavorite(ctx context.Context, verse entity.SavedVerse) (entity.SavedVerse, error) {
	verse.ID = "generated-fav-id"
	verse.CreatedAt = time.Now()
	verse.UpdatedAt = time.Now()
	m.items[verse.ID] = verse
	return verse, nil
}

func (m *mockSavedVerseRepo) DeleteByID(ctx context.Context, userID, id string) error {
	delete(m.items, id)
	return nil
}

func (m *mockSavedVerseRepo) DeleteByVerse(ctx context.Context, userID string, surahNumber, verseNumber int, verseType *entity.SavedVerseType) error {
	for id, v := range m.items {
		if v.UserID == userID && v.SurahNumber == surahNumber && v.VerseNumber == verseNumber {
			if verseType == nil || v.Type == *verseType {
				delete(m.items, id)
			}
		}
	}
	return nil
}

func (m *mockSavedVerseRepo) UpdateNote(ctx context.Context, userID, id, note string) (entity.SavedVerse, error) {
	v, ok := m.items[id]
	if !ok || v.UserID != userID {
		return entity.SavedVerse{}, apperror.ErrInternal
	}
	v.Note = &note
	v.UpdatedAt = time.Now()
	m.items[id] = v
	return v, nil
}

func (m *mockSavedVerseRepo) ListStatusBySurah(ctx context.Context, userID string, surahNumber int) ([]int, []int, error) {
	var favs, bms []int
	for _, v := range m.items {
		if v.UserID == userID && v.SurahNumber == surahNumber {
			if v.Type == entity.SavedVerseTypeFavorite {
				favs = append(favs, v.VerseNumber)
			} else if v.Type == entity.SavedVerseTypeBookmark {
				bms = append(bms, v.VerseNumber)
			}
		}
	}
	return favs, bms, nil
}

type mockRedisStore struct {
	data map[string]string
}

func newMockRedis() *mockRedisStore {
	return &mockRedisStore{data: make(map[string]string)}
}

func (r *mockRedisStore) Ping(ctx context.Context) error { return nil }
func (r *mockRedisStore) Get(ctx context.Context, key string) (string, bool, error) {
	v, ok := r.data[key]
	return v, ok, nil
}
func (r *mockRedisStore) Set(ctx context.Context, key string, val any, exp time.Duration) error {
	if s, ok := val.(string); ok {
		r.data[key] = s
	}
	return nil
}
func (r *mockRedisStore) Exists(ctx context.Context, key string) (bool, error) {
	_, ok := r.data[key]
	return ok, nil
}
func (r *mockRedisStore) Incr(ctx context.Context, key string, exp time.Duration) (int64, error) {
	return 1, nil
}
func (r *mockRedisStore) Del(ctx context.Context, keys ...string) error {
	for _, k := range keys {
		delete(r.data, k)
	}
	return nil
}
func (r *mockRedisStore) DelPattern(ctx context.Context, pattern string) error {
	return nil
}

func TestSavedVerse_ToggleFavorite(t *testing.T) {
	repo := newMockRepo()
	redis := newMockRedis()
	svc := usecase.New(repo, redis)
	ctx := context.Background()
	userID := "user-1"

	// 1. Add favorite
	res1, err := svc.ToggleFavorite(ctx, usecase.ToggleFavoriteInput{
		UserID:      userID,
		SurahNumber: 2,
		VerseNumber: 255,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res1.IsFavorite || res1.ID == nil {
		t.Errorf("expected isFavorite=true, got %v", res1.IsFavorite)
	}

	// 2. Toggle off (delete)
	res2, err := svc.ToggleFavorite(ctx, usecase.ToggleFavoriteInput{
		UserID:      userID,
		SurahNumber: 2,
		VerseNumber: 255,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res2.IsFavorite || res2.ID != nil {
		t.Errorf("expected isFavorite=false, got %v", res2.IsFavorite)
	}
}

func TestSavedVerse_BookmarkUpsertAndUpdate(t *testing.T) {
	repo := newMockRepo()
	redis := newMockRedis()
	svc := usecase.New(repo, redis)
	ctx := context.Background()
	userID := "user-1"

	// 1. Create Bookmark
	bm, err := svc.CreateOrUpsertBookmark(ctx, usecase.CreateBookmarkInput{
		UserID:      userID,
		SurahNumber: 2,
		VerseNumber: 286,
		Note:        "Pengingat sabar",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if bm.SurahName != "Al-Baqarah" || bm.PageNumber != 49 || bm.JuzNumber != 3 {
		t.Errorf("metadata auto-enrichment mismatch: %+v", bm)
	}

	// 2. Update Note
	updated, err := svc.UpdateBookmarkNote(ctx, usecase.UpdateBookmarkNoteInput{
		UserID: userID,
		ID:     bm.ID,
		Note:   "Catatan baru",
	})
	if err != nil {
		t.Fatalf("unexpected update error: %v", err)
	}
	if *updated.Note != "Catatan baru" {
		t.Errorf("expected updated note, got %v", *updated.Note)
	}

	// The write path returns the full entity (verse text joined in the same
	// statement), so the update must not drop the verse metadata.
	if updated.VerseKey == "" || updated.SurahName != "Al-Baqarah" {
		t.Errorf("expected updated entity to keep verse metadata, got %+v", updated)
	}
}

func TestSavedVerse_DeleteByVerse(t *testing.T) {
	repo := newMockRepo()
	redis := newMockRedis()
	svc := usecase.New(repo, redis)
	ctx := context.Background()
	userID := "user-1"

	_, _ = svc.CreateOrUpsertBookmark(ctx, usecase.CreateBookmarkInput{
		UserID:      userID,
		SurahNumber: 2,
		VerseNumber: 286,
		Note:        "Pengingat sabar",
	})

	bmType := entity.SavedVerseTypeBookmark
	err := svc.DeleteByVerse(ctx, usecase.DeleteByVerseInput{
		UserID:      userID,
		SurahNumber: 2,
		VerseNumber: 286,
		Type:        &bmType,
	})
	if err != nil {
		t.Fatalf("unexpected delete error: %v", err)
	}

	status, _ := svc.GetStatusBySurah(ctx, userID, 2)
	if len(status.Bookmarked) != 0 {
		t.Errorf("expected 0 bookmarked after delete by verse, got %v", status.Bookmarked)
	}
}

func TestSavedVerse_OutOfBoundsValidation(t *testing.T) {
	repo := newMockRepo()
	svc := usecase.New(repo, nil)
	ctx := context.Background()

	// Surah 1 has only 7 verses
	_, err := svc.ToggleFavorite(ctx, usecase.ToggleFavoriteInput{
		UserID:      "user-1",
		SurahNumber: 1,
		VerseNumber: 8,
	})
	if err != usecase.ErrOutOfBoundsVerse {
		t.Errorf("expected ErrOutOfBoundsVerse, got %v", err)
	}
}

func TestSavedVerse_NoteValidation(t *testing.T) {
	repo := newMockRepo()
	svc := usecase.New(repo, nil)
	ctx := context.Background()

	// Note empty
	_, err := svc.CreateOrUpsertBookmark(ctx, usecase.CreateBookmarkInput{
		UserID:      "user-1",
		SurahNumber: 1,
		VerseNumber: 1,
		Note:        "   ",
	})
	if err == nil {
		t.Errorf("expected error for empty note, got nil")
	}

	// Note > 2000 chars
	longNote := strings.Repeat("a", 2001)
	_, err = svc.CreateOrUpsertBookmark(ctx, usecase.CreateBookmarkInput{
		UserID:      "user-1",
		SurahNumber: 1,
		VerseNumber: 1,
		Note:        longNote,
	})
	if err == nil {
		t.Errorf("expected error for note > 2000 chars, got nil")
	}
}

func TestSavedVerse_ListAndPagination(t *testing.T) {
	repo := newMockRepo()
	svc := usecase.New(repo, nil)
	ctx := context.Background()
	userID := "user-1"

	_, _ = svc.ToggleFavorite(ctx, usecase.ToggleFavoriteInput{UserID: userID, SurahNumber: 1, VerseNumber: 1})
	_, _ = svc.CreateOrUpsertBookmark(ctx, usecase.CreateBookmarkInput{UserID: userID, SurahNumber: 1, VerseNumber: 2, Note: "test"})

	out, err := svc.List(ctx, usecase.ListSavedVersesInput{
		UserID: userID,
		Page:   1,
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Pagination.TotalItems != 2 {
		t.Errorf("expected totalItems=2, got %d", out.Pagination.TotalItems)
	}
}

func TestSavedVerse_StatusAndCache(t *testing.T) {
	repo := newMockRepo()
	redis := newMockRedis()
	svc := usecase.New(repo, redis)
	ctx := context.Background()
	userID := "user-1"

	_, _ = svc.ToggleFavorite(ctx, usecase.ToggleFavoriteInput{UserID: userID, SurahNumber: 2, VerseNumber: 255})
	_, _ = svc.CreateOrUpsertBookmark(ctx, usecase.CreateBookmarkInput{UserID: userID, SurahNumber: 2, VerseNumber: 286, Note: "test"})

	status, err := svc.GetStatusBySurah(ctx, userID, 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(status.Favorites) != 1 || status.Favorites[0] != 255 {
		t.Errorf("expected favorite 255, got %v", status.Favorites)
	}
	if len(status.Bookmarked) != 1 || status.Bookmarked[0] != 286 {
		t.Errorf("expected bookmarked 286, got %v", status.Bookmarked)
	}

	// Verify cached
	cachedStatus, err := svc.GetStatusBySurah(ctx, userID, 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cachedStatus.Favorites) != 1 {
		t.Errorf("expected cached status, got %v", cachedStatus)
	}

	// Mutate -> invalidates cache
	_, _ = svc.ToggleFavorite(ctx, usecase.ToggleFavoriteInput{UserID: userID, SurahNumber: 2, VerseNumber: 255})
	afterToggle, _ := svc.GetStatusBySurah(ctx, userID, 2)
	if len(afterToggle.Favorites) != 0 {
		t.Errorf("expected 0 favorites after toggle off, got %v", afterToggle.Favorites)
	}
}
