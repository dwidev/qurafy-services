-- +goose Up
-- +goose StatementBegin
-- Sumber pencatatan sesi baca (BR-CORE-10): 'app' bila dibaca di aplikasi,
-- 'physical' bila dari Quran fisik lewat timer. Flag deskriptif saja — validasi,
-- agregasi, dan progres tidak berubah.
ALTER TABLE reading_sessions
    ADD COLUMN IF NOT EXISTS reading_source TEXT NOT NULL DEFAULT 'app';

-- Baris lama tidak pernah mencatat sumbernya. Menandainya 'app' akan mengarang
-- data, jadi seluruh baris yang ada saat migrasi ini berjalan menjadi 'unknown'.
-- Default 'app' tetap berlaku untuk baris baru.
UPDATE reading_sessions SET reading_source = 'unknown';

ALTER TABLE reading_sessions
    ADD CONSTRAINT chk_reading_sessions_source
    CHECK (reading_source IN ('app', 'physical', 'unknown'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE reading_sessions DROP CONSTRAINT IF EXISTS chk_reading_sessions_source;
ALTER TABLE reading_sessions DROP COLUMN IF EXISTS reading_source;
-- +goose StatementEnd
