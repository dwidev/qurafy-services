package usecase

import (
	"sort"
	"time"

	quranpkg "qurafy-services/pkg/quran"
)

// relayPortion adalah satu porsi hasil pembagian algoritma estafet, belum
// dipetakan ke baris DB. Merepresentasikan satu rentang ayat yang dipegang
// seorang anggota pada satu hari & satu slot jam.
type relayPortion struct {
	AssigneeID    string // "" = belum ada pemegang
	DayNumber     int
	ScheduledDate time.Time
	SlotStart     *time.Time
	SlotEnd       *time.Time
	StartSurah    int
	StartAyah     int
	EndSurah      int
	EndAyah       int
}

// DayRange adalah rentang satu hari giliran: hari ke-N dari startDate.
type relayDay struct {
	DayNumber     int
	ScheduledDate time.Time
}

// TotalVerses adalah jumlah ayat mushaf yang dibagi dalam mode estafet.
const TotalVerses = quranpkg.TotalVerses

// SlotWindow adalah jendela jam giliran harian: 05:00–23:00 TZ host (18 jam),
// dibagi rata ke jumlah porsi hari itu (docs/features/khatam-group.md §10 butir 2).
const (
	slotWindowStartHour = 5
	slotWindowEndHour   = 23
)

// buildRelayPortions membagi ayat startGlobal..TotalVerses secara rata ke
// seluruh anggota, diurutkan hari → slot jam → porsi, sesuai
// docs/features/khatam-group.md §3.A.
//
// Aturan mengikat:
//   - Pembagian rata: setiap ayat startGlobal..6236 dibagi ke anggota secara
//     bergiliran per hari, sehingga tidak ada ayat terpotong dan seluruh rentang
//     tercakup tepat (BR-GROUP-10).
//   - Anggota baru bergabung: porsi selesai tetap, porsi belum tersentuh dihitung
//     ulang (BR-GROUP-10). Lihat RecalculateRemainingPortions.
//   - Urutan anggota tetap (berdasarkan joined_at).
//
// Mengembalikan porsi untuk seluruh anggota; bila anggota kosong, hasil kosong.
func buildRelayPortions(memberIDs []string, startGlobal int, startDate, targetDate time.Time, timezone *time.Location) []relayPortion {
	totalDays := daysBetween(startDate, targetDate)
	if totalDays < 1 || len(memberIDs) == 0 {
		return nil
	}

	if startGlobal < 1 {
		startGlobal = 1
	}
	if startGlobal > TotalVerses {
		return nil
	}

	days := buildRelayDays(startDate, totalDays)
	portionsPerDay := portionsPerDay(len(memberIDs), totalDays)

	// pos = indeks ayat global berikutnya yang belum dibagi (mulai startGlobal).
	pos := startGlobal
	allocator := newVerseAllocator()
	out := make([]relayPortion, 0, totalDays*portionsPerDay)

	for _, day := range days {
		slots := daySlots(day.ScheduledDate, portionsPerDay, timezone, totalDays)

		for slotIdx := 0; slotIdx < portionsPerDay; slotIdx++ {
			// Anggota bergiliran per (hari, slot): pembagian round-robin agar
			// setiap anggota mendapat porsi merata di sepanjang hari.
			assignee := memberIDs[(day.DayNumber-1+slotIdx)%len(memberIDs)]

			// Jumlah ayat porsi ini: sisa dibagi rata ke sisa slot agar seluruh
			// 6236 ayat tercakup tepat tanpa memotong ayat.
			slotsLeft := (totalDays-day.DayNumber)*portionsPerDay + (portionsPerDay - slotIdx)
			versesThisPortion := (TotalVerses - pos + 1) / slotsLeft
			if versesThisPortion < 1 {
				versesThisPortion = 1
			}
			if pos+versesThisPortion-1 > TotalVerses {
				versesThisPortion = TotalVerses - pos + 1
			}

			startIdx := pos
			endIdx := pos + versesThisPortion - 1
			pos = endIdx + 1

			startSurah, startAyah := allocator.at(startIdx)
			endSurah, endAyah := allocator.at(endIdx)

			p := relayPortion{
				AssigneeID:    assignee,
				DayNumber:     day.DayNumber,
				ScheduledDate: day.ScheduledDate,
				StartSurah:    startSurah,
				StartAyah:     startAyah,
				EndSurah:      endSurah,
				EndAyah:       endAyah,
			}

			if slotIdx < len(slots) {
				p.SlotStart = slots[slotIdx].start
				p.SlotEnd = slots[slotIdx].end
			}

			out = append(out, p)

			if pos > TotalVerses {
				return out
			}
		}
	}

	return out
}

