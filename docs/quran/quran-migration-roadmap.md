# Roadmap Migrasi Data Quran (External Proxy -> PostgreSQL Local)

Dokumen ini adalah rencana kerja dan checklist migrasi data Al-Qur'an dari arsitektur *runtime external proxy* ke *local PostgreSQL storage* untuk project `qurafy-services`.

---

## 1. Tujuan & Definisi Selesai (*Definition of Done*)

- [ ] **Latensi:** Waktu respon endpoint Al-Qur'an turun dari 300–1.800 ms menjadi **< 10 ms (cold)** dan **< 1 ms (cache hit)**.
- [ ] **Zero Runtime Upstream Dependency:** Server tidak lagi memanggil API Quran Foundation saat user membaca Al-Qur'an.
- [ ] **Data Lengkap:** 114 Surah, 6.236 Ayat, Teks Uthmani Hafs, Terjemahan Kemenag RI & Saheeh, Word-by-Word data, dan 7 Qari audio timing segments tersimpan di PostgreSQL.
- [ ] **API Contract Tetap:** Response payload untuk Flutter app tetap kompatibel 100% dengan `docs/core/api-contract.md`.
- [ ] **Test Coverage:** Unit test usecase lulus 100% dengan mocked repository.

---

## 2. Rincian Fase Pengerjaan

```
+-------------------+     +------------------+     +--------------------+
|  FASE 1: SKEMA    | --> |  FASE 2: SEEDER  | --> |  FASE 3: SQLC & DB |
|  PostgreSQL DDL   |     |  Go CLI Seeder   |     |  Queries & Gen     |
+-------------------+     +------------------+     +--------------------+
                                                             |
+-------------------+     +------------------+               v
|  FASE 5: TEST &   | <-- |  FASE 4: REFACTOR| <-------------+
|  VERIFIKASI       |     |  Usecase & Repo  |
+-------------------+     +------------------+
```

---

### Fase 1: Desain Skema Database & Migrasi Goose
**Output:** File migrasi SQL `up` dan `down` di folder `migrations/`.

- [ ] Cari nomor urut migrasi terbaru.
- [ ] Buat file `migrations/00000X_create_quran_master_tables.up.sql`:
  - Tabel `surahs` (114 records)
  - Tabel `verses` (6.236 records, kolom `words` JSONB)
  - Tabel `reciters` (7 records)
  - Tabel `surah_audio_timings` (798 records, kolom `verse_timings` JSONB)
  - Index pencarian: `(surah_id, verse_number)`, `page_number`, `juz_number`, `(reciter_id, surah_id)`.
- [ ] Buat file `migrations/00000X_create_quran_master_tables.down.sql` (Drop tables & indexes).
- [ ] Eksekusi `make migrate-up` di database lokal dan verifikasi schema.

---

### Fase 2: Pembuatan Tool Seeder (`cmd/seed_quran/`)
**Output:** CLI tool Go mandiri untuk fetch data upstream 1x dan insert batch ke PostgreSQL.

- [ ] Buat package `cmd/seed_quran/main.go`.
- [ ] **Modul Fetcher:**
  - [ ] Fetch Chapter metadata (114 Surah) dari `api.quran.com/api/v4/chapters`.
  - [ ] Fetch Verses & Word-by-Word dari `api.qurancdn.com/api/qdc/verses/by_chapter/{id}` (QPC Uthmani Hafs).
  - [ ] Fetch Translations dari `api.quran.com/api/v4/verses/by_chapter/{id}` (ID 33 Kemenag & ID 20 Saheeh).
  - [ ] Strip footnote HTML `<sup>` dari terjemahan.
  - [ ] Fetch Audio Timings & Karaoke Segments dari `api.qurancdn.com/api/qdc/audio/reciters/{id}/audio_files?chapter={surah}&segments=true`.
- [ ] **Modul Inserter:**
  - [ ] Insert batch data `surahs` (114 baris).
  - [ ] Insert batch data `verses` (6.236 baris) dengan `pgx.CopyFrom` atau multi-row `INSERT`.
  - [ ] Insert master data `reciters` (7 baris).
  - [ ] Insert batch data `surah_audio_timings` (798 baris).
- [ ] Tambahkan progress bar dan graceful error retry saat seeding.
- [ ] Tambahkan command di `Makefile`: `make seed-quran`.

