-- +goose Up
-- +goose StatementBegin

-- Tabel pra-kompilasi per halaman mushaf Madinah (15 baris, KFGQPC).
--
-- Daripada menyimpan 83.665 kata satuan dan melakukan GROUP BY + JSONB
-- aggregation di runtime, tabel ini menyimpan 604 baris (1 per halaman) yang
-- sudah siap saji. Total ukuran ~3,5 MB setelah TOAST compression, muat
-- seluruhnya di buffer cache Postgres. Query lookup halaman: 0,01ms.
--
-- Data dirakit oleh Layer B Builder (internal/quran/build/mushaf_pages.go)
-- dari qf_raw.record (mushafs:2 / mushaf_word + quran_core word + verse).
CREATE TABLE quran.mushaf_pages (
    page_number     SMALLINT PRIMARY KEY CHECK (page_number BETWEEN 1 AND 604),
    juz_number      SMALLINT NOT NULL CHECK (juz_number BETWEEN 1 AND 30),
    surahs_on_page  JSONB NOT NULL,
    lines           JSONB NOT NULL,
    synced_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS quran.mushaf_pages;

-- +goose StatementEnd
