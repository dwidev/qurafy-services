package usecase

import (
	"context"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/apperror"
	quranpkg "qurafy-services/pkg/quran"
	"qurafy-services/pkg/timeutil"
)

// RegenerateRelay membangun ulang papan giliran untuk BESOK ke depan atas
// permintaan host, memakai komposisi anggota AKTIF terkini (§6.6b).
//
// Kenapa ada: rekalkulasi komposisi (recalculatePortions, BR-GROUP-10) hanya
// terpicu otomatis saat anggota BERTAMBAH (join/accept). Ketika anggota
// berkurang — keluar, atau tak lagi tersedia — papan masa depan tetap memakai
// jumlah porsi/hari saat itu, sehingga menyisakan porsi "terbuka menggantung"
// dan jumlah porsi harian tak lagi sesuai anggota aktif. Endpoint ini memberi
// host pemicu manual satu tombol: ia akan menyapu semua porsi BELUM TUNTAS
// besok+ (termasuk yang sudah terbuka untuk relay karena ditinggal pemegang
// lama) dan membaginya ulang rata ke anggota aktif sekarang, round-robin,
// sehingga papan kembali "N porsi/hari untuk N anggota aktif".
//
// Batas yang mengikat (konsisten BR-GROUP-10 §3.A.4):
//   - Porsi HARI INI dan LAMPAU tidak disentuh. Porsi terbuka di rentang itu
//     diselesaikan lewat fitur "Ambil" (take relay) yang sudah ada; host tidak
//     boleh menyerobot giliran yang sedang berjalan hari ini.
//   - Porsi 'done' tidak pernah disentuh (kontribusi historis, BR-CORE-2/3).
//   - Bila ada porsi BESOK+ yang sedang dibaca ('running'), seluruh permintaan
//     DITOLAK dengan RELAY_REGENERATE_BLOCKED: membangun ulang grid akan
//     merampas bacaan berjalan.
//   - Grup harus sudah berjalan (isStarted) dan pemanggil harus host.
//
// Operasi tulisnya atomik lewat ReplaceFutureSlots (DELETE porsi 'scheduled'
// masa depan + INSERT grid baru dalam satu transaksi), sehingga papan tak
// pernah memperlihatkan pembagian separuh jalan.
func (s *Service) RegenerateRelay(ctx context.Context, groupID, userID string) (grouventity.GroupDetail, error) {
	record, err := s.hostGroup(ctx, groupID, userID)
	if err != nil {
		return grouventity.GroupDetail{}, err
	}

	if !record.IsStarted {
		return grouventity.GroupDetail{}, apperror.ErrGroupNotStarted
	}

	loc := loadTimezone(record.HostTimezone)

	// Sinkronkan tenggat dulu: porsi yang lewat hari gilirannya menjadi 'missed'
	// dan terbuka. Ini memastikan porsi yang menggantung hari ini/lampau sudah
	// berstatus benar sebelum kita membaca papan (meski tak kita sentuh).
	s.settleRelayDeadlines(ctx, record, loc)

	existing, err := s.relaySlots.ListByGroup(ctx, groupID)
	if err != nil {
		return grouventity.GroupDetail{}, err
	}

	ordered, err := s.orderedMemberIDs(ctx, groupID)
	if err != nil {
		return grouventity.GroupDetail{}, err
	}
	if len(ordered) == 0 {
		return grouventity.GroupDetail{}, apperror.ErrGroupEmpty
	}

	today := s.todayIn(loc)

	// Guard: porsi BESOK+ yang sedang dibaca ('running') tidak boleh dirampas.
	if blocked := futureRunningSlots(existing, today); len(blocked) > 0 {
		return grouventity.GroupDetail{}, apperror.WithData(apperror.ErrRelayRegenerateBlocked, map[string]any{
			"blockedSlots": blockedSlotsPayload(blocked),
		})
	}

	// Himpunan porsi terbuka SEBELUM rebuild, agar hanya porsi yang BARU terbuka
	// yang diumumkan (§10.2). Regenerate umumnya MENUTUP porsi terbuka (memberi
	// pemegang baru), jadi biasanya tak ada yang baru terbuka — tetapi bila ada,
	// anggota tetap harus tahu. openBefore diturunkan dari `existing` (sudah
	// dimuat), tanpa query tambahan.
	openBefore := openSetOf(existing)

	if err := s.regenerateFutureGrid(ctx, record, existing, ordered, today, loc); err != nil {
		return grouventity.GroupDetail{}, err
	}

	if newly := newlyOpenSlotIDs(openBefore, s.openSlotIDs(ctx, groupID)); len(newly) > 0 {
		s.notifyRelayOpened(ctx, record, newly)
	}

	_ = s.groups.TouchActivity(ctx, groupID)

	// Kembalikan Detail terbaru supaya klien langsung menyegarkan papan, mySlots,
	// dan badge openRelayCount tanpa panggilan tambahan (§6.3).
	return s.Detail(ctx, groupID, userID)
}

