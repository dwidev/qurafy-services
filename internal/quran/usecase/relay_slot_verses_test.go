package usecase_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"qurafy-services/internal/quran/entity"
	"qurafy-services/internal/quran/usecase"
	"qurafy-services/pkg/apperror"
)

type mockRelaySlotReader struct {
	findSlotForMemberFn func(ctx context.Context, groupID, slotID, userID string) (usecase.RelaySlotInfo, bool, error)
}

func (m *mockRelaySlotReader) FindSlotForMember(ctx context.Context, groupID, slotID, userID string) (usecase.RelaySlotInfo, bool, error) {
	if m.findSlotForMemberFn != nil {
		return m.findSlotForMemberFn(ctx, groupID, slotID, userID)
	}
	return usecase.RelaySlotInfo{}, false, nil
}

// versesFor penuh untuk surah 1 (7 ayat) + surah 2 (57 ayat), sama seperti
// fixture jalur personal, supaya rentang lintas surah bisa diuji.
func threeSurahVerses() ([]entity.Verse, error) {
	var items []entity.Verse
	for i := 1; i <= 7; i++ {
		items = append(items, entity.Verse{
			ID:          i,
			SurahID:     1,
			VerseNumber: i,
			VerseKey:    fmt.Sprintf("1:%d", i),
			TextUthmani: fmt.Sprintf("آية 1:%d", i),
		})
	}
	for i := 1; i <= 57; i++ {
		items = append(items, entity.Verse{
			ID:          7 + i,
			SurahID:     2,
			VerseNumber: i,
			VerseKey:    fmt.Sprintf("2:%d", i),
			TextUthmani: fmt.Sprintf("آية 2:%d", i),
		})
	}
	return items, nil
}

func TestVersesByRelaySlot_SuccessMarksGroupIdentity(t *testing.T) {
	reader := &mockRelaySlotReader{
		findSlotForMemberFn: func(ctx context.Context, groupID, slotID, userID string) (usecase.RelaySlotInfo, bool, error) {
			if groupID != "grp-1" || slotID != "slot-3" || userID != "user-1" {
				t.Errorf("unexpected lookup args: %s/%s/%s", groupID, slotID, userID)
			}
			return usecase.RelaySlotInfo{
				ID:         "slot-3",
				GroupID:    "grp-1",
				StartSurah: 1,
				StartAyah:  1,
				EndSurah:   2,
				EndAyah:    56,
				HasRange:   true,
			}, true, nil
		},
	}

	repo := &mockQuranRepository{
		listVersesByGlobalRangeFn: func(ctx context.Context, fromID, toID int) ([]entity.Verse, error) {
			return threeSurahVerses()
		},
	}

	svc := usecase.New(repo, nil, nil).WithRelaySlotReader(reader)
	res, err := svc.VersesByRelaySlot(context.Background(), "grp-1", "slot-3", "user-1", 7)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Identitas grup terisi, sementara scheduleId kosong (omitempty).
	if res.GroupID != "grp-1" || res.SlotID != "slot-3" {
		t.Errorf("expected group/slot identity, got group='%s' slot='%s'", res.GroupID, res.SlotID)
	}
	if res.ScheduleID != "" {
		t.Errorf("expected empty scheduleId on group path, got '%s'", res.ScheduleID)
	}

	if res.TotalVerses != 63 {
		t.Errorf("expected total verses 63, got %d", res.TotalVerses)
	}

	if res.StartPosition.Surah != 1 || res.StartPosition.Verse != 1 {
		t.Errorf("unexpected start position %+v", res.StartPosition)
	}
	if res.EndPosition.Surah != 2 || res.EndPosition.Verse != 56 {
		t.Errorf("unexpected end position %+v", res.EndPosition)
	}

	if res.NextVerse == nil {
		t.Fatal("expected NextVerse to be non-nil")
	}

	var nextVerse struct {
		ChapterID   int    `json:"chapterId"`
		VerseNumber int    `json:"verseNumber"`
		SurahName   string `json:"surahName"`
	}
	if err := json.Unmarshal(*res.NextVerse, &nextVerse); err != nil {
		t.Fatalf("failed to unmarshal nextVerse: %v", err)
	}
	if nextVerse.ChapterID != 2 || nextVerse.VerseNumber != 57 {
		t.Errorf("expected NextVerse 2:57, got %d:%d", nextVerse.ChapterID, nextVerse.VerseNumber)
	}
}

// Bentuk response harus membawa field identitas personal TETAP ada di jalur
// schedule, dan hanya menambah groupId/slotId di jalur grup. Ini yang menjaga
// kontrak lama tak berubah.
func TestVersesByRelaySlot_OmitsScheduleIDInJSON(t *testing.T) {
	reader := &mockRelaySlotReader{
		findSlotForMemberFn: func(ctx context.Context, groupID, slotID, userID string) (usecase.RelaySlotInfo, bool, error) {
			return usecase.RelaySlotInfo{
				StartSurah: 112, StartAyah: 1, EndSurah: 112, EndAyah: 4, HasRange: true,
			}, true, nil
		},
	}
	repo := &mockQuranRepository{
		listVersesByGlobalRangeFn: func(ctx context.Context, fromID, toID int) ([]entity.Verse, error) {
			var items []entity.Verse
			for i := 1; i <= 5; i++ {
				items = append(items, entity.Verse{
					ID: 6225 + i, SurahID: 112, VerseNumber: i,
					VerseKey: fmt.Sprintf("112:%d", i), TextUthmani: "x",
				})
			}
			return items, nil
		},
	}

	svc := usecase.New(repo, nil, nil).WithRelaySlotReader(reader)
	res, err := svc.VersesByRelaySlot(context.Background(), "grp-1", "slot-9", "user-1", 7)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if _, present := decoded["scheduleId"]; present {
		t.Error("scheduleId must be omitted on the group path")
	}
	if decoded["groupId"] != "grp-1" || decoded["slotId"] != "slot-9" {
		t.Errorf("expected groupId/slotId in JSON, got %v/%v", decoded["groupId"], decoded["slotId"])
	}
}

