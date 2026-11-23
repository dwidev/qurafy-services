# Rencana Eksekusi Backend: Mushaf Page API (15 Baris Madani)

*Versi 1.2 · Fitur: Quran Reader Mushaf Fisik · Dokumentasi Teknis & Rencana Eksekusi*

---

## 0. Ringkasan Fitur

Fitur **Mushaf Page API** (`GET /api/v1/quran/pages/{page}`) menyediakan data per halaman Al-Qur'an (halaman 1–604) berformat mushaf Madinah fisik (15 baris per halaman, King Fahd Complex / KFGQPC).

API ini melayani rendering berbasis vektor dan hierarki baris (`lines`) serta kata (`words`) dengan glyph ligatur QCF V1 (`codeV1`), teks Arab Utsmani standar (`text`), nomor ayat (`ayahNumber`), dan penanda jenis kata (`charType`).

---

## 1. Spesifikasi Kontrak API

- **Endpoint:** `GET /api/v1/quran/pages/{page}`
- **Auth:** Public / API Security Headers (tanpa wajib Bearer token)
- **Path Parameter:**
  - `page`: Integer `1` s.d. `604` (validasi error `400 Bad Request` jika di luar rentang)
- **Cache Header & Redis:**
  - Cache-aside di Redis dengan key `quran:mushaf:page:{page}`, TTL: 7 hari.
  - HTTP header `Cache-Control: public, max-age=604800, immutable`.

### Payload Response

Contoh representatif (halaman 3):
```json
{
  "code": "200",
  "message": "success",
  "data": {
    "pageNumber": 3,
    "totalPages": 604,
    "juzNumber": 1,
    "surahsOnPage": [
      {
        "id": 2,
        "nameSimple": "Al-Baqarah",
        "nameArabic": "البقرة",
        "nameId": "Sapi Betina",
        "startVerse": 6,
        "endVerse": 16
      }
    ],
    "lines": [
      {
        "lineNumber": 1,
        "words": [
          {
            "wordId": 6905,
            "codeV1": "ﭑ",
            "text": "إِنَّ",
            "verseKey": "2:6",
            "surahId": 2,
            "positionInLine": 1,
            "positionInVerse": 1,
            "charType": "word",
            "pageNumber": 3,
            "lineNumber": 1
          },
          {
            "wordId": 6916,
            "codeV1": "ﭜ",
            "text": "٦",
            "verseKey": "2:6",
            "surahId": 2,
            "positionInLine": 3,
            "positionInVerse": 12,
            "charType": "end",
            "ayahNumber": 6,
            "pageNumber": 3,
            "lineNumber": 2
          }
        ]
      }
    ]
  }
}
```

---

## 2. Desain Database: Tabel `quran.mushaf_pages`