// portionsPerDay menentukan berapa porsi per hari dari komposisi anggota dan
// jumlah hari. Aturan: idealnya satu porsi per anggota per hari, tetapi supaya
// jumlah slot tidak meledak saat hari sangat sedikit, dibatasi `totalDays*2`.
// Jadi:
//
//   - `memberCount <= totalDays*2` → `memberCount` porsi/hari; setiap anggota
//     kebagian porsi MASING-MASING tiap hari.
//   - `memberCount > totalDays*2`  → `totalDays*2` porsi/hari; sebagian anggota
//     tidak kebagian hari itu dan berotasi antar hari.
//
// Minimal 1 porsi/hari.
func portionsPerDay(memberCount, totalDays int) int {
	if totalDays <= 0 {
		return 1
	}
	// Jumlah porsi per hari dibatasi agar tiap anggota membaca bagian wajar.
	// Satu porsi per hari per anggota, kecuali hari sangat sedikit.
	perDay := memberCount
	if perDay > totalDays*2 {
		perDay = totalDays * 2
	}
	if perDay < 1 {
		perDay = 1
	}
	return perDay
}

// daySlot adalah satu slot jam pada satu hari.
type daySlot struct {
	start *time.Time
	end   *time.Time
}

// daySlots membagi jendela 05:00–23:00 menjadi N slot sama panjang pada tanggal
// tertentu (TZ host). Label ini murni untuk tampilan; tenggat tetap akhir hari.
func daySlots(date time.Time, n int, timezone *time.Location, totalDays int) []daySlot {
	if n < 1 {
		return nil
	}

	loc := timezone
	if loc == nil {
		loc = time.UTC
	}

	// Bila porsi per hari jauh melebihi hari, jangan bagi jendela jam: biarkan
	// semua porsi bertumpuk di satu jendela penuh agar label tidak absurd.
	windowStart := time.Date(date.Year(), date.Month(), date.Day(), slotWindowStartHour, 0, 0, 0, loc)
	windowEnd := time.Date(date.Year(), date.Month(), date.Day(), slotWindowEndHour, 0, 0, 0, loc)

	totalMinutes := int(windowEnd.Sub(windowStart).Minutes())
	if totalMinutes <= 0 || n <= 0 {
		return nil
	}

	slotMinutes := totalMinutes / n
	if slotMinutes < 1 {
		slotMinutes = 1
	}

	slots := make([]daySlot, 0, n)

	for i := 0; i < n; i++ {
		start := windowStart.Add(time.Duration(i*slotMinutes) * time.Minute)
		end := start.Add(time.Duration(slotMinutes) * time.Minute)
		if i == n-1 {
			end = windowEnd
		}
		startCopy := start
		endCopy := end
		slots = append(slots, daySlot{start: &startCopy, end: &endCopy})
	}

	return slots
}

// buildRelayDays membangun daftar hari giliran dari startDate sepanjang totalDays.
func buildRelayDays(startDate time.Time, totalDays int) []relayDay {
	days := make([]relayDay, 0, totalDays)
	for i := 0; i < totalDays; i++ {
		days = append(days, relayDay{
			DayNumber:     i + 1,
			ScheduledDate: startDate.AddDate(0, 0, i),
		})
	}
	return days
}

// daysBetween menghitung jumlah hari inklusif dari start ke target (minimal 1).
func daysBetween(start, target time.Time) int {
	start = dateOnly(start)
	target = dateOnly(target)
	days := int(target.Sub(start).Hours()/24) + 1
	if days < 1 {
		return 1
	}
	return days
}

// dateOnly membuang komponen jam, menit, detik.
func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// verseAllocator memetakan indeks ayat global (1..6236) ke (surah, ayah) dengan
// cache surah agar pembagian ribuan porsi tetap murah.
type verseAllocator struct {
	surah, ayah int
	index       int
}

// at mengembalikan (surah, ayah) untuk indeks global tertentu. Alokator berjalan
// maju saja; pemanggil harus memanggilnya dengan indeks menaik. Untuk melompat,
// gunakan resolveVerse.
func (a *verseAllocator) at(target int) (int, int) {
	if target < a.index {
		return resolveVerse(target)
	}
	for a.index < target {
		a.index++
		if a.index > TotalVerses {
			a.index = TotalVerses
		}
		s, ay, err := quranpkg.VerseFromGlobalIndex(a.index)
		if err != nil {
			break
		}
		a.surah, a.ayah = s, ay
	}
	return a.surah, a.ayah
}

// newVerseAllocator membuat alokator yang siap dari indeks 0.
func newVerseAllocator() *verseAllocator {
	return &verseAllocator{}
}

// resolveVerse memetakan indeks global ke (surah, ayah) secara langsung.
func resolveVerse(index int) (int, int) {
	if index < 1 {
		index = 1
	}
	if index > TotalVerses {
		index = TotalVerses
	}
	surah, ayah, err := quranpkg.VerseFromGlobalIndex(index)
	if err != nil {
		return 1, 1
	}
	return surah, ayah
}

// sortMemberIDs mengurutkan ID anggota berdasarkan joined_at (paling awal dulu),
// untuk menjaga urutan rotasi tetap. Input: pasangan (id, joinedAt).
func sortMemberIDs(pairs []memberJoin) []string {
	sorted := make([]memberJoin, len(pairs))
	copy(sorted, pairs)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].JoinedAt.Before(sorted[j].JoinedAt)
	})

	ids := make([]string, len(sorted))
	for i, p := range sorted {
		ids[i] = p.ID
	}
	return ids
}

// memberJoin adalah pasangan id anggota & waktu bergabung.
type memberJoin struct {
	ID       string
	JoinedAt time.Time
}
