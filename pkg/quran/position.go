package quran

// Position adalah posisi satu ayat di dalam Al-Qur'an.
//
// Satu tipe ini dipakai SELURUH backend — khatam personal, analytics, khatam
// bareng (grup), dan recap — agar wire shape posisi seragam di semua endpoint.
// Sebelumnya ada empat varian tak konsisten (`ReadingPosition` khatam,
// `ReadingPosition` analytics, `VersePosition` grup dengan `surahNameId`,
// `RecapPosition` dengan `surahNameAr`), yang membuat klien harus menebak
// bentuk posisi tergantung endpoint.
//
// juz/page bertipe int (wajib, bukan pointer) dengan keputusan sadar: posisi
// yang kita simpan & kirim selalu sudah diperkaya (lihat NewPosition /
// khatam.usecase.EnrichPosition), sehingga 0 hanya muncul pada posisi kosong
// yang memang tidak dipakai.
type Position struct {
	Page            int    `json:"page"`
	Surah           int    `json:"surah"`
	Verse           int    `json:"verse"`
	Juz             int    `json:"juz"`
	SurahNameID     string `json:"surahNameId"`
	SurahNameArabic string `json:"surahNameArabic"`
}

// NewPosition merakit Position dari nomor surah & ayat, melengkapi juz, page,
// dan nama surah (latin + Arab) dari metadata statis. Inilah sumber kebenaran:
// juz presisi 100%, page mengikuti mushaf Madani (lihat PageForGlobalIndex).
//
// Untuk surah/ayat di luar rentang yang valid, metadata dikembalikan apa adanya
// (juz/page/nama kosong) — pemanggil tetap menerima Position tanpa panic.
func NewPosition(surah, verse int) Position {
	pos := Position{Surah: surah, Verse: verse}.WithSurahNames()

	idx, err := GlobalVerseIndex(surah, verse)
	if err != nil {
		return pos
	}

	pos.Juz = JuzForGlobalIndex(idx)
	pos.Page = PageForGlobalIndex(idx)
	return pos
}

// WithSurahNames melengkapi SurahNameID (transliterasi latin, mis. "Al-Baqarah")
// dan SurahNameArabic (mis. "البقرة") dari nomor surah. Nomor di luar 1-114
// menghasilkan nama kosong.
func (p Position) WithSurahNames() Position {
	meta := SurahByNumber(p.Surah)
	p.SurahNameID = meta.NameEn
	p.SurahNameArabic = meta.NameAr
	return p
}