Alih-alih membuat tabel kata satuan yang berisi 83.665 baris dan membebani runtime dengan query `GROUP BY`/`JOIN` setiap request, kita menggunakan **tabel pra-kompilasi per halaman** yang hanya berisi **604 baris** (terukur 7,2 MB untuk seluruh Al-Qur'an — TOAST compression membuatnya muat penuh di buffer cache Postgres).

Perbandingan terukur (benchmark di PostgreSQL lokal, 604 halaman):

| Metrik | JSONB per halaman (dipilih) | Tabel kata ternormalisasi | Hybrid |
|---|---|---|---|
| Jumlah baris | **604** | 83.665 | 83.665 + 604 |
| Ukuran | **3,5 MB** (logis; 7,2 MB di disk termasuk TOAST) | 9,0 MB | 9,4 MB |
| Lookup satu halaman | **0,011 ms** | 0,032 ms | 0,103 ms |
| Runtime agregasi | **tidak ada** | 1,72 ms/halaman | tidak ada |
| Redis | opsional | wajib | wajib |

### 2.1 Skema Tabel (Goose Migration)

```sql
CREATE TABLE quran.mushaf_pages (
    page_number SMALLINT PRIMARY KEY CHECK (page_number BETWEEN 1 AND 604),
    juz_number SMALLINT NOT NULL CHECK (juz_number BETWEEN 1 AND 30),
    surahs_on_page JSONB NOT NULL,
    lines JSONB NOT NULL,
    synced_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index primary key otomatis dibuat pada page_number.
-- Query runtime sangat cepat: SELECT * FROM quran.mushaf_pages WHERE page_number = $1
```

---

## 3. Alur Build & Insert (Layer B Builder)

Sesuai arsitektur Content Sync di `docs/features/qf-content-sync-be-execution-plan.md`, proses perakitan data terjadi di **Layer B Builder** (`internal/quran/build/`), bukan di runtime request pengguna.

### 3.1 Sumber Data Input (dari `qf_raw`)

| Sumber | Field yang dipakai | Jadi apa |
|---|---|---|
| `mushafs:2` / `mushaf_word` | `word_id`, `page_number`, `line_number`, `position_in_page`, `position_in_verse`, `char_type_name`, `text` | Kerangka baris, glyph `codeV1`, `positionInLine`, `charType` |
| `mushafs:2` / `mushaf_word` | `position_in_line` | **TIDAK dipakai** — rusak di 6.259/8.820 baris (lihat §3.2) |
| `quran_core:1` / `word` | `text_imlaei`, `chapter_id` | `text` per kata (termasuk angka Arab untuk `char_type_name='end'`) + `surahId` |
| `quran_core:1` / `verse` | `verse_number`, `verse_key`, `juz_number` | `ayahNumber`, `verseKey`, `juzNumber` |
| `quran.surahs` | `name_simple`, `name_arabic`, `name_id` | `surahsOnPage[]` |

### 3.2 Logika Perakitan (SQL Builder)

Query perakitan mengagregasi 83.665 kata ke dalam 604 baris halaman secara langsung di PostgreSQL menggunakan CTE dan fungsi JSON. Implementasi final ada di `internal/quran/build/mushaf_pages.go`, jangan disalin ulang di sini.

Tiga jebakan data QF yang **wajib** ditangani (sudah diverifikasi terhadap seluruh 604 halaman):

| # | Jebakan | Fakta terukur | Penanganan |
|---|---|---|---|
| 1 | `position_in_line` tidak bisa dipercaya | 6.259 dari 8.820 baris nilainya tidak berurutan 1..n | Urutkan dengan `position_in_page` (0/8.820 rusak), lalu hitung ulang `positionInLine` sebagai `row_number()` per baris |
| 2 | `text_imlaei` tidak punya glyph ham wasl (`ا` bukan `ٱ`) dan sukunnya U+06E1 | — | **Diterima.** Teks disamakan dengan `quran.verses.words[].textImlaei`; render mushaf tetap memakai `codeV1` |
| 3 | `text_imlaei` untuk `char_type_name='end'` sudah berisi angka Arab | `"٦"`, bukan `6` | Pakai `text_imlaei` apa adanya, tanpa cabang khusus |

Catatan `ayahNumber`: tetap dikirim sebagai integer Latin (`6`) di field terpisah, sedangkan `text` berisi angka Arab (`"٦"`) untuk dirender.

### 3.3 Integrasi ke Pipeline Builder
Di `internal/quran/build/builder.go`:
- Tambahkan step `buildMushafPagesStep` ke dalam slice `steps` di method `Run()`:
  ```go
  {"mushafs", "2", func(ctx context.Context, tx pgx.Tx) (int, error) {
      return b.buildMushafPagesStep(ctx, tx, startedAt)
  }, &res.MushafPages},
  ```
- Buat file `internal/quran/build/mushaf_pages.go` yang menjalankan query kompilasi di atas secara transactional.

---

## 4. Rencana Eksekusi Bertahap (Phased Roadmap)

### Fase 1: Database Migration & Schema Setup
- [x] `migrations/0049_create_mushaf_pages.sql` — DDL `quran.mushaf_pages` + Down `DROP TABLE`.
  - Kompilasi awal TIDAK dijalankan di migrasi: isi tabel dirakit Builder, dan migrasi harus tetap jalan di DB yang `qf_raw`-nya masih kosong.

### Fase 2: Layer B Builder
- [x] `internal/quran/build/mushaf_pages.go` — `buildMushafPagesStep` + `buildMushafPages`.
- [x] Step `{"mushafs", "2"}` terdaftar di `internal/quran/build/builder.go`.
- [x] Field `MushafPages int` pada `build.Result`.
- [x] Verifikasi: 604 halaman terisi, 0 halaman hilang, 30 juz, 0 baris kosong, build 5,5 detik.

### Fase 3: sqlc Query & Domain Entity
- [x] Query `GetMushafPage` di `db/queries/quran.sql`.
- [x] `sqlc generate` (model `QuranMushafPage` + `GetMushafPageRow`).
- [x] Entity `entity.MushafPage` (JSONB diteruskan sebagai `json.RawMessage`, tanpa struct baris/kata perantara).

### Fase 4: Repository & Cache Layer
- [x] `GetMushafPage(ctx, page) (entity.MushafPage, bool, error)` pada `repository.QuranRepository`.
- [x] Implementasi sqlc di `internal/quran/repository/quran_repository.go`; `pgx.ErrNoRows` → `(zero, false, nil)`.
- [x] Cache-aside `quran:mushaf:page:{page}` TTL 7 hari lewat `cachedWithTTL` yang sudah ada.

### Fase 5: Usecase & Business Logic
- [x] `internal/quran/usecase/mushaf_page.go` — validasi 1..604 → `INVALID_REQUEST`, miss DB → `MUSHAF_PAGE_NOT_FOUND` (404).
- [x] Test `internal/quran/usecase/mushaf_page_test.go`: cache hit tidak memanggil repo, batas halaman, halaman tidak ada.

### Fase 6: Handler & Router
- [x] `Handler.MushafPage` di `internal/quran/handler/handler.go` + header `Cache-Control: public, max-age=604800, immutable`.
- [x] Route `quran.Get("/pages/{page}", ...)` di `internal/httpserver/router.go` (publik, kena rate limiter umum).
- [x] Test `TestMushafPage_RejectsInvalidPathVariable`.

### Fase 7: Verifikasi & Kontrak
- [x] `GET /api/v1/quran/pages/3` terverifikasi (138 kata, 15 baris, `surahsOnPage` sama).
- [x] `positionInLine` adalah 1..n berurutan di seluruh 83.665 kata.
- [x] Response time: 5ms cold (DB), 2ms warm (Redis).

---

## 5. Peningkatan Pasca-MVP (Opsional)

### Opsi A: Query parameter highlight
```
GET /api/v1/quran/pages/22?highlight=2:142
```
Response menambahkan field `isHighlightStart` di level kata. Mobile tidak perlu match `verseKey` sendiri di client-side — backend sudah tandai kata mana yang jadi titik mulai.

### Opsi B: Batch range endpoint
```
GET /api/v1/quran/pages/range?from=22&to=25
```
Response: array of pages (4 halaman sekaligus). Pre-fetch 4 halaman dalam 1 request. Tanpa ini, mobile fetch 4x tapi Redis cache membuat total tetap < 4ms.

Kedua opsi ini **tidak dibutuhkan untuk MVP**.
