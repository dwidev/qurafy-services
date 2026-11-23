-- =============================================================
-- Refill Analytics per User (Timezone-Aware, scope-aware)
--
-- CARA PAKAI (DBeaver / psql):
--   1. Isi UUID user pada baris "VALUES ('...')" di bawah (dengan kutip).
--   2. Select All -> Execute as Script (Alt+X).
--
--   Semua query membaca (SELECT user_id FROM target_user). Tidak ada anotasi
--   @set / variable :user_id, jadi tidak ada masalah "trailing junk" atau
--   "syntax error at or near @". Jalan di DBeaver versi apa pun & psql.
--   TEMP TABLE hidup selama satu sesi koneksi — jalankan seluruh script dalam
--   satu kali Execute as Script agar tabelnya tetap ada.
--
-- Idempotent: ON CONFLICT DO UPDATE, aman dijalankan berulang.
--
-- Sinkron dengan perilaku BE terkini:
--   * user_daily_reading_stats punya kolom scope ('personal' | 'group') dengan
--     unique (user_id, activity_date, scope). Satu hari bisa punya dua baris.
--   * Personal ditulis RecordSessionRollup dari reading_sessions scope='personal'
--     (lewat schedule_id → plan_schedules → khatam_plans).
--   * Grup ditulis RecordGroupSessionRollup dari reading_sessions scope='group'
--     (lewat relay_slot_id → group_relay_slots). Rollup grup TIDAK menyentuh
--     streak personal.
--   * Streak dihitung dari segmen personal saja.
--   * Prayer window = timeutil.PrayerWindowKey: subuh 270-390, dhuha 390-690,
--     dzuhur 690-900, ashar 900-1050, maghrib 1050-1170, isya 1170-1350,
--     night sisanya. (Versi lama salah: ashar s/d 1080, maghrib 1080-1140,
--     isya 1140-1320 — itu sebabnya time_distribution tidak cocok.)
--   * pages/verses dihitung dari GLOBAL VERSE INDEX (1..6236) yang diturunkan
--     dari data verses, bukan dari verses.id mentah. Sinkron dengan
--     quran.GlobalVerseIndex / quran.PageForGlobalIndex.
--
-- Zona waktu: Asia/Jakarta (WIB) dipakai konsisten untuk tanggal aktivitas &
-- pembagian window. Bila user memakai timezone lain, ganti literal ini.
--
-- Atribusi grup: reading_sessions scope='group' tidak menyimpan user_id. Sesi
-- diatribusikan ke group_relay_slots.assignee_id (satu-satunya tautan yang
-- tersedia). Bila sebuah porsi sudah di-relay ke pemegang lain setelah sesi
-- ditulis, sesi lama akan diatribusikan ke pemegang SAAT INI.
-- =============================================================

-- >>> ISI UUID USER DI SINI (dengan kutip tunggal, tanpa tanda kutip ganda): <<<
DROP TABLE IF EXISTS target_user;
CREATE TEMP TABLE target_user (user_id uuid);
INSERT INTO target_user (user_id) VALUES ('PASTE_USER_UUID_DISINI');

-- Cek: harus tampil satu baris UUID.
SELECT user_id AS resolved_user_id FROM target_user;