// regenerateFutureGrid membangun ulang grid porsi untuk BESOK ke depan dari
// komposisi anggota aktif terkini. Ayat yang belum tuntas dihitung mulai dari
// ayat pertama porsi belum-'done' paling awal yang jatuh SETELAH hari ini —
// sama dengan titik mulai recalculatePortions — lalu dibagi rata ke slot masa
// depan (greedy) dan dipasangkan ke anggota aktif round-robin.
//
// Grid masa depan dibangun dengan buildRelayPortions penuh dari
// startDate..targetDate (memakai anggota & jumlah hari terkini) lalu diambil
// hanya slot setelah hari ini, sehingga jumlah porsi per hari mengikuti
// komposisi TERKINI (mis. 5 anggota → 3 anggota = 3 porsi/hari) — bukan angka
// yang membeku saat grup dimulai.
//
// Bila seluruh mushaf sudah terbagi habis sebelum hari ini (tak ada ayat
// tersisa), grid masa depan yang kosong tetap dihapus agar tidak menyisakan
// porsi menggantung; bila tidak ada yang perlu diubah, ini no-op.
func (s *Service) regenerateFutureGrid(
	ctx context.Context,
	record repository.GroupRecord,
	existing []repository.RelaySlotRecord,
	ordered []string,
	today time.Time,
	loc *time.Location,
) error {
	// Titik mulai ayat: ayat pertama porsi belum-'done' paling awal yang jatuh
	// setelah hari ini. Bila tak ada porsi seperti itu, tak ada ayat tersisa
	// untuk dibagi ulang.
	startGlobal, hasRemaining, err := firstUntouchedVerseAfter(existing, today)
	if err != nil {
		return err
	}

	// Struktur grid penuh dari komposisi terkini; ambil hanya slot masa depan.
	portions := buildRelayPortions(ordered, record.StartDate, record.TargetDate, loc)
	future := futureGridSlots(portions, today)

	if !hasRemaining {
		// Semua ayat sudah tuntas/lampau: hanya bersihkan grid masa depan yang
		// menggantung tanpa pemegang berguna.
		if len(future) == 0 {
			return nil
		}
		return s.relaySlots.ReplaceFutureSlots(ctx, record.ID, today, nil)
	}

	newSlots := assignFutureVerses(future, startGlobal, ordered)

	return s.relaySlots.ReplaceFutureSlots(ctx, record.ID, today, newSlots)
}

// firstUntouchedVerseAfter mengembalikan indeks ayat global pertama yang belum
// tersentuh, yaitu awal porsi belum-'done' paling awal yang terjadwal SETELAH
// today. Porsi hari ini ke bawah diabaikan seluruhnya (dilindungi, §3.A.4).
//
// Mengembalikan hasRemaining=false bila tak ada porsi belum-'done' setelah hari
// ini — artinya tak ada ayat yang perlu dibagi ulang.
func firstUntouchedVerseAfter(existing []repository.RelaySlotRecord, today time.Time) (int, bool, error) {
	recs := append([]repository.RelaySlotRecord(nil), existing...)
	sortByTime(recs)

	for _, rec := range recs {
		if !dateOnlyIn(rec.ScheduledDate, today.Location()).After(today) {
			// Hari ini atau sebelumnya: lindungi pemiliknya, jangan disentuh.
			continue
		}
		if rec.Status == grouventity.RelaySlotDone {
			// Sudah dibaca lebih awal; jangan dialokasikan ulang.
			continue
		}

		idx, err := quranpkg.GlobalVerseIndex(rec.StartSurah, rec.StartAyah)
		if err != nil {
			return 0, false, err
		}

		return idx, true, nil
	}

	return 0, false, nil
}

// futureRunningSlots menyaring porsi BESOK+ yang berstatus 'running' — bacaan
// yang sedang berjalan dan tak boleh dirampas oleh regenerate.
func futureRunningSlots(existing []repository.RelaySlotRecord, today time.Time) []repository.RelaySlotRecord {
	out := make([]repository.RelaySlotRecord, 0)
	for _, rec := range existing {
		if rec.Status != grouventity.RelaySlotRunning {
			continue
		}
		if !dateOnlyIn(rec.ScheduledDate, today.Location()).After(today) {
			continue
		}
		out = append(out, rec)
	}
	return out
}

// blockedSlotView adalah bentuk wire satu porsi yang menghalangi regenerate,
// dipakai di Data error RELAY_REGENERATE_BLOCKED.
type blockedSlotView struct {
	ID        string `json:"id"`
	Date      string `json:"date"`
	DayNumber int    `json:"dayNumber"`
}

// blockedSlotsPayload memetakan porsi penghalang ke bentuk wire.
func blockedSlotsPayload(recs []repository.RelaySlotRecord) []blockedSlotView {
	out := make([]blockedSlotView, 0, len(recs))
	for _, rec := range recs {
		out = append(out, blockedSlotView{
			ID:        rec.ID,
			Date:      timeutil.DateOnly(rec.ScheduledDate).Format("2006-01-02"),
			DayNumber: rec.DayNumber,
		})
	}
	return out
}
