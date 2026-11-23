-- +goose Up
-- +goose StatementBegin

-- Layer B: read model yang dirakit dari qf_raw, bukan sumber baru.
--
-- Semua isi di schema ini berasal dari qf_raw (Layer A) plus dua panggilan API
-- publik QF untuk nama surah terjemahan. Tidak ada yang ditulis tangan.
--
-- Perbedaan penting dari PRD §8: tiga kolom yang ada di public.verses TIDAK
-- dibuat di sini — text_uthmani_simple, text_imlaei_simple, text_qpc_hafs.
-- Alasannya bukan lupa: ketiganya tidak tersedia di Content Sync, dan setelah
-- ditelusuri sampai ke widget Flutter qurafy_app, ketiganya tidak dibaca
-- aplikasi sama sekali (hanya dideklarasikan di model lalu dibuang). Membuat
-- kolom kosong hanya akan menambah beban tanpa manfaat. Kalau nanti ada fitur
-- "tanpa harakat", ambil dari /quran/verses/text_uthmani_simple saat itu juga
-- dan simpan sebagai cache berdurasi, bukan permanen — lihat FAQ QF soal batas
-- penyimpanan 1 minggu untuk data di luar Content Sync.
--
-- PENTING — SCHEMA TIDAK DIBUAT DI SINI.
-- Role `migrator` sengaja tidak punya CREATE pada database, hanya pada schema
-- yang sudah disiapkan. Schema `quran` dan izinnya dibuat sekali oleh admin
-- lewat blok 2c di ../db-role-permission.sql, sama seperti `qf_raw` di 0042:
--
--     psql "postgresql://admin:<password>@<host>:5432/qurafy" \
--          -f ../db-role-permission.sql
--
-- Sumber: quran_core:1 record_type=chapter.
-- name_en dan name_id TIDAK ada di Content Sync. Keduanya diambil dari
-- /chapters?language=en|id (API publik), 114 baris, sudah diverifikasi identik
-- 114/114 dengan public.surahs sebelum migrasi ini ditulis.
CREATE TABLE IF NOT EXISTS quran.surahs (
    id               smallint PRIMARY KEY,
    name_arabic      varchar(100) NOT NULL,
    name_simple      varchar(100) NOT NULL,
    name_complex     varchar(150),
    name_en          varchar(150),
    name_id          varchar(150),
    revelation_place varchar(20),
    revelation_order smallint,
    bismillah_pre    boolean NOT NULL DEFAULT false,
    verses_count     smallint NOT NULL,
    start_page       smallint,
    end_page         smallint,
    synced_at        timestamptz NOT NULL DEFAULT now()
);
-- +goose StatementEnd

