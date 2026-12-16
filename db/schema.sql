CREATE TABLE users (
    id UUID PRIMARY KEY,
	firebase_uid TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    email TEXT NOT NULL UNIQUE,
    image TEXT,
    timezone TEXT NOT NULL DEFAULT 'Asia/Jakarta',
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE refresh_tokens (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE khatam_plans (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT,
    start_position JSONB NOT NULL,
    start_source TEXT NOT NULL DEFAULT 'manual' CHECK (start_source IN ('manual', 'scan')),
    start_date DATE NOT NULL,
    target_date DATE NOT NULL,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'completed', 'cancelled')),
    completed_at TIMESTAMPTZ NULL,
    total_reading_seconds INTEGER NOT NULL DEFAULT 0,
    total_days INTEGER NOT NULL DEFAULT 0,
    last_regenerated_at TIMESTAMPTZ NULL,
    paused_until DATE NULL,
    adjustment_count INTEGER NULL DEFAULT 0 CHECK (adjustment_count IS NULL OR adjustment_count >= 0),
    smart_recovery_count INTEGER NOT NULL DEFAULT 0 CHECK (smart_recovery_count >= 0),
    last_smart_recovery_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX idx_khatam_plans_one_active_per_user
    ON khatam_plans(user_id) WHERE status = 'active';

CREATE INDEX idx_khatam_plans_user_id ON khatam_plans(user_id);

CREATE TABLE plan_pauses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    plan_id UUID NOT NULL REFERENCES khatam_plans(id) ON DELETE CASCADE,
    sequence INTEGER NOT NULL,
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    shift_days INTEGER NOT NULL DEFAULT 0,
    reason_code TEXT NULL,
    reason_note TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_plan_pauses_plan_sequence UNIQUE (plan_id, sequence),
    CONSTRAINT ck_plan_pauses_range CHECK (end_date >= start_date),
    CONSTRAINT ck_plan_pauses_reason_code
        CHECK (reason_code IS NULL OR reason_code IN ('sick', 'travel', 'work', 'menstruation', 'family', 'rest', 'other', 'postpartum')),
    CONSTRAINT ck_plan_pauses_reason_note_length
        CHECK (reason_note IS NULL OR char_length(reason_note) <= 280)
);

CREATE INDEX idx_plan_pauses_plan_id ON plan_pauses(plan_id);

CREATE TABLE plan_excluded_days (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    plan_id UUID NOT NULL REFERENCES khatam_plans(id) ON DELETE CASCADE,
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    haid_cycle_id UUID NULL REFERENCES menstrual_cycles(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_plan_excluded_range CHECK (end_date >= start_date),
    CONSTRAINT ck_plan_excluded_length CHECK (end_date - start_date <= 13)
);

CREATE INDEX idx_plan_excluded_plan_id ON plan_excluded_days(plan_id, start_date);

CREATE TABLE menstrual_cycles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    started_on DATE NOT NULL,
    ended_on DATE NULL,
    note TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_menstrual_cycles_range CHECK (ended_on IS NULL OR ended_on >= started_on),
    CONSTRAINT uq_menstrual_cycles_user_start UNIQUE (user_id, started_on)
);

CREATE INDEX idx_menstrual_cycles_user_start ON menstrual_cycles(user_id, started_on DESC);