-- ==========================================================================
-- 1. Refill user_daily_reading_stats — SCOPE PERSONAL
-- ==========================================================================
WITH surah_verse_count AS (
    SELECT surah_id, COUNT(*)::int AS verses FROM quran.verses GROUP BY surah_id
),
surah_cumulative AS (
    SELECT
        surah_id,
        COALESCE(SUM(verses) OVER (ORDER BY surah_id
            ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING), 0)::int AS before
    FROM surah_verse_count
),
verse_global AS (
    SELECT
        v.surah_id,
        v.verse_number,
        v.page_number,
        (sc.before + v.verse_number)::int AS global_index
    FROM quran.verses v
    JOIN surah_cumulative sc ON sc.surah_id = v.surah_id
),
session_positions AS (
    SELECT
        kp.user_id,
        (rs.started_at AT TIME ZONE 'Asia/Jakarta')::date AS act_date,
        COALESCE(rs.duration_seconds, 0) AS dur,
        (rs.start_position->>'surah')::int AS start_surah,
        (rs.start_position->>'verse')::int AS start_verse,
        (rs.end_position->>'surah')::int   AS end_surah,
        (rs.end_position->>'verse')::int   AS end_verse,
        rs.started_at
    FROM reading_sessions rs
    JOIN plan_schedules ps ON rs.schedule_id = ps.id
    JOIN khatam_plans kp   ON ps.plan_id = kp.id
    WHERE kp.user_id = (SELECT user_id FROM target_user)
      AND kp.status IN ('active', 'completed')
      AND rs.scope = 'personal'
),
raw_sessions AS (
    SELECT
        sp.user_id,
        sp.act_date,
        sp.dur,
        -- verses & pages hanya bila end_position valid; dihitung dari global
        -- index/page, sama seperti quran.VersesBetween & PageForGlobalIndex.
        CASE
            WHEN v_start.global_index IS NOT NULL AND v_end.global_index IS NOT NULL
                 AND v_end.global_index >= v_start.global_index
            THEN (v_end.global_index - v_start.global_index + 1)
            ELSE 0
        END AS verses,
        CASE
            WHEN v_start.page_number IS NOT NULL AND v_end.page_number IS NOT NULL
            THEN GREATEST(v_end.page_number - v_start.page_number + 1, 1)
            ELSE 0
        END AS pages,
        CASE
            WHEN (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) >= 270
             AND (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) < 390  THEN 'subuh'
            WHEN (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) >= 390
             AND (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) < 690  THEN 'dhuha'
            WHEN (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) >= 690
             AND (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) < 900  THEN 'dzuhur'
            WHEN (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) >= 900
             AND (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) < 1050 THEN 'ashar'
            WHEN (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) >= 1050
             AND (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) < 1170 THEN 'maghrib'
            WHEN (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) >= 1170
             AND (EXTRACT(HOUR FROM sp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM sp.started_at AT TIME ZONE 'Asia/Jakarta')) < 1350 THEN 'isya'
            ELSE 'night'
        END AS prayer_window
    FROM session_positions sp
    LEFT JOIN verse_global v_start
        ON v_start.surah_id = sp.start_surah AND v_start.verse_number = sp.start_verse
    LEFT JOIN verse_global v_end
        ON v_end.surah_id = sp.end_surah AND v_end.verse_number = sp.end_verse
),
daily_agg AS (
    SELECT
        user_id,
        act_date,
        SUM(dur)::int    AS total_duration,
        SUM(pages)::int  AS total_pages,
        SUM(verses)::int AS total_verses,
        COUNT(*)::int    AS cnt,
        jsonb_build_object(
            'subuh',   COALESCE(SUM(dur) FILTER (WHERE prayer_window = 'subuh'), 0),
            'dhuha',   COALESCE(SUM(dur) FILTER (WHERE prayer_window = 'dhuha'), 0),
            'dzuhur',  COALESCE(SUM(dur) FILTER (WHERE prayer_window = 'dzuhur'), 0),
            'ashar',   COALESCE(SUM(dur) FILTER (WHERE prayer_window = 'ashar'), 0),
            'maghrib', COALESCE(SUM(dur) FILTER (WHERE prayer_window = 'maghrib'), 0),
            'isya',    COALESCE(SUM(dur) FILTER (WHERE prayer_window = 'isya'), 0),
            'night',   COALESCE(SUM(dur) FILTER (WHERE prayer_window = 'night'), 0)
        ) AS time_dist
    FROM raw_sessions
    GROUP BY user_id, act_date
),
target_met AS (
    -- is_target_met = ada schedule personal 'completed' di hari itu, sama
    -- seperti RecordTargetMet dipanggil saat CompleteSchedule.
    SELECT
        kp.user_id,
        ps.scheduled_date AS act_date
    FROM plan_schedules ps
    JOIN khatam_plans kp ON ps.plan_id = kp.id
    WHERE kp.user_id = (SELECT user_id FROM target_user)
      AND ps.status = 'completed'
    GROUP BY kp.user_id, ps.scheduled_date
)
INSERT INTO user_daily_reading_stats (
    user_id, activity_date, scope,
    total_duration_seconds, total_pages_read, total_verses_read,
    session_count, is_target_met, time_distribution,
    created_at, updated_at
)
SELECT
    da.user_id,
    da.act_date,
    'personal',
    da.total_duration,
    da.total_pages,
    da.total_verses,
    da.cnt,
    (tm.act_date IS NOT NULL),
    da.time_dist,
    NOW(),
    NOW()