-- +goose StatementBegin
-- Sumber: quran_core:1 record_type=verse, dilengkapi turunan dari record lain.
--
--   text_uthmani           <- verse.text_uthmani           (identik 6236/6236
--                             dengan public.verses, sudah diverifikasi)
--   page_number            <- mushafs:2 mushaf_page (first_verse_id..last_verse_id)
--   text_indopak           <- agregasi word.text_indopak per posisi,
--                             char_type_name='word' saja (kata 'end' adalah
--                             penanda nomor ayat, bukan bagian teks)
--   text_imlaei            <- agregasi word.text_imlaei
--   text_uthmani_tajweed   <- agregasi word.text_uthmani_tajweed
--   transliteration        <- agregasi word_by_word_transliterations.text per kata
--   words                  <- kata + arti per kata, bentuk sama seperti public.verses
--
-- id adalah row_number() OVER (ORDER BY surah_id, verse_number), bukan id QF.
-- Ini yang menjaga kesetaraan 1..6236 dengan public.verses.id, karena seluruh
-- query aplikasi memakai id global (mis. group_relay_slots menghitung
-- ve.id - vs.id + 1 sebagai jumlah ayat terbaca).
CREATE TABLE IF NOT EXISTS quran.verses (
    id                     smallint PRIMARY KEY,
    surah_id               smallint NOT NULL REFERENCES quran.surahs(id) ON DELETE CASCADE,
    verse_number           smallint NOT NULL,
    verse_key              varchar(10) NOT NULL UNIQUE,
    juz_number             smallint,
    page_number            smallint,
    text_uthmani           text NOT NULL,
    text_uthmani_tajweed   text,
    text_indopak           text,
    text_imlaei            text,
    transliteration        text,
    words                  jsonb NOT NULL DEFAULT '[]'::jsonb,
    synced_at              timestamptz NOT NULL DEFAULT now(),
    UNIQUE (surah_id, verse_number)
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX IF NOT EXISTS verses_surah_idx ON quran.verses (surah_id, verse_number);
CREATE INDEX IF NOT EXISTS verses_juz_idx ON quran.verses (juz_number);
CREATE INDEX IF NOT EXISTS verses_page_idx ON quran.verses (page_number);
-- +goose StatementEnd

-- +goose StatementBegin
-- Catatan atribusi terjemahan. Resource 33 = Kemenag (Indonesia), 20 = Saheeh
-- International (Inggris). Wajib tampil di UI sesuai ketentuan QF.
CREATE TABLE IF NOT EXISTS quran.translation_resources (
    resource_id  int PRIMARY KEY,
    name         text NOT NULL,
    language     text,
    author       text,
    attribution  text,
    enabled      boolean NOT NULL DEFAULT true
);
-- +goose StatementEnd

-- +goose StatementBegin
-- Sumber: translations:33 dan translations:20.
-- footnotes dipisah ke kolom sendiri, tidak dibuang seperti cleanTranslation
-- yang lama. QF mengirimnya sebagai array terstruktur, bukan tag <sup>.
CREATE TABLE IF NOT EXISTS quran.translations (
    resource_id  int NOT NULL REFERENCES quran.translation_resources(resource_id) ON DELETE CASCADE,
    verse_key    varchar(10) NOT NULL,
    text         text NOT NULL,
    footnotes    jsonb NOT NULL DEFAULT '[]'::jsonb,
    synced_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (resource_id, verse_key)
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX IF NOT EXISTS translations_verse_idx ON quran.translations (verse_key);
-- +goose StatementEnd

-- +goose StatementBegin
-- Sumber: chapter_recitations:{id} record_type=chapter_audio_file (URL) dan
-- audio_segment (verse_timings).
--
-- reciter_id merujuk public.reciters.id tanpa foreign key lintas schema, karena
-- public.* akan dipensiunkan bertahap dan FK akan menghalangi pembersihannya.
CREATE TABLE IF NOT EXISTS quran.surah_audio_timings (
    reciter_id    smallint NOT NULL,
    surah_id      smallint NOT NULL,
    audio_url     text NOT NULL,
    duration_ms   integer NOT NULL DEFAULT 0,
    verse_timings jsonb NOT NULL DEFAULT '[]'::jsonb,
    synced_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (reciter_id, surah_id)
);
-- +goose StatementEnd

-- +goose StatementBegin
-- Prasyarat: pemetaan qari internal ke resource QF. ID keduanya kebetulan sama
-- untuk tujuh qari sekarang, tapi itu JANGAN diandalkan — kolom ini yang jadi
-- sumber kebenaran, sesuai keputusan di plan §0.3.
ALTER TABLE public.reciters ADD COLUMN IF NOT EXISTS qf_chapter_recitation_id int;
-- +goose StatementEnd

-- +goose StatementBegin
-- Catatan setiap rebuild, supaya bisa ditelusuri kapan dan dari snapshot mana
-- sebuah resource group dirakit.
CREATE TABLE IF NOT EXISTS quran.build_log (
    id                 bigserial PRIMARY KEY,
    resource_group     text NOT NULL,
    resource_id        text NOT NULL,
    built_at           timestamptz NOT NULL DEFAULT now(),
    source_synced_at   timestamptz,
    row_count          int,
    duration_ms        int,
    error              text
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX IF NOT EXISTS build_log_recent_idx ON quran.build_log (built_at DESC);
-- +goose StatementEnd

-- +goose StatementBegin
-- Watermark build delta: kapan terakhir sebuah resource group dirakit ulang.
--
-- Tanpa tabel ini, setiap perubahan sekecil apa pun memicu rebuild seluruh
-- Layer B (~31 detik, 29 detik di antaranya untuk audio yang tidak berubah).
-- Dengan watermark, incremental hanya memproses record qf_raw yang
-- synced_at-nya lebih baru.
--
-- Baris tidak ada berarti "belum pernah dibangun" — build pertama selalu penuh.
CREATE TABLE IF NOT EXISTS quran.build_watermark (
    resource_group text NOT NULL,
    resource_id    text NOT NULL,
    -- Waktu MULAI build terakhir yang sukses, bukan waktu selesai. Lihat
    -- komentar saveWatermark di internal/quran/build/watermark.go: memakai
    -- waktu selesai akan membuat record yang masuk di tengah build hilang
    -- untuk selamanya.
    last_built_at  timestamptz NOT NULL,
    row_count      integer NOT NULL DEFAULT 0,
    updated_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (resource_group, resource_id)
);
-- +goose StatementEnd

-- +goose StatementBegin
COMMENT ON TABLE quran.build_watermark IS
    'Penanda build delta. last_built_at = waktu MULAI build sukses terakhir; record qf_raw dengan synced_at lebih baru akan diproses pada build berikutnya.';
-- +goose StatementEnd

-- +goose StatementBegin
-- Index untuk pencarian delta build.
--
-- Build delta mencari "kata mana yang transliterasi/artinya berubah" lewat
-- word_id, lalu menelusuri verse_key-nya di record word. Tanpa index ini,
-- setiap build memindai seluruh 171.910 arti kata + 77.429 transliterasi,
-- sehingga delta kehilangan gunanya.
--
-- Sebelumnya hanya ada (resource_group, resource_id, record_type) dan primary
-- key — keduanya tidak membantu pencarian berdasarkan data->>'word_id'.
CREATE INDEX IF NOT EXISTS record_word_id_idx
    ON qf_raw.record (((data->>'word_id')::bigint))
    WHERE record_type IN ('word_by_word_transliterations', 'word_by_word_translations');
-- +goose StatementEnd

-- +goose StatementBegin
-- Dipakai changedVerseKeys untuk mencari record yang berubah berdasarkan
-- record_type, serta olah mushaf_page.
CREATE INDEX IF NOT EXISTS record_synced_at_idx
    ON qf_raw.record (record_type, synced_at);
-- +goose StatementEnd

-- +goose StatementBegin
-- Pemetaan qari internal ke resource QF chapter_recitations.
--
-- Untuk tujuh qari yang dipakai sekarang, ID qari internal KEBETULAN sama
-- dengan ID resource chapter_recitations QF:
--
--   reciter 12 = chapter_recitations:12  Al-Husary Muallim
--   reciter  2 = chapter_recitations:2   AbdulBaset Murattal
--   ...
--
-- Tapi itu kebetulan, bukan jaminan. Kalau QF menambah qari di awal daftar,
-- penyamaan ID akan membuat audio menempel ke qari yang salah tanpa error.
-- Karena itu pemetaan ditulis eksplisit di sini, dan builder memakai kolom
-- ini — bukan menyamakan angka.
--
-- Diverifikasi dari audio_url chapter 1 tiap resource saat sinkronisasi
-- (dokumentasi lengkap: plan §0.3).
UPDATE public.reciters AS r
SET qf_chapter_recitation_id = m.recitation_id
FROM (VALUES
    (2,  2),   -- AbdulBaset AbdulSamad      / Murattal
    (3,  3),   -- Abdur-Rahman as-Sudais     / Murattal
    (4,  4),   -- Abu Bakr al-Shatri         / Murattal
    (6,  6),   -- Mahmoud Khalil Al-Husary   / Murattal
    (7,  7),   -- Mishari Rashid al-Afasy    / Murattal
    (9,  9),   -- Mohamed Siddiq al-Minshawi / Murattal
    (12, 12)   -- Mahmoud Khalil Al-Husary   / Muallim
) AS m(reciter_id, recitation_id)
WHERE r.id = m.reciter_id
  AND r.qf_chapter_recitation_id IS DISTINCT FROM m.recitation_id;
-- +goose StatementEnd

-- +goose StatementBegin
-- View kompatibilitas: bentuknya mengikuti public.verses supaya query lama bisa
-- diarahkan ke sini dengan perubahan minimal.
--
-- translation_id dan translation_en diambil dari quran.translations, jadi
-- penggabungan terjadi di view, bukan di baris ayat. Ini yang menghilangkan
-- kedudukan terjemahan sebagai kolom wajib pada tabel ayat.
CREATE OR REPLACE VIEW quran.v_verses AS
SELECT v.id,
       v.surah_id,
       v.verse_number,
       v.verse_key,
       v.juz_number,
       v.page_number,
       v.text_uthmani,
       v.text_uthmani_tajweed,
       v.text_indopak,
       v.text_imlaei,
       tid.text AS translation_id,
       ten.text AS translation_en,
       v.transliteration,
       v.words,
       v.synced_at AS created_at
FROM quran.verses v
LEFT JOIN quran.translations tid ON tid.verse_key = v.verse_key AND tid.resource_id = 33
LEFT JOIN quran.translations ten ON ten.verse_key = v.verse_key AND ten.resource_id = 20;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS qf_raw.record_synced_at_idx;
DROP INDEX IF EXISTS qf_raw.record_word_id_idx;
DROP VIEW IF EXISTS quran.v_verses;
DROP TABLE IF EXISTS quran.build_watermark;
DROP TABLE IF EXISTS quran.build_log;
UPDATE public.reciters
SET qf_chapter_recitation_id = NULL
WHERE id IN (2, 3, 4, 6, 7, 9, 12);
ALTER TABLE public.reciters DROP COLUMN IF EXISTS qf_chapter_recitation_id;
DROP TABLE IF EXISTS quran.surah_audio_timings;
DROP TABLE IF EXISTS quran.translations;
DROP TABLE IF EXISTS quran.translation_resources;
DROP TABLE IF EXISTS quran.verses;
DROP TABLE IF EXISTS quran.surahs;
-- Schema `quran` sengaja TIDAK di-drop: dibuat admin lewat db-role-permission.sql,
-- jadi pemiliknya bukan migrasi ini. Tabel di atas sudah bersih. Untuk
-- menghapus schema sepenuhnya, lakukan manual sebagai admin.
-- +goose StatementEnd
