-- name: FindUserReadingStreak :one
SELECT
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
FROM user_reading_streaks
WHERE user_id = $1
LIMIT 1;

-- name: UpsertUserReadingStreak :one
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
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, now(), now()
)
ON CONFLICT (user_id) DO UPDATE SET
    current_streak = EXCLUDED.current_streak,
    longest_streak = EXCLUDED.longest_streak,
    total_reading_seconds = EXCLUDED.total_reading_seconds,
    total_pages_read = EXCLUDED.total_pages_read,
    total_verses_read = EXCLUDED.total_verses_read,
    total_sessions_count = EXCLUDED.total_sessions_count,
    -- total_khatam_completed is deliberately not updated here.
    --
    -- This upsert runs on every reading session, and it has no idea how many
    -- khatam the reader has finished. Writing EXCLUDED here reset the counter
    -- to whatever the caller passed, so one reading session after a khatam
    -- erased it from the analytics. The counter only ever moves through
    -- IncrementUserKhatamCompleted, which owns it; this statement must not.
    total_active_days = EXCLUDED.total_active_days,
    last_active_date = EXCLUDED.last_active_date,
    updated_at = now()
RETURNING user_id, current_streak, longest_streak, total_reading_seconds, total_pages_read, total_verses_read, total_sessions_count, total_khatam_completed, total_active_days, last_active_date, created_at, updated_at;

-- name: FindUserDailyReadingStatsByDate :one
SELECT
    id,
    user_id,
    activity_date,
    scope,
    total_duration_seconds,
    total_pages_read,
    total_verses_read,
    session_count,
    is_target_met,
    time_distribution,
    created_at,
    updated_at
FROM user_daily_reading_stats
WHERE user_id = $1 AND activity_date = $2
LIMIT 1;

-- name: FindUserDailyReadingStatsByDateAndScope :one
SELECT
    id,
    user_id,
    activity_date,
    scope,
    total_duration_seconds,
    total_pages_read,
    total_verses_read,
    session_count,
    is_target_met,
    time_distribution,
    created_at,
    updated_at
FROM user_daily_reading_stats
WHERE user_id = $1 AND activity_date = $2 AND scope = $3
LIMIT 1;

-- name: FindUserDailyReadingStatsRange :many
SELECT
    id,
    user_id,
    activity_date,
    scope,
    total_duration_seconds,
    total_pages_read,
    total_verses_read,
    session_count,
    is_target_met,
    time_distribution,
    created_at,
    updated_at
FROM user_daily_reading_stats
WHERE user_id = $1 AND activity_date >= $2 AND activity_date <= $3
ORDER BY activity_date DESC;

-- name: FindUserTimeDistributionAggregate :one
-- Satu baris agregat untuk satu rentang tanggal: total detik, total halaman, dan
-- jumlah detik per window sholat. Dijumlahkan di SQL, sehingga tidak perlu
-- menarik setiap baris harian ke aplikasi hanya untuk di-fold. Rentang memakai
-- index (user_id, activity_date). Scope tidak difilter agar sama persis dengan
-- FindUserDailyReadingStatsRange yang lama (personal + group).
--
-- Per-window SUM memakai jsonb_each_text sehingga menggandakan baris per key;
-- total detik/halaman dihitung di CTE terpisah supaya tidak ikut tergandakan.
WITH totals AS (
    SELECT
        COALESCE(SUM(ds.total_duration_seconds), 0)::bigint AS total_seconds,
        COALESCE(SUM(ds.total_pages_read), 0)::bigint AS total_pages
    FROM user_daily_reading_stats ds
    WHERE ds.user_id = $1
      AND ds.activity_date >= $2
      AND ds.activity_date <= $3
),
windows AS (
    SELECT
        kv.key AS window_key,
        SUM((kv.value)::bigint) AS seconds
    FROM user_daily_reading_stats ds
    CROSS JOIN LATERAL jsonb_each_text(ds.time_distribution) AS kv(key, value)
    WHERE ds.user_id = $1
      AND ds.activity_date >= $2
      AND ds.activity_date <= $3
    GROUP BY kv.key
)
SELECT
    totals.total_seconds,
    totals.total_pages,
    COALESCE(SUM(CASE WHEN windows.window_key = 'subuh'   THEN windows.seconds ELSE 0 END), 0)::bigint AS subuh,
    COALESCE(SUM(CASE WHEN windows.window_key = 'dhuha'   THEN windows.seconds ELSE 0 END), 0)::bigint AS dhuha,
    COALESCE(SUM(CASE WHEN windows.window_key = 'dzuhur'  THEN windows.seconds ELSE 0 END), 0)::bigint AS dzuhur,
    COALESCE(SUM(CASE WHEN windows.window_key = 'ashar'   THEN windows.seconds ELSE 0 END), 0)::bigint AS ashar,
    COALESCE(SUM(CASE WHEN windows.window_key = 'maghrib' THEN windows.seconds ELSE 0 END), 0)::bigint AS maghrib,
    COALESCE(SUM(CASE WHEN windows.window_key = 'isya'    THEN windows.seconds ELSE 0 END), 0)::bigint AS isya,
    COALESCE(SUM(CASE WHEN windows.window_key = 'night'   THEN windows.seconds ELSE 0 END), 0)::bigint AS night
