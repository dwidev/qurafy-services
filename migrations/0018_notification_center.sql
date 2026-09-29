-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS notification_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    category TEXT NOT NULL,
    kind TEXT NOT NULL,
    local_date DATE NOT NULL,
    title TEXT NOT NULL,
    body TEXT NOT NULL,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    source_id UUID NULL,
    dedup_key TEXT NOT NULL,
    read_at TIMESTAMPTZ NULL,
    push_status TEXT NOT NULL DEFAULT 'not_applicable',
    pushed_at TIMESTAMPTZ NULL,
    provider_message_id TEXT NULL,
    device_count INTEGER NOT NULL DEFAULT 0,
    attempt_count INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_notification_items_dedup UNIQUE (user_id, dedup_key),
    CONSTRAINT ck_notification_items_category
        CHECK (category IN ('reminder', 'pencapaian', 'hikmah')),
    CONSTRAINT ck_notification_items_kind CHECK (kind IN (
        'daily', 'weekend', 'behind', 'resume',
        'first_plan', 'khatam_completed',
        'streak_7', 'streak_30', 'streak_100',
        'juz_5', 'juz_10', 'juz_15',
        'daily_verse'
    )),
    CONSTRAINT ck_notification_items_push_status CHECK (push_status IN (
        'not_applicable', 'pending', 'sent', 'failed', 'skipped', 'suppressed'
    )),
    CONSTRAINT ck_notification_items_source
        CHECK ((category = 'reminder') = (source_id IS NOT NULL))
);

CREATE INDEX IF NOT EXISTS idx_notification_items_feed
    ON notification_items (user_id, created_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_notification_items_feed_category
    ON notification_items (user_id, category, created_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_notification_items_unread
    ON notification_items (user_id) WHERE read_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_notification_items_pending_push
    ON notification_items (local_date, created_at) WHERE push_status = 'pending';

CREATE INDEX IF NOT EXISTS idx_notification_items_pushed_cap
    ON notification_items (user_id, local_date) WHERE push_status = 'sent';

CREATE INDEX IF NOT EXISTS idx_notification_items_source
    ON notification_items (source_id) WHERE source_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_notification_items_prune
    ON notification_items (created_at);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS daily_verses (
    verse_date DATE PRIMARY KEY,
    verse_id SMALLINT NOT NULL REFERENCES verses(id),
    selection_algo TEXT NOT NULL DEFAULT 'rotation_v1',
    push_title TEXT NOT NULL,
    push_body TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_verses_hikmah_pool
    ON verses (id) WHERE char_length(translation_id) BETWEEN 40 AND 300;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS notification_preferences (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    hikmah_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    pencapaian_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    hikmah_send_hour SMALLINT NULL,
    hikmah_next_send_at TIMESTAMPTZ NULL,
    last_reconciled_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_np_send_hour
        CHECK (hikmah_send_hour IS NULL OR hikmah_send_hour BETWEEN 0 AND 23)
);

CREATE INDEX IF NOT EXISTS idx_notification_preferences_due
    ON notification_preferences (hikmah_next_send_at)
    WHERE hikmah_enabled AND hikmah_next_send_at IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_notification_preferences_dormant
    ON notification_preferences (last_reconciled_at NULLS FIRST)
    WHERE hikmah_enabled AND hikmah_next_send_at IS NULL;
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO notification_preferences (user_id)
SELECT id FROM users
ON CONFLICT (user_id) DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS notification_preferences;
-- +goose StatementEnd

-- +goose StatementBegin
DROP INDEX IF EXISTS idx_verses_hikmah_pool;
-- +goose StatementEnd

-- +goose StatementBegin
DROP TABLE IF EXISTS daily_verses;
-- +goose StatementEnd

-- +goose StatementBegin
DROP TABLE IF EXISTS notification_items;
-- +goose StatementEnd
