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
	openRunning := false
	for i, rec := range recs {
		if !rec.ScheduledDate.After(today) {
			// Hari ini atau sebelumnya: lindungi pemiliknya, jangan disentuh.
			continue
		}
		if rec.Status == grouventity.RelaySlotDone {
			// Sudah dibaca lebih awal; jangan dialokasikan ulang.
			continue
		}
		if rec.Status == grouventity.RelaySlotRunning {
			// Ada yang SEDANG membaca porsi ini. Mengganti grid akan merampas
			// bacaan berjalan, jadi rebuild dibatalkan demi keamanan.
			openRunning = true
		}
		if firstOpen < 0 {
			firstOpen = i
			startGlobal, err = quranpkg.GlobalVerseIndex(rec.StartSurah, rec.StartAyah)
			if err != nil {
				return err
			}
		}
	}
	if firstOpen < 0 {
		return nil
	}

	// Ada porsi masa depan yang SEDANG dibaca (running): membagi ulang akan
	// menimpa ayat & status bacaan yang sedang berjalan. Demi keamanan, seluruh
	// rekalkulasi dibatalkan — grid dibiarkan apa adanya. Ini kasus langka (porsi
	// dibaca lebih awal dari jadwalnya) dan jauh lebih baik tak mengubah apa pun
	// daripada merampas bacaan seseorang.
	if openRunning {
		return nil
	}

	// Porsi tersisa = semua porsi setelah hari ini yang belum selesai. Porsi done
	// di antaranya tetap di posisinya, sehingga ayat yang dibagi ulang hanya yang
	// benar-benar belum tersentuh.
	remaining := make([]repository.RelaySlotRecord, 0, len(recs)-firstOpen)
	for _, rec := range recs[firstOpen:] {
		if !rec.ScheduledDate.After(today) || rec.Status == grouventity.RelaySlotDone {
			continue
		}
		remaining = append(remaining, rec)
	}

	// Fase 1 — bangun ulang grid bila jumlah porsi/hari tak lagi sesuai
	// komposisi anggota (mis. 3 → 5 anggota). Hanya boleh saat seluruh porsi
	// masa depan masih 'scheduled' — sudah dipastikan lewat penjagaan openRunning
	// di atas.
	if rebuilt, err := s.rebuildFutureGrid(ctx, record, remaining, startGlobal, ordered, today); err != nil {
		return err
	} else if rebuilt {
		return nil
	}

	// Fase 2 (fallback) — hanya reassign porsi yang sudah ada. Dipakai bila
	// grid sudah benar, atau rebuild tak aman/ tak mungkin.
	updates := allocateRemaining(remaining, startGlobal, ordered, s.clock())
	if len(updates) == 0 {
		return nil
	}

	return s.relaySlots.ReassignRemaining(ctx, record.ID, updates)
}