CREATE TABLE plan_schedules (
    id UUID PRIMARY KEY,
    plan_id UUID NOT NULL REFERENCES khatam_plans(id) ON DELETE CASCADE,
    day_number INTEGER NOT NULL,
    scheduled_date DATE NOT NULL,
    start_position JSONB NOT NULL,
    end_position JSONB NOT NULL,
    status TEXT CHECK (status IN ('completed', 'missed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (plan_id, day_number)
);

CREATE INDEX idx_plan_schedules_plan_date ON plan_schedules(plan_id, scheduled_date);

CREATE TABLE reading_sessions (
    id UUID PRIMARY KEY,
    schedule_id UUID NULL REFERENCES plan_schedules(id) ON DELETE CASCADE,
    scope TEXT NOT NULL DEFAULT 'personal' CHECK (scope IN ('personal', 'group')),
    group_id UUID NULL REFERENCES khatam_groups(id) ON DELETE CASCADE,
    relay_slot_id UUID NULL REFERENCES group_relay_slots(id) ON DELETE CASCADE,
    start_position JSONB NOT NULL,
    end_position JSONB,
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ended_at TIMESTAMPTZ,
    duration_seconds INTEGER,
    request_id UUID UNIQUE,
    reading_source TEXT NOT NULL DEFAULT 'app' CHECK (reading_source IN ('app', 'physical', 'unknown')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_reading_sessions_scope_target CHECK (
        (scope = 'personal' AND schedule_id IS NOT NULL AND group_id IS NULL AND relay_slot_id IS NULL)
        OR
        (scope = 'group'    AND group_id    IS NOT NULL AND relay_slot_id IS NOT NULL AND schedule_id IS NULL)
    )
);

CREATE INDEX idx_reading_sessions_schedule_id ON reading_sessions(schedule_id);
CREATE INDEX idx_reading_sessions_created_at ON reading_sessions(created_at ASC);
CREATE INDEX idx_reading_sessions_request_id ON reading_sessions(request_id);
CREATE INDEX idx_reading_sessions_group_id ON reading_sessions(group_id) WHERE group_id IS NOT NULL;
CREATE INDEX idx_reading_sessions_relay_slot_id ON reading_sessions(relay_slot_id) WHERE relay_slot_id IS NOT NULL;

CREATE TABLE idempotency_keys (
    request_id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    endpoint TEXT NOT NULL,
    response_body JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_idempotency_keys_created_at ON idempotency_keys(created_at);

CREATE TABLE user_settings (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    theme TEXT NOT NULL DEFAULT 'system' CHECK (theme IN ('light', 'dark', 'system')),
    reader_mode TEXT NOT NULL DEFAULT 'verse' CHECK (reader_mode IN ('verse', 'mushaf')),
    arabic_font_size INTEGER NOT NULL DEFAULT 36 CHECK (arabic_font_size >= 24 AND arabic_font_size <= 52),
    arabic_font_family TEXT NOT NULL DEFAULT 'indopak' CHECK (arabic_font_family IN ('scheherazade', 'uthmanic', 'indopak', 'amiri')),
    recitation_id INTEGER NOT NULL DEFAULT 7 CHECK (recitation_id > 0),
    show_translation BOOLEAN NOT NULL DEFAULT true,
    show_transliteration BOOLEAN NOT NULL DEFAULT true,
    show_tajweed BOOLEAN NOT NULL DEFAULT false,
    mushaf_theme TEXT NOT NULL DEFAULT 'classic' CHECK (mushaf_theme IN ('classic', 'zaitun', 'krem', 'gading', 'sutra', 'zamrud', 'marun', 'nila')),
    language TEXT NOT NULL DEFAULT 'id' CHECK (language IN ('id', 'en')),
    gender TEXT NULL CHECK (gender IN ('male', 'female')),
    daily_target_minutes SMALLINT NULL CHECK (daily_target_minutes BETWEEN 5 AND 240),
    haid_enabled BOOLEAN NOT NULL DEFAULT false,
    haid_quran_notice BOOLEAN NOT NULL DEFAULT true,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE surahs (
    id SMALLINT PRIMARY KEY,
    name_arabic VARCHAR(100) NOT NULL,
    name_simple VARCHAR(100) NOT NULL,
    name_en VARCHAR(150) NOT NULL,
    name_id VARCHAR(150) NOT NULL,
    revelation_place VARCHAR(20) NOT NULL,
    revelation_order SMALLINT NOT NULL,
    bismillah_pre BOOLEAN NOT NULL DEFAULT TRUE,
    verses_count SMALLINT NOT NULL,
    start_page SMALLINT NOT NULL,
    end_page SMALLINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE verses (
    id SMALLINT PRIMARY KEY,
    surah_id SMALLINT NOT NULL REFERENCES surahs(id) ON DELETE CASCADE,
    verse_number SMALLINT NOT NULL,
    verse_key VARCHAR(10) NOT NULL UNIQUE,
    juz_number SMALLINT NOT NULL,
    page_number SMALLINT NOT NULL,
    text_uthmani TEXT NOT NULL,
    translation_id TEXT NOT NULL,
    translation_en TEXT NOT NULL,
    transliteration TEXT NOT NULL DEFAULT '',
    text_uthmani_simple TEXT NOT NULL DEFAULT '',
    text_uthmani_tajweed TEXT NOT NULL DEFAULT '',
    text_indopak TEXT NOT NULL DEFAULT '',
    text_imlaei TEXT NOT NULL DEFAULT '',
    text_imlaei_simple TEXT NOT NULL DEFAULT '',
    text_qpc_hafs TEXT NOT NULL DEFAULT '',
    words JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_verses_surah_verse ON verses (surah_id, verse_number);
CREATE INDEX idx_verses_page_number ON verses (page_number);
CREATE INDEX idx_verses_juz_number ON verses (juz_number);

CREATE TABLE reciters (
    id SMALLINT PRIMARY KEY,
    name VARCHAR(150) NOT NULL,
    style VARCHAR(100) NOT NULL,
    sample_audio_url TEXT NOT NULL DEFAULT '',
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    has_ayah_audio BOOLEAN NOT NULL DEFAULT FALSE,
    popularity_rank SMALLINT NOT NULL DEFAULT 1000,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE surah_audio_timings (
    id SERIAL PRIMARY KEY,
    reciter_id SMALLINT NOT NULL REFERENCES reciters(id) ON DELETE CASCADE,
    surah_id SMALLINT NOT NULL REFERENCES surahs(id) ON DELETE CASCADE,
    audio_url TEXT NOT NULL,
    duration_ms INTEGER NOT NULL DEFAULT 0,
    verse_timings JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_reciter_surah UNIQUE (reciter_id, surah_id)
);

CREATE TYPE saved_verse_type AS ENUM ('favorite', 'bookmark');

CREATE TABLE user_saved_verses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    surah_number INT NOT NULL CHECK (surah_number BETWEEN 1 AND 114),
    verse_number INT NOT NULL CHECK (verse_number >= 1),
    verse_key VARCHAR(16) NOT NULL,
    page_number INT NOT NULL CHECK (page_number BETWEEN 1 AND 604),
    juz_number INT NOT NULL CHECK (juz_number BETWEEN 1 AND 30),
    surah_name VARCHAR(100) NOT NULL,
    type saved_verse_type NOT NULL DEFAULT 'favorite',
    note TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_user_verse_type UNIQUE (user_id, surah_number, verse_number, type)
);

CREATE INDEX idx_user_saved_verses_user_type_created ON user_saved_verses(user_id, type, created_at DESC);
CREATE INDEX idx_user_saved_verses_lookup ON user_saved_verses(user_id, surah_number, verse_number);


CREATE TABLE user_reading_streaks (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    current_streak INT NOT NULL DEFAULT 0,
    longest_streak INT NOT NULL DEFAULT 0,
    total_reading_seconds INT NOT NULL DEFAULT 0,
    total_pages_read INT NOT NULL DEFAULT 0,
    total_verses_read INT NOT NULL DEFAULT 0,
    total_sessions_count INT NOT NULL DEFAULT 0,
    total_khatam_completed INT NOT NULL DEFAULT 0,
    total_active_days INT NOT NULL DEFAULT 0,
    last_active_date DATE NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE user_daily_reading_stats (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    activity_date DATE NOT NULL,
    scope TEXT NOT NULL DEFAULT 'personal' CHECK (scope IN ('personal', 'group')),
    total_duration_seconds INT NOT NULL DEFAULT 0,
    total_pages_read INT NOT NULL DEFAULT 0,
    total_verses_read INT NOT NULL DEFAULT 0,
    session_count INT NOT NULL DEFAULT 0,
    is_target_met BOOLEAN NOT NULL DEFAULT FALSE,
    time_distribution JSONB NOT NULL DEFAULT '{"subuh": 0, "dhuha": 0, "dzuhur": 0, "ashar": 0, "maghrib": 0, "isya": 0, "night": 0}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_user_activity_date_scope UNIQUE (user_id, activity_date, scope)
);

CREATE INDEX idx_user_daily_stats_lookup ON user_daily_reading_stats(user_id, activity_date DESC);
CREATE INDEX idx_user_daily_stats_range ON user_daily_reading_stats(user_id, activity_date);

CREATE TABLE schedule_reflections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    schedule_id UUID NOT NULL REFERENCES plan_schedules(id) ON DELETE CASCADE,
    plan_id UUID NOT NULL REFERENCES khatam_plans(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    feeling_emoji VARCHAR(32) NOT NULL,
    feeling_label VARCHAR(100) NOT NULL,
    encrypted_content TEXT NOT NULL,
    encryption_iv TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_schedule_reflections_schedule_id UNIQUE (schedule_id)
);

CREATE INDEX idx_schedule_reflections_plan_id ON schedule_reflections(plan_id);
CREATE INDEX idx_schedule_reflections_user_id ON schedule_reflections(user_id);

CREATE TABLE IF NOT EXISTS user_reminder_settings (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    timezone TEXT NOT NULL DEFAULT 'Asia/Jakarta',
    send_hour SMALLINT NOT NULL DEFAULT 20,
    behind_send_hour SMALLINT NULL,
    quiet_hours_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    quiet_hours_start_minutes SMALLINT NOT NULL DEFAULT 1320,
    quiet_hours_end_minutes SMALLINT NOT NULL DEFAULT 270,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_urs_send_hour CHECK (send_hour BETWEEN 0 AND 23),
    CONSTRAINT ck_urs_behind_send_hour
        CHECK (behind_send_hour IS NULL OR (behind_send_hour BETWEEN 0 AND 23)),
    CONSTRAINT ck_urs_quiet_start CHECK (quiet_hours_start_minutes BETWEEN 0 AND 1439),
    CONSTRAINT ck_urs_quiet_end CHECK (quiet_hours_end_minutes BETWEEN 0 AND 1439),
    CONSTRAINT ck_urs_quiet_nonempty
        CHECK (NOT quiet_hours_enabled OR quiet_hours_start_minutes <> quiet_hours_end_minutes)
);

CREATE TABLE IF NOT EXISTS user_reminders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT FALSE,
    next_send_at TIMESTAMPTZ NULL,
    last_reconciled_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_user_reminders_user_kind UNIQUE (user_id, kind),
    CONSTRAINT ck_user_reminders_kind CHECK (kind IN ('daily', 'weekend', 'behind'))
);

CREATE INDEX IF NOT EXISTS idx_user_reminders_due
    ON user_reminders (next_send_at) WHERE is_active AND next_send_at IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_user_reminders_dormant
    ON user_reminders (last_reconciled_at NULLS FIRST) WHERE is_active AND next_send_at IS NULL;

CREATE TABLE IF NOT EXISTS user_devices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token TEXT NOT NULL,
    platform TEXT NOT NULL,
    device_id TEXT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    invalidated_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_user_devices_token UNIQUE (token),
    CONSTRAINT ck_user_devices_platform CHECK (platform IN ('android', 'ios', 'web'))
);

CREATE INDEX IF NOT EXISTS idx_user_devices_active ON user_devices (user_id) WHERE is_active;

CREATE TABLE IF NOT EXISTS reminder_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    plan_id UUID NULL REFERENCES khatam_plans(id) ON DELETE SET NULL,
    kind TEXT NOT NULL,
    local_date DATE NOT NULL,
    pause_ended_on DATE NULL,
    scheduled_at TIMESTAMPTZ NULL,
    sent_at TIMESTAMPTZ NULL,
    status TEXT NOT NULL,
    skip_reason TEXT NULL,
    provider_message_id TEXT NULL,
    device_count INTEGER NOT NULL DEFAULT 0,
    attempt_count INTEGER NOT NULL DEFAULT 0,
    opened_at TIMESTAMPTZ NULL,
    open_source TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_reminder_logs_slot UNIQUE (user_id, local_date, kind),
    CONSTRAINT ck_reminder_logs_kind CHECK (kind IN ('daily', 'weekend', 'behind', 'resume')),
    CONSTRAINT ck_reminder_logs_status
        CHECK (status IN ('pending', 'sent', 'failed', 'cancelled', 'skipped')),
    CONSTRAINT ck_reminder_logs_skip_reason
        CHECK (skip_reason IS NULL OR skip_reason IN
            ('quiet_hours', 'no_valid_slot', 'already_read', 'tier_limit',
             'higher_priority_sent', 'missed_window')),
    CONSTRAINT ck_reminder_logs_open_source
        CHECK (open_source IS NULL OR open_source IN ('push_tap', 'app_open')),
    CONSTRAINT ck_reminder_logs_resume CHECK ((kind = 'resume') = (pause_ended_on IS NOT NULL))
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_reminder_logs_resume_pause
    ON reminder_logs (user_id, pause_ended_on) WHERE kind = 'resume';

CREATE INDEX IF NOT EXISTS idx_reminder_logs_user_date ON reminder_logs (user_id, local_date DESC);

CREATE INDEX IF NOT EXISTS idx_reminder_logs_pending ON reminder_logs (created_at) WHERE status = 'pending';

CREATE INDEX IF NOT EXISTS idx_reminder_logs_sent ON reminder_logs (sent_at DESC) WHERE status = 'sent';

CREATE INDEX IF NOT EXISTS idx_reminder_logs_plan ON reminder_logs (plan_id);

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
        CHECK (category IN ('reminder', 'pencapaian', 'hikmah', 'recap', 'kelompok')),
    CONSTRAINT ck_notification_items_kind CHECK (kind IN (
        'daily', 'weekend', 'behind', 'resume',
        'first_plan', 'khatam_completed',
        'streak_7', 'streak_30', 'streak_100',
        'juz_5', 'juz_10', 'juz_15', 'juz_20', 'juz_25', 'juz_29',
        'daily_verse',
        'weekly_recap',
        'group_turn_today', 'group_relay_opened',
        'group_member_joined', 'group_completed',
        'group_invite_accepted'
    )),
    CONSTRAINT ck_notification_items_push_status CHECK (push_status IN (
        'not_applicable', 'pending', 'sent', 'failed', 'skipped', 'suppressed'
    )),
    CONSTRAINT ck_notification_items_source
        CHECK ((category IN ('reminder', 'kelompok')) = (source_id IS NOT NULL))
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

CREATE TABLE IF NOT EXISTS notification_preferences (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    hikmah_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    pencapaian_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    group_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    hikmah_next_send_at TIMESTAMPTZ NULL,
    recap_next_send_at TIMESTAMPTZ NULL,
    last_reconciled_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_notification_preferences_due
    ON notification_preferences (hikmah_next_send_at)
    WHERE hikmah_enabled AND hikmah_next_send_at IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_notification_preferences_dormant
    ON notification_preferences (last_reconciled_at NULLS FIRST)
    WHERE hikmah_enabled AND hikmah_next_send_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_notification_preferences_recap_due
    ON notification_preferences (recap_next_send_at)
    WHERE pencapaian_enabled AND recap_next_send_at IS NOT NULL;

CREATE TABLE IF NOT EXISTS subscriptions (
    id                       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id                  UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tier                     TEXT NOT NULL CHECK (tier IN ('free', 'pro')),
    status                   TEXT NOT NULL CHECK (status IN ('active', 'grace', 'expired', 'refunded', 'revoked')),
    provider                 TEXT NOT NULL,
    provider_sub_id          TEXT,
    original_transaction_id  TEXT,
    linked_purchase_token    TEXT,
    last_verified_at         TIMESTAMPTZ,
    started_at               TIMESTAMPTZ NOT NULL,
    expires_at               TIMESTAMPTZ,
    cancel_at_period_end     BOOLEAN NOT NULL DEFAULT false,
    environment              TEXT NOT NULL DEFAULT 'production',
    product_id               TEXT NULL,
    trial_started_at         TIMESTAMPTZ NULL,
    created_at               TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_subscriptions_user_lookup
    ON subscriptions(user_id, status, expires_at);

CREATE UNIQUE INDEX IF NOT EXISTS idx_subscriptions_provider_sub
    ON subscriptions(provider, provider_sub_id);

CREATE UNIQUE INDEX IF NOT EXISTS idx_subscriptions_original_transaction
    ON subscriptions (provider, original_transaction_id)
    WHERE original_transaction_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS subscription_events (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id     TEXT NOT NULL UNIQUE,
    provider     TEXT NOT NULL,
    event_type   TEXT NOT NULL,
    payload      JSONB NOT NULL,
    user_id      UUID NULL REFERENCES users(id) ON DELETE CASCADE,
    product_id   TEXT NULL,
    status       TEXT NULL,
    expires_at   TIMESTAMPTZ NULL,
    environment  TEXT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_subscription_events_provider
    ON subscription_events(provider, processed_at);

CREATE INDEX IF NOT EXISTS idx_subscription_events_user
    ON subscription_events(user_id, processed_at DESC);

CREATE TABLE IF NOT EXISTS iap_verifications (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider        TEXT NOT NULL,
    provider_sub_id TEXT,
    transaction_id  TEXT NOT NULL,
    environment     TEXT NOT NULL DEFAULT 'production',
    status          TEXT NOT NULL CHECK (status IN ('verified', 'rejected', 'replayed')),
    request_hash    TEXT NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_iap_verifications_transaction
    ON iap_verifications (provider, transaction_id, environment);

CREATE TABLE IF NOT EXISTS support_contributions (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider         TEXT NOT NULL,
    provider_sub_id  TEXT NOT NULL,
    product_id       TEXT NOT NULL,
    state            TEXT NOT NULL DEFAULT 'verified' CHECK (state IN ('verified', 'consumed', 'refunded')),
    consume_attempts INTEGER NOT NULL DEFAULT 0 CHECK (consume_attempts >= 0),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_support_contributions_provider_sub UNIQUE (provider, provider_sub_id)
);

CREATE INDEX IF NOT EXISTS idx_support_contributions_user
    ON support_contributions(user_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_iap_verifications_user
    ON iap_verifications (user_id, created_at DESC);

-- Khatam Bareng (group khatam) — Mode Estafet. Wire shape & skema lengkap:
-- docs/features/khatam-group.md §6/§8. Mode "bersama" ditunda (§11): kolom
-- rentang target disiapkan nullable, tabel group_daily_* belum dibuat.

CREATE TABLE IF NOT EXISTS khatam_groups (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    host_user_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name               TEXT NOT NULL,
    mode               TEXT NOT NULL DEFAULT 'estafet'
                         CHECK (mode IN ('estafet', 'bersama')),
    host_timezone      TEXT NOT NULL,
    start_date         DATE NOT NULL,
    target_date        DATE NOT NULL,
    is_started         BOOLEAN NOT NULL DEFAULT false,
    is_scheduled       BOOLEAN NOT NULL DEFAULT false,
    range_start_surah  INT NOT NULL DEFAULT 1,
    range_start_ayah   INT NOT NULL DEFAULT 1,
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

CREATE INDEX IF NOT EXISTS idx_khatam_groups_host ON khatam_groups(host_user_id);
CREATE INDEX IF NOT EXISTS idx_khatam_groups_idle ON khatam_groups(status, last_activity_at)
    WHERE status = 'active';

CREATE TABLE IF NOT EXISTS group_members (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id          UUID NOT NULL REFERENCES khatam_groups(id) ON DELETE CASCADE,
    user_id           UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role              TEXT NOT NULL DEFAULT 'member' CHECK (role IN ('host', 'member')),
    progress_visible  BOOLEAN NOT NULL DEFAULT true,
    membership_status TEXT NOT NULL DEFAULT 'active'
                        CHECK (membership_status IN ('active', 'left', 'pending')),
    joined_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    invited_at        TIMESTAMPTZ,
    left_at           TIMESTAMPTZ,
    -- true = baris ini menempati slot "satu grup aktif per pengguna". Dimatikan
    -- saat grup completed agar anggota bebas bergabung dengan grup baru tanpa
    -- kehilangan roster/progres grup lamanya.
    active_slot       BOOLEAN NOT NULL DEFAULT true,
    UNIQUE (group_id, user_id)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_group_members_one_active
    ON group_members(user_id)
    WHERE membership_status = 'active' AND active_slot;

CREATE INDEX IF NOT EXISTS idx_group_members_pending
    ON group_members(invited_at)
    WHERE membership_status = 'pending';

CREATE INDEX IF NOT EXISTS idx_group_members_group ON group_members(group_id);

CREATE TABLE IF NOT EXISTS group_relay_slots (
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
                     CHECK (status IN ('scheduled', 'taken', 'done', 'missed')),
    open_for_relay BOOLEAN NOT NULL DEFAULT false,
    completed_at   TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_group_relay_slots_group_date ON group_relay_slots(group_id, scheduled_date);
CREATE INDEX IF NOT EXISTS idx_group_relay_slots_open ON group_relay_slots(group_id) WHERE open_for_relay;
CREATE INDEX IF NOT EXISTS idx_group_relay_slots_assignee ON group_relay_slots(assignee_id);
-- Progres pribadi anggota (myProgressPercent): WHERE group_id = ? AND assignee_id = ?
CREATE INDEX IF NOT EXISTS idx_group_relay_slots_group_assignee ON group_relay_slots(group_id, assignee_id) WHERE assignee_id IS NOT NULL;
-- Recap mingguan: porsi grup milik satu user dalam rentang tanggal.
CREATE INDEX IF NOT EXISTS idx_group_relay_slots_assignee_date ON group_relay_slots(assignee_id, scheduled_date) WHERE assignee_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS group_invites (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id   UUID NOT NULL REFERENCES khatam_groups(id) ON DELETE CASCADE,
    code       TEXT NOT NULL UNIQUE,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    is_closed  BOOLEAN NOT NULL DEFAULT false,
    closed_at  TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_group_invites_group ON group_invites(group_id);

-- Calendar: plan_schedules difilter per scheduled_date lintas plan.
CREATE INDEX IF NOT EXISTS idx_plan_schedules_scheduled_date ON plan_schedules(scheduled_date);

-- =============================================================================
-- Schema `quran` — read model dari Content Sync QF (Layer B).
--
-- Ini SALINAN dari migrations/0042 dan 0044, bukan hasil dump otomatis. Sesuai
-- pola proyek (lihat docs/features/calendar.md M0.2): db/schema.sql disunting
-- bersamaan dengan tiap migrasi, karena sqlc membaca file INI, bukan folder
-- migrations/.
--
-- Kalau mengubah migrations/0044_quran_schema.sql, salin perubahannya ke sini
-- juga — kalau tidak, sqlc akan menghasilkan kode yang tidak cocok dengan
-- database sungguhan.
--
-- Isinya hanya yang dipakai query aplikasi. Index dan komentar panjang tidak
-- disalin; yang menentukan sqlc adalah bentuk tabel dan view.
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS quran;

CREATE TABLE IF NOT EXISTS quran.surahs (
    id               smallint PRIMARY KEY,
    name_arabic      varchar(100) NOT NULL,
    name_simple      varchar(100) NOT NULL,
    name_complex     varchar(150),
    name_en          varchar(150),
    name_id          varchar(150),
    revelation_place varchar(20),
    revelation_order smallint,
    bismillah_pre    boolean NOT NULL DEFAULT false,
    verses_count     smallint NOT NULL,
    start_page       smallint,
    end_page         smallint,
    synced_at        timestamptz NOT NULL DEFAULT now()
);

-- Tiga kolom public.verses TIDAK ada di sini dengan sengaja:
-- text_uthmani_simple, text_imlaei_simple, text_qpc_hafs. Ketiganya tidak
-- tersedia di Content Sync dan tidak dirender aplikasi. Lihat komentar panjang
-- di migrations/0044_quran_schema.sql.
CREATE TABLE IF NOT EXISTS quran.verses (
    id                   smallint PRIMARY KEY,
    surah_id             smallint NOT NULL REFERENCES quran.surahs(id) ON DELETE CASCADE,
    verse_number         smallint NOT NULL,
    verse_key            varchar(10) NOT NULL UNIQUE,
    juz_number           smallint,
    page_number          smallint,
    text_uthmani         text NOT NULL,
    text_uthmani_tajweed text,
    text_indopak         text,
    text_imlaei          text,
    transliteration      text,
    words                jsonb NOT NULL DEFAULT '[]'::jsonb,
    synced_at            timestamptz NOT NULL DEFAULT now(),
    UNIQUE (surah_id, verse_number)
);

CREATE TABLE IF NOT EXISTS quran.translation_resources (
    resource_id int PRIMARY KEY,
    name        text NOT NULL,
    language    text,
    author      text,
    attribution text,
    enabled     boolean NOT NULL DEFAULT true
);

CREATE TABLE IF NOT EXISTS quran.translations (
    resource_id int NOT NULL REFERENCES quran.translation_resources(resource_id) ON DELETE CASCADE,
    verse_key   varchar(10) NOT NULL,
    text        text NOT NULL,
    footnotes   jsonb NOT NULL DEFAULT '[]'::jsonb,
    synced_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (resource_id, verse_key)
);

CREATE TABLE IF NOT EXISTS quran.tafsir_resources (
    resource_id int PRIMARY KEY,
    name        text NOT NULL,
    language    text,
    author      text,
    attribution text,
    enabled     boolean NOT NULL DEFAULT true
);

CREATE TABLE IF NOT EXISTS quran.tafsirs (
    resource_id          int NOT NULL REFERENCES quran.tafsir_resources(resource_id) ON DELETE CASCADE,
    verse_key            varchar(10) NOT NULL,
    text                 text NOT NULL DEFAULT '',
    group_verse_key_from varchar(10),
    group_verse_key_to   varchar(10),
    group_verses_count   smallint,
    source_updated_at    timestamptz,
    synced_at            timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (resource_id, verse_key)
);

CREATE TABLE IF NOT EXISTS quran.surah_audio_timings (
    reciter_id    smallint NOT NULL,
    surah_id      smallint NOT NULL,
    audio_url     text NOT NULL,
    duration_ms   integer NOT NULL DEFAULT 0,
    verse_timings jsonb NOT NULL DEFAULT '[]'::jsonb,
    synced_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (reciter_id, surah_id)
);

CREATE TABLE IF NOT EXISTS quran.build_log (
    id               bigserial PRIMARY KEY,
    resource_group   text NOT NULL,
    resource_id      text NOT NULL,
    built_at         timestamptz NOT NULL DEFAULT now(),
    source_synced_at timestamptz,
    row_count        int,
    duration_ms      int,
    error            text
);

CREATE TABLE IF NOT EXISTS quran.build_watermark (
    resource_group text NOT NULL,
    resource_id    text NOT NULL,
    last_built_at  timestamptz NOT NULL,
    row_count      integer NOT NULL DEFAULT 0,
    updated_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (resource_group, resource_id)
);

-- View kompatibilitas: bentuk kolomnya mengikuti public.verses, dikurangi tiga
-- kolom yang dihapus. Query lama cukup mengganti `FROM verses` menjadi
-- `FROM quran.v_verses`.
CREATE OR REPLACE VIEW quran.v_verses AS
SELECT v.id,
       v.surah_id,
       v.verse_number,
       v.verse_key,
       v.juz_number,
       v.page_number,
       v.text_uthmani,
       v.text_uthmani_tajweed,
       v.text_indopak,
       v.text_imlaei,
       tid.text AS translation_id,
       ten.text AS translation_en,
       v.transliteration,
       v.words,
       v.synced_at AS created_at
FROM quran.verses v
LEFT JOIN quran.translations tid ON tid.verse_key = v.verse_key AND tid.resource_id = 33
LEFT JOIN quran.translations ten ON ten.verse_key = v.verse_key AND ten.resource_id = 20;


-- Mushaf pages: pra-kompilasi per halaman mushaf Madinah (15 baris, KFGQPC).
-- 604 baris, JSONB lines sudah siap saji. Dibangun oleh Layer B Builder.
CREATE TABLE quran.mushaf_pages (
    page_number     SMALLINT PRIMARY KEY CHECK (page_number BETWEEN 1 AND 604),
    juz_number      SMALLINT NOT NULL CHECK (juz_number BETWEEN 1 AND 30),
    surahs_on_page  JSONB NOT NULL,
    lines           JSONB NOT NULL,
    synced_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);


-- ============================================
-- HABIT TRACKER
-- ============================================
CREATE TABLE habits (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    request_id TEXT,
    title TEXT NOT NULL CHECK (char_length(title) BETWEEN 1 AND 100),
    icon_key TEXT NOT NULL DEFAULT 'star',
    category TEXT NOT NULL DEFAULT 'other'
        CHECK (category IN (
            'prayer','worship','quran','self_care','learning','other',
            'exercise','health','sleep','family','work','social',
            'morning','night','food','finance',
            'hobby','household','creativity','writing','music','hygiene',
            'reflection','productivity','cooking','language'
        )),
    mode TEXT NOT NULL DEFAULT 'done'
        CHECK (mode IN ('done','increment')),
    schedule_label TEXT NOT NULL DEFAULT '',
    target INTEGER,
    target_unit TEXT NOT NULL DEFAULT '',
    is_pinned BOOLEAN NOT NULL DEFAULT false,
    source TEXT NOT NULL DEFAULT 'manual'
        CHECK (source IN ('manual','derived_tilawah')),
    status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active','archived')),
    start_date DATE NOT NULL DEFAULT CURRENT_DATE,
    reminder_enabled BOOLEAN NOT NULL DEFAULT false,
    reminder_time TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_habit_target
        CHECK (mode = 'increment' OR target IS NULL),
    CONSTRAINT chk_habit_increment_target
        CHECK (mode <> 'increment' OR (target IS NOT NULL AND target >= 1)),
    CONSTRAINT chk_habit_reminder_time
        CHECK (reminder_time IS NULL OR reminder_time ~ '^([01][0-9]|2[0-3]):[0-5][0-9]$'),
    CONSTRAINT chk_habit_reminder_enabled
        CHECK (NOT reminder_enabled OR reminder_time IS NOT NULL)
);

CREATE INDEX idx_habits_user_status ON habits(user_id, status);
CREATE UNIQUE INDEX uq_habits_user_request ON habits(user_id, request_id) WHERE request_id IS NOT NULL;
CREATE UNIQUE INDEX uq_habits_one_derived ON habits(user_id) WHERE source = 'derived_tilawah';

CREATE TABLE habit_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    habit_id UUID NOT NULL REFERENCES habits(id) ON DELETE CASCADE,
    entry_date DATE NOT NULL,
    value INTEGER NOT NULL CHECK (value >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_habit_entry UNIQUE (habit_id, entry_date)
);

CREATE INDEX idx_habit_entries_habit_date ON habit_entries(habit_id, entry_date);

CREATE TABLE prayer_logs (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    prayer_date DATE NOT NULL,
    prayer_key TEXT NOT NULL
        CHECK (prayer_key IN ('subuh','dzuhur','ashar','maghrib','isya')),
    completed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, prayer_date, prayer_key)
);

CREATE TABLE user_milestone_rollups (
    user_id              UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    completed_juz        INTEGER[] NOT NULL DEFAULT '{}',
    schedules_completed  INTEGER NOT NULL DEFAULT 0 CHECK (schedules_completed >= 0),
    khatam_count         INTEGER NOT NULL DEFAULT 0 CHECK (khatam_count >= 0),
    longest_streak_days  INTEGER NOT NULL DEFAULT 0 CHECK (longest_streak_days >= 0),
    backfilled_at        TIMESTAMPTZ NULL,
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE user_special_trophies (
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code         TEXT NOT NULL,
    unlocked_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    notified_at  TIMESTAMPTZ NULL,
    PRIMARY KEY (user_id, code)
);

CREATE INDEX idx_plan_schedules_completed_by_plan
    ON plan_schedules(plan_id) WHERE status = 'completed';

CREATE INDEX idx_khatam_plans_completed_by_user
    ON khatam_plans(user_id) WHERE status = 'completed';

CREATE INDEX idx_reading_sessions_personal_schedule
    ON reading_sessions(schedule_id) WHERE scope = 'personal';
