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
    "surahName": "Al-Fatihah"
  },
  "endPosition": {
    "page": 8,
    "surah": 2,
    "verse": 56,
    "juz": 1,
    "surahName": "Al-Baqarah"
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
   - ...
   - Ayat 286 $\rightarrow$ Global Index **293** ($7 + 286$)

### Hasil Konversi Boundary:
- `startIdx` = `GlobalVerseIndex(1, 1)` = **1**
- `endIdx` = `GlobalVerseIndex(2, 56)` = **63**
- **Target Bacaan**: Ayat dengan Global Index **1 sampai 63** (Total: **63 ayat**).

---

## 3. Alur Kerja `VersesBySchedule` (Step-by-Step)

```
[Schedule: 1:1 s/d 2:56]
         │
         ▼
[1. Konversi Global Index: 1 s/d 63]
         │
         ▼
[2. Identifikasi Surah: Surah 1 & Surah 2]
         │
         ├── Goroutine 1: VersesByChapter(1) ──> [7 ayat Al-Fatihah]
         └── Goroutine 2: VersesByChapter(2) ──> [286 ayat Al-Baqarah]
                                                         │
         ┌───────────────────────────────────────────────┘
         ▼
[3. Total Mentah Terkumpul: 293 ayat]
         │
         ▼
[4. Filter Presisi filterVersesByGlobalRange(min: 1, max: 63)]
         ├── Al-Fatihah 1..7   (Index 1..7)   ──> Diambil  (7 ayat)
         ├── Al-Baqarah 1..56  (Index 8..63)  ──> Diambil  (56 ayat)
         └── Al-Baqarah 57..286(Index 64..293)──> Dibuang  (230 ayat)
         │
         ▼
[5. Return JSON: Tepat 63 ayat]
```

---

### Detail Tiap Langkah:

### Langkah 1: Menentukan Surah yang Perlu Diambil
Schedule mulai di **Surah 1** dan selesai di **Surah 2**.
Backend membuat 2 worker paralel:
1. Fetch **Surah 1** via `VersesByChapter(1)` (Cache Redis: `quran:chapter:1`).
2. Fetch **Surah 2** via `VersesByChapter(2)` (Cache Redis: `quran:chapter:2`).

### Langkah 2: Mengambil Data Utuh per Surah (Auto-Pagination & Cache)
- **Surah 1**: API mengembalikan seluruh 7 ayat Al-Fatihah.
- **Surah 2**: API mengembalikan seluruh 286 ayat Al-Baqarah (di-fetch paralel semua halamannya dan di-cache utuh di Redis).

Total data yang diterima backend sebelum disaring = **293 ayat**.

### Langkah 3: Penyaringan Presisi (`filterVersesByGlobalRange`)
Backend memeriksa setiap ayat yang diterima terhadap rentang `[1, 63]`:

| Surah | Ayat | Global Index | Kondisi (`>= 1 && <= 63`) | Status |
| :--- | :--- | :--- | :--- | :--- |
| **Al-Fatihah (1)** | 1 | 1 | $1 \ge 1 \text{ dan } 1 \le 63$ (True) | **Diambil** |
| **Al-Fatihah (1)** | ... | ... | True | **Diambil** |
| **Al-Fatihah (1)** | 7 | 7 | $7 \ge 1 \text{ dan } 7 \le 63$ (True) | **Diambil** |
| **Al-Baqarah (2)** | 1 | 8 | $8 \ge 1 \text{ dan } 8 \le 63$ (True) | **Diambil** |
| **Al-Baqarah (2)** | ... | ... | True | **Diambil** |
| **Al-Baqarah (2)** | **56** | **63** | $63 \ge 1 \text{ dan } 63 \le 63$ (True) | **Diambil (Batas Akhir)** |
| **Al-Baqarah (2)** | 57 | 64 | $64 \le 63$ (False) | **Dibuang** |
| **Al-Baqarah (2)** | ... | ... | False | **Dibuang** |
| **Al-Baqarah (2)** | 286 | 293 | $293 \le 63$ (False) | **Dibuang** |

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
      "surahName": "Al-Fatihah"
    },
    "endPosition": {
      "page": 8,
      "surah": 2,
      "verse": 56,
      "juz": 1,
      "surahName": "Al-Baqarah"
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
