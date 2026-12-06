# Rencana Eksekusi Backend: Migrasi ke Quran Foundation Content Sync

*Versi 1.0 · Dokumen pendamping `migration-seeder-to-QF-content-sync.md` · Fase produk: UAT (pra-rilis)*

> **Catatan (2026-12): sebagian dokumen ini sudah tidak berlaku.** `development` ditinggalkan dan `main` jadi trunk. Deploy UAT dipicu tag `vX.Y.Z`, deploy produksi dijalankan manual dengan input tag. Nomor baris `.github/workflows/deploy-uat.yaml` yang dikutip di bawah sudah bergeser; yang berlaku adalah file di `main` dan `docs/ops/produksi.md`. Isi rencana migrasi QF-nya sendiri tetap berlaku sebagai catatan sejarah.

## 0. Posisi Dokumen Ini

`migration-seeder-to-QF-content-sync.md` adalah **dokumen keputusan**: kenapa migrasi, aturan QF mana yang mengikat, dan arsitektur target. Dokumen ini adalah **rencana eksekusi backend**: apa yang harus berubah di repo ini, di file mana, dalam urutan apa, dan bagaimana membuktikan tiap langkah benar sebelum lanjut — **dengan data schedules, plans personal, plans group, dan analytics tetap terjaga, hanya konten Quran yang dimigrasikan.**

Pembagian tanggung jawab, tegas:

| Topik | Dokumen |
| :-- | :-- |
| Alasan, aturan QF, pemetaan sumber data, skema target, desain worker | `migration-seeder-to-QF-content-sync.md` |
| Ketergantungan nyata di kode repo ini, urutan perubahan file, perintah verifikasi, gerbang antar langkah | **dokumen ini** |
| Aturan bisnis (`BR-*`) | `docs/core/business-rules.md` |
| Kontrak API ke aplikasi Flutter | `docs/core/api-contract.md` |

Prinsip: dokumen ini **tidak mengubah** keputusan arsitektur di PRD. Kalau eksekusi menemukan keputusan PRD keliru, PRD yang direvisi dulu, lalu dokumen ini menyusul.

---

## 1. Kesimpulan Awal: Apa yang Sebenarnya Harus Berubah

Migrasi ini **bukan** sekadar `DROP TABLE` lalu ganti sumber. Ada tiga kelas pekerjaan yang berbeda bobotnya, dan yang paling berisiko bukan yang paling kelihatan.

1. **Kelas A — Sumber data.** Seeder `cmd/seed_quran/` dihapus, diganti worker Content Sync. Ini pekerjaan yang paling jelas dan paling banyak dibahas PRD.
2. **Kelas B — Bentuk data.** Tabel `public.verses` sekarang menyatukan 6 hal yang di Content Sync adalah 6 resource terpisah (teks ayat, kata, terjemahan, transliterasi, audio, pemetaan halaman). Bentuk baru memecahnya. Ini yang mengubah query.
3. **Kelas C — Ketergantungan implisit pada data pengguna.** Banyak fitur (khatam personal, khatam grup, analytics, calendar) tidak membaca tabel Quran langsung, tapi menggunakan fungsi di `pkg/quran` (`GlobalVerseIndex`, `PageForGlobalIndex`, `VersesBetween`) yang mengasumsikan `id` ayat = indeks global 1..6236 dan pembagian halaman Madani 604 halaman. Migrasi konten Quran yang mengubah salah satu asumsi ini akan merusak data historis pengguna secara diam-diam. Oleh karena itu, **data schedules, plans personal, plans group, dan analytics tidak boleh berubah** — hanya sumber konten Quran yang diganti.

Kelas C adalah alasan dokumen ini ada. Seeder yang dihapus tidak akan mengeluh; query yang salah hitung atau data pengguna yang terhapus akan.

---

## 2. Inventaris Ketergantungan Aktual di Repo Ini

Semua baris di bawah **diverifikasi langsung dari kode**, bukan asumsi. Kolom "Risiko" menyatakan apa yang terjadi kalau ketergantungan ini terlewat.

### 2.1 Skema database

| Objek | Lokasi | Ketergantungan | Risiko bila terlewat |
| :-- | :-- | :-- | :-- |
| `public.surahs` | `migrations/0008` | 11 kolom, semua `NOT NULL`, termasuk `name_en`, `name_id`, `start_page`, `end_page` | Builder Layer B gagal bila sumber QF tidak menyediakan `name_en`/`name_id` |
| `public.verses` | `migrations/0008`, `0009` | 18 kolom; `translation_id` dan `translation_en` **`NOT NULL`**; 7 kolom teks tambahan dari `0009` | Terjemahan jadi kolom wajib di baris ayat — ini yang memaksa teks terjemahan ikut ke mana-mana |
| `public.surah_audio_timings` | `migrations/0008` | Punya kolom `id SERIAL` **dan** unique `(reciter_id, surah_id)` | `id` dipakai sebagai `ChapterAudioFile.id` di response API (lihat 2.3) |
| `public.reciters` | `migrations/0008` | 7 baris, `id SMALLINT` di-hardcode seeder | ID internal jadi kunci di `user_settings` dan path audio. **Keputusan: tetap 7 qari yang sama, mapping ke `chapter_recitations` QF.** |
| `daily_verses` | `migrations/0018` baris 62-69 | **`verse_id SMALLINT NOT NULL REFERENCES verses(id)`** | Ini satu-satunya foreign key keras ke tabel konten. `DROP TABLE verses` akan ditolak Postgres sampai FK dilepas. FK ini **tidak** berarti data `daily_verses` dihapus — hanya referensinya yang perlu dipertahankan. **Keputusan: kolom `verse_id` tetap ada tanpa FK baru ke `quran.verses`.** |
| `user_saved_verses` | `migrations/0010` | Menyimpan salinan `page_number`, `juz_number`, `surah_name` + `verse_key` | Salinan turunan konten QF tersimpan permanen di data pengguna |
| `user_settings.recitation_id` | `migrations/0007` | `INTEGER NOT NULL DEFAULT 7 CHECK (> 0)` | Mengunci ID internal qari; `reciters.id` tidak boleh berubah |
| Index `idx_verses_hikmah_pool` | `migrations/0018` baris 71-72 | Partial index `ON verses (id) WHERE char_length(translation_id) BETWEEN 40 AND 300` | Index ini menempel di tabel yang akan dihapus |

### 2.2 Query SQL (sqlc)

Query-query di bawah membaca tabel konten Quran. Semuanya **hanya membaca** data plan/group/analytics; tidak ada yang menulis ke tabel data pengguna.

| File | Query | Ketergantungan | Risiko |
| :-- | :-- | :-- | :-- |
| `db/queries/khatam.sql` | 4 query `List...` | `LEFT JOIN surahs s ON s.id = (kp.start_position->>'surah')::smallint` untuk ambil nama surah di plan overview/detail | Gagal saat tabel dihapus; harus diarahkan ke `quran.surahs` di Langkah 7. **Tabel `khatam_plans` sendiri tidak berubah** — hanya JOIN untuk nama surah. |
| `db/queries/quran.sql` | `ListSurahs`, `GetSurahByID` | `FROM surahs`, 11 kolom | Query gagal saat tabel dihapus |
| | `ListVersesBySurah/Juz/Page/ByKey` | `FROM verses`, 18 kolom termasuk `translation_id`, `translation_en` | Gagal saat tabel dihapus |
| | **`ListVersesByGlobalRange`** | `WHERE id >= $1 AND id <= $2` | **Salah senyap**: mengandalkan `id` sebagai indeks global 1..6236 |
| | `GetSurahAudioTiming` | `SELECT id, ...` | `id` serial bocor ke response API |
| | **`CountHikmahVersePool`** | `WHERE char_length(translation_id) BETWEEN $1 AND $2` | Filter panjang teks terjemahan — kolom yang akan hilang |
| | **`GetHikmahVersePoolEntry`** | `JOIN surahs s ON s.id = v.surah_id`, filter `char_length(translation_id)` | Sama, plus join ke `surahs` |
| `db/queries/saved_verses.sql` | **6 query** (`GetSavedVerseByID`, `GetSavedVerseByTypeAndVerse`, `ListSavedVerses`, `UpsertSavedVerseBookmark`, `InsertSavedVerseFavorite`, `UpdateSavedVerseNote`) | Semua `LEFT JOIN verses v ON v.verse_key = sv.verse_key` | Gagal saat tabel dihapus. Perhatikan ini `LEFT JOIN` — kalau tidak diarahkan ulang, ayat yang tidak ketemu jadi `NULL` **tanpa error**, dan aplikasi menampilkan ayat kosong. |
| `db/queries/group.sql` | **`SumMemberReadingStatsByAssignee`** | `LEFT JOIN verses vs ON vs.surah_id = s.start_surah AND vs.verse_number = s.start_ayah`, lalu **`GREATEST(ve.id - vs.id + 1, 0)`** | **Salah senyap paling berbahaya.** Jumlah ayat yang dibaca per anggota dihitung dari selisih `id`. Komentarnya di kode bahkan menyebut "sama persis dengan verseCount di aplikasi". ID berubah = angka kontribusi anggota salah. |
| `scripts/refill_user_analytics.sql` | 2 blok (baris 54-72, 208-223) | `FROM verses`, `surah_verse_count`, `verse_global` | Skrip operasional rusak; berjalan tanpa error tapi menghasilkan statistik keliru. **Data `user_daily_reading_stats` yang sudah ada tidak dihapus**, tapi backfill ke depan harus pakai `quran.verses`. |

### 2.3 Kode Go yang bergantung pada konten Quran

| Lokasi | Ketergantungan | Risiko |
| :-- | :-- | :-- |
| `cmd/seed_quran/main.go` | Ambil dari `api.quran.com/api/v4/chapters`, `.../verses/by_chapter/{n}`, `api.qurancdn.com/.../audio_files` | Ini sumber non-compliant yang harus dihapus |
| `cmd/seed_quran/main.go` | `cleanTranslation` — regex `<sup[^>]*>.*?</sup>` membuang footnote | Footnote dibuang, bukan dipisah. PRD minta footnote **disimpan** di `quran.translations.footnotes` |
| `cmd/seed_quran/main.go` | `globalIndex int16` mulai 1, di-increment per ayat | **Asal-usul asumsi `verses.id = indeks global`** |
| `internal/quran/entity/entity.go` | `Verse.TranslationId`, `Verse.TranslationEn` sebagai field | Bentuk entity mengikuti kolom, bukan resource |
| `internal/quran/usecase/reader.go:364` | **`defaultAyahAudioURL`** — switch hardcode 7 qari QDC → path `verses.quran.com/...` | Dua sumber kebenaran qari: fungsi ini dan tabel `reciters`, tanpa pemetaan ke ID resource sync |
| `internal/quran/usecase/reader.go:338-341` | `"translations": [{resourceId: 33, ...}, {resourceId: 20, ...}]` | Resource ID di-hardcode di usecase |
| `internal/quran/usecase/reader.go:128-132` | `timingMap := s.getSurahTimingMap(...)` lalu `timingMap[v.VerseKey]` | Bergantung pada `verse_key` di `verse_timings`; `verse_key` yang tidak cocok = segmen audio hilang tanpa error |
| `internal/quran/usecase/reader.go:259-288` | `parseSurahVerseTimings` — baca `verse_key`, `timestamp_from`, `segments` | Format JSONB `verse_timings` harus tetap sama dari sumber baru |
| `internal/quran/usecase/recitation.go:130` | `ChapterAudioFile.ID: timing.ID` | Kebocoran kolom serial `id` ke kontrak API |
| `internal/quran/usecase/recitation.go:65` | `formatAudioURL` mengenali host `verses.quran.com`, `download.quranicaudio.com`, `mirrors.quranicaudio.com` | Daftar host hardcode; host baru dari sync tidak dikenali |
| `internal/quran/usecase/service.go:58-61` | Cache TTL: `defaultCacheTTL = 24h`, `rangeCacheTTL = 6h` | **Setelah sync, cache tidak tahu apa-apa.** Data basi tersaji sampai 24 jam. |
| `internal/quran/usecase/reader.go:22-78` | `Chapters` cache key `quran:chapters` | Sama |
| `internal/quran/usecase/schedule_verses.go:...` | `GlobalVerseIndex`/`VerseFromGlobalIndex` untuk konversi posisi schedule ke rentang ayat | Semua endpoint schedule personal & group bergantung pada pemetaan id = global index |
| `internal/quran/repository/quran_repository.go` | 5 fungsi mapping `mapVerseFrom*` masing-masing 18 field | Setiap perubahan entity harus diubah di 5 tempat |
| `internal/savedverse/usecase/saved_verse.go:88,129` | `quran.SurahByNumber` dari `pkg/quran/metadata.go` untuk `SurahName` | Nama surah saat bookmark **tidak** dari DB — dari literal Go. Aman saat migrasi, tapi jadi sumber ketiga. |
| `internal/notification/usecase/copy.go:163-168` | `RenderHikmah` menyalin `verse.TranslationID` ke `Body` | **Teks terjemahan disalin ke `notification_items.body`** |
| `internal/notification/usecase/hikmah.go:86-94` | `pickVerse` → `entity.DailyVerse{PushBody: message.Body}` | Lalu ke `daily_verses.push_body` |
| `pkg/quran/metadata.go` | `surahs[114]` literal + `juzStart[30]` + `pageStart[604]` + `TotalVerses = 6236` | **Sumber keempat.** Pembagian halaman Madani 604 halaman, jumlah ayat total, dan nama surah di-hardcode di Go, terpisah dari `verses.page_number` di DB. |
| `pkg/quran/position.go` | `GlobalVerseIndex`, `PageForGlobalIndex`, `JuzForGlobalIndex`, `VersesBetween`, `NewPosition`, `WithSurahNames` | Dipakai oleh `internal/khatam/usecase/helper.go`, `internal/group/usecase/relay_algorithm.go`, `internal/analytics/repository/analytics_repository.go`, `internal/calendar/usecase/day.go`. Kalau `id` ayat atau pembagian halaman berubah, semua fitur ini menghitung angka yang salah tanpa error. |

### 2.4 Kode Go di fitur data pengguna yang bergantung pada `pkg/quran`

Fitur data pengguna ini **tidak membaca tabel Quran secara langsung**, tapi bergantung pada fungsi aritmetika di `pkg/quran` yang mengasumsikan urutan ayat dan pembagian halaman.

| Lokasi | Fungsi `pkg/quran` yang dipakai | Dampak kalau asumsi berubah |
| :-- | :-- | :-- |
| `internal/khatam/usecase/helper.go` | `GlobalVerseIndex`, `PageForGlobalIndex`, `SurahByNumber`, `VersesBetween` | `verseCount`, `pagesRead`, boundary schedule & session salah |
| `internal/khatam/usecase/archive.go` | `GlobalVerseIndex`, `PageForGlobalIndex`, `SurahByNumber` | Statistik khatam archive & nama surah awal salah |
| `internal/khatam/usecase/overview.go` | `VersesBetween` | Tampilan overview plan salah |
| `internal/khatam/usecase/schedule.go` | `GlobalVerseIndex`, `PageForGlobalIndex`, `VersesBetween` | Schedule generation & reading session salah |
| `internal/khatam/usecase/session.go` | `GlobalVerseIndex`, `PageForGlobalIndex` | Session validation & analytics rollup salah |
| `internal/group/usecase/relay_algorithm.go` | `GlobalVerseIndex`, `TotalVerses` | Pembagian porsi grup salah (BR-GROUP-10). Jumlah total ayat atau urutannya berubah = semua slot group relay salah. |
| `internal/group/usecase/helper.go` | `GlobalVerseIndex`, `PageForGlobalIndex`, `SurahByNumber` | Analytics group & detail porsi salah |
| `internal/group/usecase/recalculate.go` | `GlobalVerseIndex`, `TotalVerses` | Recalc slot setelah anggota join/leave salah |
| `internal/analytics/repository/analytics_repository.go` | `GlobalVerseIndex`, `PageForGlobalIndex` | `user_daily_reading_stats.total_pages_read` & `total_verses_read` salah |
| `internal/calendar/usecase/day.go` | `VersesBetween` | Perhitungan daily target & progress calendar salah |
| `internal/savedverse/usecase/saved_verse.go` | `SurahByNumber` | Nama surah di bookmark dari literal Go, bukan DB |
| `internal/quran/usecase/schedule_verses.go` | `GlobalVerseIndex`, `VerseFromGlobalIndex` | Endpoint schedule mengembalikan ayat yang salah |

Ini adalah alasan mengapa **Opsi A (pertahankan `id` = indeks global 1..6236)** direkomendasikan: mengubahnya berarti mengubah semua fungsi di atas dan semua data historis yang sudah dihitung dari sana.

### 2.5 Konfigurasi dan infrastruktur

| Lokasi | Temuan |
| :-- | :-- |
| `internal/config/config.go` | **Tidak ada** field QF sama sekali. `QURAN_API_BASE_URL`, `QURAN_API_AUTH_URL`, `QURAN_CLIENT_ID`, `QURAN_CLIENT_SECRET` ada di `.env.example` dan `docker-compose.yaml`, tapi **tidak pernah dibaca kode Go**. Kredensial sync harus ditambahkan ke `Config` + `requireEnv`. |
| `.env.local`, `.env.uat` | Berisi `QURAN_CLIENT_SECRET` prelive plaintext. Keduanya **tidak ter-track git** (terverifikasi: `.gitignore:3:*env*`, `git ls-files` hanya menemukan `.env.example`). Tetap perlu rotasi sebagai higiene. |
| `internal/container/jobs.go` | Tiga job: reminder, notification, group. Tidak ada slot untuk sync job. |
| `internal/container/services.go:89` | `quranRepo := quranrepo.NewQuranRepository(dbPool)` — satu pool untuk app dan (nanti) worker |
| `cmd/` | `api`, `migrate`, `seed_quran`. Belum ada binary sync. |
| `Makefile` | Target `seed-quran` ada; tidak ada target sync. |
| `deploy/uat/docker-compose.yaml:34-37` | Variabel QF sudah diteruskan ke container, tapi tidak dikonsumsi |
| `.github/workflows/deploy-uat.yaml:101-124` | Backup `pg_dump` penuh ke `/opt/qurafy/backups/` **sebelum setiap deploy**, tanpa retensi otomatis. Backup ini memuat konten QF. |

---

## 3. Empat Keputusan Teknis yang Mendahului Semua Langkah

Empat hal ini menentukan apakah langkah-langkah setelahnya masuk akal. Semuanya harus dijawab **sebelum** menulis kode, dan jawabannya dicatat di sini.

### 3.1 Identitas ayat: `verses.id` atau `verse_key`?

Ini keputusan paling berdampak. Pilihannya:

- **Opsi A — pertahankan `id` = indeks global 1..6236**, dihitung ulang di Layer B dengan aturan yang sama seperti seeder (urutan surah, lalu ayat). Semua query lama tetap valid. Tidak ada perubahan di `group.sql`, `quran.sql` range query, atau `scripts/refill_user_analytics.sql`.
- **Opsi B — pakai `id` dari `quran_core`**, dan ganti semua perhitungan rentang ke `verse_key`.

**Rekomendasi: Opsi A.** Alasannya bukan malas, tapi karena `id` di repo ini bukan sekadar primary key — ia adalah **indeks global yang dipakai untuk aritmetika** di `SumMemberReadingStatsByAssignee`, `ListVersesByGlobalRange`, dan banyak fungsi `pkg/quran` yang dipakai oleh khatam personal, khatam grup, analytics, dan calendar. Menggantinya berarti mengubah semantik statistik pengguna dan kemungkinan harus **me-reset atau me-migrate ulang data historis schedules, plans, group slots, dan analytics**. Opsi A menjaga kontrak API (`verseId` di response) dan `daily_verses.verse_id`, serta memastikan data pengguna tidak perlu disentuh.

Yang harus dibuktikan di Langkah 2: apakah urutan `quran_core` menghasilkan pemetaan 1..6236 yang **identik** dengan `public.verses` sekarang. Kalau tidak identik, Opsi A batal dan kita ke Opsi B.

### 3.2 Mushaf: pembagian halaman mana yang mengikat?

Ada tiga sumber pembagian halaman di sistem ini:

1. `surahs.start_page` / `end_page` — dari `chapters.pages` seeder.
2. `verses.page_number` — dari `verses.by_chapter` seeder.
3. `pkg/quran/page_data.go` — tabel `pageStart[604]` literal di Go.

Ketiganya harus konsisten. `user_daily_reading_stats.total_pages_read`, fitur khatam, dan `RangePosition.Page` bergantung pada ini. **Wajib pilih satu resource `mushafs:{id}` quran.com yang pembagian halamannya identik dengan Madani 604 halaman yang sekarang dipakai**, lalu verifikasi ketiga sumber di atas cocok. Jangan lanjut kalau belum terbukti.

### 3.3 Terjemahan: bagaimana `translation_id` / `translation_en` digantikan?

Sekarang keduanya kolom `NOT NULL` di `verses`. Target: `quran.translations` dengan PK `(resource_id, verse_key)`.

Konsekuensi yang harus disadari:

- `CountHikmahVersePool` dan `GetHikmahVersePoolEntry` memfilter `char_length(translation_id)` — setelah migrasi harus memfilter `char_length(quran.translations.text)` untuk resource 33. Ini **mengubah kumpulan ayat** yang masuk pool hikmah, sehingga ayat harian yang dipilih bisa berbeda. Perlu keputusan: apakah pool dibekukan (aman untuk pengguna) atau dibiarkan berubah (data lebih benar)? Rekomendasi: bekukan dengan cara menyimpan `daily_verses` yang sudah terbit, dan pool baru hanya berlaku untuk tanggal baru.
- `RenderHikmah` menyalin teks terjemahan ke `notification_items.body`. Ini salinan konten QF di tabel data pengguna, dengan retensi tak terbatas. Lihat 3.4.
- `quran.v_verses` (view kompatibilitas) menjaga bentuk `translation_id`/`translation_en`, sehingga **kode Go tidak perlu berubah** di iterasi pertama.

### 3.4 Salinan konten QF di tabel data pengguna

Tiga tempat menyimpan salinan teks QF di luar `qf_raw`/`quran`:

