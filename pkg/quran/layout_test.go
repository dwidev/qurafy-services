package quran_test

import (
	"testing"

	"qurafy-services/pkg/quran"
)

// TestJuzStartMatchesMushafLayout menjaga awal juz terhadap tata letak mushaf.
//
// Sumber kebenaran: mushafs:2 (QCF V1). Awal juz di mushaf cetak selalu jatuh
// di awal halaman atau awal baris, karena ornamen nomor juz dicetak di margin.
// Jadi cara memverifikasinya bukan "kata orang", tapi periksa line_number dan
// position kata pertama ayat itu di mushaf.
//
// Hanya Juz 20 yang perlu diperbaiki. Juz 4 {3,92} SUDAH BENAR dan sengaja
// diuji di sini sebagai penjaga: pernah ada usulan mengubahnya ke 3:93, dan
// usulan itu salah — 3:93 berada di tengah baris 2, sedangkan 3:92 di baris 1.
func TestJuzStartMatchesMushafLayout(t *testing.T) {
	s, a, err := quran.JuzStart(20)
	if err != nil {
		t.Fatalf("JuzStart(20): %v", err)
	}
	if s != 27 || a != 56 {
		t.Errorf("juz 20 start = %d:%d, mau 27:56 (27:56 awal baris 1 halaman 382 di mushafs:2)", s, a)
	}

	s4, a4, err := quran.JuzStart(4)
	if err != nil {
		t.Fatalf("JuzStart(4): %v", err)
	}
	if s4 != 3 || a4 != 92 {
		t.Errorf("juz 4 start = %d:%d, mau 3:92 (awal baris 1 halaman 62 di mushafs:2). "+
			"JANGAN diubah ke 3:93 — itu tengah baris", s4, a4)
	}
}

// TestJuzStartIsMonotonic memastikan tabel juz tetap terurut naik. Kesalahan
// urutan membuat JuzForGlobalIndex salah tanpa error apa pun.
func TestJuzStartIsMonotonic(t *testing.T) {
	prev := -1
	for juz := 1; juz <= 30; juz++ {
		s, a, err := quran.JuzStart(juz)
		if err != nil {
			t.Fatalf("JuzStart(%d): %v", juz, err)
		}
		idx, err := quran.GlobalVerseIndex(s, a)
		if err != nil {
			t.Fatalf("GlobalVerseIndex(%d:%d) juz %d: %v", s, a, juz, err)
		}
		if idx <= prev {
			t.Errorf("juz %d mulai di index %d, tidak lebih besar dari juz %d (index %d)", juz, idx, juz-1, prev)
		}
		prev = idx
	}
}

// TestSurahPagesStayCorrect menjaga halaman surah yang sudah benar.
//
// public.surahs dan tabel surahs di metadata.go sudah benar 114/114 dengan
// acuan mushafs:2. Test ini ada supaya tidak ada yang "memperbaiki" nilai-nilai
// ini ke mushafs:4 — kekeliruan yang pernah tertulis di versi lama plan.
func TestSurahPagesStayCorrect(t *testing.T) {
	want := map[int][2]int{
		80: {585, 585}, 84: {589, 589}, 88: {592, 592},
		90: {594, 594}, 94: {596, 596}, 96: {597, 597},
	}
	for num, pages := range want {
		s := quran.SurahByNumber(num)
		if s.StartPage != pages[0] || s.EndPage != pages[1] {
			t.Errorf("surah %d pages = [%d,%d], mau [%d,%d] (acuan mushafs:2)",
				num, s.StartPage, s.EndPage, pages[0], pages[1])
		}
	}
}

// TestPageStartMatchesMushafPages menjaga 25 halaman yang dikoreksi.
//
// Enam di antaranya tadinya menunjuk surah yang salah sama sekali: halaman 586
// dulu tercatat 80:41 padahal 81:1, dan seterusnya. Nilai di bawah diambil
// langsung dari verse_mapping mushafs:2.
func TestPageStartMatchesMushafPages(t *testing.T) {
	want := map[int][2]int{
		121: {5, 77}, 122: {5, 83}, 123: {5, 90}, 145: {6, 132},
		532: {55, 17}, 533: {55, 41}, 534: {55, 68},
		565: {68, 16}, 568: {69, 35}, 570: {70, 40}, 576: {74, 18},
		584: {79, 16},
		586: {81, 1}, 588: {83, 7}, 589: {83, 35}, 590: {85, 1},
		592: {87, 16}, 593: {89, 1}, 594: {89, 24}, 595: {91, 1},
		596: {92, 15}, 597: {95, 1}, 598: {97, 1}, 599: {98, 8},
		600: {100, 10},
	}
	for page, ga := range want {
		s, a, err := quran.ApproxVerseForPage(page)
		if err != nil {
			t.Fatalf("ApproxVerseForPage(%d): %v", page, err)
		}
		if s != ga[0] || a != ga[1] {
			t.Errorf("halaman %d mulai di %d:%d, mau %d:%d", page, s, a, ga[0], ga[1])
		}
	}
}

// TestPageStartIsMonotonic memastikan 604 halaman terurut naik dan konsisten
// dengan urutan ayat global. Satu baris yang tertukar akan membuat navigasi
// per halaman melompat tanpa error.
func TestPageStartIsMonotonic(t *testing.T) {
	prev := -1
	for page := 1; page <= quran.TotalPages; page++ {
		s, a, err := quran.ApproxVerseForPage(page)
		if err != nil {
			t.Fatalf("ApproxVerseForPage(%d): %v", page, err)
		}
		idx, err := quran.GlobalVerseIndex(s, a)
		if err != nil {
			t.Fatalf("GlobalVerseIndex(%d:%d) halaman %d: %v", s, a, page, err)
		}
		if idx <= prev {
			t.Errorf("halaman %d mulai di index %d, tidak lebih besar dari halaman %d (index %d)",
				page, idx, page-1, prev)
		}
		prev = idx
	}
}