---

### Fase 3: Query SQL & Generator Code (`sqlc`)
**Output:** Go code type-safe di `db/generated/`.

- [ ] Buat file `db/queries/quran.sql`:
  - `ListSurahs`: Ambil semua 114 surah.
  - `GetSurahByID`: Ambil detail surah berdasarkan ID.
  - `ListVersesBySurah`: Ambil semua ayat dalam 1 surah urut `verse_number`.
  - `ListVersesByJuz`: Ambil ayat dalam 1 juz.
  - `ListVersesByPage`: Ambil ayat dalam 1 halaman.
  - `ListVersesByGlobalRange`: Ambil ayat berdasarkan rentang ID global `(from_id, to_id)` untuk reading schedule.
  - `ListReciters`: Ambil daftar qari aktif.
  - `GetSurahAudioTiming`: Ambil timing audio surah dan segments berdasarkan `reciter_id` & `surah_id`.
- [ ] Jalankan `sqlc generate`.
- [ ] Verifikasi file Go yang dihasilkan di `db/generated/quran.sql.go`.

---

### Fase 4: Refactor Repository & Usecase (`internal/quran/`)
**Output:** Domain `internal/quran` membaca dari database dan Redis cache lokal.

- [ ] **Repository Layer:**
  - Buat interface di `internal/quran/repository/repository.go`.
  - Buat implementasi Postgres di `internal/quran/repository/postgres/quran_repository.go`.
- [ ] **Usecase Layer:**
  - Refactor `internal/quran/usecase/service.go` untuk menerima `QuranRepository`.
  - Refactor `internal/quran/usecase/reader.go`:
    - Baca dari Redis cache -> jika miss, baca dari Postgres -> simpan ke Redis -> return.
  - Refactor `internal/quran/usecase/schedule_verses.go`:
    - Gunakan `ListVersesByGlobalRange` langsung dari DB.
  - Refactor `internal/quran/usecase/recitations.go`:
    - Baca daftar qari & timing audio dari DB.
- [ ] **Handler Layer:**
  - Pastikan output JSON mapping tetap `camelCase` sesuai `docs/core/api-contract.md`.

---

### Fase 5: Unit Testing, Benchmarking & Verifikasi
**Output:** Test suite hijau dan verifikasi latensi.

- [ ] Update / buat unit test di `internal/quran/usecase/*_test.go` menggunakan mock repository.
- [ ] Jalankan `go test ./internal/quran/... -race`.
- [ ] Benchmark perbandingan latensi:
  - `GET /api/v1/quran/chapters`
  - `GET /api/v1/quran/chapters/1/verses`
  - `GET /api/v1/quran/schedules/:id/verses`
  - `GET /api/v1/quran/recitations/7/chapters/1`
- [ ] Jalankan `make lint` dan `make fmt`.

---

### Fase 6: Deployment & Cleanup
**Output:** Service siap rilis di UAT / Production.

- [ ] Update `docs/core/backend-requirements.md` dan `docs/core/backend-roadmap.md` mencatat perubahan arsitektur.
- [ ] Jalankan migrasi dan script seed di server staging/UAT.
- [ ] Verifikasi fungsionalitas dengan Flutter app.

---

## 3. Estimasi Jadwal & File yang Terlibat

| Komponen | File Terkait |
| :--- | :--- |
| **Migrations** | `migrations/00000X_create_quran_master_tables.up.sql`<br>`migrations/00000X_create_quran_master_tables.down.sql` |
| **Seeder CLI** | `cmd/seed_quran/main.go`<br>`cmd/seed_quran/fetcher.go`<br>`cmd/seed_quran/inserter.go` |
| **SQL Queries** | `db/queries/quran.sql`<br>`db/generated/quran.sql.go` |
| **Repository** | `internal/quran/repository/repository.go`<br>`internal/quran/repository/postgres/quran_repository.go` |
| **Usecase** | `internal/quran/usecase/service.go`<br>`internal/quran/usecase/reader.go`<br>`internal/quran/usecase/schedule_verses.go`<br>`internal/quran/usecase/recitations.go` |
| **Tests** | `internal/quran/usecase/reader_test.go`<br>`internal/quran/usecase/schedule_verses_test.go` |

