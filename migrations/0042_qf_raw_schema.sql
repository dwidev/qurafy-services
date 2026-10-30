-- +goose Up
-- +goose StatementBegin
-- Layer A: penampungan data mentah Quran Foundation Content Sync.
--
-- Schema ini hanya ditulis oleh worker sync. Tidak ada yang membacanya untuk
-- melayani aplikasi; read model ada di schema `quran` (Layer B) yang dibangun
-- ulang dari sini. Karena itu schema ini aman di-drop dan dibangun ulang.
--
-- Data disimpan apa adanya sebagai jsonb: QF pernah menambah field baru
-- (text_imlaei, text_indopak_nastaleeq) yang akan memecahkan skema berkolom
-- tetap. Kolom tetap hanya untuk kunci dan operasional.
--
-- Struktur mengikuti PRD §7 di docs/features/migration-seeder-to-QF-content-sync.md.
--
-- PENTING — SCHEMA TIDAK DIBUAT DI SINI.
-- Role `migrator` sengaja tidak punya CREATE pada database, hanya pada schema
-- qf_raw. Schema dan izinnya disiapkan sekali oleh admin lewat blok 2b di
-- ../db-role-permission.sql (satu level di atas repo ini), sebelum migrate:
--
--     psql "postgresql://admin:<password>@<host>:5432/qurafy" \
--          -f ../db-role-permission.sql
--
-- Tanpa langkah itu migrasi ini gagal dengan "permission denied for database".
-- Lihat komentar blok 2b untuk alasannya.
--
-- DO di bawah hanya assertion: kalau schema belum ada, gagal dengan pesan yang
-- menyebut apa yang harus dijalankan, bukan dengan "relation does not exist"
-- yang tidak menjelaskan apa pun.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = 'qf_raw') THEN
        RAISE EXCEPTION
            'schema qf_raw belum ada. Jalankan sebagai admin lebih dulu: psql ... -f ../db-role-permission.sql';
    END IF;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
-- Daftar resource yang ingin disinkronkan. Sengaja tabel, bukan literal di kode:
-- menambah atau mematikan resource tidak boleh menuntut migrasi skema.
CREATE TABLE IF NOT EXISTS qf_raw.sync_subscription (
    resource_group text NOT NULL,
    resource_id    text NOT NULL,
    enabled        boolean NOT NULL DEFAULT true,
    note           text,
    PRIMARY KEY (resource_group, resource_id)
);
-- +goose StatementEnd

-- +goose StatementBegin
-- Checkpoint sync, satu baris per environment.
--
-- sync_token adalah SATU-SATUNYA checkpoint yang sah (PRD §9.4). Jangan pakai
-- sync_sequence/sync_until_sequence: angka itu bergerak maju sendiri dan tidak
-- menyatakan apa yang sudah diterapkan.
--
-- filter_hash menyimpan hash daftar resource kanonik. Kalau berubah, worker
-- wajib bootstrap ulang — baris lama dari resource yang dihapus tidak akan
-- pernah diformalkan lewat perubahan inkremental.
CREATE TABLE IF NOT EXISTS qf_raw.sync_state (
    environment     text PRIMARY KEY,
    filter_hash     text NOT NULL,
    sync_token      text,
    last_success_at timestamptz,
    last_attempt_at timestamptz,
    last_error      text
);
-- +goose StatementEnd

