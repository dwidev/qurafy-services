# Analisa Arsitektur Project `/tadabbur` & Strategi Migrasi Database Quran

Dokumen ini berisi analisa menyeluruh terhadap arsitektur data, audio, dan teks Al-Qur'an pada project **`tadabbur`** serta strategi migrasi (*seeder* dan skema database) untuk diterapkan pada backend **`qurafy-services`** (PostgreSQL & Go).

---

## 1. Executive Summary

Project `/tadabbur` dirancang dengan prinsip **offline-first & zero runtime API dependency** untuk data teks Al-Qur'an dan terjemahan:
1. **Tidak melakukan HTTP call ke Quran API saat user membaca Al-Qur'an.**
2. Semua metadata surah, ayat, kata-per-kata (*word-by-word*), terjemahan (ID & EN), serta tafsir di-download **ahead-of-time (AOT)** via script (`fetch-quran-data.ts`) dan dibundel menjadi file JSON statis.
3. Audio surah menggunakan streaming CDN gapless, sedangkan data sinkronisasi kata (*karaoke / segment timestamps*) diambil dari endpoint QDC Quran.com.
4. Audio per kata (*word-by-word*) menggunakan pola CDN deterministik tanpa query ke database.

Pendekatan ini memberikan latensi baca **sub-milidetik (< 1ms)** dan menghilangkan ketergantungan pada reliabilitas external Quran API.

---

## 2. Bedah Arsitektur Project `/tadabbur`

### 2.1 Sumber Data (*Upstream Data Sources*)

| Komponen | Sumber (*Provider*) | Detail & Format |
| :--- | :--- | :--- |
| **Teks Arab & Font** | `api.qurancdn.com/api/qdc` | Font `qpc_uthmani_hafs` (King Fahd Complex encoding). Menghindari inkonsistensi rendering harakat/tanda waqaf pada font standar. |
| **Word-by-Word** | `api.qurancdn.com/api/qdc` | Teks per kata (`qpc_uthmani_hafs`) + terjemahan kata ID/EN. |
| **Terjemahan Ayat** | `api.quran.com/api/v4` | - ID: *Indonesian Islamic Affairs Ministry (Kemenag RI)* (ID 33)<br>- EN: *Saheeh International* (ID 20) |
| **Tafsir ID** | `equran.id/api/v2` & `spa5k/tafsir_api` | - Kemenag RI (via equran.id)<br>- Al-Mukhtasar & Tafsir As-Sa'di (via QUL mirror) |
| **Tafsir EN** | `api.quran.com/api/v4` | Ibn Kathir (Abridged) (ID 169) |
| **Audio Stream (Full Surah)** | `api.qurancdn.com/api/qdc` | MP3 audio stream per surah per qari. |
| **Audio Segments (Timings)** | `api.qurancdn.com/api/qdc` | `timestamp_from`, `timestamp_to`, dan tuple segments `[word_position, from_ms, to_ms]`. |
| **Audio Word-by-Word** | `audio.qurancdn.com/wbw/` | File audio MP3 statis per kata: `{surah:03d}_{verse:03d}_{word:03d}.mp3`. |

---

### 2.2 Struktur Data Statis (`tadabbur`)

#### A. Surah Metadata (`chapters.json`)
```typescript
interface Chapter {
  number: number;          // 1 - 114
  nameArabic: string;      // "الفاتحة"
  nameSimple: string;      // "Al-Fatihah"
  nameEn: string;          // "The Opener"
  nameId: string;          // "Pembuka"
  revelationPlace: string; // "makkah" | "madinah"
  revelationOrder: number;
  bismillahPre: boolean;
  versesCount: number;
  pages: [number, number]; // [startPage, endPage]
}
```

