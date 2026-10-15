-- +goose Up
-- +goose StatementBegin
-- Ubah bawaan consent keanggotaan grup: sebelumnya tersembunyi (false), kini
-- TERLIHAT (true). Anggota baru langsung tampil ke anggota lain; yang bisa
-- dilakukan anggota adalah MENYEMBUNYIKAN lewat Setelan Privasi setelah
-- bergabung (PUT /groups/{groupId}/privacy).
--
-- Backfill: seluruh baris lama yang masih `false` dianggap belum pernah memilih
-- (bawaan lama), jadi diangkat ke `true`. Konsisten dengan semantik baru —
-- menyembunyikan hanya terjadi bila anggota secara sadar mengubahnya, dan belum
-- ada UI untuk itu pada saat migrasi ini dibuat.

ALTER TABLE group_members
    ALTER COLUMN progress_visible SET DEFAULT true;

UPDATE group_members
SET progress_visible = true
WHERE progress_visible = false;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE group_members
    ALTER COLUMN progress_visible SET DEFAULT false;
-- +goose StatementEnd
