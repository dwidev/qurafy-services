# PRD: Migrasi Qurafy dari Seeder Permanen ke Quran Foundation Content Sync

*Versi 1.1 · 28 Oktober 2026 · Status: Draft untuk review, disesuaikan dengan skema database aktual · Fase produk: UAT (pra-rilis)*

## 1. Ringkasan Eksekutif

Qurafy saat ini mengisi database PostgreSQL lewat seeder satu kali dari API publik (`api.quran.com`, `api.qurancdn.com`) dan beberapa sumber pihak ketiga. Setelah seeder dijalankan, data tidak pernah diperbarui. Pola ini bertentangan dengan Developer Terms Quran Foundation (QF), yang melarang menyimpan konten QF lebih dari 1 minggu kecuali QF mengizinkan secara eksplisit atau konten tersebut tersedia lewat Content Sync APIs.

PRD ini mendefinisikan migrasi ke arsitektur berbasis **Content Sync**: sebuah worker terjadwal yang menyinkronkan konten QF ke **Layer A** (mirror mentah, apa adanya dari QF), lalu membangun **Layer B** (read model yang dipakai aplikasi Qurafy). Karena aplikasi masih UAT, migrasi dilakukan sebelum ada pengguna publik, dan seluruh data hasil seeder lama dibuang sebelum rilis.

**Keputusan inti:**

- Semua konten QF (teks Quran, terjemahan, audio, timing) hanya masuk database lewat Content Sync. Seeder dari endpoint reguler dihapus.
- Satu database, empat schema: `qf_raw` (Layer A, mirror mentah QF), `quran` (Layer B, read model untuk aplikasi), `ext` (sumber non-QF, fase berikutnya), dan `public` (data aplikasi yang sudah ada).
- Tiga tabel Quran hasil seeder di `public` (`surahs`, `verses`, `surah_audio_timings`) dihapus setelah cutover. Tabel aplikasi lain tetap di `public`.
- Worker berjalan harian dengan alarm, jauh di bawah batas 7 hari dari QF.
- Konten Quran tetap gratis. Hanya fitur milik Qurafy (statistik, pengingat cerdas, dll) yang berbayar. Konten QF tidak dikunci di balik paywall.

## 2. Latar Belakang dan Masalah

### 2.1 Kondisi saat ini

| Data | Sumber seeder lama |
| :-- | :-- |
| Metadata surah | `api.quran.com/api/v4/chapters` |
| Teks Arab dan kata-per-kata | `api.qurancdn.com/api/qdc/verses/by_chapter/{n}` |
| Terjemahan (ID 33 Kemenag, ID 20 Saheeh) | `api.quran.com/api/v4/verses/by_chapter/{n}?translations=33,20` |
| Tafsir Ibn Kathir | `api.quran.com/api/v4/tafsirs/169/by_chapter/{n}` |
| Tafsir Kemenag, Al-Mukhtasar, As-Sa'di | `equran.id` dan CDN `spa5k/tafsir_api` (bukan QF) |
| Audio murottal dan segment timing (7 qari) | `api.qurancdn.com/api/qdc/audio/reciters/...` |
| Audio kata per kata | `audio.qurancdn.com/wbw/...` |

Database Qurafy saat ini memiliki 31 tabel di schema `public`, dikelola dengan goose. Hanya tiga tabel yang berisi konten Quran hasil seeder: `surahs`, `verses`, dan `surah_audio_timings`. Tabel `verses` menyimpan teks Arab, dua terjemahan (`translation_id`, `translation_en`), transliterasi, dan `words` JSONB dalam satu baris. Tafsir belum ada di skema, jadi tidak termasuk migrasi inti. Sisanya adalah data aplikasi.

| Kelompok | Tabel | Nasib |
| :-- | :-- | :-- |
| Konten Quran hasil seeder | `surahs`, `verses`, `surah_audio_timings` | Dihapus setelah cutover, diganti schema `quran` |
| Katalog milik Qurafy | `reciters` | Tetap di `public`, ditambah kolom `qf_recitation_id` |
| Data app yang menyimpan rujukan atau salinan konten Quran | `daily_verses`, `user_saved_verses`, `notification_items`, `user_settings` (kolom `recitation_id`) | Tetap, tetapi diperiksa dan disesuaikan (Bagian 8.2) |
| Data app lain | `users`, `refresh_tokens`, `user_devices`, `subscriptions`, `subscription_events`, `iap_verifications`, `idempotency_keys`, `notification_preferences`, `user_reminders`, `user_reminder_settings`, `reminder_logs`, `khatam_groups`, `khatam_plans`, `plan_schedules`, `plan_pauses`, `group_members`, `group_invites`, `group_relay_slots`, `reading_sessions`, `user_daily_reading_stats`, `user_reading_streaks`, `schedule_reflections` | Tetap di `public` |
| Infrastruktur migrasi | `goose_db_version` | Tetap |

### 2.2 Masalah

1. **Kepatuhan.** Menyimpan konten QF tanpa batas waktu dari endpoint reguler tidak sesuai aturan penyimpanan QF. Konsekuensinya, kredensial API dapat dibekukan atau dicabut, dan itu akan mematikan fitur konten saat produk sudah berbayar.
2. **Data basi.** Koreksi terjemahan, perubahan resource, atau penghapusan konten dari QF tidak pernah sampai ke Qurafy.
3. **Risiko bisnis.** Aplikasi akan berbayar dan menargetkan pengguna nyata. Masalah kepatuhan setelah rilis jauh lebih mahal dibanding diselesaikan sekarang saat UAT.
4. **Operasional.** Tidak ada jejak kapan data terakhir diperbarui, tidak ada log, tidak ada alarm.
5. **Campur lisensi.** Data QF dan data pihak ketiga tercampur di tabel yang sama, sehingga sulit dicabut atau diaudit per sumber.

