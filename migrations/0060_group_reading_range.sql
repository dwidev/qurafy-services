-- +goose Up
-- +goose StatementBegin
-- Rentang bacaan grup estafet: titik MULAI pembagian ayat. Sisa mushaf
-- (sampai 114:6) otomatis dibagi ke seluruh porsi. Default 1:1 = seluruh mushaf,
-- sehingga grup lama tetap berperilaku sama.
ALTER TABLE khatam_groups
    ADD COLUMN IF NOT EXISTS range_start_surah INT NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS range_start_ayah  INT NOT NULL DEFAULT 1;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE khatam_groups
    DROP COLUMN IF EXISTS range_start_surah,
    DROP COLUMN IF EXISTS range_start_ayah;
-- +goose StatementEnd