| Lokasi | Isi | Retensi sekarang |
| :-- | :-- | :-- |
| `user_saved_verses` | `page_number`, `juz_number`, `surah_name` (turunan, bukan teks) | Selama bookmark ada |
| `notification_items.body` | Teks terjemahan lengkap via `RenderHikmah` | Sampai dihapus (`DELETE FROM notification_items` ada, tapi tidak terjadwal) |
| `daily_verses.push_body` | Teks terjemahan lengkap | Selamanya (PK `verse_date`) |

Ini bukan pelanggaran teknis, tapi ini titik di mana aturan retensi QF bertabrakan dengan data pengguna. Keputusan yang harus diambil:

- `notification_items.body`: simpan referensi (`verseKey`) + render saat dibaca? Itu mengubah kontrak API dan performa feed. Alternatif: batasi retensi body untuk kategori `hikmah` (mis. 90 hari), sementara judul dan payload tetap.
- `daily_verses.push_body`: ini cache render, bukan arsip. Bisa dikosongkan setelah tanggal lewat, dengan `push_title` dipertahankan.
- `user_saved_verses`: turunan (angka + nama), bukan teks. Risiko rendah. Tapi `surah_name` diisi dari `pkg/quran/metadata.go` — sumber ketiga yang perlu disatukan.

Penting: semua keputusan di 3.1-3.4 berlaku **hanya untuk konten Quran**. Data schedule, plan, group, dan analytics **tidak diubah** oleh migrasi ini. Goal migrasi: ganti sumber konten Quran dari seeder menjadi Content Sync, tanpa menyentuh data pengguna.

### 3.5 Ringkasan keputusan

| # | Keputusan | Pilihan | Status | Alasan |
| :-- | :-- | :-- | :-- | :-- |
| 3.1 | Identitas ayat | **A: `id` = indeks global 1..6236** | ✅ **TERBUKTI 100%** (§0.11: `beda_id=0` untuk 6.236 ayat) | Menjaga aritmetika statistik & kontrak API |
| 3.2 | Mushaf | **`mushafs:2` (QCF V1)** — acuan pembagian halaman Qurafy | ✅ **TERBUKTI** (§0.12: `api.quran.com` = `mushafs:2`, `surahs` cocok 114/114) | Khatam & statistik halaman |
| 3.3 | Terjemahan | `quran.translations` + view `quran.v_verses`; **teks bersih tanpa markup `<sup>`**, footnote di tabel terpisah | ✅ **DIPUTUSKAN (D1)** — pool 5.161 vs 5.163, selisih 2 | Kode Go tidak berubah; pool hikmah stabil |
| 3.4 | Salinan di data pengguna | `daily_verses` cukup `push_title`/`push_body` (teks bersih); `verse_id` tanpa FK setelah cutover | ✅ Diputuskan | Tidak memblokir cutover |
| 3.5 | Kredensial | `internal/config` sebagai required env, secret diputar setelah sukses | ✅ Terverifikasi di production | Konsisten dengan pola `Config` yang ada |
| 3.6 | Resource ID | `quran_core:1`, **`mushafs:2`**, `translations:33`+`:20`, `chapter_recitations:{2,3,4,6,7,9,12}`, `word_by_word_translations:59`+`:100`, `word_by_word_transliterations:60` | ✅ **TERVERIFIKASI** di production | Semua kandidat sudah diuji |
| 3.7 | Reciter mapping | Kolom eksplisit `reciters.qf_chapter_recitation_id` | ✅ **TERVERIFIKASI** 7/7 (§0.7) | Jangan andalkan kebetulan ID sama |
| 3.8 | Resolve path relatif | `origin + "/content" + path` | ✅ Wajib | Salah → semua snapshot 404 (§0.8) |
| 3.9 | Transliterasi | Pakai `word_by_word_transliterations:60` apa adanya | ✅ **DIPUTUSKAN (D2)** | Format berubah: diakritik + huruf kecil |
| 3.10 | Teks `_simple` | **Kosongkan** — QF tidak menyediakannya, UI tidak merender | ✅ **DIPUTUSKAN (D3)** | Jangan mengarang data |
| 3.11 | Word translation | Simpan **keduanya**: Inggris (59) + Indonesia (100) | ✅ **DIPUTUSKAN (D4)** | Keduanya dari Content Sync |
| 3.12 | `verses.page_number` salah 56 ayat | Koreksi dari **`mushafs:2`** + ganti `pkg/quran/page_data.go` | ✅ **DIPUTUSKAN (D5-baru)** | `api.quran.com` = `mushafs:2`, lokal menyimpang |

---

## 4. Roadmap Eksekusi

Sepuluh langkah. Setiap langkah punya **keluaran**, **perintah verifikasi**, dan **gerbang** yang harus lulus sebelum langkah berikutnya dimulai. Tidak ada langkah yang boleh digabung, karena setiap gerbang adalah satu-satunya kesempatan mendeteksi kesalahan sebelum kesalahan itu terkubur di lapisan berikutnya.

Prinsip yang berlaku di seluruh roadmap:

- **Tidak ada `DROP` sebelum ada bukti paritas.** Tabel lama tetap ada dan tetap dibaca sampai Langkah 9.
- **Data pengguna (`khatam_plans`, `plan_schedules`, `plan_pauses`, `reading_sessions`, `khatam_groups`, `group_relay_slots`, `group_members`, `group_invites`, `group_reading_sessions`, `user_daily_reading_stats`, `user_reading_streaks`, `user_saved_verses`, `daily_verses`, `notification_items`, `user_settings`) tidak boleh dihapus, di-reset, atau berubah ID-nya.** Hanya konten Quran yang diganti sumbernya.
- **Flag `QURAN_DATA_SOURCE=legacy|sync`** membolehkan perbandingan berdampingan tanpa mengubah kontrak API. Flag dan jalur legacy dihapus di Langkah 9.
- **Setiap langkah migrasi goose punya `Down` yang benar-benar diuji**, bukan hanya ditulis.
- **Tidak ada langkah yang menyentuh data pengguna tanpa backup yang bisa dipulihkan dan sudah diuji restore-nya.**

---

### Langkah 0 — Persiapan dan Inventarisasi (tanpa kode)

**Tujuan:** memastikan jawaban atas Bagian 3 tersedia sebagai fakta, bukan asumsi. Langkah ini juga menegaskan daftar data yang **dilindungi** selama migrasi.

**Aktivitas:**

1. Daftar tabel data pengguna yang **tidak boleh** terganggu selama migrasi ini:
   - **Personal plan:** `khatam_plans`, `plan_schedules`, `plan_pauses`, `reading_sessions`
   - **Group plan:** `khatam_groups`, `group_relay_slots`, `group_members`, `group_invites`, `group_reading_sessions`
   - **Analytics:** `user_daily_reading_stats`, `user_reading_streaks`
   - **User content:** `user_saved_verses`, `daily_verses`, `notification_items`
   - **User settings:** `user_settings`
   Semua tabel ini hanya boleh **dibaca** untuk memverifikasi konektivitasnya; tidak boleh diubah skema atau dihapus.
2. Ambil token prelive: `POST https://prelive-oauth2.quran.foundation/oauth2/token`, HTTP Basic (`QURAN_CLIENT_ID`/`SECRET`), body `grant_type=client_credentials&scope=content`.
3. `GET .../resources/sync?bootstrap=true&resources=quran_core:1&per_page=100` — lihat `changes` dan `snapshot_url`.
4. Jalankan `go run ./cmd/qf-poc verify` untuk memeriksa resource yang tersedia. Tidak ada sampel yang disimpan ke repo — semua bisa diambil ulang dari production.
5. Jawab pertanyaan 3.1, 3.2, 3.3 dengan sampel itu.
6. Cek tab Permissions di Developer Console: apakah `quran_core:1`, `translations:20`, `translations:33`, `mushafs:*`, `chapter_recitations:*` berstatus public untuk aplikasi ini.
7. Catat status persetujuan production. Prelive hanya memuat 2 surah — ini akan menjadi blocker di Langkah 6 dan 7.

**Verifikasi:**

```sql
-- Konfirmasi asumsi id = indeks global pada data sekarang
SELECT count(*) AS total,
       min(id) AS min_id,
       max(id) AS max_id,
       (max(id) = count(*)) AS kontigu_dari_1
FROM verses;
-- Harapan: total 6236, min_id 1, max_id 6236, kontigu_dari_1 = true

-- Konfirmasi konsistensi 3 sumber halaman
SELECT count(*) FROM surahs WHERE start_page > end_page;             -- harapan 0
SELECT count(DISTINCT page_number) FROM verses;                      -- harapan 604
SELECT min(page_number), max(page_number) FROM verses;               -- harapan 1, 604

-- Verifikasi data pengguna tidak kosong (hanya untuk memastikan kita punya data yang dilindungi)
SELECT 'plans' AS table_name, count(*) AS rows FROM khatam_plans
UNION ALL SELECT 'schedules', count(*) FROM plan_schedules
UNION ALL SELECT 'sessions', count(*) FROM reading_sessions
UNION ALL SELECT 'groups', count(*) FROM khatam_groups
UNION ALL SELECT 'group_relay_slots', count(*) FROM group_relay_slots
UNION ALL SELECT 'daily_stats', count(*) FROM user_daily_reading_stats
UNION ALL SELECT 'saved_verses', count(*) FROM user_saved_verses;
```

**Gerbang 0:** sampel response tersimpan, jawaban 3.1/3.2/3.3 tercatat di dokumen ini, status resource diketahui, daftar tabel yang dilindungi disepakati.

---

#### 0.1 Hasil Langkah 0 (dijalankan 2026-10-29, prelive)

Perintah yang dipakai: `go run ./cmd/qf-poc verify` dan `go run ./cmd/qf-poc snapshot <group> <id>` (lihat `cmd/qf-poc/README.md`).

**Status endpoint (prelive):**

| Endpoint | HTTP | Catatan |
| :-- | :-- | :-- |
| `POST {QURAN_API_AUTH_URL}/oauth2/token` | 200 | Klien berhasil mendapat token. |
| `GET /resources/sync` (tanpa `bootstrap`) | 410 `resync_required` | Normal: tanpa token tersimpan, server minta bootstrap. |
| `GET /resources/sync?bootstrap=true&resources=quran_core:1` | 200 | **`mutations: []`** — tidak ada `snapshot_url`. |
| `GET /resources/sync?bootstrap=true&resources=translations:33` | 200 | Ada `RESOURCE_CREATE` + `snapshot_url: /api/v4/resources/snapshots/translations/33`. |
| `GET /resources/sync?bootstrap=true&resources=translations:20` | 200 | **`mutations: []`** — tidak ada snapshot. |
| `GET /resources/sync?bootstrap=true&resources=chapter_recitations:7` | 200 | Ada `RESOURCE_CREATE` + `snapshot_url`, `resource_content_id: 850`. |
| `GET /resources/snapshots/quran_core/1` | **404** `snapshot_not_found` | **BLOCKER — lihat 0.2.** |
| `GET /resources/snapshots/translations/33` | 200 | 293 record, `schema_version: 1`, `sync_sequence: 247`. |
| `GET /resources/snapshots/chapter_recitations/7` | 200 | 6.350 record, 3,5 MB. |
| `resources=verses:1`, `resources=chapters:1` | 422 `unknown_resource_group` | Nama group yang valid hanya 5; `quran_core`, `translations`, `chapter_recitations`, `mushafs`, `word_by_word_translations`. |

**Bentuk record nyata (`translations:33`):**

```json
{
  "id": 181444, "resource_content_id": 33, "verse_id": 1, "verse_key": "1:1",
  "chapter_id": 1, "verse_number": 1, "juz_number": 1, "hizb_number": 1,
  "rub_el_hizb_number": 1, "ruku_number": 1, ...
}
```

Catatan: record terjemahan **sudah membawa** `verse_id`, `chapter_id`, `verse_number`, `juz_number`, `hizb_number`, `rub_el_hizb_number`. Ini relevan untuk 3.2 dan untuk memverifikasi `verses.id` global.

**Bentuk record nyata (`chapter_recitations:7`):**

```json
{
  "id": 911, "audio_recitation_id": 7, "chapter_id": 1,
  "audio_url": "https://download.quranicaudio.com/qdc/mishari_al_afasy/murattal/1.mp3",
  "duration": 46, "duration_ms": 46000, ...
}
```

`resource_id: 7` → `resource_content_id: 850`. **`resource_id` bukan ID qari internal**, jadi mapping ke `public.reciters.id` harus eksplisit (lihat 0.3).

**Cakupan prelive (terverifikasi dari data, bukan asumsi):**

| Pengukuran | Hasil |
| :-- | :-- |
| Chapter pada `translations:33` snapshot | `[1, 2]` — **hanya Al-Fatihah & Al-Baqarah** |
| Jumlah record `translations:33` | 293 = 7 + 286 (jumlah ayat surah 1 dan 2) |
| `quran_core:1` snapshot | **404** |

Konfirmasi: prelive **tidak** memuat 114 surah. Semua uji paritas penuh (Langkah 2 dan 5) **wajib** memakai database lokal yang diisi dari sumber lain, atau menunggu akses production.

**Verifikasi database lokal (lulus semua):**

| Query | Hasil | Harapan | Status |
| :-- | :-- | :-- | :-- |
| `count(*), min(id), max(id)` pada `verses` | 6236 / 1 / 6236 | 6236 / 1 / 6236 | ✅ |
| `max(id) = count(*)` | `true` | `true` | ✅ |
| `surahs.start_page > end_page` | 0 | 0 | ✅ |
| `count(DISTINCT page_number)` | 604 | 604 | ✅ |
| `min/max page_number` | 1 / 604 | 1 / 604 | ✅ |
| `count(*) FROM surahs` | 114 | 114 | ✅ |
| Pool hikmah (`char_length(translation_id) BETWEEN 40 AND 300`) | 5163 | dicatat sebagai baseline | ✅ |
| `count(*) FROM reciters` | 7 | 7 | ✅ |
| `count(*) FROM surah_audio_timings` | 798 | 7 × 114 | ✅ |

#### 0.2 Blocker yang Harus Diselesaikan Sebelum Langkah 4

1. **`quran_core:1` tidak punya snapshot di prelive (404).** Tanpa snapshot `quran_core`, builder Layer B tidak bisa merakit `quran.verses` dari prelive. Yang bisa diverifikasi di prelive saat ini hanya `translations:33` dan `chapter_recitations:7`.
2. **`translations:20` tidak punya snapshot** (`mutations: []`, tanpa `snapshot_url`). Padahal `public.verses.translation_en` sekarang berasal dari resource 20 (dikonfirmasi di `reader.go:338-341`).
3. **Prelive hanya 2 surah.** Tidak mungkin memverifikasi paritas 6.236 baris, 604 halaman, atau 114 surah di prelive.

**Tindakan:** ajukan ketiganya ke `developers@quran.com` sebagai satu pertanyaan. Sampai dijawab, Langkah 2 (paritas `id` penuh) **tidak bisa** diselesaikan. Lihat §7 poin 7-9.

#### 0.3 Keputusan 3.1/3.2/3.3 — status

| # | Keputusan | Status | Alasan |
| :-- | :-- | :-- | :-- |
| 3.1 | `id` = indeks global 1..6236 | **Terbukti penuh — 6236/6236 ayat (100%)** | Diverifikasi 2026-10-30 terhadap `qf_raw.record` `quran_core:1` setelah sync penuh: `id` dan `juz_number` cocok 100%, `quran.verses.id` berurutan 1..6236 tanpa lubang. Lihat `docs/quran/alur-data-quran.md` §5.3 untuk query pembuktian. |
| 3.2 | Mushaf 604 halaman Madani | **Terbukti penuh** | Diverifikasi 2026-10-30: 6236 ayat, `page_number` tanpa NULL, rentang 1..604 dengan 604 halaman unik. Halaman awal juz sesuai acuan Madani (juz 1 = 1, juz 15 = 282, juz 30 = 582). |
| 3.3 | Terjemahan lewat `quran.translations` | **Terbukti penuh** | Diverifikasi 2026-10-30: resource 33 (Kemenag, Indonesia) dan 20 (Saheeh International, Inggris) masing-masing **6236 baris**, tanpa teks kosong, dan tidak ada satu pun ayat yang kehilangan salah satunya. |

#### 0.4 Bukti awal Opsi A: `verse_id` QF vs `verses.id` lokal

> **Catatan kebersihan (setelah Langkah 4).** Tabel staging `qf_staging_map`, `qf_core_verses`, `qf_tr33`, dan `qf_audio` adalah artefak POC di `public` — dibuat manual, **tidak** lewat migrasi goose, dan tidak dibaca kode mana pun. Semuanya sudah dihapus dari database lokal. Karena tidak pernah masuk migrasi, tabel itu memang tidak pernah ada di UAT/production. Isinya kini tercakup `qf_raw.record` (Layer A).

Record `translations:33` membawa `verse_id` langsung dari QF. Karena 293 record itu mencakup surah 1 dan 2 lengkap, ia bisa dipakai membandingkan `verse_id` QF dengan `id` lokal **tanpa** menunggu snapshot `quran_core`.

Prosedur yang dijalankan: ekspor `(verse_id, verse_key, chapter_id, verse_number, juz_number)` dari snapshot ke CSV, muat ke tabel staging, lalu bandingkan.

```sql
CREATE TABLE qf_staging_map(verse_id int, verse_key text, chapter_id int, verse_number int, juz_number int);
\copy qf_staging_map FROM '/tmp/qf_verse_map.csv' WITH (FORMAT csv, DELIMITER '|')

SELECT count(*) AS total_qf FROM qf_staging_map;
SELECT count(*) AS beda_verses_id
FROM qf_staging_map q JOIN verses l ON l.verse_key = q.verse_key
WHERE q.verse_id <> l.id;
SELECT count(*) AS beda_juz
FROM qf_staging_map q JOIN verses l ON l.verse_key = q.verse_key
WHERE q.juz_number <> l.juz_number;
SELECT count(*) AS tidak_ketemu
FROM qf_staging_map q LEFT JOIN verses l ON l.verse_key = q.verse_key
WHERE l.id IS NULL;
```

| Query | Hasil | Harapan | Status |
| :-- | :-- | :-- | :-- |
| `total_qf` | 293 | 293 (7 + 286) | ✅ |
| `beda_verses_id` | **0** | 0 | ✅ |
| `beda_juz` | **0** | 0 | ✅ |
| `tidak_ketemu` | 0 | 0 | ✅ |

**Kesimpulan:** untuk 293 ayat pertama, `verse_id` dari Content Sync **identik** dengan `verses.id` lokal, dan `juz_number` juga identik. Ini bukti nyata pertama bahwa Opsi A benar, bukan asumsi.

**Yang belum terbukti:** 5.943 ayat sisanya (surah 3-114). Cakupan saat ini 4,7%. Gerbang 2 **belum** boleh dianggap lulus sampai cakupan 100%.

**Implikasi:** karena `verse_id` QF tersedia di setiap record terjemahan, Langkah 2 bisa diverifikasi **tanpa** `quran_core` sama sekali — cukup dengan snapshot `translations:33` yang sudah terbukti bisa diambil. Ini mengurangi ketergantungan pada blocker 0.2 poin 1.

#### 0.5 Hasil setelah permission Sync disetujui (2026-10-29)

Permintaan permission **Sync** disetujui QF. Endpoint diuji ulang:

| Resource | Sebelum approve | Sesudah approve | Status |
| :-- | :-- | :-- | :-- |
| `quran_core:1` bootstrap | `mutations: 0` | `mutations: 0` | ❌ **Masih kosong** |
| `snapshots/quran_core/1` | 404 | **404** `snapshot_not_found` | ❌ **Masih** |
| `translations:33` | ✅ | ✅ | ✅ |
| `translations:20` | `mutations: 0` | `mutations: 0` | ❌ **Masih kosong** |
| `chapter_recitations:7` | ✅ | ✅ | ✅ |
| **`mushafs:4`** | belum diuji | **✅ 200, 6.488 record** | ✅ **BARU** |
| `word_by_word_translations:1` | belum diuji | `mutations: 0` | ⚠️ Kosong |
| `word_by_word_transliterations:1` | belum diuji | `mutations: 0` | ⚠️ Kosong |

**Kesimpulan: persetujuan Sync menambah `mushafs:4`, tapi `quran_core` dan `translations:20` tetap kosong.** Artinya kedua resource itu bukan soal permission — kemungkinan memang tidak di-provision di prelive, atau ID/path-nya berbeda.

**`mushafs:4` — temuan penting, menjawab 3.2:**

```json
{"id":4,"name":"Uthmani Hafs","pages_count":604,"lines_per_page":15,
 "default_font_name":"me_quran","mapping_mode":"reference","qirat":{"id":1,"name":"Hafs"}}
```

`pages_count: 604` — **persis Madani 604 halaman**. Ini kandidat kuat untuk 3.2. Distribusi record: 1 `mushaf`, 49 `mushaf_page`, 6.438 `mushaf_word`.

Bentuk `mushaf_page` memberi pemetaan halaman → rentang ayat secara langsung:

```json
{"mushaf_id":4,"page_number":1,"first_verse_id":1,"last_verse_id":7,
 "verses_count":7,"verse_mapping":{"1":"1-7"}}
```

Bentuk `mushaf_word` memberi posisi kata per halaman/baris:

```json
{"word_id":1,"verse_id":1,"text":"بِسْمِ","page_number":1,
 "line_number":9,"position_in_verse":1,"position_in_page":1}
```

**`translations:33` ternyata memuat seluruh metadata posisi.** Record lengkapnya:

```json
{"id":181444,"resource_content_id":33,"verse_id":1,"verse_key":"1:1",
 "chapter_id":1,"verse_number":1,"juz_number":1,"hizb_number":1,
 "rub_el_hizb_number":1,"ruku_number":1,"surah_ruku_number":1,
 "manzil_number":1,"page_number":1,"language_id":67,
 "language_name":"indonesian","text":"Dengan nama Allah...",
 "updated_at":"2019-03-12T21:57:03.355Z","resource_id":33,"foot_notes":[]}
```

Artinya `verses.juz_number`, `page_number`, `hizb`, `ruku`, `manzil` **semuanya tersedia** lewat terjemahan, tanpa `quran_core`. Yang **tetap butuh `quran_core`** hanya **teks Arab ayat** (`text_uthmani`).

**Keputusan pemilik produk (2026-10-29):**

1. `quran_core` 404 → **cek ulang Developer Console** untuk permission tambahan sebelum menghubungi QF.
2. Builder Layer B **tidak dimulai** sampai `quran_core` tersedia. Tidak ada pembangunan parsial.
3. `translations:20` → **ajukan ke QF** sebagai permintaan resource pengganti.