// rebuildFutureGrid membangun ulang grid porsi untuk BESOK dan seterusnya bila
// grid yang ada tak lagi sesuai komposisi anggota terkini (mis. anggota 3 → 5
// tapi porsi harian tetap 3). Mengembalikan rebuilt=false bila rebuild tidak
// perlu atau tidak mungkin, sehingga pemanggil jatuh ke reassign biasa.
//
// STRUKTUR grid (tanggal, jam, jumlah slot/hari) dibangun seperti saat grup
// dimulai — buildRelayPortions dari record.StartDate..TargetDate memakai anggota
// terkini — lalu diambil hanya slot yang jatuh SETELAH today. Namun AYAT-nya
// TIDAK diambil dari grid itu: karena jumlah slot/hari berubah, batas ayat per
// hari ikut bergeser, sehingga ayat hari ini yang sudah tersimpan di DB tak lagi
// sejajar dengan grid baru. Karena itu ayat dibagi ulang mulai startGlobal —
// ayat pertama yang benar-benar belum tersentuh — memakai alokasi greedy yang
// sama dengan allocateRemaining. Ini menjamin tidak ada ayat dobel/hilang.
//
// Porsi 'done' tidak pernah ikut dihapus (dijaga ReplaceFutureSlots), jadi ayat
// yang sudah dibaca tetap milik pembacanya.
func (s *Service) rebuildFutureGrid(
	ctx context.Context,
	record repository.GroupRecord,
	remaining []repository.RelaySlotRecord,
	startGlobal int,
	ordered []string,
	today time.Time,
) (bool, error) {
	if len(remaining) == 0 || len(ordered) == 0 || startGlobal < 1 {
		return false, nil
	}

	loc := loadTimezone(record.HostTimezone)

	// Struktur grid penuh, persis seperti Start: dari startDate grup.
	portions := buildRelayPortions(ordered, record.StartDate, record.TargetDate, loc)
	if len(portions) == 0 {
		return false, nil
	}

	// Ambil slot masa depan (setelah today). Jumlahnya inilah yang menentukan
	// apakah grid perlu dibangun ulang.
	future := futureGridSlots(portions, today)
	if len(future) == 0 {
		return false, nil
	}

	// Bila jumlah slot masa depan sudah sesuai komposisi, grid sudah benar.
	// Perbandingan cukup pada jumlah slot per hari pertama masa depan: bila sama,
	// struktur grid identik (dibangun algoritma deterministik yang sama).
	if len(future) == len(remaining) {
		return false, nil
	}

	// Bagi ulang ayat belum-tersentuh ke slot masa depan, greedy & round-robin
	// anggota terkini. Ayat mulai dari startGlobal, bukan dari grid penuh, agar
	// tidak menabrak ayat hari ini/lampau yang sudah tersimpan.
	newSlots := assignFutureVerses(future, startGlobal, ordered)
	if len(newSlots) == 0 {
		return false, nil
	}

	if err := s.relaySlots.ReplaceFutureSlots(ctx, record.ID, today, newSlots); err != nil {
		return false, err
	}

	return true, nil
}

// futureGridSlots memetakan porsi algoritma yang jatuh SETELAH today ke record
// siap simpan, mempertahankan nomor hari & jam aslinya. Ayatnya belum final —
// assignFutureVerses yang mengisinya.
func futureGridSlots(portions []relayPortion, today time.Time) []repository.RelaySlotRecord {
	out := make([]repository.RelaySlotRecord, 0, len(portions))
	for _, p := range portions {
		if !dateOnlyIn(p.ScheduledDate, today.Location()).After(today) {
			continue
		}
		out = append(out, toSlotRecord(p))
	}
	return out
}

// assignFutureVerses membagi ayat startGlobal..TotalVerses ke slot masa depan
// secara greedy (sisa dibagi rata ke sisa slot) dan round-robin anggota terkini.
// Menimpa ayat & pemegang tiap slot; struktur (tanggal/jam) tetap.
func assignFutureVerses(future []repository.RelaySlotRecord, startGlobal int, ordered []string) []repository.RelaySlotRecord {
	if len(future) == 0 || len(ordered) == 0 {
		return nil
	}

	total := quranpkg.TotalVerses
	pos := startGlobal
	out := make([]repository.RelaySlotRecord, 0, len(future))

	for i, rec := range future {
		slotsLeft := len(future) - i
		verses := (total - pos + 1) / slotsLeft
		if verses < 1 {
			verses = 1
		}
		if pos+verses-1 > total {
			verses = total - pos + 1
		}
		if verses < 1 {
			// Seluruh ayat sudah terbagi; sisa slot tak perlu dibuat.
			return out
		}

		endIdx := pos + verses - 1
		startSurah, startAyah, sErr := quranpkg.VerseFromGlobalIndex(pos)
		if sErr != nil {
			return out
		}
		endSurah, endAyah, eErr := quranpkg.VerseFromGlobalIndex(endIdx)
		if eErr != nil {
			return out
		}

		assignee := ordered[i%len(ordered)]
		rec.StartSurah, rec.StartAyah = startSurah, startAyah
		rec.EndSurah, rec.EndAyah = endSurah, endAyah
		rec.AssigneeID = &assignee
		rec.Status = grouventity.RelaySlotScheduled
		rec.OpenForRelay = false
		out = append(out, rec)

		pos = endIdx + 1
		if pos > total {
			return out
		}
	}

	return out
}

// dateOnlyIn memotong komponen jam pada zona waktu tertentu.
func dateOnlyIn(t time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	t = t.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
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