### 2.3 Mengapa sekarang

Aplikasi masih UAT, belum ada pengguna produksi, dan belum ada data pengguna yang bergantung pada struktur lama. Ini waktu termurah untuk mengubah fondasi data.

## 3. Tujuan, Non-Tujuan, dan Metrik Sukses

### 3.1 Tujuan

- G1: Seluruh salinan lokal konten QF berasal dari Content Sync.
- G2: Data selalu segar: sync sukses minimal tiap 24 jam, tidak pernah melewati 7 hari.
- G3: Pemisahan tegas data QF, data pihak ketiga, dan data milik aplikasi.
- G4: Setiap baris data dapat ditelusuri ke sumber, resource, dan waktu sinkronisasi.
- G5: Tidak ada sisa data hasil seeder lama di database, backup, dan dump UAT sebelum rilis.

### 3.2 Non-tujuan

- Mengubah fitur pengguna (statistik, pengingat) atau model langganan.
- Mengintegrasikan QF User APIs (bookmark, sinkronisasi akun QF). Dapat dibahas di PRD terpisah.
- Mirroring file audio mp3 atau gambar Mushaf ke storage sendiri.
- Menyediakan API publik untuk pihak ketiga dari data QF.

### 3.3 Metrik sukses

| Metrik | Target |
| :-- | :-- |
| Selisih waktu sync sukses terakhir | Kurang dari 24 jam (alarm di 72 jam, batas keras 7 hari) |
| Jumlah record `quran_core` setelah bootstrap | 114 chapter, 6.236 verse, 83.665 word, 30 juz, 60 hizb, 240 rub\_el\_hizb |
| Baris data dari seeder lama di database | 0 |
| Sync tanpa perubahan | Mengembalikan daftar perubahan kosong |
| Hasil rebuild Layer B berulang | Identik (idempotent) |

## 4. Aturan QF dan Implikasi Desain

Ringkasan aturan dari dokumentasi QF yang kami baca (Developer Terms, Content Sync Getting Started, Quickstart, Content APIs) dan dampaknya ke desain.

| Aturan | Implikasi desain |
| :-- | :-- |
| Konten QF tidak boleh disimpan lebih dari 1 minggu, kecuali izin eksplisit QF atau tersedia lewat Content Sync | Salinan permanen hanya dari Content Sync. Seeder reguler dihapus. |
| Jika resource tersedia di Content Sync, itu satu-satunya jalur salinan offline | Tidak ada pengambilan konten dari endpoint reguler untuk disimpan. |
| Lakukan sync minimal tiap 7 hari saat ada konektivitas | Jadwal harian, alarm hari ke-3, runbook darurat. |
| Bootstrap hanya mengembalikan resource public. Snapshot untuk resource non-public mengembalikan `snapshot_not_found` (404) | Validasi resource saat bootstrap dan siapkan penanganan resource yang hilang. |
| Token, cursor, dan cache dipisah per environment | Database atau schema terpisah untuk prelive dan production. |
| Simpan `next_sync_token` hanya dari halaman terakhir | Token disimpan paling akhir dalam transaksi yang sama dengan penerapan perubahan. |
| Token OAuth2 diminta dari backend saja dengan client\_credentials, scope content. Minta ulang bila kedaluwarsa atau 401, jangan per request | Modul token dengan cache dan satu kali retry. |
| Setiap request wajib header `x-auth-token` dan `x-client-id` | Klien HTTP terpusat. |
| Font dan gambar Mushaf dari API atau CDN terdokumentasi boleh di-cache dengan akun Developer Console aktif dan atribusi ke QF | Atribusi QF di UI. Cek terms penuh sebelum caching aset. |
| Jangan memakai auto-translate browser pada teks terjemahan | Atribut `translate=no` pada elemen teks terjemahan di klien web. |
| Penggunaan konten tunduk pada lisensi dan atribusi | Tampilkan atribusi per resource (penerjemah, penerbit) di UI. |
| QF dapat membekukan atau mencabut kredensial bila terms dilanggar | Kepatuhan dijadikan gerbang rilis. |

**Catatan:** potongan Developer Terms yang berhasil dibaca bersifat parsial. Item di Bagian 16 wajib diverifikasi ke teks lengkap dan ke tim QF sebelum rilis.

## 5. Cakupan Data: Pemetaan Seeder Lama ke Content Sync

