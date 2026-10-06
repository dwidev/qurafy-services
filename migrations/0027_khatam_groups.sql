-- +goose Up
-- +goose StatementBegin
-- Khatam Bareng (group khatam) — Mode Estafet. Wire shape & skema lengkap:
-- docs/features/khatam-group.md §6/§8. Mode "bersama" ditunda (§11): kolom
-- rentang target disiapkan nullable, tabel group_daily_* belum dibuat.

CREATE TABLE khatam_groups (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    host_user_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name               TEXT NOT NULL,
    mode               TEXT NOT NULL DEFAULT 'estafet'
                         CHECK (mode IN ('estafet', 'bersama')),
    host_timezone      TEXT NOT NULL,
    start_date         DATE NOT NULL,
    target_date        DATE NOT NULL,
    is_started         BOOLEAN NOT NULL DEFAULT false,
    target_start_surah INT,
    target_start_ayah  INT,
    target_end_surah   INT,
    target_end_ayah    INT,
    status             TEXT NOT NULL DEFAULT 'active'
                         CHECK (status IN ('active', 'completed', 'archived')),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_activity_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_khatam_groups_host ON khatam_groups(host_user_id);
-- Job arsip: grup aktif yang sudah 90 hari tanpa kegiatan.
CREATE INDEX idx_khatam_groups_idle ON khatam_groups(status, last_activity_at)
    WHERE status = 'active';

-- group_members
CREATE TABLE group_members (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id          UUID NOT NULL REFERENCES khatam_groups(id) ON DELETE CASCADE,
    user_id           UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role              TEXT NOT NULL DEFAULT 'member' CHECK (role IN ('host', 'member')),
    progress_visible  BOOLEAN NOT NULL DEFAULT false,
    membership_status TEXT NOT NULL DEFAULT 'active'
                        CHECK (membership_status IN ('active', 'left')),
    joined_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    left_at           TIMESTAMPTZ,
    UNIQUE (group_id, user_id)
);

-- Satu grup aktif per pengguna (GET /groups/me). Baris keluar/arsip tidak menghalangi.
CREATE UNIQUE INDEX uq_group_members_one_active
    ON group_members(user_id)
    WHERE membership_status = 'active';

CREATE INDEX idx_group_members_group ON group_members(group_id);

-- group_relay_slots  (porsi estafet — memetakan langsung ke RelaySlot)
CREATE TABLE group_relay_slots (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id       UUID NOT NULL REFERENCES khatam_groups(id) ON DELETE CASCADE,
    assignee_id    UUID REFERENCES users(id) ON DELETE SET NULL,
    day_number     INT NOT NULL,
    scheduled_date DATE NOT NULL,
    slot_start     TIME,
    slot_end       TIME,
    start_surah    INT NOT NULL,
    start_ayah     INT NOT NULL,
    end_surah      INT NOT NULL,
    end_ayah       INT NOT NULL,
    status         TEXT NOT NULL DEFAULT 'scheduled'
                     CHECK (status IN ('scheduled', 'running', 'done', 'missed')),
    open_for_relay BOOLEAN NOT NULL DEFAULT false,
    completed_at   TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_group_relay_slots_group_date ON group_relay_slots(group_id, scheduled_date);
CREATE INDEX idx_group_relay_slots_open ON group_relay_slots(group_id) WHERE open_for_relay;
CREATE INDEX idx_group_relay_slots_assignee ON group_relay_slots(assignee_id);

-- group_invites  (kode + tautan undangan, kode multi-pakai)
CREATE TABLE group_invites (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id   UUID NOT NULL REFERENCES khatam_groups(id) ON DELETE CASCADE,
    code       TEXT NOT NULL UNIQUE,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    is_closed  BOOLEAN NOT NULL DEFAULT false,
    closed_at  TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_group_invites_group ON group_invites(group_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS group_invites;
DROP TABLE IF EXISTS group_relay_slots;
DROP INDEX IF EXISTS uq_group_members_one_active;
DROP TABLE IF EXISTS group_members;
DROP TABLE IF EXISTS khatam_groups;
-- +goose StatementEnd