#### B. Verses & Word-by-Word (`{surah}.json`)
```typescript
interface Word {
  a: string;  // Teks Arab kata (QPC Uthmani Hafs)
  en: string; // Terjemahan kata Inggris
  id: string; // Terjemahan kata Indonesia
}

interface Verse {
  n: number;       // Nomor ayat dalam surah
  key: string;     // Format "surah:verse" (contoh: "1:1")
  arabic: string;  // Teks ayat lengkap tanpa nomor ayat di akhir
  page: number;    // Halaman mushaf Madinah (1 - 604)
  juz: number;     // Juz (1 - 30)
  en: string;      // Terjemahan ayat Inggris
  id: string;      // Terjemahan ayat Indonesia
  words: Word[];   // Array kata berurutan (1-based index)
}
```

#### C. Audio Timings & Segment Structure
```typescript
interface VerseTiming {
  key: string;                          // "1:1"
  from: number;                         // Timestamp mulai (ms)
  to: number;                           // Timestamp selesai (ms)
  segments: [number, number, number][]; // [wordPosition, startMs, endMs]
}

interface SurahTimings {
  audioUrl: string;       // CDN URL MP3 1 surah penuh
  verses: VerseTiming[];  // Timings per ayat
}
```

---

### 2.3 Mekanisme Audio Player (`player.svelte.ts` & `timings.ts`)

1. **Gapless Playback 1 Surah Penuh:** Player memuat satu file audio per surah (`audioUrl`), bukan fetch per ayat satu per satu. Ini mencegah jeda antar ayat (*gapless recitation*).
2. **Audio Karaoke / Word Sync:** Player membaca array `segments: [[1, 0, 350], [2, 350, 900], ...]`. Saat audio berjalan (`timeupdate`), player mencocokkan `currentTime` dengan segment aktif untuk menyorot kata yang sedang dibaca.
3. **Audio Word-by-Word:** Saat user mengklik salah satu kata untuk mendengarkan lafaz kata tersebut, player memanggil endpoint statis CDN:
   ```
   https://audio.qurancdn.com/wbw/{pad3(surah)}_{pad3(verse)}_{pad3(word)}.mp3
   Contoh: https://audio.qurancdn.com/wbw/001_001_001.mp3
   ```
4. **Daftar Qari Terverifikasi (Word-Level Timings):**
   - Mishari Rashid al-Afasy (ID 7)
   - Mahmoud Khalil Al-Husary - Murattal (ID 6)
   - Mahmoud Khalil Al-Husary - Muallim (ID 12)
   - AbdulBaset AbdulSamad (ID 2)
   - Mohamed Siddiq al-Minshawi (ID 9)
   - Abu Bakr al-Shatri (ID 4)
   - Abdur-Rahman as-Sudais (ID 3)

---

## 3. Komparasi: Qurafy Saat Ini vs Pola Tadabbur

| Aspek | Qurafy Saat Ini | Rekomendasi (Pola Tadabbur di PostgreSQL) |
| :--- | :--- | :--- |
| **Arsitektur Data** | Runtime Proxy ke Quran.com API v4 + Cache Redis | Data statis disimpan di PostgreSQL + Cache Redis |
| **Latensi Ayat (Cold)** | 300 ms – 1.800 ms (tergantung koneksi upstream) | 1 ms – 5 ms (PostgreSQL indexed query) |
| **Latensi Ayat (Hot/Cached)** | 2 ms – 10 ms | < 1 ms |
| **Reliabilitas** | Rentan down jika Quran.com lambat / rate limit | 100% uptime independen dari pihak ketiga |
| **Word-by-word Data** | Parsing payload besar dari Quran.com saat request | Tersimpan di kolom `JSONB` atau tabel terelasi |
| **Audio Segments** | Request real-time ke upstream | Simpan metadata/segments qari di PostgreSQL |
| **Ukuran Data di DB** | 0 MB | ~25 MB (sangat kecil & efisien di Postgres) |

---

## 4. Rancangan Skema Database PostgreSQL untuk `qurafy-services`

