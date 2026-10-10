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
//   - porsi HARI INI dan sebelumnya juga TIDAK disentuh, supaya anggota yang
//     sedang membaca hari ini tidak kehilangan giliran atau ayatnya saat ada
//     anggota baru bergabung;
//   - ayat yang belum tersentuh, dihitung mulai dari ayat pertama porsi
//     belum-selesai BESOK (hari setelah hari ini, TZ host), dibagi ulang rata
//     ke porsi yang tersisa;
//   - anggota terkini mengisi porsi tersisa round-robin, urutan tetap;
//   - anggota baru dengan sendirinya mendapat bagian di hari-hari akhir karena
//     porsi tersisa adalah yang paling akhir secara waktu.
//
// Bila tidak ada porsi tersisa setelah hari ini (semua porsi hari ini ke bawah),
// tidak ada yang dibagi ulang.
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

	// Batas: porsi dengan tanggal SEBELUM ATAU SAMA DENGAN hari ini tidak
	// disentuh. Rekalkulasi hanya menyentuh porsi besok dan seterusnya.
	today := s.todayIn(loadTimezone(record.HostTimezone))

	// Titik mulai: ayat pertama milik porsi belum-selesai paling awal yang
	// jatuh SETELAH hari ini. Porsi hari ini ke bawah dilewati seluruhnya.
	startGlobal := 0
	firstOpen := -1
	for i, rec := range recs {
		if !rec.ScheduledDate.After(today) {
			// Hari ini atau sebelumnya: lindungi pemiliknya, jangan disentuh.
			continue
		}
		if rec.Status == grouventity.RelaySlotDone {
			// Sudah dibaca lebih awal; jangan dialokasikan ulang.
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

	// Porsi tersisa = semua porsi setelah hari ini yang belum selesai. Porsi
	// done di antaranya tetap di posisinya (tak ada dalam daftar ini), sehingga
	// ayat yang dibagi ulang hanya yang benar-benar belum tersentuh.
	remaining := make([]repository.RelaySlotRecord, 0, len(recs)-firstOpen)
	for _, rec := range recs[firstOpen:] {
		if !rec.ScheduledDate.After(today) || rec.Status == grouventity.RelaySlotDone {
			continue
		}
		remaining = append(remaining, rec)
	}

	updates := allocateRemaining(remaining, startGlobal, ordered, s.clock())
	if len(updates) == 0 {
		return nil
	}

	return s.relaySlots.ReassignRemaining(ctx, record.ID, updates)
}

// allocateRemaining membagi ayat dari startGlobal..6236 ke porsi tersisa secara
// round-robin, mengembalikan update siap simpan. Murni: tidak menyentuh storage
// maupun jam, sehingga dapat diuji langsung dan hasilnya deterministik
// (BR-GROUP-10). Waktu UpdatedAt datang dari pemanggil sebagai updatedAt.
func allocateRemaining(remaining []repository.RelaySlotRecord, startGlobal int, memberIDs []string, updatedAt time.Time) []repository.RelaySlotUpdate {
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
			UpdatedAt:    updatedAt,
		})

		pos = endIdx + 1
		if pos > total {
			break
		}
	}

	return updates
}
