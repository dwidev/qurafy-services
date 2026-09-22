-- +goose Up
ALTER TABLE khatam_plans
    ADD COLUMN IF NOT EXISTS completed_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS total_reading_seconds INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS total_days INTEGER NOT NULL DEFAULT 0;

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
    total_duration_seconds INT NOT NULL DEFAULT 0,
    total_pages_read INT NOT NULL DEFAULT 0,
    total_verses_read INT NOT NULL DEFAULT 0,
    session_count INT NOT NULL DEFAULT 0,
    is_target_met BOOLEAN NOT NULL DEFAULT FALSE,
    time_distribution JSONB NOT NULL DEFAULT '{"subuh": 0, "dhuha": 0, "dzuhur": 0, "ashar": 0, "maghrib": 0, "isya": 0, "night": 0}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_user_activity_date UNIQUE (user_id, activity_date)
);

CREATE INDEX idx_user_daily_stats_lookup ON user_daily_reading_stats(user_id, activity_date DESC);
CREATE INDEX idx_user_daily_stats_range ON user_daily_reading_stats(user_id, activity_date);

-- ========================================================
-- BACKFILL HISTORICAL DATA (Opsi A - Global Verses ID)
-- ========================================================

-- 1. Backfill snapshot metrik pada khatam_plans yang sudah completed
UPDATE khatam_plans kp
SET
    completed_at = COALESCE(kp.completed_at, kp.updated_at),
    total_days = COALESCE((SELECT COUNT(*) FROM plan_schedules WHERE plan_id = kp.id), 0),
    total_reading_seconds = COALESCE((
        SELECT SUM(COALESCE(rs.duration_seconds, 0))
        FROM reading_sessions rs
        JOIN plan_schedules ps ON rs.schedule_id = ps.id
        WHERE ps.plan_id = kp.id
    ), 0)
WHERE kp.status = 'completed';

-- 2. Backfill user_daily_reading_stats dari reading_sessions eksisting
WITH session_positions AS (
    SELECT
        rs.id AS session_id,
        kp.user_id,
        (rs.started_at AT TIME ZONE 'Asia/Jakarta')::date AS act_date,
        COALESCE(rs.duration_seconds, 0) AS dur,
        (rs.start_position->>'surah')::int AS start_surah,
        (rs.start_position->>'verse')::int AS start_verse,
        COALESCE((rs.start_position->>'page')::int, 1) AS start_page,
        (rs.end_position->>'surah')::int AS end_surah,
        (rs.end_position->>'verse')::int AS end_verse,
        (rs.end_position->>'page')::int AS end_page,
        rs.started_at
    FROM reading_sessions rs
    JOIN plan_schedules ps ON rs.schedule_id = ps.id
    JOIN khatam_plans kp ON ps.plan_id = kp.id
    WHERE kp.status IN ('active', 'completed')
),
raw_sessions AS (
    SELECT
        sp.user_id,
        sp.act_date,
        sp.dur,
        CASE
            WHEN sp.end_surah IS NOT NULL THEN
                GREATEST(COALESCE(sp.end_page, v_end.page_number, sp.start_page) - COALESCE(sp.start_page, v_start.page_number, 1) + 1, 1)
            ELSE 0
        END AS pages,
        CASE
            WHEN sp.end_surah IS NOT NULL THEN
                GREATEST(COALESCE(v_end.id, sp.end_verse) - COALESCE(v_start.id, sp.start_verse) + 1, 1)
            ELSE 0
        END AS verses,
        CASE
            WHEN (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60 + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) >= 270 AND (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60 + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) < 390 THEN 'subuh'
            WHEN (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60 + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) >= 390 AND (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60 + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) < 690 THEN 'dhuha'
            WHEN (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60 + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) >= 690 AND (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60 + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) < 900 THEN 'dzuhur'
            WHEN (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60 + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) >= 900 AND (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60 + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) < 1050 THEN 'ashar'
            WHEN (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60 + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) >= 1050 AND (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60 + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) < 1170 THEN 'maghrib'
            WHEN (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60 + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) >= 1170 AND (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60 + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) < 1350 THEN 'isya'
            ELSE 'night'
        END AS prayer_window
    FROM session_positions sp
    LEFT JOIN verses v_start ON v_start.surah_id = sp.start_surah AND v_start.verse_number = sp.start_verse
    LEFT JOIN verses v_end ON v_end.surah_id = sp.end_surah AND v_end.verse_number = sp.end_verse
),
daily_agg AS (
    SELECT
        user_id,
        act_date,
        SUM(dur)::int AS total_duration,
        SUM(pages)::int AS total_pages,
        SUM(verses)::int AS total_verses,
        COUNT(*)::int AS cnt,
        jsonb_build_object(
            'subuh', COALESCE(SUM(dur) FILTER (WHERE prayer_window = 'subuh'), 0),
            'dhuha', COALESCE(SUM(dur) FILTER (WHERE prayer_window = 'dhuha'), 0),
            'dzuhur', COALESCE(SUM(dur) FILTER (WHERE prayer_window = 'dzuhur'), 0),
            'ashar', COALESCE(SUM(dur) FILTER (WHERE prayer_window = 'ashar'), 0),
            'maghrib', COALESCE(SUM(dur) FILTER (WHERE prayer_window = 'maghrib'), 0),
            'isya', COALESCE(SUM(dur) FILTER (WHERE prayer_window = 'isya'), 0),
            'night', COALESCE(SUM(dur) FILTER (WHERE prayer_window = 'night'), 0)
        ) AS time_dist
    FROM raw_sessions
    GROUP BY user_id, act_date
)
INSERT INTO user_daily_reading_stats (
    user_id,
    activity_date,
    total_duration_seconds,
    total_pages_read,
    total_verses_read,
    session_count,
    is_target_met,
    time_distribution,
    created_at,
    updated_at
)
SELECT
    da.user_id,
    da.act_date,
    da.total_duration,
    da.total_pages,
    da.total_verses,
    da.cnt,
    EXISTS (
        SELECT 1
        FROM plan_schedules ps2
        JOIN khatam_plans kp2 ON ps2.plan_id = kp2.id
        WHERE kp2.user_id = da.user_id
          AND ps2.scheduled_date = da.act_date
          AND ps2.status = 'completed'
    ),
    da.time_dist,
    NOW(),
    NOW()
