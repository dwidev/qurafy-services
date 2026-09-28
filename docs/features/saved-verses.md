# Product Requirement Document (PRD) — Bookmarks & Favorites Feature (Backend & API)

**Dokumen:** Spesifikasi Teknis & API Contract Backend untuk Fitur Ayat Favorit (Love) & Bookmark (Catatan Tadabbur).  
**Target Platform Backend:** Go (Golang) · PostgreSQL · Redis Cache · REST API.

---

## 1. Latar Belakang & Domain Model

Fitur Simpanan Ayat di Qurafy terbagi menjadi 2 use-case utama:

1. **Favorit (Love / Quick Bookmark)**:
   - Pengguna menandai ayat yang disukai dengan 1 klik (toggle on/off).
   - Tanpa input teks catatan.
   - Bersifat penanda ayat inspiratif / sering dibaca ulang.

2. **Bookmark & Catatan Tadabbur**:
   - Pengguna menyimpan ayat tertentu disertai **catatan refleksi / tadabbur pribadi**.
   - Mendukung operasi create/upsert, edit teks catatan, dan delete.

---

## 2. Database Schema (PostgreSQL Migration)

```sql
-- +goose Up
CREATE TYPE saved_verse_type AS ENUM ('favorite', 'bookmark');

CREATE TABLE user_saved_verses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    surah_number INT NOT NULL CHECK (surah_number BETWEEN 1 AND 114),
    verse_number INT NOT NULL CHECK (verse_number >= 1),
    verse_key VARCHAR(16) NOT NULL, -- Contoh: "2:286"
    page_number INT NOT NULL CHECK (page_number BETWEEN 1 AND 604),
    juz_number INT NOT NULL CHECK (juz_number BETWEEN 1 AND 30),
    surah_name VARCHAR(100) NOT NULL,
    type saved_verse_type NOT NULL DEFAULT 'favorite',
    note TEXT NULL, -- Diisi untuk type 'bookmark', NULL untuk type 'favorite'
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- 1 user hanya boleh memiliki 1 record per (surah, verse, type)
    CONSTRAINT uq_user_verse_type UNIQUE (user_id, surah_number, verse_number, type)
);

CREATE INDEX idx_user_saved_verses_user_type_created ON user_saved_verses(user_id, type, created_at DESC);
CREATE INDEX idx_user_saved_verses_lookup ON user_saved_verses(user_id, surah_number, verse_number);

-- +goose Down
DROP TABLE IF EXISTS user_saved_verses;
DROP TYPE IF EXISTS saved_verse_type;
```

---

## 3. REST API Contract

Base URL: `/api/v1/saved-verses`  
Semua endpoint mewajibkan header `Authorization: Bearer <accessToken>`.

### A. List Simpanan Ayat (Favorit / Bookmark)

- **HTTP Method:** `GET /api/v1/saved-verses`
- **Query Params:**
  - `type`: `favorite` | `bookmark` (Opsional, default mengembalikan semua)
  - `page`: `1` (Default)
  - `limit`: `20` (Default, max `100`)

- **Response `200 OK` (Standar Paginated):**
```json
{
  "code": "200",
  "message": "success",
  "data": [
    {
      "id": "a3b8c9d0-1111-2222-3333-444455556666",
      "surahNumber": 2,
      "surahName": "Al-Baqarah",
      "verseNumber": 286,
      "verseKey": "2:286",
      "pageNumber": 49,
      "juzNumber": 3,
      "type": "bookmark",
      "note": "Pengingat utama saat merasa lelah menghadapi tantangan pekerjaan.",
      "createdAt": "2026-09-17T08:30:00Z",
      "updatedAt": "2026-09-17T08:30:00Z"
    }
  ],
  "pagination": {
    "page": 1,
    "limit": 20,
    "totalItems": 1,
    "totalPages": 1,
    "hasNextPage": false
  }
}
```

---

### B. Toggle Favorit Ayat (Quick Love)

Backend otomatis menyelesaikan metadata (`surahName`, `pageNumber`, `juzNumber`, `verseKey`) dari nomor surah dan ayat. Field metadata opsional dikirim dari client.

- **HTTP Method:** `POST /api/v1/saved-verses/favorite`
- **Request Body:**
```json
{
  "surahNumber": 13,
  "verseNumber": 28
}
```
- **Response `200 OK` (Berhasil Ditambahkan):**
```json
{
  "code": "200",
  "message": "Ayat berhasil ditambahkan ke favorit",
  "data": {
    "id": "b4c9d0e1-2222-3333-4444-555566667777",
    "isFavorite": true,
    "surahNumber": 13,
    "verseNumber": 28
  }
}
```
- **Response `200 OK` (Berhasil Dihapus / Toggle Off):**
```json
{
  "code": "200",
  "message": "Ayat berhasil dihapus dari favorit",
  "data": {
    "id": null,
    "isFavorite": false,
    "surahNumber": 13,
    "verseNumber": 28
  }
}
```