func TestVersesByRelaySlot_NotMemberReadsAsNotFound(t *testing.T) {
	// Adapter mengembalikan ok=false untuk bukan-anggota, dan usecase harus
	// memetakannya ke 404 — bukan 403 — agar keberadaan grup tak bocor.
	reader := &mockRelaySlotReader{
		findSlotForMemberFn: func(ctx context.Context, groupID, slotID, userID string) (usecase.RelaySlotInfo, bool, error) {
			return usecase.RelaySlotInfo{}, false, nil
		},
	}

	svc := usecase.New(&mockQuranRepository{}, nil, nil).WithRelaySlotReader(reader)
	_, err := svc.VersesByRelaySlot(context.Background(), "grp-1", "slot-3", "u-outsider", 7)

	if err != apperror.ErrRelaySlotNotFound {
		t.Fatalf("expected ErrRelaySlotNotFound, got %v", err)
	}
	if apperror.As(err).HTTPStatus != 404 {
		t.Errorf("expected 404, got %d", apperror.As(err).HTTPStatus)
	}
}

func TestVersesByRelaySlot_NoRangeYetIsConflict(t *testing.T) {
	reader := &mockRelaySlotReader{
		findSlotForMemberFn: func(ctx context.Context, groupID, slotID, userID string) (usecase.RelaySlotInfo, bool, error) {
			// Porsi ada & boleh dibaca, tapi rentangnya belum terisi.
			return usecase.RelaySlotInfo{ID: "slot-3", GroupID: "grp-1", HasRange: false}, true, nil
		},
	}

	svc := usecase.New(&mockQuranRepository{}, nil, nil).WithRelaySlotReader(reader)
	_, err := svc.VersesByRelaySlot(context.Background(), "grp-1", "slot-3", "user-1", 7)

	if err != apperror.ErrRelaySlotRangeUnavailable {
		t.Fatalf("expected ErrRelaySlotRangeUnavailable, got %v", err)
	}
	if apperror.As(err).HTTPStatus != 409 {
		t.Errorf("expected 409, got %d", apperror.As(err).HTTPStatus)
	}
}

func TestVersesByRelaySlot_MissingIdentifiers(t *testing.T) {
	svc := usecase.New(&mockQuranRepository{}, nil, nil).WithRelaySlotReader(&mockRelaySlotReader{})

	tests := []struct {
		name    string
		groupID string
		slotID  string
	}{
		{"empty group", "", "slot-3"},
		{"empty slot", "grp-1", ""},
		{"blank group", "   ", "slot-3"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.VersesByRelaySlot(context.Background(), tt.groupID, tt.slotID, "user-1", 7)
			if err == nil {
				t.Fatal("expected an error")
			}
			if apperror.As(err).HTTPStatus != 400 {
				t.Errorf("expected 400, got %d (%v)", apperror.As(err).HTTPStatus, err)
			}
		})
	}
}

func TestVersesByRelaySlot_ProviderNotConfigured(t *testing.T) {
	// Service tanpa relay slot reader (mis. jalur personal saja) harus menjawab
	// 5xx yang jelas, bukan panic.
	svc := usecase.New(&mockQuranRepository{}, nil, nil)
	_, err := svc.VersesByRelaySlot(context.Background(), "grp-1", "slot-3", "user-1", 7)

	if err == nil {
		t.Fatal("expected an error when provider is not configured")
	}
	if apperror.As(err).HTTPStatus != 500 {
		t.Errorf("expected 500, got %d", apperror.As(err).HTTPStatus)
	}
}

// Rentang grup yang menyeberangi beberapa surah harus tetap melabeli tiap ayat
// dengan surahnya — perilaku ini diwarisi dari inti yang sama dengan jalur
// personal, jadi diuji di sini untuk mengunci kontraknya.
func TestVersesByRelaySlot_NamesEverySurahInRange(t *testing.T) {
	reader := &mockRelaySlotReader{
		findSlotForMemberFn: func(ctx context.Context, groupID, slotID, userID string) (usecase.RelaySlotInfo, bool, error) {
			return usecase.RelaySlotInfo{
				StartSurah: 1, StartAyah: 6,
				EndSurah: 2, EndAyah: 3,
				HasRange: true,
			}, true, nil
		},
	}

	repo := &mockQuranRepository{
		listVersesByGlobalRangeFn: func(ctx context.Context, fromID, toID int) ([]entity.Verse, error) {
			return threeSurahVerses()
		},
	}

	svc := usecase.New(repo, nil, nil).WithRelaySlotReader(reader)
	res, err := svc.VersesByRelaySlot(context.Background(), "grp-1", "slot-3", "user-1", 7)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 1:6, 1:7, 2:1, 2:2, 2:3 → 5 ayat.
	if res.TotalVerses != 5 {
		t.Fatalf("expected 5 verses, got %d", res.TotalVerses)
	}

	names := make(map[string]bool)
	for _, v := range res.Verses {
		var meta struct {
			VerseKey  string `json:"verseKey"`
			SurahName string `json:"surahName"`
		}
		if err := json.Unmarshal(v, &meta); err != nil {
			t.Fatalf("unmarshal verse: %v", err)
		}
		names[meta.VerseKey] = meta.SurahName != ""
	}

	for _, key := range []string{"1:6", "1:7", "2:1", "2:2", "2:3"} {
		if !names[key] {
			t.Errorf("verse %s missing surahName", key)
		}
	}
}
