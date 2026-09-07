<!--
Qurafy Backend - Dokumentasi Arsitektur Metadata Quran
-->

# Arsitektur & Logika `pkg/quran/metadata.go`

Dokumen ini menjelaskan struktur data, proses inisialisasi, dan fungsi-fungsi inti di dalam `pkg/quran/metadata.go`.

---

## 1. Tujuan & Tanggung Jawab

Package `pkg/quran` menyediakan metadata statis independen (tanpa dependensi eksternal/jaringan) untuk:
1. Menghitung pembagian jadwal khatam yang presisi ayat (**No Overlap, Zero Drift**).
2. Mengonversi bolak-balik antara `(Surah, Verse)` dan `GlobalVerseIndex (1..6236)`.
3. Menentukan `Juz` dan `Page` secara instan lewat *Binary Search Lookup*.

---

## 2. Struktur Data Utama

### A. Metadata Statis
- **`surahs [114]Surah`**: Daftar 114 surah beserta nama Arab, nama Latin, halaman mulai/selesai, dan total ayat.
- **`juzStart [30]juzBoundary`**: Titik mulai `(Surah, Verse)` untuk setiap Juz 1 s/d 30 (Standar Mushaf Madani).
- **`pageStart [604]juzBoundary`** (`pkg/quran/page_data.go`): Titik mulai `(Surah, Verse)` untuk setiap Halaman 1 s/d 604.

### B. Lookup Table (Pre-computed)
Di-generate sekali saat aplikasi start (`init()`) untuk pencarian instan $O(\log N)$:
1. **`surahCumulativeAyah [115]int`**:
   - Jumlah kumulatif ayat dari Surah 1 hingga Surah $i$.
   - `surahCumulativeAyah[0] = 0`, `surahCumulativeAyah[1] = 7`, ..., `surahCumulativeAyah[114] = 6236`.
2. **`juzStartGlobalIndex [31]int`**:
   - Global Verse Index di mana Juz 1..30 dimulai.
3. **`pageStartGlobalIndex [605]int`**:
   - Global Verse Index di mana Halaman 1..604 dimulai.

---

## 3. Inisialisasi Tunggal (`init()`)

Semua validasi integritas dan pre-computation digabungkan dalam satu `init()`:

```go
func init() {
    // 1. Hitung kumulatif ayat dan validasi total == 6236 ayat
    sum := 0
    for i := 1; i <= 114; i++ {
        sum += surahs[i-1].Verses
        surahCumulativeAyah[i] = sum
    }
    if sum != TotalVerses {
        panic("quran metadata drift")
    }

    // 2. Pre-compute Global Index awal untuk setiap Juz (1..30)
    for juz := 1; juz <= 30; juz++ {
        b := juzStart[juz-1]
        idx, _ := GlobalVerseIndex(b.Surah, b.Ayah)
        juzStartGlobalIndex[juz] = idx
    }

    // 3. Pre-compute Global Index awal untuk setiap Halaman (1..604)
    for page := 1; page <= TotalPages; page++ {
        b := pageStart[page-1]
        idx, _ := GlobalVerseIndex(b.Surah, b.Ayah)
        pageStartGlobalIndex[page] = idx
    }
}
```

---

## 4. Fungsi Publik & Kompleksitas Algoritma

| Fungsi | Kompleksitas | Kegunaan |
| :--- | :--- | :--- |
| `GlobalVerseIndex(surah, ayah)` | $O(1)$ | Mengubah `(Surah, Verse)` $\rightarrow$ Index `1..6236`. |
| `VerseFromGlobalIndex(index)` | $O(\log 114)$ | Mengubah Index `1..6236` $\rightarrow$ `(Surah, Verse)` via binary search. |
| `VersesBetween(s1, a1, s2, a2)` | $O(1)$ | Menghitung selisih jumlah ayat inklusif. |
| `JuzForGlobalIndex(index)` | $O(\log 30)$ | Menemukan nomor Juz (1–30) dari suatu Global Index. |
| `JuzStart(juz)` | $O(1)$ | Mengambil `(Surah, Verse)` awal dari Juz tertentu. |
| `PageForGlobalIndex(index)` | $O(\log 604)$ | Menemukan nomor Halaman (1–604) dari suatu Global Index. |
| `ApproxVerseForPage(page)` | $O(1)$ | Mengambil `(Surah, Verse)` awal dari Halaman tertentu. |
| `SurahByNumber(number)` | $O(1)$ | Mengambil metadata nama dan total ayat surah. |

---

## 5. Hubungan dengan Schedule Generation Engine

1. **Plan Generator (`internal/khatam/usecase/khatam.go`)**:
   - Membagi `TotalVerses` secara rata per hari menggunakan `GlobalVerseIndex`.
   - Memanggil `VerseFromGlobalIndex` untuk mendapatkan boundary `(Surah, Verse)` harian.
2. **Position Enricher (`EnrichPosition`)**:
   - Mengisi otomatis nilai `Juz`, `Page`, dan `SurahName` secara presisi 100% sebelum dikirim ke client.