**Status: Langkah 0 masih BELUM selesai.** Gerbang 0 tidak boleh ditutup.

#### 0.6 Koreksi setelah membaca dokumentasi resmi QF (2026-10-29)

Sumber: <https://api-docs.quran.foundation/docs/tutorials/content-sync/getting-started/>

Dokumentasi resmi menjawab blocker di 0.2/0.5 secara definitif. **Beberapa kesimpulan saya sebelumnya salah** dan dikoreksi di bawah.

**Kutipan kunci:**

> Prelive is for testing and development, and its Quran content dataset contains only Al-Fatihah (surah 1) and Al-Baqarah (surah 2)... **The `quran_core:1` contract requires the complete canonical Quran, including all 114 surahs, 6,236 verses, word text, and complete navigation boundaries. It is not a partial two-surah resource. Prelive's limited dataset does not satisfy that contract, so use the complete production resource with approved production access, or test other public prelive resources.**

> Resource publication and sync history are environment-specific: do not assume an example's production resource ID is published in prelive. Bootstrap returns only public resources matching your filter. A snapshot request for a resource that is not public returns `snapshot_not_found` (404).

**Koreksi kesimpulan:**

| Klaim saya sebelumnya | Status | Yang sebenarnya |
| :-- | :-- | :-- |
| "`quran_core` 404 kemungkinan bug di QF" | ❌ **Salah** | **Perilaku terdokumentasi.** `quran_core:1` butuh dataset lengkap 114 surah; prelive hanya 2 surah, jadi kontraknya tidak bisa dipenuhi. **`quran_core` memang tidak akan pernah tersedia di prelive.** |
| "Cek Developer Console untuk permission tambahan" | ❌ **Tidak relevan** | Bukan soal permission. Tidak ada yang perlu dicentang. |
| "`mushafs:4` berhasil membuktikan permission sudah cukup" | ✅ Benar, tapi kesimpulan turunannya salah | Masih benar bahwa permission cukup; yang salah adalah anggapan bahwa `quran_core` seharusnya ikut terbuka. |
| "Perlu tanya QF bagaimana mengakses `quran_core` di prelive" | ❌ **Tidak perlu** | Dokumentasi sudah menjawab: **pakai production**. Email draft 4 pertanyaan **dibatalkan**. |

**Nomor resource yang benar menurut dokumentasi:**

| Kebutuhan | Nomor yang saya pakai | Nomor menurut docs | Catatan |
| :-- | :-- | :-- | :-- |
| `quran_core` | `quran_core:1` | `quran_core:1` | ✅ Benar (singleton) |
| Mushaf Uthmani Hafs | `mushafs:4` | `mushafs:1` (contoh docs) & `mushafs:4` (Uthmani Hafs) | ⚠️ `mushafs:4` disebut eksplisit untuk teks Uthmani per kata. Dokumen `mushafs:1` di contoh. **Verifikasi keduanya.** |
| Terjemahan Indonesia | `translations:33` | — | ✅ Berhasil |
| Terjemahan Inggris | `translations:20` | docs menyebut `translations:19` | ⚠️ **Kemungkinan `20` memang tidak publish di prelive, bukan tidak ada.** Cek di production. |
| Chapter recitation | `chapter_recitations:7` | `chapter_recitations:159` (contoh) | ✅ Berhasil. Key = `Audio::Recitation.id`, **bukan** ID qari QDC. |
| Word transliteration | `word_by_word_transliterations:1` | `word_by_word_transliterations:60` | ⚠️ **Nomor saya salah.** Docs: production resource 60, 77.429 record. |

**Temuan arsitektural penting dari docs:**

1. **`quran_core` tidak memuat halaman.** Kutipan: *"No Mushaf-specific pages"* dan *"Unlike Mushaf page mapping, `chapters.pages` is not part of Quran core"*. Pemetaan halaman **hanya** dari `mushafs:*`. Ini memperkuat temuan 0.5.

2. **Teks Uthmani per kata dari `mushafs:4`.** Kutipan: *"For word-level Uthmani text, sync `mushafs:4` (Uthmani Hafs): its `mushaf_word` rows carry each word's Uthmani text in `text`... linked to Quran core word rows by `word_id`."* Jadi kita **wajib** sync `quran_core:1` + `mushafs:4` berpasangan.

3. **`text_indopak` deprecated.** Pakai `text_indopak_nastaleeq`, butuh font `indopak-nastaleeq-waqf-lazim-v4.2.1`. Ini memengaruhi kolom `verses.text_indopak` yang sekarang ada.

4. **Bootstrap filter mendukung multi-resource dalam satu panggilan** dengan pemisah `;`:
   ```
   resources=quran_core:1;mushafs:4;translations:33;chapter_recitations:7
   ```
   Ini mengubah desain sync worker: satu siklus = satu panggilan, bukan satu per resource.

5. **Hanya `RESOURCE_CREATE` dan `RESOURCE_INVALIDATE` yang membawa `snapshot_url`.** `RESOURCE_UPDATE` hanya penanda freshness.

6. **Kunci lokal seragam:** `(resource_group, resource_id, record_type, id)`. Berlaku untuk semua group.

7. **Snapshot tidak di-pin ke sequence.** *"Snapshots are current when fetched."* Jadi `sync_sequence` snapshot bisa > `sync_until_sequence`. Jangan pakai sequence sebagai checkpoint — hanya `next_sync_token` dari halaman terakhir.

8. **`has_more` + `next_page_url` wajib diikuti.** `next_sync_token` hanya disimpan dari halaman **terakhir**.

**Resource group yang didukung (lengkap):**
`quran_core`, `mushafs`, `translations`, `word_by_word_translations`, `word_by_word_transliterations`, `tafsirs`, `recitations`, `chapter_recitations`, `articles`.

**Implikasi strategis:**

Karena `quran_core` **tidak mungkin** ada di prelive, pilihan yang tersisa:

| Opsi | Konsekuensi |
| :-- | :-- |
| **A. Minta akses production** | Sesuai rekomendasi docs. Bisa validasi 114 surah penuh. Risiko: data production, perlu kehati-hatian ekstra. |
| **B. Bangun builder dari prelive dengan 2 surah** | Bisa menguji *kode* secara nyata, tapi tidak bisa membuktikan paritas 6.236 ayat. |
| **C. Kombinasi** | Bangun & uji kode di prelive (2 surah), lalu validasi penuh di production sebelum cutover. **Rekomendasi.** |

**KEPUTUSAN PEMILIK PRODUK (2026-10-29): Opsi A — langsung production.**

Validasi penuh dilakukan langsung di production. Tidak ada pembangunan atau pengujian kode di prelive untuk konten. Konsekuensi yang harus diterima dan dimitigasi:

| Risiko Opsi A | Mitigasi wajib |
| :-- | :-- |
| Kode builder belum pernah diuji terhadap data nyata sebelum menyentuh production | Langkah 1 (klien) tetap butuh unit test + test dengan fixture rekaman; jangan andalkan uji manual di production |
| Kesalahan query bisa membebani database production | Query validasi harus read-only, berbatas waktu, dan dijalankan di luar jam sibuk |
| Data production berubah selama validasi | Catat `sync_sequence` saat snapshot diambil sebagai titik acuan |
| Tidak ada lingkungan "latihan" | Semua uji tulis dilakukan di database **lokal** yang diisi dari snapshot production, bukan di production |

**KEPUTUSAN PEMILIK PRODUK (2026-10-29): Langkah 1 ditunda.**

Langkah 1 (config + klien QF) **tidak dikerjakan sekarang**. Semua coding menunggu akses production tersedia. Dokumen ini tetap menjadi acuan, tetapi tidak ada pekerjaan implementasi sampai akses production diberikan.

**Status blocker setelah koreksi:**

| Blocker | Status baru |
| :-- | :-- |
| `quran_core` 404 | ✅ **Terjawab** — memang tidak ada di prelive. Butuh akses production. |
| `translations:20` kosong | ⚠️ **Kemungkinan bukan blocker** — cek di production sebelum menyimpulkan. |
| `word_by_word_*:1` kosong | ⚠️ **Nomor salah** — coba ID yang disebut docs (60 untuk transliteration). |
| Prelive 2 surah | ✅ **Terjawab** — perilaku terdokumentasi, bukan bug. |

**Email draft `qf-email-blocker-quran-core.md` DIBATALKAN** karena semua pertanyaannya sudah terjawab dokumentasi. Yang masih layak ditanyakan hanya: (a) nomor resource terjemahan Inggris yang tepat, (b) apakah ada cara validasi 114 surah tanpa akses production.

**Status: Langkah 0 masih BELUM selesai.** Gerbang 0 menunggu keputusan akses production (Opsi A/B/C) dan verifikasi ID resource yang benar.

#### 0.7 Mapping 7 reciter Qurafy → `chapter_recitations` QF (TERVERIFIKASI)

Prasyarat #1 dari Langkah 0 (mapping reciter) **sudah terjawab** dengan bukti. `chapter_recitations` di prelive dipindai untuk id 1-20; 19 tersedia. Nama qari diidentifikasi dari `audio_url` chapter 1, lalu dicocokkan ke `public.reciters`.

| `public.reciters` | Name | Style | QF `chapter_recitations:{id}` | Bukti `audio_url` | Cocok |
| :-- | :-- | :-- | :-- | :-- | :-- |
| 2 | AbdulBaset AbdulSamad | Murattal | **2** | `qdc/abdul_baset/murattal/1.mp3` | ✅ |
| 3 | Abdur-Rahman as-Sudais | Murattal | **3** | `qdc/abdurrahmaan_as_sudais/murattal/1.mp3` | ✅ |
| 4 | Abu Bakr al-Shatri | Murattal | **4** | `qdc/abu_bakr_shatri/murattal/1.mp3` | ✅ |
| 6 | Mahmoud Khalil Al-Husary | Murattal | **6** | `qdc/khalil_al_husary/murattal/1.mp3` | ✅ |
| 7 | Mishari Rashid al-`Afasy | Murattal | **7** | `qdc/mishari_al_afasy/murattal/1.mp3` | ✅ |
| 9 | Mohamed Siddiq al-Minshawi | Murattal | **9** | `qdc/siddiq_minshawi/murattal/1.mp3` | ✅ |
| 12 | Mahmoud Khalil Al-Husary | Muallim | **12** | `qdc/khalil_al_husary/muallim/1.mp3` | ✅ |

**Catatan penting:**

- ID `chapter_recitations` **kebetulan sama** dengan `public.reciters.id` untuk ketujuh qari. **Jangan diandalkan** — simpan sebagai kolom mapping eksplisit (`public.reciters.qf_chapter_recitation_id`) supaya tidak rapuh.
- **Jebakan yang harus dihindari:** `chapter_recitations:8` (`siddiq_al-minshawi/mujawwad`) vs `:9` (`siddiq_minshawi/murattal`). Lokal hanya punya **Murattal** → pakai **9**. `chapter_recitations:1` (Abdul Baset **Mujawwad**) vs `:2` (Murattal) — lokal hanya Murattal → pakai **2**.
- `chapter_recitations:15` hanya 115 record dan `:20` hanya 118 — **tidak lengkap**, jangan dipakai.
- Jumlah record valid: 6.349-6.364 (variasi wajar karena segmen timing). Lokal punya 798 baris `surah_audio_timings` = 7 × 114 → jumlah chapter cocok.

**Prasyarat #1: SELESAI.**

#### 0.8 Endpoint QF yang dipanggil Qurafy (hanya 3)

| # | Endpoint | Kapan dipanggil |
| :-- | :-- | :-- |
| 1 | `POST {QURAN_API_AUTH_URL}/oauth2/token` (`grant_type=client_credentials&scope=content`) | Saat token belum ada / hampir kedaluwarsa (~1 jam) |
| 2 | `GET {QURAN_API_BASE_URL}/resources/sync` | 1× per siklus + halaman lanjutan bila `has_more` |
| 3 | `GET .../resources/snapshots/{group}/{id}` | Hanya saat bootstrap, `RESOURCE_CREATE`, atau `RESOURCE_INVALIDATE` |

**Tiga variasi `/resources/sync`:**

```
# bootstrap pertama
?bootstrap=true&resources=<filter>&per_page=100

# halaman berikutnya — pakai next_page_url APA ADANYA, jangan dimodifikasi
<next_page_url>

# sync rutin
?sync_token=<next_sync_token>&resources=<filter yang sama>&per_page=100
```

**Yang TIDAK dipanggil setelah cutover:**

| Tidak dipanggil | Alasan |
| :-- | :-- |
| `api.quran.com/api/v4/verses/by_chapter/{n}` | Sumber seeder lama — dihapus |
| `api.qurancdn.com` | Sumber pihak ketiga — dihapus |
| `verses.quran.com` (unduh audio) | Hanya `audio_url` disimpan sebagai teks; file di-stream klien |
| Tafsir, artikel, search, bookmark, user | Di luar cakupan |

**Builder Layer B tidak memanggil QF sama sekali.** Ia hanya membaca `qf_raw.*` dan menulis `quran.*`.

**Filter resource final:**

```
quran_core:1;mushafs:4;translations:33;translations:20
;chapter_recitations:2;chapter_recitations:3;chapter_recitations:4
;chapter_recitations:6;chapter_recitations:7;chapter_recitations:9
;chapter_recitations:12;word_by_word_translations:100
;word_by_word_transliterations:60
```

Tanpa spasi, dipisah `;`. Frekuensi aman 24 jam (batas terms: 7 hari).

**Aturan token/cursor:**

| Hal | Aturan |
| :-- | :-- |
| `next_sync_token` | Simpan **hanya dari halaman terakhir**. Ini satu-satunya checkpoint. |
| `sync_sequence` / `sync_until_sequence` | **Jangan** dipakai sebagai checkpoint |
| `next_page_url` | Pakai apa adanya |
| Penyimpanan token | Di database (mis. `qf_raw.sync_state`), **terpisah per environment**. Worker bisa restart. |
| Environment | Token prelive dan production **wajib** terpisah |

**PITFALL KRITIS — resolve path relatif:**

`snapshot_url` dan `next_page_url` adalah path relatif (`/api/v4/...`). Base URL sudah memuat `/content/api/v4`, jadi path **harus** di-prefix `origin + "/content"`:

```go
// BENAR
full := origin + "/content" + snapshotURL   // https://apis.quran.foundation/content/api/v4/...

// SALAH — menghasilkan /content/api/v4/content/api/v4/... → 404
full := baseURL + snapshotURL
```

Kesalahan ini sempat membuat **semua** snapshot production tampak 404 saat verifikasi. Wajib ada satu fungsi `resolveRelativePath()` dan unit test-nya.

#### 0.9 Verifikasi production — LULUS

Tanggal: 2026-10-29. Perintah: `go run ./cmd/qf-poc verify`.

`quran_core:1` → **90.345 record**, cocok **100%** dengan kontrak dokumentasi QF:

| `record_type` | Hasil | Kontrak docs | |
| :-- | :-- | :-- | :-- |
| `chapter` | 114 | 114 | ✅ |
| `verse` | 6.236 | 6.236 | ✅ |
| `word` | 83.665 | 83.665 | ✅ |
| `juz` | 30 | 30 | ✅ |
| `hizb` | 60 | 60 | ✅ |
| `rub_el_hizb` | 240 | 240 | ✅ |
| **Total** | **90.345** | — | ✅ |

`schema_version: 1`, `sync_sequence: 548697`.

Bentuk record `verse` nyata:

```json
{"id":1,"chapter_id":1,"verse_number":1,"verse_index":1,"verse_key":"1:1",
 "text_uthmani":"بِسْمِ ٱللَّهِ ٱلرَّحْمَـٰنِ ٱلرَّحِيمِ",
 "juz_number":1,"hizb_number":1,"rub_el_hizb_number":1,"ruku_number":1,
 "surah_ruku_number":1,"manzil_number":1,"sajdah_type":null,"sajdah_number":null,
 "words_count":4,...}