-- +goose StatementBegin
-- Log tiap putaran sync. Satu baris per percobaan, termasuk yang gagal.
--
-- finished_at NULL + status 'running' berarti proses mati di tengah jalan.
-- Itu sinyal yang dipakai alarm (Langkah 8), bukan sesuatu yang dibersihkan
-- otomatis: jejak crash lebih berguna daripada baris yang hilang.
--
-- missing_resources mencatat resource langganan yang TIDAK mengembalikan
-- mutasi saat bootstrap. Alasannya: di prelive hanya 9 dari 14 resource yang
-- ada, dan tanpa kolom ini sync_run terlihat berhasil penuh (status ok,
-- halaman 14) padahal 5 resource tidak pernah masuk. Kegagalan seperti itu
-- diam, dan pernah memakan dua kali investigasi hanya untuk menemukan bahwa
-- datanya memang tidak tersedia di prelive.
--
-- NULL berarti semua resource tersinkron. Pada production kolom ini seharusnya
-- selalu NULL; kalau tidak, ada resource yang hilang dan itu perlu diselidiki.
CREATE TABLE IF NOT EXISTS qf_raw.sync_run (
    id                bigserial PRIMARY KEY,
    environment       text NOT NULL,
    mode              text NOT NULL CHECK (mode IN ('bootstrap', 'incremental')),
    started_at        timestamptz NOT NULL DEFAULT now(),
    finished_at       timestamptz,
    status            text NOT NULL CHECK (status IN ('running', 'ok', 'failed')),
    pages_fetched     int NOT NULL DEFAULT 0,
    changes_count     int NOT NULL DEFAULT 0,
    snapshots_count   int NOT NULL DEFAULT 0,
    error             text,
    missing_resources text[]
);
-- +goose StatementEnd

-- +goose StatementBegin
-- Status tiap resource yang pernah disinkronkan.
CREATE TABLE IF NOT EXISTS qf_raw.resource (
    resource_group text NOT NULL,
    resource_id    text NOT NULL,
    status         text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'deleted')),
    snapshot_at    timestamptz,
    last_change_at timestamptz,
    record_count   int NOT NULL DEFAULT 0,
    PRIMARY KEY (resource_group, resource_id)
);
-- +goose StatementEnd

-- +goose StatementBegin
-- Mirror baris data QF.
--
-- Kunci mengikuti rekomendasi QF: (resource_group, resource_id, record_type,
-- record_key). record_key adalah kunci lokal record — untuk verse biasanya
-- string id QF.
CREATE TABLE IF NOT EXISTS qf_raw.record (
    resource_group text NOT NULL,
    resource_id    text NOT NULL,
    record_type    text NOT NULL,
    record_key     text NOT NULL,
    data           jsonb NOT NULL,
    synced_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (resource_group, resource_id, record_type, record_key)
);

-- Builder Layer B selalu membaca per (group, resource, type). Tanpa index ini
-- rebuild penuh 90.000 record jadi sequential scan.
CREATE INDEX IF NOT EXISTS record_type_idx
    ON qf_raw.record (resource_group, resource_id, record_type);
-- +goose StatementEnd

-- +goose StatementBegin
-- Jejak perubahan untuk audit dan debugging. Bukan sumber kebenaran.
--
-- Sengaja tabel terpisah dari `record`: baris di sini boleh kedaluwarsa dan
-- dihapus (retensi pendek), sedangkan `record` harus utuh.
CREATE TABLE IF NOT EXISTS qf_raw.change_log (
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

-- Index retensi: pembersihan berkala menghapus baris lebih tua dari N hari.
CREATE INDEX IF NOT EXISTS change_log_logged_at_idx ON qf_raw.change_log (logged_at);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- Menghapus tabel saja, BUKAN schema.
--
-- Schema dibuat dan dimiliki admin (blok 2b di ../db-role-permission.sql).
-- Migrasi tidak boleh menghapus objek yang bukan miliknya: `make migrate-down`
-- tidak seharusnya mencabut wadah yang disiapkan operator, dan `up` berikutnya
-- akan gagal karena tidak berhak membuatnya lagi.
--
-- Urutan drop mengikuti dependensi: change_log merujuk sync_run.
DROP TABLE IF EXISTS qf_raw.change_log;
DROP TABLE IF EXISTS qf_raw.record;
DROP TABLE IF EXISTS qf_raw.resource;
DROP TABLE IF EXISTS qf_raw.sync_run;
DROP TABLE IF EXISTS qf_raw.sync_state;
DROP TABLE IF EXISTS qf_raw.sync_subscription;
-- +goose StatementEnd