FROM totals
LEFT JOIN windows ON true
GROUP BY totals.total_seconds, totals.total_pages;

-- name: UpsertUserDailyReadingStats :one
INSERT INTO user_daily_reading_stats (
    user_id,
    activity_date,
    scope,
    total_duration_seconds,
    total_pages_read,
    total_verses_read,
    session_count,
    is_target_met,
    time_distribution,
    created_at,
    updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, now(), now()
)
ON CONFLICT (user_id, activity_date, scope) DO UPDATE SET
    total_duration_seconds = user_daily_reading_stats.total_duration_seconds + EXCLUDED.total_duration_seconds,
    total_pages_read = user_daily_reading_stats.total_pages_read + EXCLUDED.total_pages_read,
    total_verses_read = user_daily_reading_stats.total_verses_read + EXCLUDED.total_verses_read,
    session_count = user_daily_reading_stats.session_count + EXCLUDED.session_count,
    is_target_met = CASE WHEN EXCLUDED.is_target_met THEN TRUE ELSE user_daily_reading_stats.is_target_met END,
    time_distribution = $10,
    updated_at = now()
RETURNING id, user_id, activity_date, scope, total_duration_seconds, total_pages_read, total_verses_read, session_count, is_target_met, time_distribution, created_at, updated_at;

-- name: SetDailyTargetMet :exec
INSERT INTO user_daily_reading_stats (
    user_id,
    activity_date,
    scope,
    is_target_met,
    time_distribution,
    created_at,
    updated_at
) VALUES (
    $1, $2, $3, true, '{"subuh":0,"dhuha":0,"dzuhur":0,"ashar":0,"maghrib":0,"isya":0,"night":0}'::jsonb, now(), now()
)
ON CONFLICT (user_id, activity_date, scope) DO UPDATE SET
    is_target_met = true,
    updated_at = now();

-- name: GetUserDailyStatsTotals :one
-- Total baca SEUMUR HIDUP pengguna (personal + Khatam Bareng/group), dibaca
-- langsung dari user_daily_reading_stats (bukan user_reading_streaks) supaya
-- summary.totalReading/pages/verses/sessions konsisten dengan monthly/yearly/
-- comparison yang sudah menjumlahkan kedua scope. Streak & active days tetap
-- dari user_reading_streaks (BR-GROUP-12).
SELECT
    COALESCE(SUM(total_duration_seconds), 0)::bigint AS total_duration_seconds,
    COALESCE(SUM(total_pages_read), 0)::bigint AS total_pages_read,
    COALESCE(SUM(total_verses_read), 0)::bigint AS total_verses_read,
    COALESCE(SUM(session_count), 0)::bigint AS total_sessions_count
FROM user_daily_reading_stats
WHERE user_id = $1;

-- name: GetUserDailyStatsTotalsRange :one
-- Total baca satu rentang tanggal (personal + Khatam Bareng/group), dibaca dari
-- user_daily_reading_stats. Dipakai summary saat period=week supaya total ayat
-- dan sesi mencerminkan minggu yang dipilih, bukan angka seumur hidup. Rentang
-- memakai index (user_id, activity_date) dan scope tidak difilter agar sama
-- persis dengan GetUserDailyStatsTotals.
SELECT
    COALESCE(SUM(total_duration_seconds), 0)::bigint AS total_duration_seconds,
    COALESCE(SUM(total_pages_read), 0)::bigint AS total_pages_read,
    COALESCE(SUM(total_verses_read), 0)::bigint AS total_verses_read,
    COALESCE(SUM(session_count), 0)::bigint AS total_sessions_count