FROM daily_agg da
LEFT JOIN target_met tm ON tm.user_id = da.user_id AND tm.act_date = da.act_date
ON CONFLICT (user_id, activity_date, scope) DO UPDATE SET
    total_duration_seconds = EXCLUDED.total_duration_seconds,
    total_pages_read       = EXCLUDED.total_pages_read,
    total_verses_read      = EXCLUDED.total_verses_read,
    session_count          = EXCLUDED.session_count,
    is_target_met          = EXCLUDED.is_target_met,
    time_distribution      = EXCLUDED.time_distribution,
    updated_at             = NOW();


-- ==========================================================================
-- 2. Refill user_daily_reading_stats — SCOPE GROUP
--    Sesi grup diatribusikan ke group_relay_slots.assignee_id.
-- ==========================================================================
WITH surah_verse_count AS (
    SELECT surah_id, COUNT(*)::int AS verses FROM quran.verses GROUP BY surah_id
),
surah_cumulative AS (
    SELECT
        surah_id,
        COALESCE(SUM(verses) OVER (ORDER BY surah_id
            ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING), 0)::int AS before
    FROM surah_verse_count
),
verse_global AS (
    SELECT
        v.surah_id,
        v.verse_number,
        v.page_number,
        (sc.before + v.verse_number)::int AS global_index
    FROM quran.verses v
    JOIN surah_cumulative sc ON sc.surah_id = v.surah_id
),
group_positions AS (
    SELECT
        gsl.assignee_id AS user_id,
        (rs.started_at AT TIME ZONE 'Asia/Jakarta')::date AS act_date,
        COALESCE(rs.duration_seconds, 0) AS dur,
        (rs.start_position->>'surah')::int AS start_surah,
        (rs.start_position->>'verse')::int AS start_verse,
        (rs.end_position->>'surah')::int   AS end_surah,
        (rs.end_position->>'verse')::int   AS end_verse,
        rs.started_at
    FROM reading_sessions rs
    JOIN group_relay_slots gsl ON gsl.id = rs.relay_slot_id
    WHERE rs.scope = 'group'
      AND rs.end_position IS NOT NULL
      AND gsl.assignee_id = (SELECT user_id FROM target_user)
),
raw_sessions AS (
    SELECT
        gp.user_id,
        gp.act_date,
        gp.dur,
        CASE
            WHEN v_start.global_index IS NOT NULL AND v_end.global_index IS NOT NULL
                 AND v_end.global_index >= v_start.global_index
            THEN (v_end.global_index - v_start.global_index + 1)
            ELSE 0
        END AS verses,
        CASE
            WHEN v_start.page_number IS NOT NULL AND v_end.page_number IS NOT NULL
            THEN GREATEST(v_end.page_number - v_start.page_number + 1, 1)
            ELSE 0
        END AS pages,
        CASE
            WHEN (EXTRACT(HOUR FROM gp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM gp.started_at AT TIME ZONE 'Asia/Jakarta')) >= 270
             AND (EXTRACT(HOUR FROM gp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM gp.started_at AT TIME ZONE 'Asia/Jakarta')) < 390  THEN 'subuh'
            WHEN (EXTRACT(HOUR FROM gp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM gp.started_at AT TIME ZONE 'Asia/Jakarta')) >= 390
             AND (EXTRACT(HOUR FROM gp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM gp.started_at AT TIME ZONE 'Asia/Jakarta')) < 690  THEN 'dhuha'
            WHEN (EXTRACT(HOUR FROM gp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM gp.started_at AT TIME ZONE 'Asia/Jakarta')) >= 690
             AND (EXTRACT(HOUR FROM gp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM gp.started_at AT TIME ZONE 'Asia/Jakarta')) < 900  THEN 'dzuhur'
            WHEN (EXTRACT(HOUR FROM gp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM gp.started_at AT TIME ZONE 'Asia/Jakarta')) >= 900
             AND (EXTRACT(HOUR FROM gp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM gp.started_at AT TIME ZONE 'Asia/Jakarta')) < 1050 THEN 'ashar'
            WHEN (EXTRACT(HOUR FROM gp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM gp.started_at AT TIME ZONE 'Asia/Jakarta')) >= 1050
             AND (EXTRACT(HOUR FROM gp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM gp.started_at AT TIME ZONE 'Asia/Jakarta')) < 1170 THEN 'maghrib'
            WHEN (EXTRACT(HOUR FROM gp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM gp.started_at AT TIME ZONE 'Asia/Jakarta')) >= 1170
             AND (EXTRACT(HOUR FROM gp.started_at AT TIME ZONE 'Asia/Jakarta') * 60
                + EXTRACT(MINUTE FROM gp.started_at AT TIME ZONE 'Asia/Jakarta')) < 1350 THEN 'isya'
            ELSE 'night'
        END AS prayer_window
    FROM group_positions gp
    LEFT JOIN verse_global v_start
        ON v_start.surah_id = gp.start_surah AND v_start.verse_number = gp.start_verse
    LEFT JOIN verse_global v_end
        ON v_end.surah_id = gp.end_surah AND v_end.verse_number = gp.end_verse
),
daily_agg AS (
    SELECT
        user_id,
        act_date,
        SUM(dur)::int    AS total_duration,
        SUM(pages)::int  AS total_pages,
        SUM(verses)::int AS total_verses,
        COUNT(*)::int    AS cnt,
        jsonb_build_object(
            'subuh',   COALESCE(SUM(dur) FILTER (WHERE prayer_window = 'subuh'), 0),
            'dhuha',   COALESCE(SUM(dur) FILTER (WHERE prayer_window = 'dhuha'), 0),
            'dzuhur',  COALESCE(SUM(dur) FILTER (WHERE prayer_window = 'dzuhur'), 0),
            'ashar',   COALESCE(SUM(dur) FILTER (WHERE prayer_window = 'ashar'), 0),
            'maghrib', COALESCE(SUM(dur) FILTER (WHERE prayer_window = 'maghrib'), 0),
            'isya',    COALESCE(SUM(dur) FILTER (WHERE prayer_window = 'isya'), 0),
            'night',   COALESCE(SUM(dur) FILTER (WHERE prayer_window = 'night'), 0)
        ) AS time_dist
    FROM raw_sessions
    GROUP BY user_id, act_date
)
INSERT INTO user_daily_reading_stats (
    user_id, activity_date, scope,
    total_duration_seconds, total_pages_read, total_verses_read,
    session_count, is_target_met, time_distribution,
    created_at, updated_at
)
SELECT
    da.user_id,
    da.act_date,
    'group',
    da.total_duration,
    da.total_pages,
    da.total_verses,
    da.cnt,
    FALSE,
    da.time_dist,
    NOW(),
    NOW()
