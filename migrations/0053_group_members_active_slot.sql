-- +goose Up
-- +goose StatementBegin
-- Grup yang sudah tuntas tetap menyimpan baris keanggotaan 'active' agar roster,
-- progres, dan analitiknya utuh. Karena itu indeks "satu grup aktif per
-- pengguna" tidak bisa lagi hanya melihat membership_status: anggota grup
-- completed harus bebas bergabung dengan grup baru.
--
-- active_slot adalah cermin "keanggotaan ini menempati slot grup aktif".
-- Nilainya dimatikan saat grup bertransisi ke completed, dan dinyalakan lagi
-- saat anggota diterima/diaktifkan kembali di grup lain.
ALTER TABLE group_members
    ADD COLUMN IF NOT EXISTS active_slot BOOLEAN NOT NULL DEFAULT true;

-- Backfill: grup yang sudah completed/archived sebelum migrasi ini tidak boleh
-- terus menempati slot grup aktif. Undangan pending-nya ikut dibuang (D8).
UPDATE group_members m
SET active_slot = false
FROM khatam_groups g
WHERE m.group_id = g.id
  AND m.membership_status = 'active'
  AND g.status <> 'active';

DELETE FROM group_members m
USING khatam_groups g
WHERE m.group_id = g.id
  AND m.membership_status = 'pending'
  AND g.status <> 'active';

DROP INDEX IF EXISTS uq_group_members_one_active;

CREATE UNIQUE INDEX IF NOT EXISTS uq_group_members_one_active
    ON group_members(user_id)
    WHERE membership_status = 'active' AND active_slot;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- Indeks lama hanya mengenal membership_status. Baris yang tidak lagi memegang
-- slot aktif dikeluarkan dulu supaya pembuatan indeks tidak gagal.
UPDATE group_members
SET membership_status = 'left', left_at = now()
WHERE membership_status = 'active' AND active_slot = false;

DROP INDEX IF EXISTS uq_group_members_one_active;

CREATE UNIQUE INDEX IF NOT EXISTS uq_group_members_one_active
    ON group_members(user_id)
    WHERE membership_status = 'active';

ALTER TABLE group_members DROP COLUMN IF EXISTS active_slot;
-- +goose StatementEnd