| Tabel dan kolom sekarang | Sumber Content Sync | Catatan |
| :-- | :-- | :-- |
| `surahs`: name\_arabic, name\_simple, verses\_count, revelation\_place, revelation\_order, bismillah\_pre | `quran_core:1` (chapter) | Butuh akses production yang disetujui. Prelive hanya berisi 2 surah. |
| `surahs`: name\_en, name\_id | Belum jelas | Nama terjemahan belum tentu ada di `quran_core`. Verifikasi di Fase 1. |
| `surahs`: start\_page, end\_page; `verses.page_number` | `mushafs:{id}` | Pilih Mushaf dengan pembagian halaman yang sama seperti sekarang (kemungkinan Madani 604 halaman, verifikasi). Fitur khatam dan statistik halaman bergantung pada ini. |
| `verses`: text\_uthmani, text\_imlaei, juz\_number | `quran_core:1` (verse, word, juz) | Teks ayat dirakit dari kata bila perlu. |
| `verses`: text\_uthmani\_tajweed, text\_indopak | `quran_core:1` (word) | `text_indopak` deprecated di QF. Gantinya `text_indopak_nastaleeq`, yang butuh font IndoPak Nastaleeq yang kompatibel. |
| `verses`: text\_qpc\_hafs, text\_uthmani\_simple, text\_imlaei\_simple | `mushafs:4` atau turunan `quran_core` | Padanan belum jelas. Verifikasi di Fase 1. |
| `verses.words` (JSONB) | `quran_core:1` (word) + `mushafs:4` + `word_by_word_translations` | Dirakit di Layer B. |
| `verses`: translation\_id, translation\_en | `translations:33`, `translations:20` | Dipisah ke tabel terjemahan. View kompatibilitas menjaga bentuk lama. Footnote sudah nested, tidak perlu regex. |
| `verses.transliteration` | `word_by_word_transliterations:{id}` | Dirakit dari transliterasi per kata. Cek kecocokan dengan teks sekarang. |
| `surah_audio_timings`: audio\_url, duration\_ms, verse\_timings | `chapter_recitations:{id}` | `audio_url` dari chapter\_audio\_file, `verse_timings` dari audio\_segment. Asal `duration_ms` belum jelas. ID qari QDC belum tentu sama dengan ID resource sync. |
| `reciters` | Bukan konten QF | Katalog Qurafy, tetap di `public`. |
| Tafsir | `tafsirs:169` + sumber non-QF on-demand | QF Ibn Kathir disinkronkan ke `quran.tafsirs` (migrasi 0052). Non-QF (Kemenag, Al-Mukhtasar, As-Sa'di) **tidak dibulk**: diambil per surah saat diminta lewat `GET /quran/tafsirs/{verseKey}` dan di-cache per ayat 24 jam. Lisensi non-QF masih perlu diverifikasi. |
| Audio kata per kata | Tidak ada di sync | Streaming dari URL, tidak di-mirror. Cek terms. |

## 6. Arsitektur

```
 Quran Foundation
  oauth2.quran.foundation  -> token (client_credentials, scope content)
  apis.quran.foundation    -> /content/api/v4/resources/sync, /resources/snapshots/{group}/{id}
            |
            v
  +---------------------------+
  | Sync Worker (cron harian) |  lock, token cache, retry, log
  +-------------+-------------+
                v
  +--------------------------------------------------------+
  | PostgreSQL (satu database)                             |
  |  schema qf_raw : Layer A (mirror mentah QF)            |
  |  schema quran  : Layer B (read model untuk aplikasi)   |
  |  schema ext    : sumber non-QF (fase berikutnya)       |
  |  schema public : data app (users, langganan, khatam,   |
  |                  statistik, pengingat, reciters, ...)  |
  +-------------------------+------------------------------+
                            v
               Backend API Qurafy -> Aplikasi
```

**Prinsip desain:**

1. Layer A (`qf_raw`) tidak pernah diedit manual. Ia hanya diubah oleh worker.
2. Layer B (`quran`) dapat dibangun ulang kapan saja dari Layer A, sehingga dianggap data turunan.
3. Tabel di `public` merujuk ayat lewat `verse_key` (misalnya `2:255`) atau nomor surah dan ayat, tanpa foreign key ke schema `quran`. Rebuild Layer B tidak merusak data pengguna.
4. Semua operasi sync idempotent. Menjalankan ulang setelah crash aman.
5. Pembersihan teks (misalnya merapikan footnote) hanya terjadi di Layer B, tidak pernah di Layer A.

## 7. Skema Layer A (Data QF, schema `qf_raw`)

Layer A menyimpan data apa adanya memakai JSONB, agar penambahan field baru dari QF (seperti yang pernah terjadi pada `text_imlaei` dan `text_indopak_nastaleeq`) tidak memecahkan skema.

```sql
CREATE SCHEMA IF NOT EXISTS qf_raw;

-- Konfigurasi resource yang ingin disinkronkan
CREATE TABLE qf_raw.sync_subscription (
  resource_group text NOT NULL,
  resource_id    text NOT NULL,
  enabled        boolean NOT NULL DEFAULT true,
  note           text,
  PRIMARY KEY (resource_group, resource_id)
);

-- Checkpoint sync, satu baris per environment
CREATE TABLE qf_raw.sync_state (
  environment      text PRIMARY KEY,        -- 'production' | 'prelive'
  filter_hash      text NOT NULL,           -- hash dari filter resources kanonik
  sync_token       text,
  last_success_at  timestamptz,
  last_attempt_at  timestamptz,
  last_error       text
);

-- Log tiap putaran sync
CREATE TABLE qf_raw.sync_run (
  id             bigserial PRIMARY KEY,
  environment    text NOT NULL,
  mode           text NOT NULL CHECK (mode IN ('bootstrap','incremental')),
  started_at     timestamptz NOT NULL DEFAULT now(),
  finished_at    timestamptz,
  status         text NOT NULL CHECK (status IN ('running','ok','failed')),
  pages_fetched  int NOT NULL DEFAULT 0,
  changes_count  int NOT NULL DEFAULT 0,
  snapshots_count int NOT NULL DEFAULT 0,
  error          text
);

-- Status tiap resource
CREATE TABLE qf_raw.resource (
  resource_group text NOT NULL,
  resource_id    text NOT NULL,
  status         text NOT NULL DEFAULT 'active' CHECK (status IN ('active','deleted')),
  snapshot_at    timestamptz,
  last_change_at timestamptz,
  record_count   int NOT NULL DEFAULT 0,
  PRIMARY KEY (resource_group, resource_id)
);

-- Mirror baris data
CREATE TABLE qf_raw.record (
  resource_group text NOT NULL,
  resource_id    text NOT NULL,
  record_type    text NOT NULL,
  record_key     text NOT NULL,
  data           jsonb NOT NULL,
  synced_at      timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (resource_group, resource_id, record_type, record_key)
);
CREATE INDEX record_type_idx ON qf_raw.record (resource_group, resource_id, record_type);

-- Jejak perubahan (opsional, untuk audit dan debugging, retensi pendek)
CREATE TABLE qf_raw.change_log (
  id             bigserial PRIMARY KEY,
  run_id         bigint REFERENCES qf_raw.sync_run(id),
  change_type    text NOT NULL,
  resource_group text,
  resource_id    text,
  record_type    text,
  record_key     text,
  sequence       bigint,
  logged_at      timestamptz NOT NULL DEFAULT now()
);
```

**Catatan:** kunci `qf_raw.record` mengikuti kunci lokal yang direkomendasikan QF: `(resource_group, resource_id, record_type, id atau record_key)`. Apakah `record_key` pada mutasi selalu sama dengan `id` pada baris snapshot harus diverifikasi saat spike (Fase 1). Retensi `change_log` disarankan pendek (misalnya 14 hari) agar tidak menjadi salinan data tersembunyi. Semua tabel ini dibuat lewat migrasi goose.

## 8. Skema Layer B (Read Model Qurafy, schema `quran`)

Layer B adalah tabel yang dibaca backend dan aplikasi. Bentuknya sengaja mengikuti tabel `surahs`, `verses`, dan `surah_audio_timings` yang ada sekarang, supaya perubahan kode backend minimal. Terjemahan dipisah ke tabel sendiri, dan view `quran.v_verses` mengembalikan bentuk `verses` yang lama. Kolom yang sumbernya belum terverifikasi dibuat nullable sampai Fase 1 selesai.

```sql
CREATE SCHEMA IF NOT EXISTS quran;

CREATE TABLE quran.surahs (
  id               smallint PRIMARY KEY,
  name_arabic      varchar NOT NULL,
  name_simple      varchar NOT NULL,
  name_en          varchar,            -- sumber perlu diverifikasi
  name_id          varchar,            -- sumber perlu diverifikasi
  revelation_place varchar,
  revelation_order smallint,
  bismillah_pre    boolean,
  verses_count     smallint NOT NULL,
  start_page       smallint,           -- dari mushafs:{id}
  end_page         smallint,
  synced_at        timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE quran.verses (
  id                     smallint PRIMARY KEY,
  surah_id               smallint NOT NULL REFERENCES quran.surahs(id),
  verse_number           smallint NOT NULL,
  verse_key              varchar NOT NULL UNIQUE,   -- contoh: 2:255
  juz_number             smallint,
  page_number            smallint,                  -- dari mushafs:{id}
  text_uthmani           text NOT NULL,
  text_uthmani_simple    text,
  text_uthmani_tajweed   text,
  text_indopak_nastaleeq text,                      -- pengganti text_indopak (deprecated di QF)
  text_imlaei            text,
  text_imlaei_simple     text,
  text_qpc_hafs          text,
  transliteration        text,                      -- dirakit dari transliterasi per kata
  words                  jsonb,                     -- dirakit dari kata + arti per kata
  synced_at              timestamptz NOT NULL DEFAULT now(),
  UNIQUE (surah_id, verse_number)
);
CREATE INDEX verses_surah_idx ON quran.verses (surah_id, verse_number);

CREATE TABLE quran.translation_resources (   -- metadata + atribusi untuk UI
  resource_id  int PRIMARY KEY,              -- id resource QF, misalnya 33 dan 20
  name         text NOT NULL,
  language     text,
  author       text,
  attribution  text,
  enabled      boolean NOT NULL DEFAULT true
);

CREATE TABLE quran.translations (
  resource_id  int NOT NULL REFERENCES quran.translation_resources(resource_id),
  verse_key    varchar NOT NULL,
  text         text NOT NULL,                -- teks bersih untuk tampilan
  footnotes    jsonb,                        -- footnote dipisah, bukan dibuang
  synced_at    timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (resource_id, verse_key)
);

-- Pengganti public.surah_audio_timings
CREATE TABLE quran.surah_audio_timings (
  reciter_id    smallint NOT NULL,           -- merujuk public.reciters(id), tanpa FK lintas schema
  surah_id      smallint NOT NULL,
  audio_url     text NOT NULL,               -- hanya URL, file tidak disimpan
  duration_ms   integer,                     -- asal nilai diverifikasi di Fase 1
  verse_timings jsonb,                       -- dirakit dari audio_segment
  synced_at     timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (reciter_id, surah_id)         -- tabel lama punya kolom id: cek apakah dipakai backend
);

-- Catatan build: kapan Layer B terakhir dibangun dari snapshot mana
CREATE TABLE quran.build_log (
  resource_group     text NOT NULL,
  resource_id        text NOT NULL,
  built_at           timestamptz NOT NULL DEFAULT now(),
  source_snapshot_at timestamptz,
  row_count          int,
  PRIMARY KEY (resource_group, resource_id, built_at)
);

-- View kompatibilitas: mengembalikan bentuk public.verses yang lama
CREATE VIEW quran.v_verses AS
SELECT v.id, v.surah_id, v.verse_number, v.verse_key, v.juz_number, v.page_number,
       v.text_uthmani, v.text_uthmani_simple, v.text_uthmani_tajweed,
       v.text_indopak_nastaleeq AS text_indopak,   -- sementara, verifikasi tampilannya
       v.text_imlaei, v.text_imlaei_simple, v.text_qpc_hafs,
       v.transliteration, v.words,
       tid.text AS translation_id,
       ten.text AS translation_en
FROM quran.verses v
LEFT JOIN quran.translations tid ON tid.verse_key = v.verse_key AND tid.resource_id = 33
LEFT JOIN quran.translations ten ON ten.verse_key = v.verse_key AND ten.resource_id = 20;

-- Katalog qari tetap di public, ditambah pemetaan ke resource QF
ALTER TABLE public.reciters ADD COLUMN qf_recitation_id int;
```

### 8.1 Sumber non-QF (on-demand, bukan bulk)

Sumber non-QF tidak punya aliran perubahan dan hanya menyajikan satu file per surah, jadi isinya **tidak dibulk ke database**. `usecase.Tafsir` mengambil satu surah dari sumber saat ada request, lalu menyimpan hasilnya di Redis dengan kunci `quran:tafsir:{source}:{verseKey}` selama 24 jam. Satu request pertama mengisi cache semua ayat dalam surah itu, jadi ayat berikutnya tidak memicu request baru.

Tidak ada tabel maupun migration untuk data ini — hanya cache Redis. Kalau kelak ada konten non-QF lain yang perlu disimpan permanen, buat schema/tabelnya saat itu.

### 8.2 Data milik aplikasi (tetap di schema `public`)

Semua tabel aplikasi yang ada tetap di `public` dan tidak dipindah. Aturannya: rujukan ke konten Quran memakai `verse_key` atau nomor surah dan ayat, tanpa foreign key ke schema `quran`. Dengan begitu rebuild Layer B tidak merusak data pengguna, dan data pengguna tidak ikut terhapus bila konten QF dicabut. Tabel berikut perlu diperiksa atau disesuaikan sebelum tabel lama dihapus.

| Tabel | Kolom terkait | Tindakan |
| :-- | :-- | :-- |
| `daily_verses` | `verse_id` (smallint), `push_title`, `push_body` | Cek foreign key ke `verses.id`. Pastikan `id` ayat di `quran.verses` sama dengan yang lama, atau petakan ulang lewat `verse_key`. Cek apakah `push_body` memuat teks terjemahan. |
| `user_saved_verses` | `surah_name`, `page_number`, `juz_number` | Salinan turunan konten Quran yang tersimpan permanen. Simpan cukup `surah_number`, `verse_number`, `verse_key`, lalu ambil sisanya lewat join ke `quran.*` saat baca. |
| `notification_items` | `title`, `body`, `payload` | Cek apakah memuat potongan terjemahan. Bila ya, simpan referensi ayat saja atau batasi retensinya. |
| `reciters` | seluruh tabel | Tetap di `public`, tambah `qf_recitation_id`. ID internal tidak berubah, jadi `user_settings.recitation_id` aman. Kolom `is_active` berfungsi sebagai kill switch qari. |
| `khatam_groups`, `group_relay_slots`, `khatam_plans`, `plan_schedules`, `reading_sessions` | posisi surah dan ayat (angka atau JSONB) | Tidak menyimpan teks Quran. Pastikan tidak ada foreign key ke tabel lama. |
| `user_daily_reading_stats`, `user_reading_streaks` | `total_pages_read` | Bergantung pada pembagian halaman Mushaf. Tetapkan resource Mushaf yang sama dengan sekarang (Fase 1). |

### 8.3 Strategi build Layer B

Untuk skala data ini (6.236 ayat, sekitar 83 ribu kata), Layer B dibangun ulang penuh per resource group dalam satu transaksi (hapus lalu isi ulang) setelah sync yang mengubah group tersebut. Pembaca tetap melihat data lama sampai transaksi commit (MVCC), jadi tidak ada jeda kosong. Pendekatan ini lebih sederhana dan lebih mudah dibuktikan benar dibanding update inkremental.

## 9. Desain Sync Worker

### 9.1 Autentikasi

- Token: `POST https://oauth2.quran.foundation/oauth2/token` dengan HTTP Basic (client ID dan secret), body `grant_type=client_credentials&scope=content`.
- Cache token di memori sampai mendekati kedaluwarsa. Bila API membalas 401, minta token baru dan ulangi request sekali.
- Setiap request ke API: header `x-auth-token` dan `x-client-id`.

### 9.2 Filter resource

Filter dibentuk dari tabel `sync_subscription`, diurutkan kanonik, misalnya `quran_core:1;mushafs:4;translations:20;translations:33;tafsirs:169;chapter_recitations:{id}`. Hash filter disimpan di `sync_state`. Jika hash berubah (resource ditambah atau dikurangi), worker melakukan bootstrap ulang.

### 9.3 Algoritma

```
run_sync(env):
  acquire pg_advisory_lock('qf_sync')            -- cegah dua worker berjalan bersamaan
  run = insert qf_raw.sync_run(status='running')
  state = read qf_raw.sync_state(env)
  filter = build_canonical_filter()

  if state.sync_token is null or state.filter_hash != hash(filter):
      mode = bootstrap  -> GET /resources/sync?bootstrap=true&resources=...&per_page=100
  else:
      mode = incremental -> GET /resources/sync?sync_token=...&resources=...&per_page=100

  snapshots = []
  BEGIN TRANSACTION
    loop pages (ikuti next_page_url apa adanya, sampai has_more = false):
      for change in page.changes (urut sequence naik):
        RESOURCE_CREATE / RESOURCE_INVALIDATE -> upsert qf_raw.resource; snapshots.add(snapshot_url)
        RESOURCE_DELETE -> qf_raw.resource.status='deleted'; delete qf_raw.record milik resource itu
        RESOURCE_UPDATE -> update resource.last_change_at saja
        ROW_CREATE / ROW_UPDATE -> upsert qf_raw.record
        ROW_DELETE -> delete qf_raw.record

    for url in snapshots:                         -- awali path dengan base URL environment yang sama
      records = GET url
      delete qf_raw.record milik resource; insert records; update resource.snapshot_at, record_count

    rebuild schema quran untuk group yang berubah
    save next_sync_token (dari halaman terakhir saja) + last_success_at
  COMMIT
  update sync_run(status='ok'); release lock
  on error: ROLLBACK; sync_run(status='failed'); sync_state.last_error; alert bila perlu
```

### 9.4 Aturan wajib

- Terapkan perubahan sesuai urutan `sequence`.
- Jangan memakai `sync_sequence` atau `sync_until_sequence` sebagai checkpoint. Hanya `next_sync_token`.
- Snapshot adalah kondisi terkini saat diambil, bukan kondisi pada sequence tertentu. Perubahan setelahnya akan datang di sync berikutnya.
- Ikuti `next_page_url` dan `snapshot_url` ke environment yang sama yang mengembalikannya.
- Jika token ditolak server, fallback ke bootstrap ulang (perilaku persisnya diverifikasi di Fase 1).
- Seluruh siklus berada dalam satu transaksi, atau minimal satu transaksi per resource dengan token disimpan setelah semuanya selesai. Jika ukuran data membuat satu transaksi tidak praktis, gunakan staging table lalu swap.

## 10. Operasional

| Aspek | Rancangan |
| :-- | :-- |
| Jadwal | Cron harian (misalnya 03:00 waktu server). Boleh ditambah trigger manual untuk admin. |
| Retry | Backoff eksponensial untuk error jaringan dan 5xx, maksimal beberapa kali per putaran. |
| Konkurensi | `pg_advisory_lock` agar satu worker saja berjalan. |
| Alarm | Peringatan bila `last_success_at` lebih dari 72 jam, kritis bila lebih dari 120 jam (jauh sebelum batas 7 hari). Alarm juga untuk sync gagal 2 kali berturut-turut. |
| Observabilitas | Log terstruktur per putaran (mode, jumlah halaman, perubahan, snapshot, durasi), tabel `qf_raw.sync_run`, dan endpoint health internal yang menampilkan umur data. |
| Kill switch | Kolom `enabled` di `quran.translation_resources` untuk menyembunyikan terjemahan, dan `public.reciters.is_active` untuk menyembunyikan qari, misalnya saat menerima `RESOURCE_DELETE`. |
| Environment | Prelive dan production memakai kredensial, token, cursor, dan database terpisah. |
| Migrasi skema | Semua perubahan schema dan tabel lewat migrasi goose (`-- +goose Up` dan `Down`), agar UAT dan production identik. |
| Runbook | Dokumen langkah jika sync gagal beberapa hari: cek token, cek kredensial, bootstrap ulang manual, hubungi QF. |

## 11. Keamanan dan Kredensial

- Client Secret hanya di backend (secret manager atau env var), tidak pernah di app mobile, repo, screenshot, atau log.
- Rotasi secret terjadwal. Setelah rotate, secret lama tidak berlaku. Pastikan semua service memakai yang baru.
- Token tidak dicatat di log.
- Role database terpisah: role worker sync menulis ke `qf_raw` dan `quran`. Role aplikasi hanya membaca `quran`, tidak punya akses ke `qf_raw`, dan menulis hanya ke tabel `public`.
- Backup database mengikuti kebijakan retensi terbatas. Data QF di dalam backup tunduk pada aturan penyimpanan yang sama, jadi tidak boleh ada backup lama tanpa batas yang menyimpan konten QF hasil seeder.

## 12. Rencana Migrasi

Estimasi durasi bersifat indikatif dan bergantung pada kapasitas tim.

| Fase | Kegiatan | Keluaran | Estimasi |
| :-- | :-- | :-- | :-- |
| 0. Persiapan | Kirim pertanyaan komersial dan atribusi ke QF (Bagian 16). Baca Developer Terms penuh. Simpan Client Secret production di backend. Cek tab Permissions dan Requests di Developer Console. Inventarisasi ketergantungan: jalankan query foreign key (Bagian 12.1) dan lihat isi `daily_verses.push_body` serta `notification_items`. | Kepastian awal, kredensial siap, daftar ketergantungan | 1-2 hari |
| 1. Spike | Ambil token. Bootstrap kecil (`translations:20`), lalu `quran_core:1`. Simpan sampel response nyata. Verifikasi poin Bagian 16 (padanan kolom teks, Mushaf untuk halaman, sumber nama surah, ID qari). | Dokumen bentuk data nyata, skema Layer B final | 2-3 hari |
| 2. Layer A + Worker | Migrasi goose untuk schema `qf_raw`. Modul token, klien HTTP, worker bootstrap dan incremental, lock, log, alarm dasar. | Sync berjalan end-to-end ke `qf_raw` | 4-6 hari |
| 3. Layer B | Migrasi goose untuk schema `quran`, view `quran.v_verses`, dan kolom `public.reciters.qf_recitation_id`. Builder per resource group. Uji paritas terhadap `public.verses`, `public.surahs`, dan `public.surah_audio_timings`. | `quran.*` terisi dan tervalidasi | 4-6 hari |
| 4. Cutover | Backend membaca `quran.*`. Sesuaikan `daily_verses` dan `user_saved_verses` (Bagian 8.2). Hapus tabel Quran lama di `public` (Bagian 12.1), kode seeder, dan data lama di backup serta dump UAT. | Tidak ada sisa data seeder | 2-3 hari |
| 5. Hardening | Uji gagal (crash, jaringan putus, token kedaluwarsa), uji tanpa perubahan, uji sync berhari-hari, runbook. | Worker teruji | 3-4 hari |
| 6. Gerbang rilis | Checklist rilis (Bagian 17) disetujui. | Siap rilis | 1 hari |
| Pasca-migrasi | Tafsir (opsional): tambah `tafsirs:169` dan/atau sumber non-QF di schema `ext`, setelah ada kebutuhan fitur dan lisensi diverifikasi. | Fitur tafsir | Menyusul |

Karena masih UAT, cutover dapat dilakukan langsung (hard cutover) tanpa mode paralel yang panjang. Selama Fase 3 cukup menjaga flag konfigurasi `DATA_SOURCE=legacy|sync` untuk membandingkan hasil, lalu flag dan jalur legacy dihapus di Fase 4.

### 12.1 Urutan Menghapus Tabel Quran Lama

Hapus hanya setelah `quran.*` terbukti benar dan backend sudah membaca schema baru. Jangan memakai `CASCADE`, supaya ketergantungan yang terlewat ditolak Postgres alih-alih terhapus diam-diam.

```sql
-- 1) Cek foreign key yang menunjuk ke tabel lama
SELECT conrelid::regclass AS tabel, conname, pg_get_constraintdef(oid) AS definisi
FROM pg_constraint
WHERE contype = 'f'
  AND confrelid IN ('public.verses'::regclass, 'public.surahs'::regclass,
                    'public.surah_audio_timings'::regclass, 'public.reciters'::regclass);

-- 2) Setelah paritas terbukti dan kode backend pindah ke schema quran
DROP TABLE public.surah_audio_timings;
DROP TABLE public.verses;
DROP TABLE public.surahs;
```

Setelah itu, periksa view, fungsi, dan trigger yang masih merujuk tabel lama, lalu hapus backup dan dump UAT yang masih berisi data seeder. Tabel `public.reciters` tidak dihapus.

## 13. Pengujian dan Kriteria Penerimaan

**Fungsional**

- Bootstrap `quran_core:1` menghasilkan 114 chapter, 6.236 verse, 83.665 word, 30 juz, 60 hizb, 240 rub\_el\_hizb.
- Paritas dengan data lama: `quran.surahs` berisi 114 baris dan `quran.verses` 6.236 baris. `text_uthmani`, `juz_number`, dan `page_number` identik dengan `public.verses` (atau selisihnya terdokumentasi dan disetujui).
- `quran.v_verses` mengembalikan kolom yang sama dengan `public.verses` lama, termasuk `translation_id` dan `translation_en`.
- Setiap ayat memiliki terjemahan untuk resource 33 dan 20 (atau terdaftar sebagai pengecualian).
- Setiap qari aktif memiliki audio dan `verse_timings` untuk 114 surah (atau terdaftar sebagai pengecualian).
- Sync berikutnya tanpa perubahan mengembalikan `changes` kosong dan tidak mengubah data.
- Mutasi `ROW_UPDATE`, `ROW_DELETE`, `RESOURCE_INVALIDATE`, dan `RESOURCE_DELETE` diterapkan benar (diuji dengan data buatan di lingkungan tes, karena API publik tidak dapat memicu perubahan sesuai permintaan).

**Ketahanan**

- Worker dimatikan di tengah sync, lalu dijalankan lagi: hasil akhir konsisten, tidak ada duplikasi.
- Token kedaluwarsa di tengah sync: worker meminta token baru dan melanjutkan.
- Dua worker dijalankan bersamaan: hanya satu yang bekerja.
- Rebuild Layer B dua kali berturut-turut: hasil identik.
- Data di `public` (termasuk `daily_verses`, `user_saved_verses`, dan `reciters`) tetap utuh setelah rebuild Layer B.

**Kepatuhan**

- Tidak ada kode yang mengambil konten QF dari endpoint reguler untuk disimpan.
- Tidak ada data hasil seeder lama di database, backup, dan dump.
- Atribusi QF dan atribusi per terjemahan/tafsir tampil di UI.
- Teks terjemahan tidak memicu auto-translate browser.
- Client Secret tidak ada di repo, log, atau kode klien.

## 14. Risiko dan Mitigasi

| Risiko | Dampak | Mitigasi |
| :-- | :-- | :-- |
| Persetujuan production untuk `quran_core:1` belum ada | Teks inti tidak bisa disinkronkan | Cek status di Developer Console sejak Fase 0. Hubungi QF lebih awal. |
| Resource yang dipakai (misalnya 33, 20, resource qari) tidak public di sync | Konten tidak tersedia offline | Validasi di Fase 1. Siapkan pengganti atau ajukan ke QF. |
| Skema baris berubah dari QF | Builder Layer B gagal | Layer A berbasis JSONB, builder defensif, alarm bila build gagal, kontrak diuji. |
| Worker gagal berhari-hari | Mendekati pelanggaran batas 7 hari | Alarm 72 jam, runbook, trigger manual, pemantauan berlapis. |
| Resource dihapus atau dicabut QF | Konten hilang | Kill switch per resource, UI menangani konten kosong dengan baik. |
| Kredensial dibekukan | Sync berhenti | Patuhi terms, simpan kontak QF, pantau status kredensial. |
| ID ayat baru berbeda dari `verses.id` lama | `daily_verses.verse_id` menunjuk ayat yang salah | Uji paritas ID di Fase 3. Bila berbeda, petakan ulang lewat `verse_key`. |
| Foreign key dari tabel app ke tabel lama | `DROP TABLE` ditolak, atau data app rusak | Query foreign key di Fase 0, putus FK sebelum drop, tanpa `CASCADE`. |
| Nomor halaman berbeda dari Mushaf lama | Fitur khatam dan statistik halaman bergeser | Pilih Mushaf yang sama, uji paritas `page_number` dan `start_page`/`end_page`. |
| Salinan teks Quran tersimpan di data pengguna (`user_saved_verses`, `notification_items`, `daily_verses`) | Konten QF tersimpan lebih lama dari batas terms | Simpan referensi ayat saja, atau batasi retensi teks. |
| Lisensi sumber non-QF tidak jelas | Risiko hukum | Verifikasi per sumber sebelum menambah tafsir, tabel `ext` terpisah agar mudah dicabut. |
| Backup atau dump UAT menyimpan data lama | Sisa data tidak patuh | Inventarisasi dan hapus saat Fase 4. |
| Aset audio atau font di-cache tanpa memenuhi syarat | Pelanggaran terms | Streaming dari URL. Caching aset hanya setelah syarat dipenuhi. |

## 15. Aspek Bisnis: Aplikasi Berbayar dengan Konten Gratis

Model yang direncanakan: konten Quran gratis, fitur milik Qurafy (statistik, pengingat cerdas, dan sejenisnya) berbayar. Prinsip desain agar model ini tetap sejalan dengan aturan QF:

- Konten QF tidak dikunci di balik paywall dan tidak dijual sebagai produk. Yang dijual adalah fitur buatan Qurafy.
- Data pengguna (statistik, pengingat, langganan, khatam) hidup di schema `public`, terpisah dari konten QF (schema `qf_raw` dan `quran`), sehingga nilai produk berbayar tidak bergantung pada penyimpanan konten QF.
- Atribusi ke QF dan ke penerjemah atau penerbit ditampilkan jelas di UI.
- Ketentuan terkait penggunaan komersial dan aplikasi berbayar harus dikonfirmasi langsung ke QF (lihat Bagian 16). Jangan berasumsi sebelum ada jawaban.

## 16. Pertanyaan Terbuka dan Item Verifikasi

**Ke tim QF (developers@quran.com) dan teks terms lengkap:**

1. Apakah aplikasi berbayar (fitur berbayar, konten gratis) diperbolehkan di bawah Developer Terms dan Developer Policies? Adakah syarat tambahan untuk penggunaan komersial?
2. Format dan penempatan atribusi QF yang diwajibkan di UI.
3. Apakah penyajian konten QF kepada pengguna akhir (termasuk cache di perangkat) memerlukan kondisi khusus?
4. Status persetujuan production untuk `quran_core:1` pada aplikasi Qurafy.
5. Apakah Qurafy perlu Developer Console account aktif sebagai syarat untuk caching font dan gambar Mushaf?

**Verifikasi teknis di Fase 1:**

1. Bentuk response sync dan snapshot yang sebenarnya, termasuk nama field persis.
2. Hubungan `record_key` pada mutasi dengan `id` pada baris snapshot.
3. Bentuk baris `translation` dan `audio_segment`, dan cara footnote nested.
4. Apakah resource 33, 20, dan resource qari yang dipakai tampil public di bootstrap.
5. Pemetaan ID qari QDC ke ID resource `chapter_recitations`, lalu isi `public.reciters.qf_recitation_id`.
6. Padanan kolom teks: `text_qpc_hafs`, `text_uthmani_simple`, `text_imlaei_simple`, dan `text_uthmani_tajweed` (level kata atau ayat). Apakah `text_indopak_nastaleeq` dapat menggantikan `text_indopak` tanpa mengubah tampilan, dan apakah teks `mushafs:4` setara dengan `qpc_uthmani_hafs`.
7. Sumber `name_en` dan `name_id` pada `surahs`: tersedia di `quran_core` atau perlu sumber lain.
8. Resource Mushaf yang menghasilkan `start_page`, `end_page`, dan `page_number` yang sama dengan data sekarang.
9. Asal `duration_ms` dan apakah bentuk `verse_timings` hasil rakitan cocok dengan format lama yang dibaca aplikasi.
10. Apakah `id` ayat di `quran_core` sama dengan `public.verses.id`, dan apakah kolom `id` pada `surah_audio_timings` dipakai backend.
11. Apakah transliterasi per ayat yang dirakit dari transliterasi per kata cocok dengan `verses.transliteration` sekarang.
12. Perilaku server saat sync token tidak valid atau kedaluwarsa.

**Keputusan internal:**

1. Daftar final qari dan terjemahan yang diaktifkan saat rilis.
2. Kapan tafsir ditambahkan dan dari sumber mana (lisensi equran.id dan spa5k diverifikasi lebih dulu).
3. Retensi backup.
4. Apakah `user_saved_verses` dan `notification_items` dikurangi menjadi referensi ayat saja.

## 17. Lampiran

### 17.1 Endpoint ringkas

| Fungsi | Endpoint |
| :-- | :-- |
| Token (production) | `POST https://oauth2.quran.foundation/oauth2/token` |
| Sync | `GET https://apis.quran.foundation/content/api/v4/resources/sync` |
| Snapshot | `GET https://apis.quran.foundation/content/api/v4/resources/snapshots/{group}/{id}` |
| Token (prelive) | `POST https://prelive-oauth2.quran.foundation/oauth2/token` |
| Sync (prelive) | `GET https://apis-prelive.quran.foundation/content/api/v4/resources/sync` |

Parameter sync: `bootstrap=true` (pertama kali), `sync_token` (berikutnya), `resources` (filter), `per_page`. Header: `x-auth-token`, `x-client-id`.

### 17.2 Tipe mutasi dan tindakan klien

| Tipe | Tindakan |
| :-- | :-- |
| `RESOURCE_CREATE` / `RESOURCE_INVALIDATE` | Ambil `snapshot_url`, ganti semua baris lokal resource itu |
| `RESOURCE_DELETE` | Hapus atau sembunyikan resource lokal |
| `RESOURCE_UPDATE` | Penanda kesegaran, data dipertahankan |
| `ROW_CREATE` / `ROW_UPDATE` | Upsert satu baris |
| `ROW_DELETE` | Hapus satu baris |

### 17.3 Checklist gerbang rilis

- [ ] Jawaban QF atas pertanyaan komersial dan atribusi tercatat
- [ ] Developer Terms penuh sudah dibaca dan dipetakan
- [ ] Seluruh resource final berstatus public dan tersinkron di production
- [ ] `public.surahs`, `public.verses`, dan `public.surah_audio_timings` sudah dihapus, tanpa foreign key atau view yang tertinggal
- [ ] Seeder lama dan data hasilnya terhapus (database, backup, dump UAT)
- [ ] `daily_verses` dan `user_saved_verses` tervalidasi terhadap `quran.*`
- [ ] `public.reciters.qf_recitation_id` terisi untuk semua qari aktif
- [ ] Worker harian berjalan minimal 7 hari berturut-turut di UAT tanpa intervensi
- [ ] Alarm dan runbook teruji
- [ ] Atribusi QF dan sumber tampil di UI
- [ ] Client Secret aman dan tidak bocor
- [ ] Lisensi sumber non-QF terverifikasi sebelum tafsir ditambahkan
- [ ] Konten Quran tidak berada di balik paywall
