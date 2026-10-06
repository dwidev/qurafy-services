package usecase

import (
	"context"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	quranpkg "qurafy-services/pkg/quran"
)

// recalculatePortions membagi ulang porsi yang belum selesai ketika komposisi
// berubah (BR-GROUP-10, §3.A.4, §10 butir 10):
//
//   - porsi yang sudah selesai (status done) TIDAK disentuh sama sekali;
//   - ayat yang belum tersentuh (dari ayat pertama porsi belum-selesai paling
//     awal sampai ayat terakhir mushaf) dibagi ulang rata ke porsi yang tersisa;
//   - anggota terkini mengisi porsi tersisa round-robin, urutan tetap;
//   - anggota baru dengan sendirinya mendapat bagian di hari-hari akhir karena
//     porsi tersisa adalah yang terakhir secara waktu.
func (s *Service) recalculatePortions(ctx context.Context, record repository.GroupRecord) error {
	existing, err := s.relaySlots.ListByGroup(ctx, record.ID)
	if err != nil {
		return err
	}
	if len(existing) == 0 {
		return nil
	}

	ordered, err := s.orderedMemberIDs(ctx, record.ID)
	if err != nil {
		return err
	}
	if len(ordered) == 0 {
		return nil
	}

	// Urutkan porsi menurut waktu (hari → jam); ini urutan papan, bukan urutan
	// ayat, tetapi keduanya sinkron karena porsi dibagi berurutan.
	recs := append([]repository.RelaySlotRecord(nil), existing...)
	sortByTime(recs)

	// Titik mulai: ayat pertama milik porsi belum-selesai paling awal. Bila
	// semua selesai, tidak ada yang perlu dibagi ulang.
	startGlobal := 0
	firstOpen := -1
	for i, rec := range recs {
		if rec.Status == grouventity.RelaySlotDone {
			continue
		}
		firstOpen = i
		startGlobal, err = quranpkg.GlobalVerseIndex(rec.StartSurah, rec.StartAyah)
		if err != nil {
			return err
		}
		break
	}
	if firstOpen < 0 {
		return nil
	}

	remaining := recs[firstOpen:]
	updates := allocateRemaining(remaining, startGlobal, ordered)
	if len(updates) == 0 {
		return nil
	}

	return s.relaySlots.ReassignRemaining(ctx, record.ID, updates)
}

// allocateRemaining membagi ayat dari startGlobal..6236 ke porsi tersisa secara
// round-robin, mengembalikan update siap simpan. Murni: tidak menyentuh storage,
// sehingga dapat diuji langsung (BR-GROUP-10).
func allocateRemaining(remaining []repository.RelaySlotRecord, startGlobal int, memberIDs []string) []repository.RelaySlotUpdate {
	if len(remaining) == 0 || len(memberIDs) == 0 {
		return nil
	}

	total := quranpkg.TotalVerses
	pos := startGlobal
	updates := make([]repository.RelaySlotUpdate, 0, len(remaining))

	for i, rec := range remaining {
		slotsLeft := len(remaining) - i
		verses := (total - pos + 1) / slotsLeft
		if verses < 1 {
			verses = 1
		}
		if pos+verses-1 > total {
			verses = total - pos + 1
		}

		endIdx := pos + verses - 1
		startSurah, startAyah, sErr := quranpkg.VerseFromGlobalIndex(pos)
		if sErr != nil {
			break
		}
		endSurah, endAyah, eErr := quranpkg.VerseFromGlobalIndex(endIdx)
		if eErr != nil {
			break
		}

		// Round-robin atas anggota terkini; penempatan berdasarkan urutan porsi
		// tersisa, jadi anggota baru (paling akhir dalam `ordered`) mengisi porsi
		// belakangan — yaitu hari-hari akhir.
		assignee := memberIDs[i%len(memberIDs)]

		updates = append(updates, repository.RelaySlotUpdate{
			ID:           rec.ID,
			AssigneeID:   &assignee,
			StartSurah:   startSurah,
			StartAyah:    startAyah,
			EndSurah:     endSurah,
			EndAyah:      endAyah,
			OpenForRelay: false,
			Status:       grouventity.RelaySlotScheduled,
			UpdatedAt:    time.Now().UTC(),
		})

		pos = endIdx + 1
		if pos > total {
			break
		}
	}

	return updates
}