### 4.1 Tabel `surahs`
```sql
CREATE TABLE surahs (
    id SMALLINT PRIMARY KEY, -- 1 s/d 114
    name_arabic VARCHAR(50) NOT NULL,
    name_simple VARCHAR(50) NOT NULL,
    name_en VARCHAR(100) NOT NULL,
    name_id VARCHAR(100) NOT NULL,
    revelation_place VARCHAR(10) NOT NULL, -- 'makkah' | 'madinah'
    revelation_order SMALLINT NOT NULL,
    bismillah_pre BOOLEAN NOT NULL DEFAULT TRUE,
    verses_count SMALLINT NOT NULL,
    start_page SMALLINT NOT NULL,
    end_page SMALLINT NOT NULL
);
```

### 4.2 Tabel `verses`
```sql
CREATE TABLE verses (
    id SMALLINT PRIMARY KEY, -- Global ordinal (1 s/d 6236)
    surah_id SMALLINT NOT NULL REFERENCES surahs(id) ON DELETE CASCADE,
    verse_number SMALLINT NOT NULL,
    verse_key VARCHAR(10) NOT NULL UNIQUE, -- '1:1', '114:6'
    juz_number SMALLINT NOT NULL,
    page_number SMALLINT NOT NULL,
    text_uthmani TEXT NOT NULL, -- Teks QPC Uthmani Hafs
    translation_id TEXT NOT NULL, -- Kemenag RI
    translation_en TEXT NOT NULL, -- Saheeh International
    words JSONB NOT NULL DEFAULT '[]'::jsonb, -- Array [{a, en, id}]
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_verses_surah_id_verse_num ON verses (surah_id, verse_number);
CREATE INDEX idx_verses_page_number ON verses (page_number);
CREATE INDEX idx_verses_juz_number ON verses (juz_number);
```

### 4.3 Tabel `reciters` & `surah_audio_timings`
```sql
CREATE TABLE reciters (
    id SMALLINT PRIMARY KEY, -- ID dari QDC (misal 7 untuk Alafasy)
    name VARCHAR(100) NOT NULL,
    style VARCHAR(50) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE surah_audio_timings (
    id SERIAL PRIMARY KEY,
    reciter_id SMALLINT NOT NULL REFERENCES reciters(id) ON DELETE CASCADE,
    surah_id SMALLINT NOT NULL REFERENCES surahs(id) ON DELETE CASCADE,
    audio_url TEXT NOT NULL,
    duration_ms INTEGER NOT NULL DEFAULT 0,
    verse_timings JSONB NOT NULL, -- Array [{key, from, to, segments: [[word, from, to]]}]
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_reciter_surah UNIQUE (reciter_id, surah_id)
);

CREATE INDEX idx_audio_reciter_surah ON surah_audio_timings (reciter_id, surah_id);
```

---

## 5. Rencana Eksekusi & Migrasi

1. **Step 1: Migrasi Skema (`migrations/`)**
   - Buat migrasi SQL `00000X_create_quran_master_tables.up.sql` dan `.down.sql`.
2. **Step 2: Script Seeder (`cmd/seed_quran/`)**
   - Buat CLI tool/seeder Go untuk membaca dataset (bisa dari static data tadabbur atau langsung fetch dari QDC & Kemenag sekali jalan).
   - Insert batch ke PostgreSQL (`surahs`, `verses`, `reciters`, `surah_audio_timings`).
3. **Step 3: Update `sqlc` Queries & Repository**
   - Tambahkan queries di `db/queries/quran.sql` (`GetSurahs`, `GetVersesBySurah`, `GetVersesByJuz`, `GetVersesByRange`, `GetAudioTimings`).
   - Run `sqlc generate`.
4. **Step 4: Refactor Usecase `internal/quran`**
   - Ganti external HTTP call dengan repository database + Redis cache.
   - Response payload tetap kompatibel 100% dengan `docs/core/api-contract.md`.

---