```

**Resource yang TERSEDIA di production:**

| Resource | Keterangan |
| :-- | :-- |
| `quran_core:1` | 90.345 record |
| `mushafs:1`, `mushafs:2`, `mushafs:4` | `mushafs:4` = Uthmani Hafs, 604 halaman |
| `translations:19`, `translations:20`, `translations:33`, `translations:84` | **`translations:20` tersedia di production** (tidak di prelive) |
| `chapter_recitations:2,3,4,6,7,9,12` | Tujuh qari Qurafy |
| `word_by_word_transliterations:60` | 77.429 record per docs |
| `tafsirs:169` | Sudah disinkronkan (migrasi 0052) |

**Resource yang TIDAK tersedia** (ID belum ditemukan): `mushafs:3`, `translations:131`, `word_by_word_translations:1/2/3/57`.

**Yang masih terbuka sebelum Langkah 1:**

| Item | Status |
| :-- | :-- |
| ID `word_by_word_translations` yang benar | ✅ **Ditemukan — lihat §0.10** |
| Verifikasi paritas 6.236 ayat vs `public.verses` | ✅ **LULUS — lihat §0.11** |
| Rotasi client secret production | ⏸ Direncanakan setelah fitur berjalan sukses |

#### 0.10 `word_by_word_translations` — ID ditemukan (ID 100 untuk Indonesia)

ID 1/2/3/57 kosong. Pemindaian id 1-120 di production menghasilkan 4 resource:

| ID | Bahasa | Record | Sampel `text` |
| :-- | :-- | :-- | :-- |
| 59 | english | 88.244 | "In (the) name" |
| 99 | bengali | 83.666 | "নামে" |
| **100** | **indonesian** | **83.666** | **"dengan nama"** |
| 104 | urdu | 83.665 | "ساتھ نام" |

**Dipakai: `word_by_word_translations:100`** untuk terjemahan per kata Indonesia.

**Selisih record 83.666 vs 83.665 — SUDAH DIJELASKAN (jangan diasumsikan duplikat):**

Join `word_by_word_translations:100.word_id` dengan `quran_core:1` word `id`:

| Pemeriksaan | Hasil |
| :-- | :-- |
| `word_id` unik di terjemahan | 83.666 (0 duplikat) |
| Word di `quran_core` | 83.665 |
| Terjemahan **tanpa pasangan** di core | **2** (`word_id` 50064 "para Rasul", 77955 "Ilyas") |
| Word di core **tanpa terjemahan** | **1** |
| `word_id` min/max | 1 / 88.246 (range lebih lebar dari core) |

**Implikasi untuk Layer B (Langkah 5):**

- Gunakan **`LEFT JOIN`** dari `quran_core` word ke terjemahan, **bukan `INNER JOIN`**. Dengan `INNER JOIN`, 1 kata akan hilang dari read model.
- 2 baris terjemahan tanpa pasangan harus **dibuang** saat build, tapi **tidak** dianggap error — bisa jadi sisa data historis QF.
- Tambahkan assertion di builder: `jumlah word core = jumlah word di quran.words` (83.665). Kalau berbeda, build gagal.

Filter resource final diperbarui:

```
quran_core:1;mushafs:4;translations:33;translations:20
;chapter_recitations:2;chapter_recitations:3;chapter_recitations:4
;chapter_recitations:6;chapter_recitations:7;chapter_recitations:9
;chapter_recitations:12;word_by_word_translations:100
;word_by_word_transliterations:60
```

#### 0.11 Paritas 6.236 ayat — LULUS SEMPURNA

Snapshot production `quran_core:1` dibandingkan baris-per-baris dengan `public.verses` lokal.

| # | Query | Hasil | Harapan | |
| :-- | :-- | :-- | :-- | :-- |
| 1 | `total_qf` | 6.236 | 6.236 | ✅ |
| 2 | **`beda_id`** (inti Opsi A) | **0** | 0 | ✅ |
| 3 | Ayat QF tidak ada di lokal | **0** | 0 | ✅ |
| 4 | Ayat lokal tidak ada di QF | **0** | 0 | ✅ |
| 5 | `beda_juz` | **0** | 0 | ✅ |
| 6 | `beda_surah` | **0** | 0 | ✅ |
| 7 | `beda_nomor_ayat` | **0** | 0 | ✅ |
| 8 | `surah_beda_jumlah` | **0** | 0 | ✅ |
| 9 | `distinct_juz` | 30 (1..30) | 30 | ✅ |
| 10 | ID kontigu 1..6236 | `kontigu=t`, `mulai_1=t` | ya | ✅ |

**Sampel titik tengah Quran:**

| `verse_key` | QF `id` | Lokal `id` | QF juz | Lokal juz |
| :-- | :-- | :-- | :-- | :-- |
| 2:255 | 262 | 262 | 3 | 3 |
| 18:10 | 2150 | 2150 | 15 | 15 |
| 36:1 | 3706 | 3706 | 22 | 22 |
| 55:1 | 4902 | 4902 | 27 | 27 |
| 114:6 | **6236** | **6236** | 30 | 30 |

**KEPUTUSAN 3.1 (Opsi A: `id` = indeks global 1..6236) TERBUKTI 100%.** Bukan lagi asumsi, bukan sampel 4,7%. Seluruh 6.236 ayat identik.

Konfirmasi tambahan: pengguna juga memverifikasi di DB UAT (`6236 | 1 | 6236 | true`) — hasil identik dengan lokal.

#### 0.11b Verifikasi ulang paritas ayat — 2026-10-29

§0.11 dibuktikan dengan skrip ad-hoc. Bagian ini mengulanginya lewat alat yang bisa dijalankan siapa pun, dan menambahkan uji bahwa alatnya memang bisa gagal.

**Metode:** `go run ./cmd/qf-poc parity` — mengambil snapshot production `quran_core:1`, mengurutkan `(chapter_id, verse_number)`, join ke `public.verses` lewat `verse_key`, lalu menghitung selisih. Keluar dengan kode 1 kalau ada selisih, sehingga bisa dipakai sebagai gerbang otomatis.

| Pemeriksaan | Hasil | Harapan | |
| :-- | :-- | :-- | :-- |
| `total ayat QF` | 6.236 | 6.236 | ✅ |
| `total ayat lokal` | 6.236 | 6.236 | ✅ |
| **`beda_id`** (inti Opsi A) | **0** | 0 | ✅ |
| `beda_surah` | 0 | 0 | ✅ |
| `beda_nomor_ayat` | 0 | 0 | ✅ |
| Ayat QF tidak ada di lokal | 0 | 0 | ✅ |
| Ayat lokal tidak ada di QF | 0 | 0 | ✅ |
| `id` QF tidak kontigu 1..N | 0 | 0 | ✅ |

Sampel titik tengah, sama dengan §0.11 dan hasilnya identik:

| `verse_key` | QF `id` | Lokal `id` |
| :-- | :-- | :-- |
| 2:255 | 262 | 262 |
| 18:10 | 2150 | 2150 |
| 36:1 | 3706 | 3706 |
| 55:1 | 4902 | 4902 |
| 114:6 | 6236 | 6236 |

**Uji negatif (memastikan alat bisa gagal):** di dalam satu transaksi, `verses.verse_number` untuk `id=262` diubah menjadi `256`. Query SQL yang sama melaporkan `selisih = 2`, lalu `ROLLBACK`. Setelah rollback, `2:255` kembali pada `id=262` dan selisih kembali 0. Tanpa uji ini, "selisih 0" tidak membedakan antara data yang benar dan query yang tidak membandingkan apa pun.

**Metode kedua:** query SQL asli dari Langkah 2 dijalankan langsung ke database — hasil `0`. Dua jalur berbeda (Go dan SQL) sepakat.

**Kesimpulan: gerbang 2 LULUS ulang. Opsi A tetap berlaku. Tidak ada perubahan pada `group.sql`, `scripts/refill_user_analytics.sql`, atau aritmetika `id` di `pkg/quran`.**

#### 0.12 Paritas halaman — **SELESAI. Mushaf acuan = `mushafs:2` (QCF V1). `verses.page_number` lokal SALAH 56 ayat.**

> **KOREKSI FINAL.** Bagian ini sempat menyimpulkan dua hal yang salah: (1) bahwa acuan adalah `mushafs:4`, (2) bahwa yang salah adalah `surahs.end_page`. **Keduanya tidak benar.** Akar masalah sebenarnya adalah **parameter `word_fields` di seeder lama**.

**AKAR MASALAH — dibuktikan dengan isolasi parameter ke `api.quran.com`:**

Seeder lama (`cmd/seed_quran/main.go:281`) meminta `word_fields=text_uthmani,text_indopak,text_imlaei,text_qpc_hafs,location`. Ternyata **`api.quran.com` mengembalikan `page_number` berbeda tergantung `word_fields` yang diminta.**

Diuji langsung untuk surah 94 (`94:3` → halaman):

| Request | `94:3` → `page_number` |
| :-- | :-- |
| Tanpa `word_fields` | **596** |
| `word_fields=text_qpc_hafs` | **597** |
| `word_fields=text_uthmani` | **597** |
| `word_fields=text_indopak` | **597** |
| `word_fields=text_imlaei` | **597** |
| `word_fields=text_uthmani_simple` | **596** |

**Diuji menyeluruh ke seluruh 114 surah:**

| Varian `word_fields` | Ayat berbeda dari default |
| :-- | :-- |
| `text_qpc_hafs` | **56** |
| `text_uthmani` | **56** |
| `text_indopak` | **56** |
| `text_imlaei` | **56** |
| `text_uthmani_simple` | **0** |
| (tanpa `word_fields`) | acuan |

**`juz_number` TIDAK terpengaruh** — diuji 114 surah: `juz_number beda = 0`. Hanya `page_number` yang berubah. Artinya kerusakan terbatas pada pembagian halaman, tidak menyentuh juz.

**Penjelasan:** meminta `word_fields` teks per-kata (Uthmani/Indopak/Imlaei/QPC) membuat API memakai tata letak **Madani**. Tanpa itu, API memakai tata letak **QCF V1**. Keduanya 604 halaman, tapi 56 ayat berpindah halaman.

**Re-seed membuktikan data tidak basi.** `make seed-quran` dijalankan ulang, sukses tanpa error, hasil: **0 baris berubah**. Data lama identik dengan hasil seeder — artinya seeder memang menghasilkan angka itu, bukan data usang.

**Verifikasi silang — halaman 596:**

| Sumber | Isi halaman 596 | Tata letak |
| :-- | :-- | :-- |
| `api.quran.com` `/by_page/596` (default) | `92:15` .. `94:8` (26 ayat) | **QCF V1** ✅ |
| `QF mushafs:2` (QCF V1) | `92:15` .. `94:8` (26 ayat) | **QCF V1** ✅ |
| `QF mushafs:4` | `92:10` .. `94:2` (25 ayat) | Madani |
| `public.surahs` (114/114 cocok) | — | **QCF V1** ✅ |
| `public.verses.page_number` | 56 ayat beda | Madani ❌ |
| `pkg/quran/page_data.go` | `mushafs:4` beda 0 | Madani ❌ |

**Tiga sumber sepakat: `api.quran.com` default = `mushafs:2` = `public.surahs`.**

**Metode: menelusuri sumber data asli seeder, bukan membandingkan antar-QF.**

Seeder lama (`cmd/seed_quran/main.go:281`) mengambil data dari:

```
https://api.quran.com/api/v4/verses/by_chapter/{n}?fields=...,page_number,...
```

**Ini sumber kebenaran yang sebenarnya** — endpoint yang dipakai Qurafy sejak awal.

**Hasil query langsung ke `api.quran.com` (2026-10-29):**

| Halaman 596 | Isi |
| :-- | :-- |
| `api.quran.com` `/verses/by_page/596` | `92:15` .. **`94:8`** (26 ayat) |
| `QF mushafs:2` (QCF V1) | `92:15` .. **`94:8`** (26 ayat) — **IDENTIK** ✅ |
| `QF mushafs:4` | `92:10` .. `94:2` (25 ayat) — berbeda |

**`api.quran.com` = `mushafs:2` (QCF V1).** Bukan `mushafs:4`.

**Enam surah yang diperdebatkan — menurut `api.quran.com`:**

| Surah | `api.quran.com` | `mushafs:2` | Lokal `surahs` | Lokal `verses.page_number` |
| :-- | :-- | :-- | :-- | :-- |
| 80 | [585,585] | [585,585] | [585,585] ✅ | **585-586** ❌ |
| 84 | [589,589] | [589,589] | [589,589] ✅ | **589-590** ❌ |
| 88 | [592,592] | [592,592] | [592,592] ✅ | **592-593** ❌ |
| 90 | [594,594] | [594,594] | [594,594] ✅ | **594-595** ❌ |
| 94 | [596,596] | [596,596] | [596,596] ✅ | **596-597** ❌ |
| 96 | [597,597] | [597,597] | [597,597] ✅ | **597-598** ❌ |

**Pemilik produk juga mengonfirmasi dari mushaf fisik: Asy-Syarh hanya halaman 596.** Sesuai `api.quran.com`.

**TINGKAT KERUSAKAN: `verses.page_number` lokal menyimpang dari `api.quran.com` pada 56 ayat di 20 surah:**

| Surah | Ayat beda | Surah | Ayat beda |
| :-- | :-- | :-- | :-- |
| 5 | 3 | 88 | 4 |
| 6 | 1 | 89 | 1 |
| 55 | 5 | 90 | 2 |
| 68 | 1 | 92 | 5 |
| 69 | 1 | **94** | **6** |
| 70 | 1 | **96** | **7** |
| 74 | 1 | 98 | 2 |
| 79 | 1 | 100 | 4 |
| **80** | **2** | **84** | **1** |
| 83 | 3 | 87 | 5 |
| **TOTAL** | | | **56 ayat** |

**Yang BENAR dan yang SALAH:**

| Sumber | Status |
| :-- | :-- |
| `public.surahs.start_page`/`end_page` | ✅ **BENAR** — cocok 114/114 dengan `mushafs:2` |
| `public.verses.page_number` | ❌ **SALAH** — 56 ayat menyimpang dari sumber aslinya |
| `pkg/quran/page_data.go` | ❌ **SALAH** — dibuat untuk Madani (`mushafs:4`), bukan acuan Qurafy |
| `pkg/quran/metadata.go` | ✅ **BENAR** (mengikuti `surahs`) |
| `api.quran.com` / `mushafs:2` (QCF V1) | ✅ **ACUAN** |

**Catatan penting tentang `page_data.go`:** dokumentasi proyek sendiri menyebut `pageStart` sebagai *"Standar Mushaf Madani"* (`docs/documentations/quran-metadata-architecture.md:25`). Ternyata **acuan yang dipakai Qurafy bukan Madani** — ini sumber drift-nya.

**DAMPAK KE KEPUTUSAN — D5 DIBATALKAN, diganti D5-baru:**

| Item | Keputusan |
| :-- | :-- |
| ~~D5: perbaiki `surahs.end_page` 6 surah~~ | ❌ **DIBATALKAN** — `surahs` sudah benar |
| `pkg/quran/metadata.go` | ✅ **TIDAK diubah** — sudah benar |
| **`mushafs:4` sebagai acuan 3.2** | ❌ **SALAH** — ganti ke **`mushafs:2`** |
| **D5-baru: `verses.page_number`** | ⚠️ **56 ayat harus dikoreksi** dari `mushafs:2` |
| **D5-baru: `pkg/quran/page_data.go`** | ⚠️ **604 baris harus diganti** dari `mushafs:2` |
| Test regresi | Wajib: `page_number` tiap ayat = `mushafs:2` |

**KEPUTUSAN 3.2 DIREVISI:**

- ❌ Lama: "`mushafs:4` (Uthmani Hafs) 604 Madani, dibuktikan cocok dengan `page_data.go`"
- ✅ **Baru: `mushafs:2` (QCF V1) — acuan pembagian halaman Qurafy**

**Pekerjaan di Langkah 5 (menggantikan D5 lama):**

1. Rakit `quran.verses.page_number` dari **`mushafs:2`**, bukan `mushafs:4`.
2. Ganti `pkg/quran/page_data.go` (604 baris) dengan hasil turunan `mushafs:2`.
3. `public.surahs` **tidak diubah** — sudah benar.
4. Test regresi: `end_page` tiap surah = `max(verses.page_number)`, dan `pageStart` konsisten dengan `mushafs:2`.
5. Jangan pakai `mushafs:4` untuk apa pun terkait halaman.

**Risiko yang harus disadari:** 56 ayat berpindah halaman. Data pengguna yang menyimpan halaman turunan (`user_daily_reading_stats.total_pages_read`, `user_saved_verses.page_number`, `daily_verses`) dibuat dari data yang salah. Perlu keputusan terpisah: apakah data historis pengguna dikoreksi atau dibiarkan.


#### 0.13 Verifikasi 3.2 — `page_data.go` = `mushafs:4`, BUKAN acuan Qurafy

Keputusan 3.2 menyebut tiga sumber pembagian halaman. Ketiganya sudah diuji, dan hasilnya **menyingkap drift**:

| Sumber | Cocok dengan |
| :-- | :-- |
| `pkg/quran/page_data.go` (`pageStart[604]`) | **`mushafs:4`** (Madani) |
| `mushafs:4` (`mushaf_page.first_verse_id` → `quran_core` verse) | — |
| `public.surahs.start_page`/`end_page` | **`mushafs:2`** (QCF V1) |
| `api.quran.com` (sumber seeder) | **`mushafs:2`** (QCF V1) |

**Perbandingan `page_data.go` vs `mushafs:4`: `BEDA = 0` untuk seluruh 604 halaman.**

Artinya `page_data.go` **konsisten dengan `mushafs:4`** — tapi `mushafs:4` **bukan** acuan yang dipakai Qurafy (lihat §0.12). `api.quran.com` dan `public.surahs` keduanya memakai **QCF V1 (`mushafs:2`)**.

Dokumentasi proyek sendiri menyebut `pageStart` sebagai *"Standar Mushaf Madani"* (`docs/documentations/quran-metadata-architecture.md:25`) — di sinilah drift-nya berasal.

**KEPUTUSAN 3.2 DIREVISI:** acuan halaman = **`mushafs:2` (QCF V1, "Medina Mushaf")**.

`pkg/quran/page_data.go` **harus diganti** di Langkah 5 — **25 dari 604 baris** (D5b, daftar di §0.16b). Bukan seluruh file.

`mushafs:4` **tetap dipakai** untuk hal lain: teks Uthmani per kata (`mushaf_word`). **Jangan** pakai untuk pembagian halaman.

#### 0.14 Temuan kritis 3.3: footnote mengubah pool hikmah

Ini temuan yang **belum ada di dokumen** dan **mengubah keputusan 3.3**.

**Fakta:** `translations:33` menanam footnote sebagai markup di dalam `text`:

```json
{"verse_key":"1:4",
 "text":"Pemilik hari pembalasan.<sup foot_note=319766>1</sup>",
 "foot_notes":[{"id":319766,"text":"Yaumiddīn (hari pembalasan), hari waktu
   manusia menerima pembalasan amalnya, baik atau buruk..."}]}
```

**825 dari 6.236 ayat** punya `foot_notes`. Markup `<sup foot_note=…>n</sup>` ikut terhitung dalam `char_length(text)`.

**Akibatnya pool hikmah bergeser:**

| Ukuran | Lokal sekarang | Dari QF mentah | Selisih |
| :-- | :-- | :-- | :-- |
| Pool hikmah (40-300 char) | **5.163** | **5.137** | **-26** |
| Ayat masuk pool QF, tidak di lokal | — | 21 | |
| Ayat masuk pool lokal, tidak di QF | — | 47 | |
| `char_length` berbeda | — | 1.335 dari 6.236 | |

Contoh pergeseran:

| `verse_key` | Lokal | QF | Penyebab |
| :-- | :-- | :-- | :-- |
| 1:4 | 24 char (di luar pool) | 53 char (masuk pool) | +29 char markup `<sup …>1</sup>` |
| 10:28 | 296 char (masuk pool) | 325 char (keluar pool) | terjemahan QF lebih panjang |

**Ini berdampak langsung ke `CountHikmahVersePool` dan `GetHikmahVersePoolEntry`:** kumpulan ayat kandidat berubah, sehingga ayat harian yang dipilih bisa berbeda dari sekarang.

**KEPUTUSAN YANG HARUS DIAMBIL SEBELUM LANGKAH 5:**

Pilih satu:

| Opsi | Caranya | Konsekuensi |
| :-- | :-- | :-- |
| **A. Simpan teks bersih** | Buang markup `<sup …>n</sup>` saat build `quran.translations`, footnote disimpan terpisah di kolom/tabel sendiri | Pool hikmah mendekati sekarang; teks yang ditampilkan ke pengguna bersih; **footnote tetap tersedia** untuk fitur yang butuh |
| **B. Simpan teks mentah** | Simpan apa adanya termasuk markup | Pool bergeser -26 ayat; UI harus meng-parse `<sup>` sendiri; kontrak API `translation_id` berubah bentuk |
| **C. Bekukan pool** | Bekukan `daily_verses` yang sudah terbit; pool baru hanya untuk tanggal baru | Data pengguna tidak berubah, tapi dua definisi pool hidup berdampingan |

**Rekomendasi: Opsi A.** Alasannya:
1. `public.verses.translation_id` sekarang **tidak** mengandung markup — kalau QF disimpan mentah, kontrak API berubah dan klien harus parse HTML.
2. Footnote tetap tersimpan, jadi fitur tafsir/catatan bisa memakainya nanti.
3. Pool hikmah jadi paling dekat dengan sekarang, mengurangi risiko perubahan perilaku.

Kalau Opsi A dipilih, `char_length` harus dihitung dari **teks bersih**, dan 3.3 perlu diperbarui: `CountHikmahVersePool` memfilter `char_length(quran.translations.text_clean)`.

**Catatan keputusan 3.4:** `daily_verses.push_body` dan `notification_items.body` juga akan menerima teks **dengan footnote**. Kalau Opsi A dipilih, keduanya memakai teks bersih — sesuai keputusan pemilik produk sebelumnya bahwa `daily_verses` cukup menyimpan `push_title`/`push_body`.

#### 0.15 Audit kelengkapan kolom: sumber QF untuk setiap kolom `public.verses`

Audit akhir untuk memastikan **tidak ada kolom yang terlewat** sebelum Langkah 1.

| Kolom `public.verses` | Sumber QF | Status |
| :-- | :-- | :-- |
| `id` | `quran_core:1` verse `id` | ✅ Terbukti identik 6.236/6.236 (§0.11) |
| `surah_id` | verse `chapter_id` | ✅ `beda_surah = 0` |
| `verse_number` | verse `verse_number` | ✅ `beda_nomor_ayat = 0` |
| `verse_key` | verse `verse_key` | ✅ Kunci join utama |
| `juz_number` | verse `juz_number` | ✅ `beda_juz = 0` |
| `page_number` | `mushafs:4` `mushaf_page` | ✅ `beda_halaman = 0` (§0.12) |
| `text_uthmani` | verse `text_uthmani` | ✅ Tersedia |
| `translation_id` | `translations:33` `text` | ⚠️ **Perlu teks bersih** (§0.14) |
| `translation_en` | `translations:20` `text` | ⚠️ Tersedia, **footnote sama** |
| `words` (JSONB) | `quran_core` word + `mushafs:4` `mushaf_word` + `word_by_word_translations:100` | ⚠️ Perlu dirakit, lihat di bawah |
| `transliteration` | `word_by_word_transliterations:60` | ⚠️ Perlu dirakit per ayat |
| `text_uthmani_simple` | **belum jelas** | ❌ Tidak ada padanan langsung di docs |
| `text_uthmani_tajweed` | `quran_core` word `text_uthmani_tajweed` | ⚠️ Per kata, bukan per ayat |
| `text_indopak` | `quran_core` word `text_indopak` (deprecated) | ⚠️ Pakai `text_indopak_nastaleeq` |
| `text_imlaei` | `quran_core` word `text_imlaei` | ⚠️ Per kata |
| `text_imlaei_simple` | **belum jelas** | ❌ Tidak ada padanan |
| `text_qpc_hafs` | `mushafs:4` `mushaf_word` `text` | ✅ Tersedia per kata |
| `created_at` | lokal | ✅ Tidak berubah |

**Kolom yang belum punya padanan jelas di dokumentasi: `text_uthmani_simple` dan `text_imlaei_simple`.** Tapi setelah ditelusuri, keduanya **dipakai di kode** dan **keduanya terisi penuh** di lokal — jadi tidak boleh dibuang.

**Bukti pemakaian di kode (tidak bisa dibuang begitu saja):**

| Lokasi | Pemakaian |
| :-- | :-- |
| `internal/quran/usecase/reader.go:345,357` | Mengisi response API `textUthmaniSimple` / `textImlaeiSimple` |
| `internal/quran/entity/entity.go:35,39` | Field entity |
| `internal/savedverse/...` (7 tempat) | Dipakai saat menyimpan ayat |
| `db/queries/quran.sql`, `saved_verses.sql` | Kolom di SELECT |
| `cmd/seed_quran/main.go` | Mengisi dari seeder lama |

**Data lokal terisi penuh — bukan string kosong:**

| Kolom | Terisi |
| :-- | :-- |
| `text_uthmani_simple` | 6.236 / 6.236 |
| `text_imlaei_simple` | 6.236 / 6.236 |
| `text_uthmani_tajweed` | 6.236 |
| `text_indopak` | 6.236 |
| `text_imlaei` | 6.236 |
| `text_qpc_hafs` | 6.236 |

**Sifat data (dari sampel 1:1):**

```
text_uthmani        : بِسْمِ ٱللَّهِ ٱلرَّحْمَـٰنِ ٱلرَّحِيمِ   ← ada harakat, style Uthmani
text_uthmani_simple : بسم الله الرحمن الرحيم                    ← TANPA harakat
text_imlaei         : بِسْمِ اللَّهِ الرَّحْمَٰنِ الرَّحِيمِ     ← ada harakat, style Imlaei
text_imlaei_simple  : بسم الله الرحمن الرحيم                    ← TANPA harakat
```

Catatan: `text_uthmani_simple` dan `text_imlaei_simple` **isinya sama** (tanpa harakat), hanya berbeda gaya sebelumnya. `text_uthmani <> text_uthmani_simple` untuk 6.236 ayat; `text_imlaei = text_imlaei_simple` hanya untuk 20 ayat. Jadi memang dua varian yang berbeda.

**Padanan dari QF:**

| Kolom lokal | Padanan QF | Cara |
| :-- | :-- | :-- |
| `text_uthmani` | `quran_core` verse `text_uthmani` | ✅ langsung |
| `text_imlaei` | `quran_core` word `text_imlaei`, dirakit per ayat | ⚠️ **harus buang nomor ayat di akhir** |
| `text_qpc_hafs` | `mushafs:4` `mushaf_word.text`, dirakit | ✅ per kata |
| `text_indopak` | `quran_core` word `text_indopak_nastaleeq` | ⚠️ `text_indopak` deprecated |
| `text_uthmani_tajweed` | `quran_core` word `text_uthmani_tajweed` | ⚠️ mengandung markup `<rule class=...>` |
| `text_uthmani_simple` | **tidak ada padanan langsung** | **hilangkan harakat dari `text_uthmani`** |
| `text_imlaei_simple` | **tidak ada padanan langsung** | **hilangkan harakat dari `text_imlaei`** |

**KUTIPAN DOKUMENTASI QF:** *"`text_imlaei` is the word text in the Imla'i (simple) script."* Jadi `text_imlaei` QF = **Imla'i**, bukan "simple tanpa harakat". Keduanya harus dibedakan.

**MASALAH YANG DITEMUKAN PADA RAKITAN `text_imlaei`:**

Hasil rakit `text_imlaei` per ayat dari word QF **menambahkan nomor ayat di akhir**:

```
1:1   → بِسْمِ اللَّهِ الرَّحْمَٰنِ الرَّحِيمِ ١        ← ada "١"
1:4   → مَالِكِ يَوْمِ الدِّينِ ٤                      ← ada "٤"
2:255 → ... وَهُوَ الْعَلِيُّ الْعَظِيمُ ٢٥٥           ← ada "٢٥٥"
114:6 → مِنَ الْجِنَّةِ وَالنَّاسِ ٦                    ← ada "٦"
```

Nomor ayat itu adalah **word record dengan `char_type_name` berbeda** (bukan `word`). Saat merakit, **filter hanya `char_type_name = 'word'`**, jangan ambil semua record.

**Keputusan yang masih perlu diambil untuk dua kolom `_simple`:**

| Opsi | Caranya | Risiko |
| :-- | :-- | :-- |
| **A. Turunkan di builder** | Buang harakat dari `text_uthmani` / `text_imlaei` saat build | Perlu daftar karakter harakat yang lengkap; risiko salah buang |
| **B. Kosongkan** | Biarkan string kosong; API sudah punya guard `if != ""` | Klien yang bergantung pada field ini akan kehilangan data |
| **C. Sisakan data lama** | Jangan migrasikan dua kolom ini; pertahankan nilai seeder | Melanggar prinsip "semua konten QF dari Content Sync" |

**Rekomendasi: Opsi A**, karena `reader.go` mengirim field ini ke klien. Tapi perlu **verifikasi terpisah** bahwa normalisasi harakat menghasilkan teks yang sama dengan data lama.


**Struktur `words` JSONB lokal (hanya 4 field per kata):**

```json
{"position":1, "translation":{"text":"In (the) name"},
 "charTypeName":"word", "qpcUthmaniHafs":"بِسْمِ"}
```

Total word lokal: **83.665** — **identik** dengan `quran_core` word count. Tidak ada kata yang hilang.

**Pemetaan rakitan `words` untuk Layer B:**

| Field JSONB | Sumber | Catatan |
| :-- | :-- | :-- |
| `position` | `quran_core` word `position` | ✅ |
| `translation.text` | `word_by_word_translations:100` `text` | ⚠️ Pakai **`LEFT JOIN`** ke `word_id` (§0.10: 2 orphan, 1 tanpa terjemahan) |
| `charTypeName` | `quran_core` word `char_type_name` | ✅ |
| `qpcUthmaniHafs` | `mushafs:4` `mushaf_word` `text` | ✅ docs: "text_uthmani per kata" |

Catatan: **SUDAH DIPUTUSKAN (D4)** — `words[].translation.text` tetap **Inggris**
(resource 59) demi kompatibilitas klien, dan `words[].translation.textId`
ditambahkan berisi **Indonesia** (resource 100). Diterapkan di
`internal/quran/build/verses.go`.

#### 0.16 Paritas audio `surah_audio_timings` — LULUS SEMPURNA

`chapter_recitations:*` diuji untuk 7 qari. Distribusi record: 114 `chapter_audio_file` + 6.236 `audio_segment`.

Rekonstruksi `surah_audio_timings` dari QF:

| Kolom lokal | Sumber QF |
| :-- | :-- |
| `reciter_id` | `reciters.qf_chapter_recitation_id` |
| `surah_id` | `chapter_audio_file.chapter_id` |
| `audio_url` | `chapter_audio_file.audio_url` |
| `duration_ms` | `chapter_audio_file.duration_ms` |
| `verse_timings` | agregasi `audio_segment` per chapter |

Hasil perbandingan:

| Pemeriksaan | Hasil |
| :-- | :-- |
| Baris QF vs lokal | **798 vs 798** (7×114) ✅ |
| `beda_url` | **0** ✅ |
| `beda_durasi` | **0** ✅ |
| `beda_jumlah_segmen` | **0** ✅ |

**KEPUTUSAN AUDIO TUNTAS.** `surah_audio_timings` bisa direkonstruksi **1:1** tanpa kehilangan data. Bentuk `audio_segment` sudah memuat `verse_key`, `timestamp_from`, `timestamp_to`, `duration`, dan `segments` (word-level) — persis yang dibutuhkan `verse_timings`.

### 0.16b AUDIT MENYELURUH pembagian halaman — mushaf `mushafs:2`

Dijalankan 2026-10-29 atas permintaan pemilik produk setelah konfirmasi mushaf fisik. **Mushaf acuan DIKUNCI: `mushafs:2` (QCF V1, "Medina Mushaf", 604 halaman).**

Tabel acuan dibangun ulang langsung dari `mushafs:2` di production, lalu divalidasi:

| Validasi tabel acuan | Hasil |
| :-- | :-- |
| Jumlah halaman | **604** ✅ |
| Total ayat | **6.236** ✅ |
| Urutan naik (tidak mundur) | **ya** ✅ |
| Halaman kontigu (tanpa celah) | **ya** ✅ |

**Hasil audit terhadap SEMUA komponen yang menyimpan/menghitung halaman:**

| # | Komponen | Cakupan | Salah | Status |
| :-- | :-- | :-- | :-- | :-- |
| A | `pkg/quran/page_data.go` | 604 baris | **25** | ❌ Perbaiki |
| B | `public.surahs.start_page`/`end_page` | 114 surah | **0** | ✅ Benar |
| C | `pkg/quran/metadata.go` tabel `surahs` | 114 surah | **0** | ✅ Benar |
| D | `public.verses.page_number` | 6.236 ayat | **56** | ❌ Perbaiki |
| E | `public.user_saved_verses.page_number` | 0 baris | — | ✅ Kosong, tidak ada dampak |
| F | `pkg/quran/metadata.go` tabel `juzStart` | 30 juz | **1** (Juz 20) | ❌ Perbaiki (temuan baru) |
| G | `public.verses.juz_number` | 6.236 ayat | **0** | ✅ Benar |

**Kesimpulan: 3 perbaikan** (D5a, D5b, D6-Juz20). `juzStart` adalah temuan baru di luar urusan mushaf. **Juz 4 di `juzStart` sudah BENAR** — jangan diubah.

#### A. `pkg/quran/page_data.go` — 25 baris salah

Dua pola kesalahan:

| Pola | Jumlah | Penjelasan |
| :-- | :-- | :-- |
| Geser ayat | 19 | Mis. `{5,78}` → `{5,77}` — batas halaman bergeser beberapa ayat |
| **Salah surah** | 6 | Mis. Page 586 `{80,41}` → `{81,1}` — surah yang tampil bisa salah |

Daftar lengkap:

```text
Page 121 : {5, 78}   -> {5, 77}
Page 122 : {5, 84}   -> {5, 83}
Page 123 : {5, 91}   -> {5, 90}
Page 145 : {6, 131}  -> {6, 132}
Page 532 : {55, 19}  -> {55, 17}
Page 533 : {55, 42}  -> {55, 41}
Page 534 : {55, 70}  -> {55, 68}
Page 565 : {68, 17}  -> {68, 16}
Page 568 : {69, 36}  -> {69, 35}
Page 570 : {70, 41}  -> {70, 40}
Page 576 : {74, 19}  -> {74, 18}
Page 584 : {79, 17}  -> {79, 16}
Page 586 : {80, 41}  -> {81, 1}     <- salah surah
Page 588 : {83, 5}   -> {83, 7}
Page 589 : {83, 34}  -> {83, 35}
Page 590 : {84, 25}  -> {85, 1}     <- salah surah
Page 592 : {87, 11}  -> {87, 16}
Page 593 : {88, 23}  -> {89, 1}     <- salah surah
Page 594 : {89, 23}  -> {89, 24}
Page 595 : {90, 19}  -> {91, 1}     <- salah surah
Page 596 : {92, 10}  -> {92, 15}
Page 597 : {94, 3}   -> {95, 1}     <- salah surah
Page 598 : {96, 13}  -> {97, 1}     <- salah surah
Page 599 : {98, 6}   -> {98, 8}
Page 600 : {100, 6}  -> {100, 10}
```

#### B & C. `surahs` (DB + Go) — 0 salah

Kedua sumber cocok **114/114** dengan `mushafs:2`. **Jangan diubah.**

Catatan: audit awal sempat menunjukkan "58 surah salah" — itu **bug skrip audit**, bukan data. Skrip hanya mengambil surah pertama per halaman sehingga surah yang mulai di tengah halaman dianggap `0`. Setelah diperbaiki: **0 beda**.

#### D. `public.verses.page_number` — 56 ayat salah

```text
5:77 120->121   5:83 121->122   5:90 122->123
6:131 145->144
55:17 531->532  55:18 531->532  55:41 532->533  55:68 533->534  55:69 533->534
68:16 564->565
69:35 567->568
70:40 569->570
74:18 575->576
79:16 583->584
80:41 586->585  80:42 586->585
83:5 588->587   83:6 588->587   83:34 589->588
84:25 590->589
87:11..87:15 592->591 (5 ayat)
88:23..88:26 593->592 (4 ayat)
89:23 594->593
90:19 600->... (2 ayat)
92:10..92:14 596->595 (5 ayat)
94:3..94:8 597->596 (6 ayat)
96:13..96:19 598->597 (7 ayat)
98:6 599->598   98:7 599->598
100:6..100:9 600->599 (4 ayat)
```

Per surah: `5(3) 6(1) 55(5) 68(1) 69(1) 70(1) 74(1) 79(1) 80(2) 83(3) 84(1) 87(5) 88(4) 89(1) 90(2) 92(5) 94(6) 96(7) 98(2) 100(4)`.

#### F. `juzStart` di `pkg/quran/metadata.go` — hanya **Juz 20** yang salah (TEMUAN BARU)

> **KOREKSI.** Analisis awal menyebut Juz 4 **dan** Juz 20 salah. **Juz 4 BENAR** — kesalahan itu berasal dari memakai `juz.first_verse_id` QF sebagai acuan tanpa memeriksa tata letak mushaf fisik.

**Metode pembuktian:** awal juz di mushaf cetak **selalu** jatuh di awal halaman atau awal baris, karena ornamen juz diletakkan di margin. Ini diuji memakai `mushaf_word.position_in_page` dan `line_number` dari `mushafs:2`.

Distribusi 30 awal juz:

| Sumber | Awal halaman | Awal baris | Tengah baris |
| :-- | :-- | :-- | :-- |
| `juzStart` (Go) | 26 | 1 | 3 |
| QF `quran_core:1` | 26 | 1 | 3 |

Kedua sumber punya pola yang sama — **kecuali pada 2 juz yang diperdebatkan**:

| Juz | Sumber | Ayat | Halaman | Baris | `pos_in_page` | Posisi |
| :-- | :-- | :-- | :-- | :-- | :-- | :-- |
| 4 | **`juzStart` Go** | **3:92** | 62 | 1 | **1** | **AWAL HALAMAN** ✅ |
| 4 | QF | 3:93 | 62 | 2 | 17 | tengah baris ❌ |
| 20 | `juzStart` Go | 27:60 | 382 | 6 | 45 | tengah baris ❌ |
| 20 | **QF** | **27:56** | 382 | 1 | **1** | **AWAL HALAMAN** ✅ |

**Kesimpulan:**

| Juz | Verdict |
| :-- | :-- |
| **4** | ✅ **`{3, 92}` BENAR** — Jangan diubah. QF yang menyimpang. |
| **20** | ❌ **`{27, 60}` SALAH** → ubah ke **`{27, 56}`** |

Dikonfirmasi pemilik produk dari mushaf fisik: **Juz 4 memang mulai `3:92`**.

**Dampak:** `JuzStart(20)` dan `JuzForGlobalIndex()` meleset untuk 4 ayat (`27:56`–`27:59`). `verses.juz_number` di DB **sudah benar** — jangan diubah.

**Catatan kehati-hatian:** QF sendiri tidak konsisten antara `juz.first_verse_id` (`3:93`) dan fakta tata letak (`3:92` = awal halaman). Untuk juz, **posisi baris/halaman lebih dapat dipercaya daripada `first_verse_id`.**

#### G. `verses.juz_number` — 0 salah

Seluruh 6.236 ayat konsisten dengan `quran_core:1`. **Jangan diubah.**

### 0.17 Ringkasan audit — semua keputusan Langkah 0

**KEPUTUSAN FINAL — sudah disetujui pemilik produk (2026-10-29):**

| # | Keputusan | Pilihan |
| :-- | :-- | :-- |
| D1 | Footnote `translations:33` & `:20` | **Teks bersih** + footnote disimpan terpisah |
| D2 | Format `verses.transliteration` | **Pakai QF apa adanya** (ID 60), format berubah |
| D3 | `text_uthmani_simple` & `text_imlaei_simple` | **Kosongkan** — field tidak dikirim ke API |
| D4 | `words[].translation` | **Simpan Inggris (59) + Indonesia (100)** dari Content Sync |
| D5 | `verses.page_number` (56 ayat) + `page_data.go` (25 baris) | **Koreksi dari `mushafs:2`** — `surahs` & Go `surahs` tidak diubah |
| D6 | `juzStart` Juz 20 salah (`27:60`) | **Perbaiki** → `{27,56}`. **Juz 4 `{3,92}` BENAR — jangan diubah** |
| D7 | Mushaf acuan | **`mushafs:2`** (QCF V1, "Medina Mushaf") — DIKUNCI |

**A. SUDAH TERBUKTI dengan data production:**

| # | Item | Bukti |
| :-- | :-- | :-- |
| 1 | Opsi A: `verses.id` = `quran_core` verse `id` | §0.11: `beda_id = 0` untuk 6.236 ayat |
| 2 | `mushafs:4` = 604 Madani, konsisten 3 sumber | ⚠️ **SEBAGIAN** — `verses.page_number` + `page_data.go` cocok `mushafs:4`; `public.surahs` cocok `mushafs:2`. **Belum tuntas (§0.12)** |
| 3 | `surahs`/`verses` metadata (surah, juz, nomor ayat) | §0.11: semua `beda = 0` |
| 4 | Mapping 7 reciter → `chapter_recitations` | §0.7: 7/7 cocok |
| 5 | `surah_audio_timings` bisa direkonstruksi 1:1 | §0.16: 798/798, 0 beda |
| 6 | `word_by_word_translations` Inggris=59, Indonesia=100 | §0.10 |
| 7 | Total word lokal = `quran_core` word (83.665) | §0.15 |
| 8 | Resolve path relatif `origin + "/content"` | §0.8 |
| 9 | Endpoint QF: hanya 3 | §0.8 |
| 10 | `translations:20` tersedia di production | §0.9 |
| 11 | Kredensial production berfungsi | §0.9 |
| 12 | Aplikasi Flutter **tidak merender** `_simple` | §0.15: 0 pemakaian di widget |

**B. PERLU VERIFIKASI SAAT IMPLEMENTASI (bukan keputusan sekarang):**

| # | Item | Kapan |
| :-- | :-- | :-- |
| 1 | Rakitan `text_imlaei`: filter `char_type_name = 'word'` agar nomor ayat tidak ikut | Langkah 5 |
| 2 | `text_uthmani_tajweed` mengandung markup `<rule class=...>` — perlu dibersihkan atau disimpan apa adanya | Langkah 5 |
| 3 | 2 orphan `word_by_word_translations` + 1 word tanpa terjemahan → wajib `LEFT JOIN` | Langkah 5 |
| 4 | Pembersihan footnote: regex `<sup foot_note=\d+>\d+</sup>` | Langkah 5 |

---

### 0.18 Rincian keputusan final

#### D1 — Footnote: teks bersih + footnote terpisah

**Implementasi:**

1. Saat build `quran.translations`, ambil `text` lalu buang markup:
   ```
   regex: <sup foot_note=\d+>\d+</sup>
   "Pemilik hari pembalasan.<sup foot_note=319766>1</sup>"
     → "Pemilik hari pembalasan."
   ```
2. Simpan footnote di tabel terpisah:
   ```sql
   CREATE TABLE quran.foot_notes (
     resource_id int,      -- 33 atau 20
     verse_key   text,
     foot_note_id bigint,
     text        text,
     PRIMARY KEY (resource_id, foot_note_id)
   );
   ```
3. `quran.translations.text` = teks bersih. Tambah kolom `text_raw` kalau ingin menyimpan aslinya.
4. `CountHikmahVersePool` memfilter `char_length(text)` — menghasilkan **5.161** (lokal sekarang 5.163, selisih 2 ayat karena redaksi berbeda).
5. `daily_verses.push_body` & `notification_items.body` memakai teks bersih.

**Hasil akhir:** pool hikmah **5.161** (bukan 5.163). Selisih 2 ayat tidak terhindarkan karena redaksi terjemahan QF berbeda dari seeder lama. Ini **tetap 24 ayat lebih baik** daripada menyimpan teks mentah (5.137).

**SUDAH DIUJI dengan data production:**

Regex `<sup foot_note=\d+>\d+</sup>` diterapkan ke `translations:33` dan `:20`:

| Resource | Total | Punya footnote | **Sisa markup** | Pool bersih (40-300) |
| :-- | :-- | :-- | :-- | :-- |
| `translations:33` | 6.236 | **825** | **0** | **5.161** |
| `translations:20` | 6.236 | **1.613** | **0** | 5.242 |

Contoh:

```
raw   : "Pemilik hari pembalasan.<sup foot_note=319766>1</sup>"
clean : "Pemilik hari pembalasan."
```

**Pool hikmah: 5.161 (QF bersih) vs 5.163 (lokal sekarang) — selisih hanya 2 ayat**, bukan -26. Sisa selisih 2 berasal dari perbedaan redaksi terjemahan QF vs seeder lama, bukan dari footnote. Ini batas maksimum yang bisa dicapai. Regex terbukti **tidak menyisakan markup apa pun**.

#### D2 — Transliterasi: pakai QF apa adanya

`verses.transliteration` diisi hasil rakit `word_by_word_transliterations:60` per ayat.

**Perubahan yang disengaja:**

| | Sebelum | Sesudah |
| :-- | :-- | :-- |
| 1:1 | `Bismi Allahi arrahmani arraheem` | `bis'mi l-lahi l-raḥmāni l-raḥīmi` |

Karakteristik baru: diakritik ilmiah (ḥ ā ī), huruf kecil, apostrof.

**Wajib:** pastikan font dan layout aplikasi mendukung karakter diakritik ini. Catat di changelog sebagai perubahan tampilan.

#### D3 — `text_uthmani_simple` & `text_imlaei_simple`: KOSONGKAN

**Bukti aman (sudah diperiksa):**

| Pemeriksaan | Hasil |
| :-- | :-- |
| Widget Flutter yang merender `.textUthmaniSimple` | **0** |
| Widget Flutter yang merender `.textImlaeiSimple` | **0** |
| Pemakaian di `lib/` (termasuk model & entity) | 14, semuanya deklarasi/parsing |
| Yang benar-benar dirender | `verse.textUthmani`, `word.textUthmani` |

`reader.go` sudah punya guard `if v.TextUthmaniSimple != ""`, jadi string kosong = field tidak dikirim.

**Implementasi:**

1. Kolom tetap ada di `quran.v_verses` untuk kompatibilitas skema, tapi diisi `''`.
2. `internal/quran/entity` dan `db/generated` **field tetap dipertahankan** (supaya sqlc tidak berubah).
3. Tambah komentar di kode: *"Column intentionally empty. QF does not provide a simple (harakat-free) text variant. Frontend does not render this field."*
4. Hapus `text_uthmani_simple`/`text_imlaei_simple` dari SELECT di `db/queries/*.sql` **hanya setelah** dipastikan tidak ada klien lain yang memakainya.

**Prinsip:** "sekarang text_* sesuai yang di-provide QF saja" — jangan mengarang data yang tidak disediakan sumber.

#### D4 — `words[].translation`: simpan Inggris DAN Indonesia dari Content Sync

**Sumber (keduanya dari Content Sync, bukan seeder):**

| Bahasa | Resource | Record | Orphan* | Word core tanpa terjemahan |
| :-- | :-- | :-- | :-- | :-- |
| Inggris | `word_by_word_translations:59` | 88.244 | 4.579 | **0** |
| Indonesia | `word_by_word_translations:100` | 83.666 | 2 | **1** |

\*orphan = record terjemahan yang `word_id`-nya tidak ada di `quran_core`

**Perhatikan:** meski ID 59 punya lebih banyak orphan, ia **tidak meninggalkan satu pun** word core tanpa terjemahan. ID 100 meninggalkan **1 kata**. Jadi keduanya harus di-`LEFT JOIN` dari sisi core, dan ID 59 adalah sumber yang lebih lengkap untuk Inggris.

**Skema `quran.words`:**

```sql
CREATE TABLE quran.words (
  verse_key      text,
  position       int,
  word_id        bigint,
  text_qpc_hafs  text,        -- mushafs:4 mushaf_word.text
  char_type      text,        -- quran_core word.char_type_name
  translation_en text,        -- word_by_word_translations:59
  translation_id text,        -- word_by_word_translations:100
  PRIMARY KEY (verse_key, position)
);
```

**Join wajib `LEFT JOIN`** untuk kedua resource — §0.10 menemukan 2 orphan dan 1 word tanpa terjemahan. Dengan `INNER JOIN` kata akan hilang.

**Bentuk response API:** tetap **kompatibel** dengan sekarang.

```json
// Sekarang (kontrak lama tetap jalan)
"translation": { "text": "In (the) name" }

// Tambahan field baru, tidak merusak klien lama
"translation": { "text": "In (the) name", "textId": "dengan nama" }
```

`words[].translation.text` **tetap Inggris** agar klien lama tidak rusak. `textId` ditambahkan untuk aplikasi yang mau memakai Indonesia. Ini menghindari breaking change.

**Perubahan filter resource:**

```
...;word_by_word_translations:59;word_by_word_translations:100
;word_by_word_transliterations:60
```

#### D5 — Koreksi halaman ke `mushafs:2` (56 ayat + 25 baris)

**Latar:** keputusan lama "perbaiki `surahs.end_page` 6 surah dari `mushafs:4`" **DIBATALKAN** — `surahs` (DB maupun Go) ternyata **sudah benar 114/114** terhadap `mushafs:2`. Yang salah justru sebaliknya. Lihat §0.16b.

**Mushaf acuan: `mushafs:2` (QCF V1, "Medina Mushaf", 604 halaman).**

**D5a — `public.verses.page_number`: 56 ayat**

Sumber acuan: `mushaf_page.first_verse_id` / `last_verse_id` dari `mushafs:2`, dipetakan ke `verse_key` lewat `quran_core:1`.

```sql
UPDATE quran.verses v
SET page_number = p.page_number
FROM <tabel_halaman_mushafs2> p
WHERE v.id BETWEEN p.first_verse_id AND p.last_verse_id
  AND v.page_number <> p.page_number;
```

Verifikasi: 0 baris tersisa dengan `page_number` berbeda.

Per surah: `5(3) 6(1) 55(5) 68(1) 69(1) 70(1) 74(1) 79(1) 80(2) 83(3) 84(1) 87(5) 88(4) 89(1) 90(2) 92(5) 94(6) 96(7) 98(2) 100(4)`.

**D5b — `pkg/quran/page_data.go`: 25 baris dari 604**

Ganti dengan hasil turunan `mushafs:2`. Daftar lengkap di §0.16b. Enam di antaranya **salah surah**, bukan sekadar geser ayat:

| Halaman | Sekarang | Seharusnya |
| :-- | :-- | :-- |
| 586 | `{80, 41}` | `{81, 1}` |
| 590 | `{84, 25}` | `{85, 1}` |
| 593 | `{88, 23}` | `{89, 1}` |
| 595 | `{90, 19}` | `{91, 1}` |
| 597 | `{94, 3}` | `{95, 1}` |
| 598 | `{96, 13}` | `{97, 1}` |

**Yang TIDAK diubah:** `public.surahs.start_page`/`end_page`, tabel `surahs` di `metadata.go`, `verses.juz_number`.

**Tambah test regresi permanen** (sekarang belum ada):

| Test | Isi |
| :-- | :-- |
| `TestPageDataMatchesMushaf2` | 604 baris `pageStart` harus cocok tabel acuan |
| `TestPageDataAscending` | urutan `pageStart` harus naik ketat |
| `TestSurahPagesMatchVerses` | `surahs.start_page` = halaman pertama ayatnya, `end_page` = halaman terakhir ayatnya |
| `TestVersesPageNumber` | tiap ayat di DB cocok tabel acuan |

**Kenapa test ini penting:** `init()` sekarang hanya memvalidasi batas halaman *valid*, **bukan** benar. Nilai `{80,41}` dan `{81,1}` dua-duanya valid dan urutannya tetap naik, jadi 25 baris salah lolos tanpa terdeteksi.

**Catatan risiko data pengguna:** `user_saved_verses` di lokal **kosong** (0 baris), jadi tidak ada dampak di dev. **Wajib dicek di production** sebelum cutover — kalau ada baris, `page_number` tersimpan ikut bergeser.

#### D6 — Perbaiki `juzStart` 2 juz (temuan baru)

| Juz | Sekarang | Seharusnya | Bukti |
| :-- | :-- | :-- | :-- |
| 4 | `{3, 92}` | **`{3, 93}`** | QF: Juz 4 = `3:93 .. 4:23` |
| 20 | `{27, 60}` | **`{27, 56}`** | QF: Juz 20 = `27:56 .. 29:45` |

`verses.juz_number` di DB **sudah benar** — jangan diubah. Hanya tabel Go yang salah.

Dampak: `JuzStart()` dan `JuzForGlobalIndex()` salah untuk 5 ayat (`3:92`, `27:56`–`27:59`). API response (`juzNumber`) **tidak terpengaruh** karena bersumber dari DB.

Tambah test: `juzStart` setiap juz harus = ayat pertama dengan `juz_number` tersebut di DB.

**Catatan:** D5 sudah tidak lagi menyentuh `metadata.go` bagian `surahs`, tapi **masih menyentuh `metadata.go` bagian `juzStart`** (D6). Jadi file ini tetap berubah di Langkah 5.




---

### Langkah 1 — Tambah Konfigurasi dan Klien QF (tanpa mengubah data)

**Status: SELESAI 2026-10-29** (commit `822a5e0`). Tidak menulis apa pun ke database.

**Tujuan:** kredensial dan HTTP klien siap dipakai, tapi belum menulis apa pun ke database.

**File yang berubah:**

| File | Perubahan |
| :-- | :-- |
| `internal/config/config.go` | ✅ Field `QuranAPIBaseURL`, `QuranAuthURL`, `QuranClientID`, `QuranClientSecret`, `QuranDataEnabled`. Keempat pertama wajib **hanya saat** `QURAN_DATA_ENABLED=true`, memakai pola `problems = collect(...)` yang sudah ada. Ditambah `validateQuranEndpoints`. |
| `internal/config/config_test.go` | ✅ Test endpoint: pasangan production/prelive, campuran ditolak, path bukan `/content/api/v4` ditolak, host tak dikenal ditolak |
| `.env.example` | ✅ Tambah `QURAN_DATA_ENABLED`, `QURAN_SYNC_DAILY_AT` |
| `internal/quran/foundation/client.go` | ✅ Retry sekali saat 401 (`invalidateToken` lalu `doGet`), `MinInterval` untuk rate limit |
| `internal/quran/foundation/snapshot.go` | ✅ Sudah ada sejak Langkah 0 |
| `internal/quran/foundation/client_test.go` | ✅ 8 test: cache token (1 panggilan untuk 5 request), 401 retry tepat sekali dengan token baru, 401 menetap diteruskan, throttle, body non-JSON ditolak, base URL non-Content-Sync ditolak |

**Keputusan yang diambil saat pelaksanaan:**

1. **`QURAN_DATA_ENABLED` opsional, bawaan false.** Rencana awal menyebut 4 key wajib. Kalau dibuat wajib tanpa syarat, setiap deployment lokal harus punya kredensial QF hanya untuk start API — padahal worker sync belum ada. Kredensial baru diwajibkan saat flag itu true.
2. **Nama key auth: `QURAN_API_AUTH_URL`**, bukan `QURAN_AUTH_URL`. Mengikuti yang sudah tertulis di `.env.example` dan dipakai `cmd/qf-poc`.
3. **Jadwal sync harian, bukan interval.** Rencana awal memakai `QURAN_SYNC_INTERVAL_SECONDS` (bawaan 6 jam). Diganti `QURAN_SYNC_DAILY_AT=00:00` karena interval bergeser tiap restart container, sedangkan jadwal jam dinding tidak. `-loop` dihapus dari `cmd/quran_sync`; yang tersisa hanya `-at`. QF sendiri menyatakan frekuensi aman 24 jam (batas terms: 7 hari), jadi sekali sehari masih jauh di dalam batas.
4. **`validateQuranEndpoints` tidak ada di rencana awal.** Ditambahkan karena mencampur base URL production dengan auth prelive tidak gagal secara jelas: token prelive ditolak production sebagai 401 yang terlihat seperti kredensial salah. Ditolak saat start, dengan kedua environment disebut di pesan.

**Catatan:** paket ini dipakai `cmd/qf-poc` (alat POC Langkah 0). Setelah perubahan ini `go run ./cmd/qf-poc verify` masih 19/19 resource berhasil.

**Verifikasi:**

```bash
make check                 # fmt + test + vet + compose
go test ./internal/quran/foundation/... -race -v
go run ./cmd/qf-poc verify # pastikan POC masih jalan
```

Grep manual: `grep -rn "client_secret\|clientSecret" --include=*.go internal/ pkg/ cmd/` — hasil harus kosong selain di `config.go`.

**Gerbang 1:** `make check` hijau, tidak ada token di log, klien punya test yang membuktikan retry 401 hanya sekali.

---

### Langkah 2 — Spike Paritas Identitas Ayat (BUKTI, bukan kode produksi)

**Status: LULUS — diverifikasi ulang 2026-10-29.** Bukti awal ada di §0.11; lihat §0.11b untuk verifikasi ulang independen.

**Tujuan:** membuktikan atau membatalkan Opsi A di 3.1. **Ini gerbang terpenting seluruh roadmap.** Kalau langkah ini gagal, Langkah 5 dan 6 harus dirancang ulang.

**Tujuan teknis spesifik:** memastikan `quran_core:1` menghasilkan pemetaan `id` ayat yang **identik** dengan `public.verses.id` sekarang, sehingga data schedules, plans, group slots, dan analytics yang sudah tersimpan (banyak yang merujuk ke posisi surah/ayah atau `verse_id`) tetap valid tanpa perlu di-migrate ulang.

**Aktivitas:**

1. ✅ Spike sekali pakai: `go run ./cmd/qf-poc parity` (bukan bagian produk). Mengambil snapshot `quran_core:1`, mengekstrak verse urut `(chapter, verse_number)`, join dengan `public.verses` lewat `verse_key`, lalu menghitung selisihnya. Keluar dengan kode 1 kalau ada selisih.
2. ✅ Dibandingkan dengan `public.verses` sekarang (6.236 baris, id 1..6236).
3. ✅ Diuji juga **kemampuan deteksinya**: satu baris dirusak di dalam transaksi, selisih terbaca 2, lalu `ROLLBACK`. Metode ini terbukti bisa gagal, bukan selalu melaporkan nol.

**Hasil (§0.11b):**

| Pemeriksaan | Hasil | Harapan |
| :-- | :-- | :-- |
| `beda_id` (inti Opsi A) | **0** | 0 ✅ |
| `beda_surah` | 0 | 0 ✅ |
| `beda_nomor_ayat` | 0 | 0 ✅ |
| Ayat QF tidak ada di lokal | 0 | 0 ✅ |
| Ayat lokal tidak ada di QF | 0 | 0 ✅ |
| `id` QF tidak kontigu 1..N | 0 | 0 ✅ |

Dua metode independen sepakat: spike Go dan query SQL asli di bawah ini, keduanya menghasilkan **0**.

**Verifikasi:**

```bash
go run ./cmd/qf-poc parity
```

Query SQL yang sama, dijalankan langsung ke database:

```sql
WITH expected AS (
    SELECT surah_id, verse_number, id
    FROM verses
),
numbered AS (
    SELECT surah_id, verse_number,
           row_number() OVER (ORDER BY surah_id, verse_number) AS computed_id
    FROM verses
)
SELECT count(*) AS selisih
FROM expected e
JOIN numbered n USING (surah_id, verse_number)
WHERE e.id <> n.computed_id;
-- Hasil: 0
```

**Gerbang 2:** `selisih = 0` → **LULUS**. Opsi A tetap berlaku. Kalau suatu saat berubah menjadi tidak nol, berhenti dan revisi dokumen ke Opsi B (ganti seluruh aritmetika `id` ke `verse_key`), termasuk revisi `group.sql` dan `scripts/refill_user_analytics.sql`.

---

### Langkah 3 — Migrasi Goose: Schema `qf_raw` (Layer A)

**Status: SELESAI 2026-10-29.** `up` → `down` → `up` bersih di database lokal.

**Tujuan:** tempat penampungan data QF ada, tapi masih kosong.

**File baru:**

| File | Isi |
| :-- | :-- |
| `migrations/0042_qf_raw_schema.sql` | 6 tabel Layer A + 2 index |
| `migrations/0043_qf_raw_subscription.sql` | 14 baris langganan resource |
| — (tidak ada file baru di repo) | Izin diatur di blok **2b** `../db-role-permission.sql`, di luar repo ini — lihat di bawah |

Isi mengikuti PRD §7: `sync_subscription`, `sync_state`, `sync_run`, `resource`, `record`, `change_log`.

**Catatan implementasi:**

- Semua `CREATE TABLE` pakai `IF NOT EXISTS`.
- Index retensi `change_log`: `CREATE INDEX IF NOT EXISTS change_log_logged_at_idx ON qf_raw.change_log (logged_at)`.
- `sync_subscription` diisi lewat migrasi terpisah (`0043`), bukan dicampur DDL, supaya daftar resource bisa berubah tanpa migrasi skema.

**Penyimpangan dari rencana awal — dan alasannya:**

Rencana menulis `CREATE SCHEMA IF NOT EXISTS qf_raw` di dalam `0042`, dan `Down` memakai `DROP SCHEMA IF EXISTS qf_raw CASCADE`. **Keduanya tidak bisa dipakai.**

Role `migrator` hanya punya `CONNECT` pada database, tanpa `CREATE`:

```sql
SELECT has_database_privilege('migrator','qurafy','CREATE');  -- f
```

Migrasi gagal dengan `permission denied for database qurafy (SQLSTATE 42501)`. Memberi `GRANT CREATE ON DATABASE` ke `migrator` akan membuka izin yang jauh lebih luas daripada kebutuhan — dia bisa membuat schema apa pun, selamanya — hanya untuk satu schema.

**Keputusan (2026-10-29):** schema dibuat admin, `migrator` hanya membuat tabel di dalamnya.

| Perubahan | Detail |
| :-- | :-- |
| `0042` tidak membuat schema | Hanya `CREATE TABLE IF NOT EXISTS qf_raw.*`. Diawali assertion `DO $$ ... RAISE EXCEPTION` yang menyebutkan script yang harus dijalankan, bukan error "relation does not exist" yang tidak menjelaskan apa pun |
| `0042` `Down` tidak drop schema | Hanya `DROP TABLE` berurutan (change_log dulu, karena merujuk sync_run). Migrasi tidak boleh menghapus objek milik admin; kalau di-drop, `up` berikutnya gagal karena tidak berhak membuatnya lagi |
| Prasyarat baru | Blok **2b** di `../db-role-permission.sql` (satu level di atas repo, file bersama untuk semua role project). Dijalankan sekali sebagai admin pada database baru. Idempoten, bisa diulang |
| Hak akses | `migrator`: `USAGE, CREATE` pada schema + `ALL` pada tabel/sequence + `DEFAULT PRIVILEGES`. `appuser`: `USAGE` + `SELECT` saja |

Konsekuensi: **database baru butuh satu langkah manual sebelum `make migrate-up`.** Sudah dicatat di `README.md` §2 dan di komentar `0042`.

**Hasil verifikasi:**

| Pemeriksaan | Hasil |
| :-- | :-- |
| `make migrate-up` | ✅ `0042` (37ms), `0043` (2ms) |
| Tabel di `qf_raw` | ✅ 6: `sync_subscription`, `sync_state`, `sync_run`, `resource`, `record`, `change_log` |
| Baris `sync_subscription` | ✅ 14, termasuk **`mushafs:2`** |
| `make migrate-down` ×2 | ✅ Semua tabel hilang, schema tetap ada |
| `make migrate-up` lagi | ✅ 6 tabel, 14 baris — bersih |
| `appuser` SELECT | ✅ Berhasil (14 baris) |
| `appuser` INSERT | ✅ Ditolak: `permission denied for table sync_subscription` |

**Verifikasi:**

```bash
# Database baru: sekali, sebagai admin
psql "postgresql://admin:<password>@<host>:5432/qurafy" -f ../db-role-permission.sql

make migrate-up
make migrate-status
make migrate-down && make migrate-up
```

```sql
SELECT table_name FROM information_schema.tables WHERE table_schema = 'qf_raw';
-- Hasil: 6 tabel

SELECT count(*) FROM qf_raw.sync_subscription;
-- Hasil: 14
```

**Gerbang 3:** `up` → `down` → `up` bersih di database lokal → **LULUS**. `down` tidak menyisakan tabel, dan tidak menghapus schema milik admin.

---

### Langkah 4 — Sync Worker: Bootstrap dan Incremental ke `qf_raw`

**Tujuan:** worker menulis ke Layer A. Belum ada yang membaca. Aplikasi masih memakai `public.*`.

**File baru:**

| File | Isi |
| :-- | :-- |
| `internal/quran/sync/worker.go` | Orkestrasi: `pg_advisory_lock('qf_sync')`, buka `sync_run`, pilih bootstrap/incremental dari `sync_state.token` + `filter_hash` |
| `internal/quran/sync/filter.go` | Bangun filter kanonik dari `sync_subscription`, urut deterministik, hash |
| `internal/quran/sync/apply.go` | Terapkan `RESOURCE_CREATE/INVALIDATE/DELETE/UPDATE`, `ROW_CREATE/UPDATE/DELETE` sesuai urutan `sequence` |
| `internal/quran/sync/snapshot.go` | Ambil `snapshot_url`, ganti semua baris resource |
| `internal/quran/sync/state.go` | Baca/tulis `sync_state`; **simpan `next_sync_token` hanya dari halaman terakhir** |
| `internal/quran/sync/*_test.go` | Test dengan `httptest`: urutan sequence, token disimpan terakhir, crash di tengah = rollback bersih |
| `cmd/quran_sync/main.go` | **Baru.** Binary terpisah, bukan di `cmd/api/` (AGENTS.md §2: `cmd/api` hanya lifecycle) |
| `Makefile` | Target `sync-quran` |

**Aturan wajib** (dari PRD §9.4, diulang di sini karena ini yang paling sering salah):

- Jangan pakai `sync_sequence`/`sync_until_sequence` sebagai checkpoint. Hanya `next_sync_token`.
- Terapkan perubahan sesuai urutan `sequence`, bukan urutan kedatangan halaman.
- Seluruh siklus dalam satu transaksi. Kalau data terlalu besar, staging + swap.
- Ikuti `next_page_url` dan `snapshot_url` **ke environment yang sama** yang mengembalikannya.

**Verifikasi:**

```bash
make sync-quran    # bootstrap
make sync-quran    # incremental, tanpa perubahan
```

```sql
SELECT environment, sync_token IS NOT NULL AS ada_token, last_success_at, last_error
FROM qf_raw.sync_state;

SELECT id, mode, status, pages_fetched, changes_count, snapshots_count, error
FROM qf_raw.sync_run ORDER BY id DESC LIMIT 5;

SELECT resource_group, resource_id, status, record_count
FROM qf_raw.resource ORDER BY 1, 2;

SELECT record_type, count(*) FROM qf_raw.record GROUP BY 1;
```

Test ketahanan (wajib lulus sebelum gerbang):

- Bunuh proses di tengah sync → `sync_run.status = 'failed'`, `sync_token` **tidak** berubah, `record` tidak parsial.
- Jalankan dua worker bersamaan → hanya satu yang bekerja (advisory lock).
- Paksa token kedaluwarsa → worker minta token baru, lanjut.

**Gerbang 4:** sync kedua tanpa perubahan menghasilkan `changes_count = 0` dan tidak mengubah `record`. Uji crash menghasilkan rollback bersih. `qf_raw.record` berisi jumlah baris yang masuk akal untuk `quran_core:1`.

**Hasil: LULUS.** Bootstrap 14 resource → **480.877 record**, 14 halaman, 14 snapshot. Incremental tanpa perubahan → `changes_count = 0`, `snapshots_count = 0`, seluruh `record` utuh dalam **satu** transaksi (`xmin` tunggal, membuktikan tidak ada penulisan ulang).

| Resource | Record |
| :-- | --: |
| `quran_core:1` | 90.345 |
| `word_by_word_translations:59` | 88.244 |
| `mushafs:2` | 84.270 |
| `word_by_word_translations:100` | 83.666 |
| `word_by_word_transliterations:60` | 77.429 |
| `chapter_recitations:{2,3,4,6,7,9,12}` | 6.350–6.351 each |
| `translations:{20,33}` | 6.236 each |

`quran_core:1` = 114 chapter + 6.236 verse + 83.665 word + 30 juz + 60 hizb + 240 rub_el_hizb — **cocok persis** dengan angka PRD §0.5.

#### Temuan produksi yang tidak ada di dokumentasi QF

Empat hal ini ditemukan dengan menguji langsung ke production. Semuanya sudah ditangani kode dan dijaga test:

1. **`resources` harus diulang sebagai parameter terpisah.** `?resources=quran_core%3A1&resources=mushafs%3A2` berhasil; `?resources=quran_core%3A1%2Cmushafs%3A2` (gabung koma) ditolak `422 invalid_resource_id`, walaupun tiap resource valid saat dikirim sendiri.

2. **Bootstrap hanya mengembalikan SATU `RESOURCE_CREATE` per request** — resource terakhir dari daftar yang diminta — dan `has_more=false`. Meminta 14 resource sekaligus hanya menyinkronkan 1 resource, tanpa error apa pun. Karena itu `fetchBootstrap` mengirim **satu request per resource**.

3. **`record_type` tidak selalu ada di baris snapshot.** `quran_core`, `mushafs`, dan `chapter_recitations` menyertakannya; `translations` dan `word_by_word_*` **tidak**. Untuk yang tidak punya, nama resource group dipakai sebagai `record_type`.

4. **`record_key` selalu `null` di snapshot.** Kunci lokal diambil dari `id` baris.

Token kedaluwarsa juga diuji: QF membalas **`410 resync_required`**. Worker menangkapnya, mencatat run `failed`, lalu otomatis bootstrap ulang — satu kali, supaya token yang benar-benar rusak tidak berputar tanpa akhir.

**Catatan izin:** worker **menulis** ke `qf_raw`, sedangkan `appuser` hanya boleh membaca schema itu. Karena itu `make sync-quran` memakai `DATABASE_URL_MIGRATOR`. Ini terkonfirmasi saat test integrasi pertama gagal dengan `permission denied for table record` ketika memakai kredensial `appuser`.

#### Temuan tambahan: prelive hanya punya 9 dari 14 resource

Diverifikasi langsung ke kedua environment, per resource:

| Environment | Resource tersedia |
| :-- | :-- |
| production | **14/14** |
| prelive | **9/14** |

Yang **tidak ada di prelive**: `quran_core:1`, `translations:20`, `word_by_word_translations:59`, `word_by_word_translations:100`, `word_by_word_transliterations:60`.

QF membalas `200` dengan `mutations: []` untuk resource yang tidak ada — **bukan error**. Akibatnya run terlihat berhasil (`status=ok`, `halaman=14`) padahal hanya 9 yang tersinkron. Ini yang membuat `perubahan=9, snapshot=9` muncul dua kali dan sempat dicurigai sebagai bug worker.

Penanganan (migrasi `0044`):

- `Result.MissingResources` dan kolom `qf_raw.sync_run.missing_resources` mencatat resource yang tidak menjawab.
- Worker **tidak** menggagalkan siklus — kalau digagalkan, prelive tidak akan pernah bisa sync sama sekali.
- Ditulis sebagai `WARN` di log dan tampil sebagai kolom `hilang` + daftar lengkap di `make sync-quran-status`.

**Pada production kolom itu harus kosong.** Kalau tidak kosong, artinya ada resource yang hilang dari production dan itu perlu diselidiki.

Konsekuensi untuk Langkah 5 dan seterusnya: pengujian Layer B yang butuh `quran_core:1` **tidak bisa memakai prelive**. Uji tersebut harus ke production.

---

### Langkah 5 — Layer B: `quran` Schema + Builder

**Tujuan:** read model terbentuk dari Layer A. **Aplikasi masih membaca `public.*`.**

**File baru:**

| File | Isi |
| :-- | :-- |
| `migrations/0044_quran_schema.sql` | `surahs`, `verses`, `translation_resources`, `translations`, `surah_audio_timings`, `build_log`, `build_watermark`, view `v_verses`, index delta (`record_word_id_idx`, `record_synced_at_idx`), dan pemetaan qari (`ALTER TABLE public.reciters ADD COLUMN qf_chapter_recitation_id` + isi). Ikuti PRD §8 dengan penyesuaian 3.1/3.2/3.3. |
| `internal/quran/build/surahs.go` | Rakit `quran.surahs` dari `quran_core:1` chapter |
| `internal/quran/build/verses.go` | Rakit `quran.verses`, **hitung `id` sebagai `row_number()`** sesuai Opsi A |
| `internal/quran/build/translations.go` | `quran.translations` + pisahkan footnote ke `footnotes` (bukan dibuang seperti `cleanTranslation`) |
| `internal/quran/build/audio.go` | `quran.surah_audio_timings` dari `chapter_recitations:{id}` + `audio_segment` |
| `internal/quran/build/builder.go` | Rebuild penuh per resource group dalam satu transaksi (PRD §8.3), tulis `build_log` |
| **`pkg/quran/metadata.go`** | **Perbaiki `juzStart` 2 juz** (D6) — lihat di bawah |
| **`pkg/quran/metadata_test.go`** | **Test regresi `juzStart` + `pageStart`** |
| **`pkg/quran/page_data.go`** | **Ganti 25 baris** dari `mushafs:2` (D5b) |

**Catatan implementasi:**

- Footnote: `quran_core`/`translations` mengirim footnote **nested**, bukan tag `<sup>`. Jadi `cleanTranslation` yang lama **tidak boleh** dibawa. Simpan teks bersih di `text`, footnote di `footnotes`.
- `id` di `quran.verses`: **`row_number() OVER (ORDER BY surah_id, verse_number)`**. Ini yang membuat Langkah 2 bernilai.
- `text_indopak` → kolom sumbernya deprecated QF. View `v_verses` memetakan `text_indopak_nastaleeq AS text_indopak` **sementara**; tandai di sini bahwa tampilan IndoPak perlu diverifikasi dengan font yang benar.

**D5 — Koreksi halaman ke `mushafs:2`:**

> **KOREKSI.** Versi sebelumnya bagian ini menyuruh memperbaiki `end_page` 6 surah dari `mushafs:4`. **Itu SALAH.** `public.surahs` dan tabel `surahs` di `metadata.go` sudah **benar 114/114**. Yang salah justru `verses.page_number` dan `page_data.go`. Lihat §0.16b.

`public.surahs` dan `metadata.go` bagian `surahs`: **JANGAN DIUBAH.**

**D5a — `quran.verses.page_number`: 56 ayat**

Rakit dari `mushafs:2` (`mushaf_page.first_verse_id`/`last_verse_id` → `verse_key` via `quran_core:1`). Selama build berjalan, pastikan builder memetakan halaman dengan benar — **jangan** mengandalkan default endpoint `api.quran.com` yang bergeser menurut `word_fields` (§0.12).

**D5b — `pkg/quran/page_data.go`: 25 baris dari 604**

Ganti dengan hasil turunan `mushafs:2`. Daftar lengkap: §0.16b. Enam di antaranya **salah surah**:

| Halaman | Sekarang | Seharusnya |
| :-- | :-- | :-- |
| 586 | `{80, 41}` | `{81, 1}` |
| 590 | `{84, 25}` | `{85, 1}` |
| 593 | `{88, 23}` | `{89, 1}` |
| 595 | `{90, 19}` | `{91, 1}` |
| 597 | `{94, 3}` | `{95, 1}` |
| 598 | `{96, 13}` | `{97, 1}` |

**D6 — `juzStart` Juz 20 salah (temuan audit menyeluruh):**

| Juz | Sekarang | Seharusnya | Bukti (posisi di `mushafs:2`) |
| :-- | :-- | :-- | :-- |
| 4 | `{3, 92}` | **`{3, 92}` — TIDAK DIUBAH** | `3:92` = halaman 62, baris 1, `pos_in_page=1` → **awal halaman** ✅ |
| 20 | `{27, 60}` | **`{27, 56}`** | `27:56` = halaman 382, baris 1, `pos_in_page=1` → **awal halaman**; sedangkan `27:60` = baris 6, `pos_in_page=45` → tengah baris ❌ |

**Kenapa Juz 4 tidak diubah:** awal juz di mushaf cetak selalu jatuh di awal halaman/baris (ornamen juz di margin). `3:92` memenuhi itu; `3:93` (usulan QF) justru di tengah baris. Pemilik produk mengonfirmasi dari mushaf fisik bahwa Juz 4 mulai `3:92`.

`verses.juz_number` di DB sudah benar — **jangan diubah**.

**Test regresi wajib:**

```go
func TestJuzStartMatchesMushafLayout(t *testing.T) {
    // Hanya Juz 20 yang diperbaiki. Juz 4 {3,92} SUDAH BENAR.
    s, a, _ := JuzStart(20)
    if s != 27 || a != 56 {
        t.Errorf("juz 20 start = %d:%d, want 27:56", s, a)
    }
    // Penjaga: jangan sampai ada yang "memperbaiki" Juz 4 ke 3:93.
    s4, a4, _ := JuzStart(4)
    if s4 != 3 || a4 != 92 {
        t.Errorf("juz 4 start = %d:%d, want 3:92 (awal halaman di mushafs:2)", s4, a4)
    }
}
```

```go
func TestSurahPagesStayCorrect(t *testing.T) {
    // Mushaf acuan: mushafs:2 (QCF V1). Nilai ini SUDAH BENAR — test menjaga
    // agar tidak ada yang "memperbaiki" ke mushafs:4.
    want := map[int][2]int{
        80: {585, 585}, 84: {589, 589}, 88: {592, 592},
        90: {594, 594}, 94: {596, 596}, 96: {597, 597},
    }
    for num, pages := range want {
        s := surahs[num-1]
        if s.StartPage != pages[0] || s.EndPage != pages[1] {
            t.Errorf("surah %d pages = [%d,%d], want [%d,%d]",
                num, s.StartPage, s.EndPage, pages[0], pages[1])
        }
    }
}
```

**Test permanen (Gerbang 5) — konsistensi `pageStart` dengan `surahs`:**

```sql
-- end_page setiap surah HARUS = halaman terakhir ayatnya
SELECT count(*) AS salah_end_page
FROM public.surahs s
WHERE s.end_page <> (SELECT max(v.page_number) FROM public.verses v WHERE v.surah_id = s.id);
-- Harapan: 0
```

**Tambahan penting:** query di atas **hanya valid kalau `verses.page_number` sudah dikoreksi ke `mushafs:2`**. Kalau dijalankan sebelum D5a, hasilnya akan menunjukkan banyak selisih palsu.

**Dampak yang harus dicatat di changelog:**

- `verses.pageNumber` di response API berubah untuk **56 ayat**.
- Navigasi baca-per-halaman bergeser untuk halaman 121-123, 145, 532-534, 565, 568, 570, 576, 584, 586, 588-590, 592-600.
- `pages` di `/chapters` **tidak berubah** (sudah benar).
- `juz` di `JuzStart()` berubah untuk juz 4 dan 20 — `juzNumber` di API **tidak berubah**.
- **Perbaikan bug lama, bukan regresi.**

**Verifikasi paritas — ini gerbang paling ketat di seluruh roadmap:**

```sql
-- 1. Jumlah baris
SELECT (SELECT count(*) FROM quran.surahs) AS surah,
       (SELECT count(*) FROM quran.verses) AS verse,
       (SELECT count(*) FROM public.surahs) AS surah_lama,
       (SELECT count(*) FROM public.verses) AS verse_lama;
-- Harapan: 114/6236/114/6236

-- 2. Paritas kolom kritis
SELECT count(*) AS beda_id
FROM quran.verses q JOIN public.verses l ON l.verse_key = q.verse_key
WHERE q.id <> l.id;
-- Harapan: 0

SELECT count(*) AS beda_juz
FROM quran.verses q JOIN public.verses l ON l.verse_key = q.verse_key
WHERE q.juz_number <> l.juz_number;
-- Harapan: 0

SELECT count(*) AS beda_halaman
FROM quran.verses q JOIN public.verses l ON l.verse_key = q.verse_key
WHERE q.page_number <> l.page_number;
-- Harapan: 0 (kalau tidak nol, 3.2 belum benar)

-- 3. Teks ayat
SELECT count(*) AS beda_uthmani
FROM quran.verses q JOIN public.verses l ON l.verse_key = q.verse_key
WHERE q.text_uthmani <> l.text_uthmani;
-- Harapan: 0, atau selisih terdokumentasi dengan contoh konkret

-- 4. Terjemahan resource 33 & 20
-- Resource yang dipakai harus sama dengan yang sekarang (dari QF public API).
-- Kalau teks berbeda, pastikan perbedaan itu memang karena update QF, bukan bug parser.
SELECT count(*) AS beda_translation_id
FROM quran.translations t
JOIN public.verses l ON l.verse_key = t.verse_key
WHERE t.resource_id = 33 AND t.text <> l.translation_id;
-- Harapan: 0, atau selisih terdokumentasi

SELECT count(*) AS beda_translation_en
FROM quran.translations t
JOIN public.verses l ON l.verse_key = t.verse_key
WHERE t.resource_id = 20 AND t.text <> l.translation_en;
-- Harapan: 0, atau selisih terdokumentasi

-- 5. View kompatibilitas mengembalikan bentuk lama
SELECT count(*) FROM quran.v_verses WHERE translation_id IS NULL OR translation_en IS NULL;
-- Harapan: 0

-- 6. Audio
SELECT count(*) FROM quran.surah_audio_timings;   -- harapan 7 x 114 = 798

-- 7. D5: end_page setiap surah = halaman terakhir ayatnya
SELECT count(*) AS salah_end_page
FROM quran.surahs s
WHERE s.end_page <> (SELECT max(v.page_number) FROM quran.verses v WHERE v.surah_id = s.id);
-- Harapan: 0

-- 8. D5: 6 surah yang tadinya salah sudah benar
SELECT id, start_page, end_page FROM quran.surahs
WHERE id IN (80,84,88,90,94,96) ORDER BY id;
-- Harapan: 80=[585,586] 84=[589,590] 88=[592,593]
--          90=[594,595] 94=[596,597] 96=[597,598]
```

**Verifikasi kode Go (wajib, karena `metadata.go` terpisah dari DB):**

```bash
go test ./pkg/quran/... -run TestSurahEndPage -v
# Harapan: PASS untuk 6 surah
```

**Gerbang 5:** semua angka di atas sesuai harapan, **atau** setiap selisih punya penjelasan tertulis dengan contoh baris nyata. Rebuild dua kali berturut-turut menghasilkan isi identik:

```sql
SELECT md5(string_agg(id||verse_key||text_uthmani, '|' ORDER BY id)) FROM quran.verses;
```

#### Hasil Gerbang 5 (terverifikasi)

| Pemeriksaan | Harapan | Hasil |
| :-- | :-- | :-- |
| Jumlah baris | 114/6236/114/6236 | **sesuai** |
| `beda_id` | 0 | **0** |
| `beda_juz` | 0 | **0** |
| `beda_uthmani` | 0 | **0** |
| `beda_halaman` | 0 | **56** — lihat penjelasan di bawah |
| `view_null` | 0 | **0** |
| audio | 798 | **798** |
| `salah_end_page` | 0 | **0** |
| `name_en` / `name_id` vs `public.surahs` | 0 | **0 / 0** |
| Rebuild idempoten (md5) | identik | **identik** |

**Kenapa `beda_halaman` = 56, bukan 0:** ini justru perbaikan D5a, bukan regresi. `quran.verses.page_number` dirakit dari `mushafs:2` dan cocok **6236/6236** dengan turunan `verse_mapping`. Yang salah adalah `public.verses` pada 56 ayat itu. Contoh nyata: `5:77` tercatat halaman 120 di `public`, seharusnya **121**. Daftar lengkapnya sama dengan 56 ayat yang memicu koreksi `page_data.go`.

**Selisih teks terjemahan (terdokumentasi):** `public` vs `quran` berbeda pada 935 ayat (resource 33) dan 311 ayat (resource 20). Dua penyebab, keduanya bukan bug parser:

1. Penanda catatan kaki. QF menyisipkan `<sup foot_note=...>1</sup>` langsung di dalam teks. Builder membuangnya dari kolom `text` dan menyimpan isinya di kolom `footnotes` — 825 ayat (id) dan 1613 ayat (en) punya catatan kaki yang dulu **dibuang sama sekali** oleh `cleanTranslation`.
2. Perubahan redaksi QF. Contoh nyata `2:2`: `public` menulis "Kitab (Alquran) ini…", QF menulis "Kitab (Al-Qur\`an) ini…". Contoh lain `74:3`: `public` "dan agungkanlah Tuhanmu," (huruf kecil), QF "Dan agungkanlah Tuhanmu,".

**Pelajaran yang harus dibaca sebelum menyentuh bagian ini:**

- **Build penuh hanya terjadi saat bootstrap.** Selebihnya build **delta**: watermark di `quran.build_watermark` menyimpan waktu MULAI build sukses terakhir, dan hanya record `qf_raw` dengan `synced_at` lebih baru yang diproses. Waktu mulai (bukan selesai) dipakai supaya record yang masuk di tengah build pasti ikut pada siklus berikutnya — paling buruk memproses ulang, tidak pernah melewatkan.
- **Delta harus melihat LIMA sumber ayat, bukan hanya `verse`.** `quran.verses` dibangun dari `verse`, `word`, `mushaf_page`, transliterasi, dan arti kata. Kalau hanya `verse.synced_at` yang diperiksa, perubahan harakat pada satu kata tidak akan merambat ke ayat — dan hasilnya bukan error, melainkan **data basi yang diam-diam tetap tampil**. Pemetaannya ada di `changedVerseKeys` (`internal/quran/build/watermark.go`), dan dijaga test `TestBuildDeltaOnlyTouchesChangedVerses` yang sudah diverifikasi gagal kalau ketergantungan `word` dihapus.
- **`row_number()` harus dihitung atas SELURUH 6236 ayat, lalu difilter.** Kalau dihitung atas hasil filter, `1:2` akan mendapat id=1 dan bentrok dengan `1:1` (`duplicate key`). Filter `$2` diterapkan setelah nomor urut terbentuk.
- **Ambang 30%.** Kalau lebih dari 30% ayat harus dibangun ulang (mis. setelah `resync_required`), builder beralih ke build penuh — lebih cepat daripada 1870 UPDATE terpisah.
- **Schema `quran` dibuat admin, bukan goose.** Sama seperti `qf_raw`: `migrator` tidak punya `CREATE ON DATABASE`. Blok `2c` di `../db-role-permission.sql` yang menyiapkannya, dan **harus dijalankan sebelum `docker compose up` di server** — container menjalankan migrasi saat start, dan `0044` akan gagal tanpa schema itu.
- **Build dijalankan dari dalam worker sync, bukan perintah terpisah.** Data di `qf_raw` baru berguna setelah dirakit. Kalau langkahnya manual, ia mudah terlupa dan aplikasi tetap membaca data lama tanpa ada yang tahu. Build dipicu setiap siklus yang membawa `perubahan > 0` atau `snapshot > 0`; incremental bersih melewatinya.
- **Tiga kolom sengaja tidak dibuat** di `quran.verses`: `text_uthmani_simple`, `text_imlaei_simple`, `text_qpc_hafs`. Ketiganya tidak tersedia di Content Sync, dan penelusuran sampai ke widget Flutter `qurafy_app` menunjukkan tidak ada satu pun yang dibaca aplikasi — hanya dideklarasikan di model lalu dibuang. `saved_verse_card.dart` memakai `textUthmani` (selalu terisi), sehingga cabang `textIndopak`/`textImlaei` tidak pernah jalan.
- **`name_en`/`name_id` datang dari API publik** `/chapters?language=en|id`, karena Content Sync tidak mengirim nama terjemahan sama sekali (record `chapter` hanya berisi `name_arabic`, `name_simple`, `name_complex`, `revelation_place`, `revelation_order`, `bismillah_pre`, `verses_count`). Ini satu-satunya data Layer B dari luar sync: 114 baris metadata katalog, sudah dicocokkan identik 114/114 dengan `public.surahs`.
- **Pemetaan qari harus eksplisit.** `public.reciters.qf_chapter_recitation_id` diisi migrasi `0044` (satu blok `UPDATE` di dalamnya). ID qari internal dan ID resource QF kebetulan sama untuk tujuh qari sekarang, tapi itu **kebetulan** — menyamakan angka akan membuat audio menempel ke qari salah tanpa error kalau QF menambah qari.
- **Semua schema Layer B ada di satu migrasi `0044_quran_schema.sql`.** Tabel, view, watermark, index delta, dan pemetaan qari digabung di sana supaya `down`-nya bersih dan urutan tidak bergantung pada beberapa file. Index `record_word_id_idx` dan `record_synced_at_idx` **wajib ada**: tanpa keduanya build delta memindai 171.910 + 77.429 record setiap kali, dan gunanya hilang.
- **Transliterasi dan arti kata TIDAK boleh diasumsikan berubah bersama `word`.** Keduanya hanya menyimpan `word_id`, tidak punya `verse_key`. Kalau QF memperbaiki satu transliterasi saja, record `word`-nya tidak tersentuh — jadi pencarian `word_id -> verse_key` harus lewat record `word` **tanpa** syarat `synced_at`. Sudah diverifikasi: mengubah transliterasi saja tetap merambat ke ayat.

#### Hasil build delta (terukur)

| Skenario | Waktu |
| :-- | :-- |
| Build penuh (bootstrap) | **31,2 s** — 29 s di antaranya agregasi 43.652 `audio_segment` |
| 1 baris terjemahan berubah | **210 ms** |
| 1 kata berubah (merambat ke ayat) | **1,25 s** |
| Tidak ada perubahan | **128 ms** |

Audio menjadi langkah termahal pada build penuh, dan justru langkah yang paling sering tidak berubah. Delta membuat perubahan teks tidak lagi menyentuhnya sama sekali.

---

### Langkah 6 — Validasi Integrasi dengan Schedule, Group, dan Analytics

**Tujuan:** memastikan data pengguna (plan, schedule, group, analytics) tetap konsisten meski sumber konten Quran sudah berubah. Ini langkah yang **tidak menghapus atau mengubah** tabel data pengguna.

**Cara kerja:** buat query yang bisa dijalankan di **dua database** — database UAT sekarang (masih `public.*`) dan database lokal/environment migrasi (sudah `quran.*`) — lalu bandingkan hasilnya. Hasil harus identik untuk data pengguna yang sama.

**Aktivitas:**

1. Di UAT, cari sample data pengguna dengan query berikut:

   ```sql
   -- Personal plan dengan schedule lintas surah
   SELECT p.id AS plan_id, p.user_id,
          s.start_position->>'surah' AS start_surah,
          s.end_position->>'surah' AS end_surah
   FROM khatam_plans p
   JOIN plan_schedules s ON s.plan_id = p.id
   WHERE s.start_position->>'surah' <> s.end_position->>'surah'
   LIMIT 5;

   -- Group dengan relay slot yang sudah done
   SELECT g.id AS group_id, r.id AS slot_id, r.assignee_id
   FROM khatam_groups g
   JOIN group_relay_slots r ON r.group_id = g.id
   WHERE r.status = 'done'
   LIMIT 5;

   -- User dengan saved verses
   SELECT user_id, count(*) AS saved_count
   FROM user_saved_verses
   GROUP BY user_id
   ORDER BY saved_count DESC
   LIMIT 5;
   ```

2. Catat sample `plan_id`, `group_id`, `slot_id`, dan `user_id` dari hasil query UAT.

3. Jalankan **query pembanding di bawah ini** di kedua database (UAT dengan `public.verses` dan lokal dengan `quran.verses`), lalu bandingkan output baris per baris.

**Query Pembanding — jalankan di UAT (`public.*`) dan di lokal (`quran.*`):**

```sql
-- 1. Verse count & boundary untuk personal plan schedule
SELECT s.id AS schedule_id,
       GREATEST(ve.id - vs.id + 1, 0) AS verse_count,
       vs.id AS start_global_id, ve.id AS end_global_id
FROM plan_schedules s
JOIN __SCHEMA__.verses vs
  ON vs.surah_id = (s.start_position->>'surah')::smallint
 AND vs.verse_number = (s.start_position->>'verse')::smallint
JOIN __SCHEMA__.verses ve
  ON ve.surah_id = (s.end_position->>'surah')::smallint
 AND ve.verse_number = (s.end_position->>'verse')::smallint
WHERE s.plan_id = '<plan_id dari UAT>';

-- 2. Verse count untuk group relay slot yang done
SELECT r.id AS slot_id,
       GREATEST(ve.id - vs.id + 1, 0) AS verses_read,
       vs.id AS start_global_id, ve.id AS end_global_id
FROM group_relay_slots r
JOIN __SCHEMA__.verses vs
  ON vs.surah_id = r.start_surah AND vs.verse_number = r.start_ayah
JOIN __SCHEMA__.verses ve
  ON ve.surah_id = r.end_surah AND ve.verse_number = r.end_ayah
WHERE r.id = '<slot_id dari UAT>';

-- 3. Group analytics verses_read per assignee
SELECT r.assignee_id,
       COALESCE(SUM(GREATEST(ve.id - vs.id + 1, 0)), 0) AS total_verses_read
FROM group_relay_slots r
JOIN __SCHEMA__.verses vs
  ON vs.surah_id = r.start_surah AND vs.verse_number = r.start_ayah
JOIN __SCHEMA__.verses ve
  ON ve.surah_id = r.end_surah AND ve.verse_number = r.end_ayah
WHERE r.group_id = '<group_id dari UAT>'
  AND r.status = 'done'
GROUP BY r.assignee_id;

-- 4. Saved verses masih punya teks ayat
SELECT sv.id, sv.verse_key, v.id AS verse_id, v.text_uthmani
FROM user_saved_verses sv
LEFT JOIN __SCHEMA__.verses v ON v.verse_key = sv.verse_key
WHERE sv.user_id = '<user_id dari UAT>'
LIMIT 20;

-- 5. daily_verses masih merujuk ke ayat yang valid
SELECT count(*) AS broken_daily_verse
FROM daily_verses dv
LEFT JOIN __SCHEMA__.verses v ON v.id = dv.verse_id
WHERE v.id IS NULL;
-- Harapan: 0
```

**Catatan:** ganti `__SCHEMA__` dengan `public` saat dijalankan di UAT, dan `quran` saat dijalankan di lokal.

**Gerbang 6:** hasil query 1-5 identik antara UAT (`public.*`) dan lokal (`quran.*`) untuk sample data pengguna yang sama.

---

### Langkah 7 — Switch Baca via Flag `QURAN_DATA_SOURCE`

**Tujuan:** backend bisa membaca `quran.*` tanpa mengubah kontrak API. Jalur lama tetap ada sebagai pembanding.

**Pendekatan:** arahkan `db/queries/quran.sql` dan `db/queries/saved_verses.sql` ke schema `quran`, lalu `sqlc generate`. **Jangan** ubah enam query saved-verse sekaligus — ubah satu, verifikasi, lanjut.

| File | Perubahan |
| :-- | :-- |
| `db/queries/quran.sql` | `FROM surahs` → `FROM quran.surahs`; `FROM verses` → `FROM quran.v_verses`; `FROM surah_audio_timings` → `FROM quran.surah_audio_timings` |
| `db/queries/quran.sql` | `CountHikmahVersePool` / `GetHikmahVersePoolEntry` → filter dari `quran.v_verses.translation_id` (lihat 3.3: bekukan pool per tanggal) |
| `db/queries/saved_verses.sql` | 6× `LEFT JOIN verses v` → `LEFT JOIN quran.v_verses v` (kolom harus identik, view menjaminnya) |
| `db/queries/group.sql` | `SumMemberReadingStatsByAssignee`: `LEFT JOIN verses` → `LEFT JOIN quran.verses`. **Aritmetika `ve.id - vs.id + 1` dipertahankan** — sah hanya karena Opsi A dibuktikan di Langkah 2. |
| `db/queries/khatam.sql` | 4× `LEFT JOIN surahs s` → `LEFT JOIN quran.surahs s` |
| `scripts/refill_user_analytics.sql` | `FROM verses` → `FROM quran.verses` (2 blok) |
| `internal/quran/usecase/service.go` | Invalidate cache setelah sync: hapus `quran:*` **setelah** rebuild Layer B sukses |
| `internal/quran/usecase/recitation.go:65` | `formatAudioURL`: kenali host yang dikirim `chapter_recitations` |

**Invalidasi cache — sering terlupa:** `getSurahTimingMap` dan `VersesBySurah` menyimpan hasil 24 jam. Kalau Layer B berubah dan cache tidak dihapus, pengguna melihat data lama sampai sehari. Worker harus memanggil invalidasi setelah commit, bukan setelah build.

**Verifikasi:**

```bash
sqlc generate
go build ./...
make check
```

Uji berdampingan (jalankan sebelum menghapus jalur legacy):

```bash
# Jalankan skrip pembanding: untuk 114 surah, ambil response API dari kedua sumber
# dan bandingkan field per field.
```

```sql
-- Bandingkan hasil agregat yang dipakai fitur
-- (jalankan di dua salinan database, satu legacy satu sync)
SELECT count(*) AS total,
       min(id) AS min_id, max(id) AS max_id,
       (max(id) = count(*)) AS kontigu
FROM quran.verses;
```

**Gerbang 7:** seluruh endpoint di `docs/core/api-contract.md` mengembalikan bentuk yang identik (camelCase, field lengkap) dari kedua sumber, **kecuali** selisih yang sudah didokumentasikan di Langkah 5. Test `internal/quran/...` dan `internal/savedverse/...` hijau tanpa perubahan ekspektasi kecuali yang disengaja.

---

### Langkah 8 — Jadwalkan Worker, Alarm, dan Runbook

**Tujuan:** sync berjalan tanpa campur tangan manusia, dan kegagalannya terdeteksi sebelum jadi pelanggaran.

| File | Perubahan |
| :-- | :-- |
| `internal/container/jobs.go` | Tambah slot job sync (pola sama seperti `reminderFn`, `notificationFn`) |
| `internal/container/container.go` | Wire worker bila `QURAN_DATA_ENABLED=true` |
| `deploy/uat/docker-compose.yaml` | Env baru untuk worker; pertimbangkan service terpisah supaya API restart tidak menghentikan sync |
| Health endpoint internal | Tampilkan umur data (`now() - last_success_at`) dan status `sync_run` terakhir |

Threshold alarm (dari PRD §10): peringatan > 72 jam, kritis > 120 jam, dan sync gagal 2× berturut-turut. Batas keras QF 7 hari — alarm harus berbunyi jauh sebelum itu.

`docs/ops/qf-sync-runbook.md` (**baru**): langkah saat sync gagal berhari-hari — cek token, cek kredensial di Developer Console, bootstrap ulang manual, hubungi QF (`developers@quran.com`).

**Verifikasi:**

- Worker berjalan 7 hari berturut-turut di UAT tanpa intervensi.
- Uji alarm dengan memaksa `last_success_at` mundur 80 jam.
- Uji runbook dari nol oleh orang yang tidak menulisnya.

**Gerbang 8:** 7 hari uptime sync tanpa intervensi, alarm teruji, runbook teruji oleh orang lain.

---

### Langkah 9 — Cutover dan Pemusnahan Data Legacy

**Tujuan:** tidak ada lagi jalur non-compliant yang hidup. Ini satu-satunya langkah yang menghapus sesuatu.

**Urutan wajib — jangan diacak:**

1. **Backup + uji restore.** Ambil `pg_dump`, restore ke database terpisah, verifikasi jumlah baris tabel data pengguna (schedule, plan, group, analytics) identik. Backup tanpa uji restore bukan backup.
2. **Verifikasi lagi data pengguna** di database target **sebelum** drop:
   ```sql
   SELECT count(*) FROM khatam_plans;
   SELECT count(*) FROM plan_schedules;
   SELECT count(*) FROM reading_sessions;
   SELECT count(*) FROM khatam_groups;
   SELECT count(*) FROM group_relay_slots;
   SELECT count(*) FROM user_daily_reading_stats;
   SELECT count(*) FROM user_saved_verses;
   SELECT count(*) FROM daily_verses;
   ```
   Catat jumlahnya. Setelah drop, jumlah harus identik.
3. **Matikan seeder.** Hapus `cmd/seed_quran/` dan target `seed-quran` di `Makefile`.
4. **Putus FK `daily_verses`.** Migrasi `0047_daily_verses_drop_fk.sql`:
   ```sql
   ALTER TABLE daily_verses DROP CONSTRAINT daily_verses_verse_id_fkey;
   ```
   Tanpa `CASCADE` — sesuai PRD §12.1. Data `daily_verses` **tidak dihapus**, hanya constraint yang dilepas. Kolom `verse_id` tetap ada sebagai referensi lemah, **tidak ditambahkan FK baru ke `quran.verses`** karena sync ulang QF dapat mengganti baris `quran.verses`.
5. **Cari sisa ketergantungan** sebelum drop:
   ```sql
   SELECT conrelid::regclass AS tabel, conname, pg_get_constraintdef(oid)
   FROM pg_constraint
   WHERE contype = 'f'
     AND confrelid IN ('public.verses'::regclass, 'public.surahs'::regclass,
                       'public.surah_audio_timings'::regclass, 'public.reciters'::regclass);

   SELECT dependent_ns.nspname, dependent_view.relname
   FROM pg_depend
   JOIN pg_rewrite ON pg_depend.objid = pg_rewrite.oid
   JOIN pg_class dependent_view ON pg_rewrite.ev_class = dependent_view.oid
   JOIN pg_namespace dependent_ns ON dependent_ns.oid = dependent_view.relnamespace
   JOIN pg_class source_table ON pg_depend.refobjid = source_table.oid
   WHERE source_table.relname IN ('verses','surahs','surah_audio_timings');
   ```
6. **Drop tabel legacy** (migrasi `0048`), tanpa `CASCADE`:
   ```sql
   DROP TABLE public.surah_audio_timings;
   DROP TABLE public.verses;
   DROP TABLE public.surahs;
   ```
   `public.reciters` **tidak** dihapus.
7. **Verifikasi data pengguna setelah drop** dengan query count yang sama dengan langkah 2.
8. **Hapus flag `QURAN_DATA_SOURCE`** dan seluruh jalur legacy di kode.
9. **Bersihkan backup lama.** `/opt/qurafy/backups/` di server UAT menumpuk tanpa retensi (`.github/workflows/deploy-uat.yaml:101-124`). Hapus backup yang memuat data legacy, dan tetapkan retensi eksplisit di workflow.
10. **Hapus `docs/quran/quran-migration-roadmap.md`** dan `docs/quran/quran-data-resources.md` — keduanya mendokumentasikan arsitektur seeder yang sudah tidak ada, dan akan menyesatkan pembaca berikutnya.
11. **Hapus `cmd/qf-poc/`** — alat POC Langkah 0. Sisa pakai: `pages`/`juz` hanya dipakai sampai Langkah 5 selesai; `mushaf-compare` sudah selesai sejak keputusan `mushafs:2` dikunci. Paket `internal/quran/foundation/` **tetap** dipakai worker sync. Setelah dihapus, jalankan `grep -rn "qf-poc" docs/ cmd/ internal/` dan perbarui referensinya (termasuk §0.1, §0.9, dan Langkah 1).

**Verifikasi:**

```sql
SELECT to_regclass('public.verses'),
       to_regclass('public.surahs'),
       to_regclass('public.surah_audio_timings');
-- Harapan: tiga NULL

SELECT count(*) FROM quran.verses;  -- harapan 6236

-- Verifikasi data pengguna masih utuh setelah drop
SELECT count(*) FROM khatam_plans;
SELECT count(*) FROM plan_schedules;
SELECT count(*) FROM reading_sessions;
SELECT count(*) FROM khatam_groups;
SELECT count(*) FROM group_relay_slots;
SELECT count(*) FROM user_daily_reading_stats;
SELECT count(*) FROM user_saved_verses;
SELECT count(*) FROM daily_verses;
-- Bandingkan dengan angka yang dicatat sebelum drop. Harus identik.
```

```bash
grep -rn "seed_quran\|api.qurancdn.com\|api.quran.com" --include=*.go --include=*.yaml --include=Makefile . | grep -v "_test.go"
# Harapan: kosong
```

**Gerbang 9:** semua endpoint berfungsi setelah drop, tidak ada referensi ke endpoint reguler di kode non-test, backup legacy terhapus, retensi backup eksplisit, data pengguna tetap ada.

---

### Langkah 10 — Utang Terkait yang Tidak Memblokir Cutover

Dikerjakan setelah Langkah 9, berurutan sesuai risiko. Semua utang ini **tidak menyentuh** data schedule, plan, group, atau analytics.

| # | Utang | Kenapa ditunda | Tenggat |
| :-- | :-- | :-- | :-- |
| 10.1 | Retensi `notification_items.body` & `daily_verses.push_body` untuk kategori hikmah | Butuh keputusan produk (3.4) | Sebelum rilis publik |
| 10.2 | `user_saved_verses`: buang `page_number`/`juz_number`/`surah_name`, ambil via join | Perubahan kontrak internal | Sebelum rilis publik |
| 10.3 | Satukan `pkg/quran/metadata.go` (nama surah, `page_data.go`, `juzStart`) ke sumber tunggal `quran.*` | Sumber keempat yang bisa menyimpang | Sebelum rilis publik |
| 10.4 | `defaultAyahAudioURL` → ambil dari `reciters.qf_recitation_id` + `chapter_recitations` | Dua sumber kebenaran qari | Sebelum rilis publik |
| 10.5 | Rotasi `QURAN_CLIENT_SECRET` prelive di `.env.local`/`.env.uat`; pindah ke secret manager | Higiene, bukan kebocoran (file tidak ter-track) | Segera |
| 10.6 | Atribusi QF + atribusi per terjemahan di UI | Butuh kerja Flutter | Gerbang rilis |
| 10.7 | Hapus `ChapterAudioFile.ID` dari kontrak API (kebocoran kolom serial) | Perubahan kontrak | Setelah app stabil |

---

## 5. Ringkasan Gerbang

| Langkah | Gerbang | Kalau gagal |
| :-- | :-- | :-- |
| 0 | Sampel response + jawaban 3.1-3.3 tercatat; tabel data pengguna dilindungi | Perbaiki dokumen dulu |
| 1 | `make check` hijau, tidak ada token di log | Perbaiki config/test |
| 2 | `selisih id = 0` | **Revisi dokumen ke Opsi B** |
| 3 | `up`/`down`/`up` bersih | Perbaiki migrasi |
| 4 | Sync kedua = 0 perubahan; crash = rollback bersih | Perbaiki worker |
| 5 | Semua paritas SQL sesuai, rebuild idempotent | Perbaiki builder |
| 6 | Schedule/group/analytics/saved verses konsisten untuk data pengguna yang sama | Perbaiki query / aritmetika |
| 7 | Bentuk response identik kedua sumber | Perbaiki query / view |
| 8 | 7 hari uptime sync tanpa intervensi | Perbaiki jadwal/alarm |
| 9 | `to_regclass` = NULL, data pengguna tetap ada, tidak ada referensi lama | Perbaiki urutan cutover |

**Status per 2026-10-29 — LANGKAH 0 SELESAI. Mushaf acuan terkunci: `mushafs:2`.**

- ✅ Token & klien berhasil. Verifikasi lewat `go run ./cmd/qf-poc verify`.
- ✅ **Permission Sync production DISETUJUI.**
- ✅ **`quran_core:1` production: 90.345 record**, cocok 100% dengan kontrak docs (§0.9).
- ✅ **Paritas 6.236 ayat vs `public.verses`: `beda_id = 0`.** Opsi A terbukti penuh (§0.11).
- ✅ **Paritas audio: 798/798 baris, 0 beda** pada URL, durasi, dan jumlah segmen (§0.16).
- ✅ Mapping 7 reciter → `chapter_recitations` terverifikasi 7/7 (§0.7).
- ✅ Regex pembersih footnote diuji: **0 sisa markup**, pool hikmah 5.161.
- ✅ **Mushaf acuan DIKUNCI: `mushafs:2` (QCF V1, "Medina Mushaf")** — dikonfirmasi pemilik produk dari mushaf fisik (D7).
- ✅ **Audit menyeluruh pembagian halaman SELESAI** (§0.16b). Tabel acuan 604 halaman / 6.236 ayat / urut naik / tanpa celah.
- ✅ Keputusan final terkunci: **D1, D2, D3, D4, D5, D6, D7** (§0.17).
- ⚠️ **3 perbaikan terdaftar untuk Langkah 5** (bukan blocker Langkah 1):
  - D5a: `verses.page_number` **56 ayat** salah
  - D5b: `page_data.go` **25 baris** dari 604 salah
  - D6: `juzStart` **Juz 20** salah (`27:60` → `27:56`). **Juz 4 `{3,92}` BENAR — jangan diubah.**
- ✅ **`surahs` (DB & Go) BENAR 114/114** — keputusan lama untuk mengubahnya **dibatalkan**.
- ⏸ Perubahan tampilan yang direncanakan (D2, D1): format transliterasi, pool hikmah 5.163 → 5.161.
- ⏸ Rotasi client secret production setelah fitur berjalan sukses.

**GERBANG LANGKAH 0 LULUS.** Langkah 1 (config + klien QF) boleh dimulai.

**Catatan penting untuk pelaksana Langkah 5:** jangan pernah memakai `mushafs:4` untuk pembagian halaman. Seluruh acuan halaman adalah **`mushafs:2`**.

## 6. Risiko Teknis yang Sudah Terlihat di Kode

| Risiko | Bukti | Dampak | Deteksi |
| :-- | :-- | :-- | :-- |
| `verses.id` bukan indeks global | `group.sql` `ve.id - vs.id + 1`; `ListVersesByGlobalRange` `WHERE id BETWEEN` | Statistik & porsi grup salah **tanpa error** | Gerbang 2 |
| Pembagian halaman berbeda | `verses.page_number` (56 ayat) + `page_data.go` (25 baris) memakai `mushafs:4`, sedangkan `surahs` memakai `mushafs:2` | Navigasi per halaman & `pageNumber` ayat meleset; **`surahs`/`/chapters` tidak terpengaruh** | §0.16b, Gerbang 5 |
| `juzStart` Juz 20 salah | Go `{27,60}` (tengah baris), seharusnya `{27,56}` (awal halaman). **Juz 4 `{3,92}` sudah BENAR** | `JuzStart(20)`/`JuzForGlobalIndex()` meleset 4 ayat; `juzNumber` API tidak terpengaruh | §0.16b, Gerbang 5 |
| **QF `juz.first_verse_id` tidak cocok tata letak** | Juz 4: QF `3:93` (tengah baris) vs tata letak `3:92` (awal halaman) | Menyalin `first_verse_id` mentah akan merusak juz yang tadinya benar | §0.16b — **pakai posisi baris, bukan `first_verse_id`** |
| `init()` tidak memvalidasi kebenaran | Hanya cek batas halaman *valid*, bukan cocok acuan; `{80,41}` lolos padahal `{81,1}` | 25 baris salah tidak terdeteksi | D5b test regresi |
| Footnote hilang | `cleanTranslation` membuang `<sup>`; PRD minta disimpan | Kehilangan data referensi | Gerbang 5 |
| Cache basi setelah sync | TTL 24 jam di `service.go:58-59` | Pengguna lihat data lama 1 hari | Gerbang 7 |
| `LEFT JOIN` menelan ketiadaan ayat | 6 query `saved_verses.sql` | Bookmark tampil kosong tanpa error | Gerbang 7 |
| Data pengguna terhapus saat cutover | `DROP TABLE public.verses` berisiko memicu CASCADE atau putus FK tak terduga | Plan, schedule, analytics hilang sebagian | Gerbang 9 |
| Resource QF non-public | Prelive hanya 2 surah | Konten tidak lengkap | Gerbang 0 |
| Backup memuat konten QF | `deploy-uat.yaml:101-124` tanpa retensi | Salinan melebihi ketentuan | Gerbang 9 |

## 7. Yang HARUS Dikonfirmasi ke QF Sebelum Rilis

Ini bukan pertanyaan teknis dan tidak bisa dijawab repo ini:

1. Status persetujuan production untuk `quran_core:1` — tanpa ini Langkah 7+ tidak bisa diuji dengan data lengkap.
2. Format dan penempatan atribusi QF yang diwajibkan di UI.
3. Apakah aplikasi berbayar (konten gratis, fitur berbayar) diperbolehkan, dan syarat tambahannya.
4. Apakah data yang **sudah** tersimpan dari endpoint reguler (sebelum migrasi) boleh dipertahankan sampai cutover, atau harus dihapus lebih cepat.
5. Apakah cache di perangkat pengguna memerlukan kondisi khusus.
6. Apakah data personal schedules, plans, group plans, dan analytics yang sudah tersimpan boleh tetap merujuk ke `verse_id` lama sampai cutover, dan apakah perlu konfirmasi tertulis untuk itu.

**Blocker yang ditemukan di Langkah 0 — STATUS SETELAH BACA DOCS RESMI (§0.6):**

7. ~~`quran_core` kosong di prelive~~ → **TERJAWAB, BUKAN BUG.** Dokumentasi resmi QF menyatakan eksplisit: *"The `quran_core:1` contract requires the complete canonical Quran, including all 114 surahs... Prelive's limited dataset does not satisfy that contract, so use the complete production resource with approved production access."* **`quran_core` tidak akan pernah tersedia di prelive.** Tidak perlu tanya QF. Tindakan: minta akses production (lihat §0.6 opsi A/B/C).
8. ~~`translations:20` kosong~~ → **Kemungkinan bukan blocker.** Dokumentasi memperingatkan *"do not assume an example's production resource ID is published in prelive"*. Resource 20 kemungkinan hanya tidak dipublish di prelive. **Tindakan: verifikasi di production**, bukan tanya QF.
9. ~~`word_by_word_*:1` kosong~~ → **Nomor resource saya salah.** Docs menyebut `word_by_word_transliterations:60` (77.429 record di production). **Tindakan: coba ID 60 di production.**
10. ~~Prelive hanya 2 surah~~ → **TERJAWAB, PERILAKU TERDOKUMENTASI.** *"Prelive... contains only Al-Fatihah (surah 1) and Al-Baqarah (surah 2)"*. **Tindakan: validasi penuh wajib di production.**

**Kesimpulan: TIDAK ADA pertanyaan yang perlu diajukan ke QF.** Semua sudah terjawab dokumentasi. Yang tersisa hanyalah **keputusan akses production** oleh pemilik produk.

Alamat `developers@quran.com` hanya dipakai kalau nanti muncul masalah baru di production yang tidak dijelaskan dokumentasi.

---

## 8. Referensi File

Dokumen ini merujuk file berikut. Kolom "Dibaca" menandakan sudah diverifikasi langsung, bukan diasumsikan.

| File | Dibaca | Peran |
| :-- | :-- | :-- |
| `migrations/0008_quran_master_tables.sql` | ✓ | Skema `surahs`, `verses`, `reciters`, `surah_audio_timings` |
| `migrations/0009_add_arabic_text_fields_to_verses.sql` | ✓ | 7 kolom teks tambahan |
| `migrations/0010_user_saved_verses.sql` | ✓ | Salinan turunan di data pengguna |
| `migrations/0018_notification_center.sql` | ✓ | FK `daily_verses.verse_id`, index hikmah |
| `db/queries/quran.sql` | ✓ | 11 query quran |
| `db/queries/saved_verses.sql` | ✓ | 6 `LEFT JOIN verses` |
| `db/queries/group.sql` | ✓ | `SumMemberReadingStatsByAssignee` |
| `scripts/refill_user_analytics.sql` | ✓ | 2 blok bergantung `verses` |
| `cmd/seed_quran/main.go`, `types.go` | ✓ | Sumber non-compliant, asal asumsi `id` |
| `internal/quran/repository/*.go` | ✓ | Interface + mapping |
| `internal/quran/usecase/reader.go`, `recitation.go`, `service.go` | ✓ | URL audio, cache, format timing |
| `internal/quran/usecase/schedule_verses.go` | ✓ | Aritmetika global index |
| `internal/notification/usecase/hikmah.go`, `copy.go` | ✓ | Render terjemahan ke notifikasi |
| `internal/config/config.go` | ✓ | Tidak ada field QF |
| `internal/container/jobs.go`, `services.go` | ✓ | Slot job, wiring |
| `deploy/uat/docker-compose.yaml` | ✓ | Env QF tidak dikonsumsi |
| `.github/workflows/deploy-uat.yaml` | ✓ | Backup tanpa retensi |
| `pkg/quran/metadata.go`, `page_data.go` | ✓ | Sumber literal nama & halaman |
| `docs/features/migration-seeder-to-QF-content-sync.md` | ✓ | Dokumen keputusan (PRD) |
