package usecase

import (
	"testing"
	"time"

	quranpkg "qurafy-services/pkg/quran"
)

func date(y, m, d int) time.Time {
	return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
}

// TestRelayCoversAllVersesExactly membuktikan seluruh 6236 ayat tercakup tepat
// sekali, tidak ada yang terpotong (BR-GROUP-10).
func TestRelayCoversAllVersesExactly(t *testing.T) {
	cases := []struct {
		name    string
		members int
		days    int
	}{
		{"1 anggota 30 hari", 1, 30},
		{"5 anggota 30 hari", 5, 30},
		{"5 anggota 90 hari", 5, 90},
		{"2 anggota 60 hari", 2, 60},
		{"50 anggota 30 hari", 50, 30},
		{"3 anggota 7 hari", 3, 7},
		{"10 anggota 365 hari", 10, 365},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ids := make([]string, tc.members)
			for i := range ids {
				ids[i] = string(rune('a' + i))
			}

			start := date(2026, 1, 1)
			target := start.AddDate(0, 0, tc.days-1)
			portions := buildRelayPortions(ids, 1, start, target, time.UTC)

			if len(portions) == 0 {
				t.Fatal("expected portions, got none")
			}

			total := 0
			for i, p := range portions {
				startIdx, err := quranpkg.GlobalVerseIndex(p.StartSurah, p.StartAyah)
				if err != nil {
					t.Fatalf("portion %d: invalid start: %v", i, err)
				}
				endIdx, err := quranpkg.GlobalVerseIndex(p.EndSurah, p.EndAyah)
				if err != nil {
					t.Fatalf("portion %d: invalid end: %v", i, err)
				}
				if endIdx < startIdx {
					t.Fatalf("portion %d: end before start (%d < %d)", i, endIdx, startIdx)
				}
				total += endIdx - startIdx + 1
			}

			if total != quranpkg.TotalVerses {
				t.Fatalf("verses covered = %d, want %d", total, quranpkg.TotalVerses)
			}
		})
	}
}

// TestRelayStartsAtRequestedVerse membuktikan pembagian dimulai dari titik
// rentang yang dipilih host (mis. awal juz 29 = Al-Mulk 1) dan tetap berakhir
// di 114:6.
func TestRelayStartsAtRequestedVerse(t *testing.T) {
	startGlobal, err := quranpkg.GlobalVerseIndex(67, 1)
	if err != nil {
		t.Fatalf("GlobalVerseIndex: %v", err)
	}

	ids := []string{"a", "b", "c"}
	start := date(2026, 1, 1)
	target := start.AddDate(0, 0, 29)

	portions := buildRelayPortions(ids, startGlobal, start, target, time.UTC)
	if len(portions) == 0 {
		t.Fatal("expected portions, got none")
	}

	first, err := quranpkg.GlobalVerseIndex(portions[0].StartSurah, portions[0].StartAyah)
	if err != nil {
		t.Fatalf("first portion: %v", err)
	}
	if first != startGlobal {
		t.Fatalf("first verse = %d, want %d", first, startGlobal)
	}

	last := portions[len(portions)-1]
	lastIdx, err := quranpkg.GlobalVerseIndex(last.EndSurah, last.EndAyah)
	if err != nil {
		t.Fatalf("last portion: %v", err)
	}
	if lastIdx != quranpkg.TotalVerses {
		t.Fatalf("last verse = %d, want %d", lastIdx, quranpkg.TotalVerses)
	}
}

// TestRelayPortionsAreContiguous membuktikan porsi-porsi berurutan tanpa celah
// dan tanpa tumpang tindih: akhir porsi N = awal porsi N+1.
func TestRelayPortionsAreContiguous(t *testing.T) {
	ids := []string{"a", "b", "c"}
	start := date(2026, 1, 1)
	target := start.AddDate(0, 0, 29)

	portions := buildRelayPortions(ids, 1, start, target, time.UTC)

	expectedPrev := 0
	for i, p := range portions {
		startIdx, _ := quranpkg.GlobalVerseIndex(p.StartSurah, p.StartAyah)
		if startIdx != expectedPrev+1 {
			t.Fatalf("portion %d: starts at %d, want %d (gap or overlap)", i, startIdx, expectedPrev+1)
		}
		endIdx, _ := quranpkg.GlobalVerseIndex(p.EndSurah, p.EndAyah)
		expectedPrev = endIdx
	}

	if expectedPrev != quranpkg.TotalVerses {
		t.Fatalf("last portion ends at %d, want %d", expectedPrev, quranpkg.TotalVerses)
	}
}