FROM user_daily_reading_stats
WHERE user_id = $1 AND activity_date >= $2 AND activity_date <= $3;

-- name: GetDailyStatsComparisonAggregates :one
-- Total komparasi menjumlahkan bacaan personal + Khatam Bareng (group),
-- konsisten dengan monthlyOverview.totalDuration dan yearly.totals.totalDuration.
-- Sebelumnya hanya scope='personal', sehingga "total baca" di komparasi lebih
-- kecil dari total bulanan/tahunan untuk periode yang sama.
SELECT
    COALESCE(SUM(total_duration_seconds), 0)::bigint AS duration_seconds,
    COALESCE(SUM(total_pages_read), 0)::bigint AS pages_read,
    COALESCE(SUM(session_count), 0)::bigint AS session_count
FROM user_daily_reading_stats
WHERE user_id = $1 AND activity_date >= $2 AND activity_date <= $3;

-- name: FindRecentReadingSessionsByUserID :many
-- Menggabungkan sesi PRIBADI (lewat plan_schedules) dan sesi GRUP (lewat
-- group_relay_slots.assignee_id). Sesi grup TIDAK punya schedule_id, jadi
-- plan/schedule/title/day_number NULL dan diisi placeholder di lapisan repo.
SELECT
    rs.scope,
    rs.id AS session_id,
    kp.id AS plan_id,
    ps.id AS schedule_id,
    COALESCE(kp.name, 'Target Khatam (Hari ke-' || ps.day_number || ')') AS title,
    ps.day_number,
    rs.started_at,
    rs.ended_at,
    rs.duration_seconds,
    rs.start_position,
    rs.end_position,
    COALESCE(ps.status = 'completed', false)::bool AS is_completed
FROM reading_sessions rs
JOIN plan_schedules ps ON rs.schedule_id = ps.id
JOIN khatam_plans kp ON ps.plan_id = kp.id
WHERE rs.scope = 'personal'
  AND kp.user_id = $1

UNION ALL

SELECT
    rs.scope,
    rs.id AS session_id,
    NULL::uuid AS plan_id,
    NULL::uuid AS schedule_id,
    NULL::text AS title,
    0 AS day_number,
    rs.started_at,
    rs.ended_at,
    rs.duration_seconds,
    rs.start_position,
    rs.end_position,
    COALESCE(gsl.status = 'done', false)::bool AS is_completed
FROM reading_sessions rs
JOIN group_relay_slots gsl ON gsl.id = rs.relay_slot_id
WHERE rs.scope = 'group'
  AND gsl.assignee_id = $1

ORDER BY started_at DESC, session_id DESC
LIMIT $2;

-- name: FindCompletedKhatamPlansByUserID :many
SELECT
    id,
    name,
    total_days,
    total_reading_seconds,
    completed_at
FROM khatam_plans
WHERE user_id = $1 AND status = 'completed'
ORDER BY completed_at DESC NULLS LAST, updated_at DESC;

-- name: CompleteKhatamPlanWithStats :exec
UPDATE khatam_plans
SET status = 'completed',
    completed_at = $2,
    total_reading_seconds = $3,
    total_days = $4,
    updated_at = now()
WHERE id = $1;

-- name: IncrementUserKhatamCompleted :exec
INSERT INTO user_reading_streaks (
    user_id,
    total_khatam_completed,
    created_at,
    updated_at
) VALUES (
    $1, 1, now(), now()
)
ON CONFLICT (user_id) DO UPDATE SET
    total_khatam_completed = user_reading_streaks.total_khatam_completed + 1,
    updated_at = now();

-- name: ListNotificationMilestoneCandidates :many
-- A three-day window around the caller's date, not an equality, because the
-- stored date is the reader's local one while the caller reasons in UTC. The
-- window covers every timezone offset; the caller confirms using each row's own
-- last_active_date.
SELECT s.user_id,
       s.current_streak,
       s.longest_streak,
       s.total_pages_read,
       s.total_khatam_completed,
       s.last_active_date,
       COALESCE(d.total_pages_read, 0) AS pages_today
FROM user_reading_streaks s
LEFT JOIN user_daily_reading_stats d
    ON d.user_id = s.user_id AND d.activity_date = s.last_active_date
   AND d.scope = 'personal'
WHERE s.last_active_date >= $1::date - 1
  AND s.last_active_date <= $1::date + 1;