FROM daily_agg da
ON CONFLICT (user_id, activity_date, scope) DO UPDATE SET
    total_duration_seconds = EXCLUDED.total_duration_seconds,
    total_pages_read       = EXCLUDED.total_pages_read,
    total_verses_read      = EXCLUDED.total_verses_read,
    session_count          = EXCLUDED.session_count,
    is_target_met          = EXCLUDED.is_target_met,
    time_distribution      = EXCLUDED.time_distribution,
    updated_at             = NOW();


-- ==========================================================================
-- 3. Bersihkan baris rollup yatim (hari yang tak lagi punya sesi sumber),
--    agar angka lama tidak tertinggal saat sesi/durasi sudah berubah.
-- ==========================================================================
DELETE FROM user_daily_reading_stats uds
WHERE uds.user_id = (SELECT user_id FROM target_user)
  AND uds.scope = 'personal'
  AND NOT EXISTS (
      SELECT 1
      FROM reading_sessions rs
      JOIN plan_schedules ps ON rs.schedule_id = ps.id
      JOIN khatam_plans kp   ON ps.plan_id = kp.id
      WHERE kp.user_id = uds.user_id
        AND rs.scope = 'personal'
        AND (rs.started_at AT TIME ZONE 'Asia/Jakarta')::date = uds.activity_date
  );

DELETE FROM user_daily_reading_stats uds
WHERE uds.user_id = (SELECT user_id FROM target_user)
  AND uds.scope = 'group'
  AND NOT EXISTS (
      SELECT 1
      FROM reading_sessions rs
      JOIN group_relay_slots gsl ON gsl.id = rs.relay_slot_id
      WHERE rs.scope = 'group'
        AND gsl.assignee_id = uds.user_id
        AND (rs.started_at AT TIME ZONE 'Asia/Jakarta')::date = uds.activity_date
  );