FROM daily_agg da
ON CONFLICT (user_id, activity_date) DO UPDATE SET
    total_duration_seconds = EXCLUDED.total_duration_seconds,
    total_pages_read = EXCLUDED.total_pages_read,
    total_verses_read = EXCLUDED.total_verses_read,
    session_count = EXCLUDED.session_count,
    is_target_met = EXCLUDED.is_target_met,
    time_distribution = EXCLUDED.time_distribution,
    updated_at = NOW();

-- 3. Backfill user_reading_streaks
WITH streak_groups AS (
    SELECT
        user_id,
        activity_date,
        activity_date - (ROW_NUMBER() OVER (PARTITION BY user_id ORDER BY activity_date) * INTERVAL '1 day') AS grp
    FROM user_daily_reading_stats
),
streak_calc AS (
    SELECT
        user_id,
        COUNT(*) AS streak_length,
        MAX(activity_date) AS streak_end_date
    FROM streak_groups
    GROUP BY user_id, grp
),
user_streaks AS (
    SELECT
        user_id,
        COALESCE(MAX(streak_length), 0)::int AS longest_streak,
        COALESCE(
            MAX(CASE
                WHEN streak_end_date >= (CURRENT_DATE AT TIME ZONE 'Asia/Jakarta')::date - 1
                THEN streak_length
                ELSE 0
            END), 0
        )::int AS current_streak
    FROM streak_calc
    GROUP BY user_id
),
user_summary AS (
    SELECT
        uds.user_id,
        SUM(uds.total_duration_seconds)::int AS total_reading_seconds,
        SUM(uds.total_pages_read)::int AS total_pages_read,
        SUM(uds.total_verses_read)::int AS total_verses_read,
        SUM(uds.session_count)::int AS total_sessions_count,
        COUNT(*)::int AS total_active_days,
        MAX(uds.activity_date) AS last_active_date
    FROM user_daily_reading_stats uds
    GROUP BY uds.user_id
)
INSERT INTO user_reading_streaks (
    user_id,
    current_streak,
    longest_streak,
    total_reading_seconds,
    total_pages_read,
    total_verses_read,
    total_sessions_count,
    total_khatam_completed,
    total_active_days,
    last_active_date,
    created_at,
    updated_at
)
SELECT
    us.user_id,
    COALESCE(ust.current_streak, 0),
    COALESCE(ust.longest_streak, 0),
    us.total_reading_seconds,
    us.total_pages_read,
    us.total_verses_read,
    us.total_sessions_count,
    (SELECT COUNT(*)::int FROM khatam_plans WHERE user_id = us.user_id AND status = 'completed'),
    us.total_active_days,
    us.last_active_date,
    NOW(),
    NOW()
FROM user_summary us
LEFT JOIN user_streaks ust ON us.user_id = ust.user_id
ON CONFLICT (user_id) DO UPDATE SET
    current_streak = EXCLUDED.current_streak,
    longest_streak = EXCLUDED.longest_streak,
    total_reading_seconds = EXCLUDED.total_reading_seconds,
    total_pages_read = EXCLUDED.total_pages_read,
    total_verses_read = EXCLUDED.total_verses_read,
    total_sessions_count = EXCLUDED.total_sessions_count,
    total_khatam_completed = EXCLUDED.total_khatam_completed,
    total_active_days = EXCLUDED.total_active_days,
    last_active_date = EXCLUDED.last_active_date,
    updated_at = NOW();

-- +goose Down
DROP TABLE IF EXISTS user_daily_reading_stats;
DROP TABLE IF EXISTS user_reading_streaks;

ALTER TABLE khatam_plans
    DROP COLUMN IF EXISTS completed_at,
    DROP COLUMN IF EXISTS total_reading_seconds,
    DROP COLUMN IF EXISTS total_days;