---

### C. Buat / Upsert Bookmark & Catatan Tadabbur

Jika bookmark pada ayat tersebut sudah pernah ada, endpoint ini melakukan update note secara aman (upsert).

- **HTTP Method:** `POST /api/v1/saved-verses/bookmark`
- **Request Body:**
```json
{
  "surahNumber": 2,
  "verseNumber": 286,
  "note": "Pengingat utama saat merasa lelah menghadapi tantangan pekerjaan."
}
```
- **Response `201 Created` / `200 OK`:**
```json
{
  "code": "201",
  "message": "success",
  "data": {
    "id": "a3b8c9d0-1111-2222-3333-444455556666",
    "surahNumber": 2,
    "surahName": "Al-Baqarah",
    "verseNumber": 286,
    "verseKey": "2:286",
    "pageNumber": 49,
    "juzNumber": 3,
    "type": "bookmark",
    "note": "Pengingat utama saat merasa lelah menghadapi tantangan pekerjaan.",
    "createdAt": "2026-09-17T08:30:00Z",
    "updatedAt": "2026-09-17T08:30:00Z"
  }
}
```

---

### D. Update Catatan Tadabbur

- **HTTP Method:** `PATCH /api/v1/saved-verses/bookmark/:id`
- **Request Body:**
```json
{
  "note": "Teks catatan tadabbur yang telah diperbarui."
}
```
- **Response `200 OK`:**
```json
{
  "code": "200",
  "message": "Catatan tadabbur berhasil diperbarui",
  "data": {
    "id": "a3b8c9d0-1111-2222-3333-444455556666",
    "surahNumber": 2,
    "surahName": "Al-Baqarah",
    "verseNumber": 286,
    "verseKey": "2:286",
    "pageNumber": 49,
    "juzNumber": 3,
    "type": "bookmark",
    "note": "Teks catatan tadabbur yang telah diperbarui.",
    "createdAt": "2026-09-17T08:30:00Z",
    "updatedAt": "2026-09-17T09:15:00Z"
  }
}
```

---

### E. Hapus Simpanan Ayat (Bookmark / Favorit)

- **HTTP Method:** `DELETE /api/v1/saved-verses/:id`
- **Response `200 OK`:**
```json
{
  "code": "200",
  "message": "Simpanan ayat berhasil dihapus"
}
```

---

### F. Batch Verse Status Check (Untuk Reader Page)

Digunakan oleh aplikasi mobile saat memuat daftar ayat pada surah agar status Love/Bookmark langsung diketahui tanpa query satu per satu.

- **HTTP Method:** `GET /api/v1/saved-verses/status?surahNumber=2`
- **Response `200 OK`:**
```json
{
  "code": "200",
  "message": "success",
  "data": {
    "surahNumber": 2,
    "favorites": [28, 255, 286],
    "bookmarked": [286]
  }
}
```

---

## 4. Business Rules & Validations

1. **Data Ownership**: User hanya dapat membaca, mengubah, dan menghapus ayat tersimpan miliknya sendiri (`user_id = auth.user_id`).
2. **Duplikasi & Idempotensi**:
   - Menambahkan favorit yang sudah ada memicu toggle off (hapus).
   - Menambahkan bookmark pada ayat yang sudah memiliki bookmark akan memperbarui (`UPSERT`) catatan tadabbur ayat tersebut.
3. **Validasi Batas Al-Qur'an**:
   - `surahNumber`: 1 – 114 (divalidasi terhadap metadata resmi).
   - `verseNumber`: 1 – total ayat surah tersebut (divalidasi via static metadata).
   - `note`: Wajib untuk tipe bookmark, maksimal 2.000 karakter.
4. **Enrichment Otomatis**:
   - `surahName`, `pageNumber`, `juzNumber`, `verseKey` di-resolve server-side via static Quran metadata agar data selalu konsisten.
5. **Caching & Invalidation**:
   - Cache status user tersimpan di Redis key `user:{userId}:verses_status:{surahNumber}` dengan TTL 1 jam.
   - Setiap mutasi (`POST`/`PATCH`/`DELETE`) wajib meng-invalidate cache Redis terkait surah tersebut.

---

## 5. Error Code Matrix

| HTTP Status | Error Code | Keterangan |
|---|---|---|
| `400` | `INVALID_PAYLOAD` | Payload JSON tidak valid atau note melebihi 2.000 karakter. |
| `401` | `UNAUTHORIZED` | Token JWT kedaluwarsa atau tidak disertakan. |
| `404` | `SAVED_VERSE_NOT_FOUND` | ID simpanan ayat tidak ditemukan atau bukan milik user. |
| `422` | `OUT_OF_BOUNDS_VERSE` | Nomor surah atau ayat di luar batas mushaf. |
| `500` | `INTERNAL_SERVER_ERROR` | Kesalahan internal basis data / server. |
