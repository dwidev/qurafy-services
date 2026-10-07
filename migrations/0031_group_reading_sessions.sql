-- +goose Up
-- +goose StatementBegin
-- Penanda tujuan sesi baca (BR-GROUP-12): sesi bisa milik rencana pribadi
-- (schedule_id) atau porsi Khatam Bareng (group_id). Keduanya tak pernah
-- bercampur — CHECK menjaga tiap sesi punya tepat satu tujuan.
ALTER TABLE reading_sessions
    ADD COLUMN IF NOT EXISTS scope TEXT NOT NULL DEFAULT 'personal'
        CHECK (scope IN ('personal', 'group'));

ALTER TABLE reading_sessions
    ADD COLUMN IF NOT EXISTS group_id UUID NULL
        REFERENCES khatam_groups(id) ON DELETE CASCADE;

-- relay_slot_id: porsi relay yang sedang dibaca sesi grup ini. Wajib untuk
-- sesi grup agar validasi kelanjutan posisi tahu "sesi sebelumnya" porsi mana.
ALTER TABLE reading_sessions
    ADD COLUMN IF NOT EXISTS relay_slot_id UUID NULL
        REFERENCES group_relay_slots(id) ON DELETE CASCADE;

-- Sesi grup tak punya plan_schedules (porsi relay bukan jadwal pribadi), jadi
-- schedule_id harus boleh NULL.
ALTER TABLE reading_sessions
    ALTER COLUMN schedule_id DROP NOT NULL;

ALTER TABLE reading_sessions
    ADD CONSTRAINT chk_reading_sessions_scope_target
    CHECK (
        (scope = 'personal' AND schedule_id IS NOT NULL AND group_id IS NULL AND relay_slot_id IS NULL)
        OR
        (scope = 'group'    AND group_id    IS NOT NULL AND relay_slot_id IS NOT NULL AND schedule_id IS NULL)
    );

CREATE INDEX IF NOT EXISTS idx_reading_sessions_group_id
    ON reading_sessions(group_id) WHERE group_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_reading_sessions_relay_slot_id
    ON reading_sessions(relay_slot_id) WHERE relay_slot_id IS NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_reading_sessions_relay_slot_id;
DROP INDEX IF EXISTS idx_reading_sessions_group_id;
ALTER TABLE reading_sessions DROP CONSTRAINT IF EXISTS chk_reading_sessions_scope_target;
-- Sesi grup harus dihapus dulu sebelum schedule_id bisa NOT NULL kembali.
DELETE FROM reading_sessions WHERE scope = 'group';
ALTER TABLE reading_sessions ALTER COLUMN schedule_id SET NOT NULL;
ALTER TABLE reading_sessions DROP COLUMN IF EXISTS relay_slot_id;
ALTER TABLE reading_sessions DROP COLUMN IF EXISTS group_id;
ALTER TABLE reading_sessions DROP COLUMN IF EXISTS scope;
-- +goose StatementEnd
