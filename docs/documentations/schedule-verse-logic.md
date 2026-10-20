<!--
Qurafy - Penjelasan Logika GlobalVerseIndex dan VersesBySchedule
-->

# Studi Kasus: Logika Pengambilan Ayat pada Schedule Khatam

Dokumen ini menjelaskan alur kerja fungsi `VersesBySchedule` dan konsep `GlobalVerseIndex` dengan studi kasus nyata.

---

## 1. Studi Kasus Target Schedule

Data target dari schedule hari ini:

```json
{
  "startPosition": {
    "page": 1,
    "surah": 1,
    "verse": 1,
    "juz": 1,
    "surahNameId": "Al-Fatihah",
    "surahNameArabic": "الفاتحة"
  },
  "endPosition": {
    "page": 8,
    "surah": 2,
    "verse": 56,
    "juz": 1,
    "surahNameId": "Al-Baqarah",
    "surahNameArabic": "البقرة"
  }
}
```

---

## 2. Apa itu `GlobalVerseIndex` pada Kasus Ini?

Al-Qur'an memiliki **6.236 ayat** bernomor urut berkesinambungan (1 s/d 6.236):

1. **Surah 1 (Al-Fatihah)**: Total 7 ayat
   - Ayat 1 $\rightarrow$ Global Index **1**
   - Ayat 7 $\rightarrow$ Global Index **7**

2. **Surah 2 (Al-Baqarah)**: Total 286 ayat (dimulai setelah ayat ke-7)
   - Ayat 1 $\rightarrow$ Global Index **8** ($7 + 1$)
   - Ayat 2 $\rightarrow$ Global Index **9** ($7 + 2$)
   - ...
   - Ayat 56 $\rightarrow$ Global Index **63** ($7 + 56$)
   - Ayat 57 $\rightarrow$ Global Index **64** ($7 + 57$) — *Next Verse*

### Hasil Konversi Boundary:
- `startIdx` = `GlobalVerseIndex(1, 1)` = **1**
- `endIdx` = `GlobalVerseIndex(2, 56)` = **63**
- `nextVerseIdx` = **64** (Surah 2 Ayat 57)
- **Target Bacaan**: Ayat dengan Global Index **1 sampai 63** (Total: **63 ayat**) + 1 ayat preview (`nextVerse`).

---

## 3. Alur Kerja `VersesBySchedule` (Optimized via VersesByRange)

Arsitektur saat ini menggunakan **Direct Range Query** ke upstream Quran.com API (`/verses/by_range?from=1:1&to=2:57`) yang langsung di-cache di Redis per rentang ayat (`quran:range:1:1:2:57`, TTL 6 jam).

```
[Schedule: 1:1 s/d 2:56]
         │
         ▼
[1. Hitung Range + Next Verse: 1:1 s/d 2:57]
         │
         ▼
[2. Cek Cache Redis: "quran:range:1:1:2:57"]
         ├── HIT  ──> Instant JSON (~1-5ms)
         └── MISS ──> Call Upstream /verses/by_range?from=1:1&to=2:57
                         │
                         ▼
                      [Cache ke Redis (TTL 6 jam) + Maxmemory LRU Policy]
                         │
         ┌───────────────┘
         ▼
[3. Parsing Memori di Go (<1ms)]
         ├── Pisahkan ayat 1..63  ──> schedule.verses (63 ayat)
         └── Ambil ayat ke-64     ──> schedule.nextVerse (Al-Baqarah:57)
         │
         ▼
[4. Return JSON Response]
```

---

### Keuntungan Arsitektur Range + Shared Cache

1. **Zero Overfetching**: Tidak lagi mendownload 286 ayat utuh Surah 2 jika yang dibutuhkan hanya ayat 1–56.
2. **Single Network Roundtrip**: 1 call upstream langsung mencakup seluruh ayat schedule + `nextVerse`.
3. **Shared Antar User**: Semua user dengan target durasi khatam yang menghasilkan boundary sama akan mendapatkan **100% Cache HIT** dari Redis.
4. **Memory-Safe**: Redis dikonfigurasi dengan `--maxmemory 256mb` dan eviction policy `allkeys-lru` serta TTL 6 jam, sehingga cache otomatis terbersihkan tanpa risiko Out-Of-Memory.

---

## 4. Hasil Output JSON

API `GET /api/v1/quran/schedules/:id/verses` mengembalikan:

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "scheduleId": "s1234567-1234-5678-90ab-cdef12345678",
    "startPosition": {
      "page": 1,
      "surah": 1,
      "verse": 1,
      "juz": 1,
      "surahNameId": "Al-Fatihah",
      "surahNameArabic": "الفاتحة"
    },
    "endPosition": {
      "page": 8,
      "surah": 2,
      "verse": 56,
      "juz": 1,
      "surahNameId": "Al-Baqarah",
      "surahNameArabic": "البقرة"
    },
    "nextVerse": {
      "page": 8,
      "surah": 2,
      "verse": 57,
      "juz": 1,
      "surahName": "Al-Baqarah",
      "textUthmani": "وَظَلَّلْنَا عَلَيْكُمُ ٱلْغَمَامَ...",
      "data": {
        "id": 64,
        "verse_number": 57,
        "verse_key": "2:57",
        "text_uthmani": "وَظَلَّلْنَا عَلَيْكُمُ ٱلْغَمَامَ...",
        "page_number": 8,
        "juz_number": 1
      }
    },
    "totalVerses": 63,
    "verses": [
      /* Berisi 63 objek ayat lengkap: Al-Fatihah 1..7 dan Al-Baqarah 1..56 */
    ]
  }
}
```
