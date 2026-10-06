-- +goose Up
-- +goose StatementBegin
-- Undangan anggota yang menunggu konfirmasi. Sebelumnya, pengguna yang dipilih
-- host saat buat grup langsung masuk sebagai 'active'. Sekarang mereka masuk
-- sebagai 'pending' sampai yang bersangkutan menekan Terima (ACC) sendiri.
--
-- Aturan:
--   * pending TIDAK dihitung sebagai anggota aktif & TIDAK dapat porsi.
--   * pending TIDAK memesan slot; kapasitas dicek ulang saat ACC. Bila grup
--     sudah penuh saat ACC, permintaan ditolak dengan GROUP_FULL.
--   * pending kedaluwarsa 7 hari setelah invited_at (diperlakukan kadaluwarsa
--     saat dibaca/di-ACC — lazy expiry, tanpa scheduler).
--   * indeks unik "satu grup aktif per pengguna" tetap hanya untuk 'active',
--     jadi seorang pengguna boleh punya beberapa undangan pending sekaligus.
ALTER TABLE group_members
    DROP CONSTRAINT IF EXISTS group_members_membership_status_check;

ALTER TABLE group_members
    ADD CONSTRAINT group_members_membership_status_check
        CHECK (membership_status IN ('active', 'left', 'pending'));

ALTER TABLE group_members
    ADD COLUMN IF NOT EXISTS invited_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_group_members_pending
    ON group_members(invited_at)
    WHERE membership_status = 'pending';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_group_members_pending;

-- Baris pending dibuang sebelum CHECK dikembalikan semula (tak bisa diwakili).
DELETE FROM group_members WHERE membership_status = 'pending';

ALTER TABLE group_members DROP COLUMN IF EXISTS invited_at;

ALTER TABLE group_members
    DROP CONSTRAINT IF EXISTS group_members_membership_status_check;

ALTER TABLE group_members
    ADD CONSTRAINT group_members_membership_status_check
        CHECK (membership_status IN ('active', 'left'));
-- +goose StatementEnd