// TestRelayAllMembersGetPortions membuktikan setiap anggota mendapat minimal satu
// porsi saat jumlah hari cukup.
func TestRelayAllMembersGetPortions(t *testing.T) {
	ids := []string{"a", "b", "c", "d", "e"}
	start := date(2026, 1, 1)
	target := start.AddDate(0, 0, 89)

	portions := buildRelayPortions(ids, 1, start, target, time.UTC)

	seen := map[string]bool{}
	for _, p := range portions {
		seen[p.AssigneeID] = true
	}

	for _, id := range ids {
		if !seen[id] {
			t.Errorf("member %q got no portion", id)
		}
	}
}

// TestRelayDayNumbersSequential membuktikan nomor hari berurutan 1..totalDays.
func TestRelayDayNumbersSequential(t *testing.T) {
	ids := []string{"a", "b"}
	start := date(2026, 3, 1)
	target := start.AddDate(0, 0, 9) // 10 hari

	portions := buildRelayPortions(ids, 1, start, target, time.UTC)

	maxDay := 0
	for _, p := range portions {
		if p.DayNumber > maxDay {
			maxDay = p.DayNumber
		}
	}

	if maxDay != 10 {
		t.Fatalf("max day number = %d, want 10", maxDay)
	}
}

// TestRelayEmptyMembersReturnsNil membuktikan grup tanpa anggota tidak membagi apa pun.
func TestRelayEmptyMembersReturnsNil(t *testing.T) {
	start := date(2026, 1, 1)
	if got := buildRelayPortions(nil, 1, start, start.AddDate(0, 0, 29), time.UTC); got != nil {
		t.Fatalf("expected nil for no members, got %d portions", len(got))
	}
}

// TestRelaySlotWindowWithinBounds membuktikan slot jam berada dalam jendela
// 05:00–23:00 TZ host.
func TestRelaySlotWindowWithinBounds(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Skip("tzdata unavailable")
	}

	ids := []string{"a", "b", "c"}
	start := date(2026, 1, 1)
	portions := buildRelayPortions(ids, 1, start, start.AddDate(0, 0, 29), loc)

	for _, p := range portions {
		if p.SlotStart == nil || p.SlotEnd == nil {
			continue
		}
		s := p.SlotStart.In(loc)
		e := p.SlotEnd.In(loc)
		if s.Hour() < slotWindowStartHour {
			t.Fatalf("slot starts before %d:00: %v", slotWindowStartHour, s)
		}
		if e.Hour() > slotWindowEndHour || (e.Hour() == slotWindowEndHour && e.Minute() > 0) {
			t.Fatalf("slot ends after %d:00: %v", slotWindowEndHour, e)
		}
	}
}

// TestDaysBetween menghitung jumlah hari inklusif dengan benar.
func TestDaysBetween(t *testing.T) {
	cases := []struct {
		start, target time.Time
		want          int
	}{
		{date(2026, 1, 1), date(2026, 1, 1), 1},
		{date(2026, 1, 1), date(2026, 1, 30), 30},
		{date(2026, 1, 1), date(2026, 2, 1), 32},
		{date(2026, 1, 30), date(2026, 1, 1), 1}, // target sebelum start → klamp 1
	}

	for _, tc := range cases {
		if got := daysBetween(tc.start, tc.target); got != tc.want {
			t.Errorf("daysBetween(%v,%v) = %d, want %d", tc.start, tc.target, got, tc.want)
		}
	}
}

// TestVerseAllocatorMatchesLookup membuktikan alokator (dengan cache) menghasilkan
// (surah, ayah) yang identik dengan lookup langsung untuk setiap indeks.
func TestVerseAllocatorMatchesLookup(t *testing.T) {
	alloc := newVerseAllocator()

	for idx := 1; idx <= quranpkg.TotalVerses; idx++ {
		gotSurah, gotAyah := alloc.at(idx)
		wantSurah, wantAyah, err := quranpkg.VerseFromGlobalIndex(idx)
		if err != nil {
			t.Fatalf("index %d: %v", idx, err)
		}
		if gotSurah != wantSurah || gotAyah != wantAyah {
			t.Fatalf("index %d: allocator gave (%d,%d), want (%d,%d)", idx, gotSurah, gotAyah, wantSurah, wantAyah)
		}
	}
}

// TestSortMemberIDsPreservesJoinOrder membuktikan rotasi mengikuti joined_at.
func TestSortMemberIDsPreservesJoinOrder(t *testing.T) {
	pairs := []memberJoin{
		{ID: "late", JoinedAt: date(2026, 5, 1)},
		{ID: "early", JoinedAt: date(2026, 1, 1)},
		{ID: "mid", JoinedAt: date(2026, 3, 1)},
	}

	got := sortMemberIDs(pairs)

	want := []string{"early", "mid", "late"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order[%d] = %q, want %q (full: %v)", i, got[i], want[i], got)
		}
	}
}
