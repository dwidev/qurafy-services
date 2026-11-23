-- +goose Up
-- +goose StatementBegin
-- Tafsir Ibn Kathir (Abridged, Inggris) dari Content Sync QF.
--
-- Ditambahkan sekarang, bukan sejak awal, karena fase migrasi konten sengaja
-- menundanya sampai ada kebutuhan fitur. Resource 169 adalah satu-satunya
-- tafsir QF yang dipakai; sumber Indonesia diambil on-demand dari non-QF.
INSERT INTO qf_raw.sync_subscription (resource_group, resource_id, enabled, note)
VALUES ('tafsirs', '169', true, 'Tafsir Ibn Kathir (Abridged) — Inggris')
ON CONFLICT (resource_group, resource_id) DO UPDATE
SET enabled = EXCLUDED.enabled, note = EXCLUDED.note;
-- +goose StatementEnd

-- +goose StatementBegin
-- Katalog tafsir QF. Atribusi wajib tampil di UI sesuai ketentuan QF.
CREATE TABLE IF NOT EXISTS quran.tafsir_resources (
    resource_id  int PRIMARY KEY,
    name         text NOT NULL,
    language     text,
    author       text,
    attribution  text,
    enabled      boolean NOT NULL DEFAULT true
);
-- +goose StatementEnd

-- +goose StatementBegin
-- Satu baris per (resource, ayat). Ayat tanpa tafsir tetap disimpan dengan
-- text kosong: QF mengelompokkan tafsir beberapa ayat, dan kolom group_*
-- memberi tahu rentang ayat yang dijelaskan oleh teks tersebut.
CREATE TABLE IF NOT EXISTS quran.tafsirs (
    resource_id           int NOT NULL REFERENCES quran.tafsir_resources(resource_id) ON DELETE CASCADE,
    verse_key             varchar(10) NOT NULL,
    text                  text NOT NULL DEFAULT '',
    group_verse_key_from  varchar(10),
    group_verse_key_to    varchar(10),
    group_verses_count    smallint,
    source_updated_at     timestamptz,
    synced_at             timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (resource_id, verse_key)
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX IF NOT EXISTS tafsirs_verse_idx ON quran.tafsirs (verse_key);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM qf_raw.sync_subscription
WHERE resource_group = 'tafsirs' AND resource_id = '169';

DROP TABLE IF EXISTS quran.tafsirs;
DROP TABLE IF EXISTS quran.tafsir_resources;
-- +goose StatementEnd
