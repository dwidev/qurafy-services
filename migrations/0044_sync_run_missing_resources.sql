-- +goose Up
-- +goose StatementBegin
-- Resource langganan yang TIDAK mengembalikan mutasi saat bootstrap.
--
-- Kenapa kolom ini ada: di prelive hanya 9 dari 14 resource yang ada. Tanpa
-- catatan ini, sync_run terlihat seperti berhasil penuh (status ok, halaman 14)
-- padahal 5 resource tidak pernah masuk. Kegagalan seperti ini diam, dan
-- pernah membuat dua kali investigasi hanya untuk menemukan bahwa datanya
-- memang tidak tersedia di prelive.
--
-- Kosong (NULL) berarti semua resource tersinkron. Pada production kolom ini
-- seharusnya selalu NULL.
ALTER TABLE qf_raw.sync_run
    ADD COLUMN IF NOT EXISTS missing_resources text[];
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE qf_raw.sync_run
    DROP COLUMN IF EXISTS missing_resources;
-- +goose StatementEnd