-- ==========================================================================
-- 4. Refill user_reading_streaks
--    HANYA dari segmen personal (bacaan grup bukan disiplin pribadi).
--    Catatan: pause ranges tidak disimulasikan di sini; jalankan ulang setelah
--    plan berhenti dijeda bila butuh presisi streak penuh.
-- ==========================================================================
WITH personal_days AS (
    SELECT DISTINCT activity_date
    FROM user_daily_reading_stats
    WHERE user_id = (SELECT user_id FROM target_user)
      AND scope = 'personal'
),
streak_groups AS (
    SELECT
        activity_date,
        activity_date - (ROW_NUMBER() OVER (ORDER BY activity_date) * INTERVAL '1 day') AS grp
    FROM personal_days
),
streak_calc AS (
    SELECT
        COUNT(*)::int      AS streak_length,
        MAX(activity_date) AS streak_end_date
    FROM streak_groups
    GROUP BY grp
),
user_streaks AS (
    SELECT
        COALESCE(MAX(streak_length), 0)::int AS longest_streak,
        COALESCE(
            MAX(CASE
                WHEN streak_end_date >= (CURRENT_DATE AT TIME ZONE 'Asia/Jakarta')::date - 1
                THEN streak_length
                ELSE 0
            END), 0
        )::int AS current_streak
    FROM streak_calc
),
user_summary AS (
    SELECT
        SUM(total_duration_seconds)::int AS total_reading_seconds,
        SUM(total_pages_read)::int       AS total_pages_read,
        SUM(total_verses_read)::int      AS total_verses_read,
        SUM(session_count)::int          AS total_sessions_count,
        COUNT(*)::int                    AS total_active_days,
        MAX(activity_date)               AS last_active_date
    FROM user_daily_reading_stats
    WHERE user_id = (SELECT user_id FROM target_user)
      AND scope = 'personal'
)
INSERT INTO user_reading_streaks (
    user_id, current_streak, longest_streak,
    total_reading_seconds, total_pages_read, total_verses_read,
    total_sessions_count, total_khatam_completed, total_active_days,
    last_active_date, created_at, updated_at
)
SELECT
    (SELECT user_id FROM target_user),
    COALESCE(ust.current_streak, 0),
    COALESCE(ust.longest_streak, 0),
    COALESCE(us.total_reading_seconds, 0),
    COALESCE(us.total_pages_read, 0),
    COALESCE(us.total_verses_read, 0),
    COALESCE(us.total_sessions_count, 0),
    (SELECT COUNT(*)::int FROM khatam_plans
     WHERE user_id = (SELECT user_id FROM target_user) AND status = 'completed'),
    COALESCE(us.total_active_days, 0),
    us.last_active_date,
    NOW(),
    NOW()
FROM user_summary us
LEFT JOIN user_streaks ust ON TRUE
ON CONFLICT (user_id) DO UPDATE SET
    current_streak         = EXCLUDED.current_streak,
    longest_streak         = EXCLUDED.longest_streak,
    total_reading_seconds  = EXCLUDED.total_reading_seconds,
    total_pages_read       = EXCLUDED.total_pages_read,
    total_verses_read      = EXCLUDED.total_verses_read,
    total_sessions_count   = EXCLUDED.total_sessions_count,
    total_khatam_completed = EXCLUDED.total_khatam_completed,
    total_active_days      = EXCLUDED.total_active_days,
    last_active_date       = EXCLUDED.last_active_date,
    updated_at             = NOW();


-- ==========================================================================
-- 5. VALIDASI: bandingkan rollup PERSONAL vs jumlah mentah reading_sessions.
--    Harus 0 baris. Bila ada baris, refill personal belum sinkron.
-- ==========================================================================
WITH raw AS (
    SELECT
        (rs.started_at AT TIME ZONE 'Asia/Jakarta')::date AS act_date,
        SUM(COALESCE(rs.duration_seconds, 0))::int AS dur,
        COUNT(*)::int AS cnt
    FROM reading_sessions rs
    JOIN plan_schedules ps ON rs.schedule_id = ps.id
    JOIN khatam_plans kp   ON ps.plan_id = kp.id
    WHERE kp.user_id = (SELECT user_id FROM target_user)
      AND rs.scope = 'personal'
    GROUP BY 1
)
SELECT
    r.act_date,
    r.dur AS sessions_duration,
    uds.total_duration_seconds AS rollup_duration,
    r.cnt AS sessions_count,
    uds.session_count AS rollup_count
FROM raw r
JOIN user_daily_reading_stats uds
  ON uds.user_id = (SELECT user_id FROM target_user)
 AND uds.scope = 'personal'
 AND uds.activity_date = r.act_date
WHERE uds.total_duration_seconds <> r.dur
   OR uds.session_count <> r.cnt;

-- Bersihkan tabel sementara (juga otomatis hilang saat koneksi ditutup).
DROP TABLE IF EXISTS target_user;

-- ============================================================
-- Setelah selesai, invalidasi Redis cache user:
--   redis-cli KEYS "analytics:global:<user_id>:*" | xargs redis-cli DEL
-- ============================================================
