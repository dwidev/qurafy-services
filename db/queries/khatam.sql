-- name: CreateKhatamPlan :one
INSERT INTO khatam_plans (id, user_id, name, start_position, start_source, start_date, target_date, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now(), now())
RETURNING id, user_id, name, start_position, start_source, start_date, target_date, status, completed_at, total_reading_seconds, total_days, last_regenerated_at, paused_until, smart_recovery_count, last_smart_recovery_at, created_at, updated_at;

-- name: FindActiveKhatamPlanByUserID :one
SELECT id, user_id, name, start_position, start_source, start_date, target_date, status, completed_at, total_reading_seconds, total_days, last_regenerated_at, paused_until, smart_recovery_count, last_smart_recovery_at, created_at, updated_at
FROM khatam_plans
WHERE user_id = $1 AND status = 'active'
LIMIT 1;

-- name: FindActiveKhatamPlansByUserIDs :many
SELECT id, user_id, name, start_position, start_source, start_date, target_date, status, completed_at, total_reading_seconds, total_days, last_regenerated_at, paused_until, smart_recovery_count, last_smart_recovery_at, created_at, updated_at
FROM khatam_plans
WHERE user_id = ANY($1::uuid[]) AND status = 'active';

-- name: FindKhatamPlanByID :one
SELECT id, user_id, name, start_position, start_source, start_date, target_date, status, completed_at, total_reading_seconds, total_days, last_regenerated_at, paused_until, smart_recovery_count, last_smart_recovery_at, created_at, updated_at
FROM khatam_plans
WHERE id = $1
LIMIT 1;

-- name: FindKhatamPlanByIDForUser :one
-- Owner-scoped lookup for every entry point that receives an id straight from
-- the client. The row is returned only when the caller owns it, so a plan id
-- that belongs to another reader reads as not found (SEC-AC-1).
SELECT id, user_id, name, start_position, start_source, start_date, target_date, status, completed_at, total_reading_seconds, total_days, last_regenerated_at, paused_until, smart_recovery_count, last_smart_recovery_at, created_at, updated_at
FROM khatam_plans
WHERE id = $1 AND user_id = $2
LIMIT 1;

-- name: FindKhatamSchedulesByPlanID :many
SELECT id, plan_id, day_number, scheduled_date, start_position, end_position, status, created_at, updated_at
FROM plan_schedules
WHERE plan_id = $1
ORDER BY day_number;

-- name: FindKhatamSchedulesByPlanIDPaginated :many
SELECT id, plan_id, day_number, scheduled_date, start_position, end_position, status, created_at, updated_at
FROM plan_schedules
WHERE plan_id = $1
  AND (
    sqlc.arg(status)::text = 'all'
    OR (sqlc.arg(status)::text = 'completed' AND status = 'completed')
    OR (sqlc.arg(status)::text = 'upcoming' AND (status IS NULL OR status != 'completed'))
  )
  AND (
    sqlc.narg(from_date)::date IS NULL
    OR scheduled_date >= sqlc.narg(from_date)::date
  )
ORDER BY day_number
LIMIT $2 OFFSET $3;

-- name: CountKhatamSchedulesByPlanID :one
SELECT count(*)
FROM plan_schedules
WHERE plan_id = $1
  AND (
    sqlc.arg(status)::text = 'all'
    OR (sqlc.arg(status)::text = 'completed' AND status = 'completed')
    OR (sqlc.arg(status)::text = 'upcoming' AND (status IS NULL OR status != 'completed'))
  )
  AND (
    sqlc.narg(from_date)::date IS NULL
    OR scheduled_date >= sqlc.narg(from_date)::date
  );

-- name: GetKhatamPlanSchedulesSummary :one
SELECT
    count(*)::int AS total,
    count(*) FILTER (WHERE status IS NULL OR status != 'completed')::int AS upcoming,
    count(*) FILTER (WHERE status = 'completed')::int AS completed
FROM plan_schedules
WHERE plan_id = $1;

-- name: GetKhatamPlanProgressStats :one
SELECT
    count(*)::int AS total_days,
    count(*) FILTER (WHERE status = 'completed')::int AS completed_days
FROM plan_schedules
WHERE plan_id = $1;

-- name: FindKhatamConsistencyByPlanID :many
SELECT day_number, scheduled_date, status
FROM plan_schedules
WHERE plan_id = $1
ORDER BY day_number;

-- name: FindKhatamScheduleByID :one
SELECT id, plan_id, day_number, scheduled_date, start_position, end_position, status, created_at, updated_at
FROM plan_schedules
WHERE id = $1
LIMIT 1;

-- name: FindKhatamScheduleByIDForUser :one
-- Owner-scoped schedule lookup. Ownership lives on the plan, so the schedule is
-- joined to it and returned only for the reader who owns the plan (SEC-AC-1).
SELECT ps.id, ps.plan_id, ps.day_number, ps.scheduled_date, ps.start_position, ps.end_position, ps.status, ps.created_at, ps.updated_at
FROM plan_schedules ps
JOIN khatam_plans kp ON kp.id = ps.plan_id
WHERE ps.id = $1 AND kp.user_id = $2
LIMIT 1;

-- name: CreateKhatamSchedule :one
INSERT INTO plan_schedules (id, plan_id, day_number, scheduled_date, start_position, end_position, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, now(), now())
RETURNING id, plan_id, day_number, scheduled_date, start_position, end_position, status, created_at, updated_at;

-- name: CreateKhatamSession :one
INSERT INTO reading_sessions (id, schedule_id, scope, group_id, relay_slot_id, start_position, end_position, started_at, ended_at, duration_seconds, request_id, reading_source, created_at)
VALUES ($1, $2, 'personal', NULL, NULL, $3, $4, $5, $6, $7, $8, $9, now())
RETURNING *;

-- name: FindTodayScheduleByPlanID :one
SELECT id, plan_id, day_number, scheduled_date, start_position, end_position, status, created_at, updated_at
FROM plan_schedules
WHERE plan_id = $1 AND scheduled_date = $2
LIMIT 1;

-- name: FindNextUpcomingScheduleByPlanID :one
SELECT id, plan_id, day_number, scheduled_date, start_position, end_position, status, created_at, updated_at
FROM plan_schedules
WHERE plan_id = $1 AND scheduled_date > $2 AND (status IS NULL OR status != 'completed')
ORDER BY day_number ASC
LIMIT 1;

-- name: FindLastCompletedScheduleByPlanID :one
SELECT id, plan_id, day_number, scheduled_date, start_position, end_position, status, created_at, updated_at
FROM plan_schedules
WHERE plan_id = $1 AND status = 'completed'
ORDER BY day_number DESC
LIMIT 1;

-- name: FindKhatamSessionsByScheduleID :many
SELECT *
FROM reading_sessions
WHERE schedule_id = $1
ORDER BY started_at ASC, created_at ASC;

-- name: FindKhatamSessionsByScheduleIDs :many
SELECT *
FROM reading_sessions
WHERE schedule_id = ANY($1::uuid[])
ORDER BY started_at ASC, created_at ASC;

-- name: FindKhatamSessionsByPlanID :many
SELECT rs.*
FROM reading_sessions rs
JOIN plan_schedules ps ON rs.schedule_id = ps.id
WHERE ps.plan_id = $1
ORDER BY rs.started_at ASC, rs.created_at ASC;

-- name: FindKhatamSessionByID :one
SELECT *
FROM reading_sessions
WHERE id = $1
LIMIT 1;

-- name: UpdateKhatamPlanStatus :exec
UPDATE khatam_plans SET status = $2, updated_at = now() WHERE id = $1;

-- name: UpdateKhatamPlanTargetDate :exec
UPDATE khatam_plans SET target_date = $2, last_regenerated_at = now(), updated_at = now() WHERE id = $1;

-- name: UpdateKhatamScheduleStatus :exec
UPDATE plan_schedules SET status = $2, updated_at = now() WHERE id = $1;

-- name: DeleteFutureKhatamSchedules :exec
DELETE FROM plan_schedules ps
WHERE ps.plan_id = $1
  AND ps.scheduled_date >= $2
  AND ps.status IS DISTINCT FROM 'completed'
  AND NOT EXISTS (SELECT 1 FROM reading_sessions rs WHERE rs.schedule_id = ps.id)
  AND NOT EXISTS (SELECT 1 FROM schedule_reflections sr WHERE sr.schedule_id = ps.id);

-- name: DeleteUntouchedSchedulesInPauseRanges :exec
DELETE FROM plan_schedules ps
WHERE ps.plan_id = $1
  AND ps.status IS NULL
  AND EXISTS (
      SELECT 1 FROM plan_pauses pp
      WHERE pp.plan_id = ps.plan_id
        AND ps.scheduled_date BETWEEN pp.start_date AND pp.end_date
  )
  AND NOT EXISTS (SELECT 1 FROM reading_sessions rs WHERE rs.schedule_id = ps.id)
  AND NOT EXISTS (SELECT 1 FROM schedule_reflections sr WHERE sr.schedule_id = ps.id);

-- name: FindMaxScheduleDayNumber :one
SELECT COALESCE(max(ps.day_number), 0)::int AS max_day_number
FROM plan_schedules ps
WHERE ps.plan_id = $1;

-- name: FindLastKeptScheduleDate :one
SELECT max(ps.scheduled_date)::date AS last_kept_date
FROM plan_schedules ps
WHERE ps.plan_id = $1
  AND (
      ps.status = 'completed'
      OR EXISTS (SELECT 1 FROM reading_sessions rs WHERE rs.schedule_id = ps.id)
      OR EXISTS (SELECT 1 FROM schedule_reflections sr WHERE sr.schedule_id = ps.id)
  );

-- name: MarkPastSchedulesAsMissed :exec
UPDATE plan_schedules ps
SET status = 'missed', updated_at = now()
WHERE ps.plan_id = $1
  AND ps.scheduled_date < $2
  AND ps.status IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM plan_pauses pp
      WHERE pp.plan_id = ps.plan_id
        AND ps.scheduled_date BETWEEN pp.start_date AND pp.end_date
  )
  AND NOT EXISTS (
      SELECT 1 FROM plan_excluded_days pe
      WHERE pe.plan_id = ps.plan_id
        AND ps.scheduled_date BETWEEN pe.start_date AND pe.end_date
  );

-- name: CountMissedSchedulesSinceDate :one
SELECT count(*)::int
FROM plan_schedules
WHERE plan_id = $1 AND status = 'missed' AND scheduled_date >= $2;

-- name: CountTotalMissedSchedules :one
SELECT count(*)::int
FROM plan_schedules
WHERE plan_id = $1 AND status = 'missed';

-- name: CreateScheduleReflection :one
INSERT INTO schedule_reflections (
    id, schedule_id, plan_id, user_id, feeling_emoji, feeling_label, encrypted_content, encryption_iv, created_at, updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, now(), now()
)
ON CONFLICT (schedule_id) DO UPDATE SET
    feeling_emoji = EXCLUDED.feeling_emoji,
    feeling_label = EXCLUDED.feeling_label,
    encrypted_content = EXCLUDED.encrypted_content,
    encryption_iv = EXCLUDED.encryption_iv,
    updated_at = now()
RETURNING id, schedule_id, plan_id, user_id, feeling_emoji, feeling_label, encrypted_content, encryption_iv, created_at, updated_at;

-- name: FindReflectionByScheduleID :one
SELECT id, schedule_id, plan_id, user_id, feeling_emoji, feeling_label, encrypted_content, encryption_iv, created_at, updated_at
FROM schedule_reflections
WHERE schedule_id = $1
LIMIT 1;

-- name: FindReflectionsByScheduleIDs :many
SELECT id, schedule_id, plan_id, user_id, feeling_emoji, feeling_label, encrypted_content, encryption_iv, created_at, updated_at
FROM schedule_reflections
WHERE schedule_id = ANY($1::uuid[]);

-- name: LockKhatamPlanForUpdate :one
SELECT id
FROM khatam_plans
WHERE id = $1
FOR UPDATE;

-- name: SetPlanPausedUntil :exec
UPDATE khatam_plans
SET paused_until = sqlc.narg('paused_until')::date, updated_at = now()
WHERE id = $1;

-- name: CreatePlanPause :one
INSERT INTO plan_pauses (id, plan_id, sequence, start_date, end_date, shift_days, reason_code, reason_note, created_at, updated_at)
VALUES (
    $1,
    $2,
    COALESCE((SELECT max(sequence) FROM plan_pauses WHERE plan_id = $2), 0) + 1,
    $3,
    $4,
    $5,
    sqlc.narg('reason_code'),
    sqlc.narg('reason_note'),
    now(),
    now()
)
RETURNING id, plan_id, sequence, start_date, end_date, shift_days, reason_code, reason_note, created_at, updated_at;

-- name: FindLatestPlanPauseByPlanID :one
SELECT id, plan_id, sequence, start_date, end_date, shift_days, reason_code, reason_note, created_at, updated_at
FROM plan_pauses
WHERE plan_id = $1
ORDER BY sequence DESC
LIMIT 1;

-- name: FindPlanPausesByPlanID :many
SELECT id, plan_id, sequence, start_date, end_date, shift_days, reason_code, reason_note, created_at, updated_at
FROM plan_pauses
WHERE plan_id = $1
ORDER BY sequence ASC;

-- name: CountPlanPausesByPlanID :one
SELECT count(*)::int AS pause_count
FROM plan_pauses
WHERE plan_id = $1;

-- name: SumPlanPauseShiftDaysByPlanID :one
SELECT COALESCE(sum(shift_days), 0)::int AS total_shift_days
FROM plan_pauses
WHERE plan_id = $1;

-- name: UpdatePlanPause :exec
UPDATE plan_pauses
SET end_date = $2, shift_days = $3, updated_at = now()
WHERE id = $1;

-- name: DeletePlanPause :exec
DELETE FROM plan_pauses
WHERE id = $1;

-- name: DeleteRunningPausesByPlanID :exec
-- Removes every pause of a plan that has not been closed yet (shift_days = 0).
-- A finished pause always carries shift_days > 0: resume truncation and plan
-- cancellation both record the days actually paused, so zero-shift rows are
-- exactly the ones a same-day resume must discard — including every segment
-- created by extending a running pause.
DELETE FROM plan_pauses
WHERE plan_id = $1
  AND shift_days = 0;

-- name: FindPauseRangesByPlanID :many
SELECT start_date, end_date
FROM plan_pauses
WHERE plan_id = $1
ORDER BY start_date ASC;

-- name: FindPauseRangesByUserID :many
SELECT pp.start_date, pp.end_date
FROM plan_pauses pp
JOIN khatam_plans kp ON kp.id = pp.plan_id
WHERE kp.user_id = $1
ORDER BY pp.start_date ASC;

-- name: FindActivePlanPauseRangesByUserID :many
-- Freeze scope for the streak is the running plan only (BR-PAUSE-7). A paused
-- range outlives its plan, so a cancelled or completed plan's ranges must not
-- keep freezing the streak of the next journey.
SELECT pp.start_date, pp.end_date
FROM plan_pauses pp
JOIN khatam_plans kp ON kp.id = pp.plan_id
WHERE kp.user_id = $1 AND kp.status = 'active'
ORDER BY pp.start_date ASC;

-- name: HasAnyKhatamPlan :one
SELECT EXISTS(SELECT 1 FROM khatam_plans WHERE user_id = $1);

-- name: LastPastScheduleIsUnread :one
-- Reports whether the reader is currently behind: the most recent schedule day
-- before the given date is still unread. Historical missed days are ignored, so
-- a reader who fell behind and then resumed is no longer behind — the reminder
-- means "you are behind now", not "you were once behind". A plan with no past
-- schedule day is not behind.
SELECT COALESCE(
    (
        SELECT (ps.status IS NULL OR ps.status = 'missed')
        FROM plan_schedules ps
        WHERE ps.plan_id = $1
          AND ps.scheduled_date < $2
        ORDER BY ps.scheduled_date DESC
        LIMIT 1
    ),
    false
)::boolean AS behind;

-- name: ListKhatamArchivesByUserID :many
SELECT
    kp.id,
    kp.name,
    kp.start_position,
    kp.start_source,
    kp.start_date,
    kp.completed_at,
    kp.total_days,
    kp.total_reading_seconds,
    kp.adjustment_count,
    COALESCE(s.name_simple, '') AS starting_surah_name,
    (
        SELECT count(DISTINCT page_number)::int
        FROM plan_schedules archive_schedule
        JOIN reading_sessions archive_session ON archive_session.schedule_id = archive_schedule.id
        CROSS JOIN LATERAL generate_series(
            LEAST(
                (archive_session.start_position->>'page')::int,
                COALESCE((archive_session.end_position->>'page')::int, (archive_session.start_position->>'page')::int)
            ),
            GREATEST(
                (archive_session.start_position->>'page')::int,
                COALESCE((archive_session.end_position->>'page')::int, (archive_session.start_position->>'page')::int)
            )
        ) AS page_series(page_number)
        WHERE archive_schedule.plan_id = kp.id
          AND page_number BETWEEN 1 AND 604
    ) AS pages_read
FROM khatam_plans kp
LEFT JOIN quran.surahs s ON s.id = (kp.start_position->>'surah')::smallint
WHERE kp.user_id = $1
  AND kp.status = 'completed'
  AND kp.completed_at IS NOT NULL
ORDER BY kp.completed_at DESC, kp.id DESC
LIMIT $2 OFFSET $3;

-- name: CountKhatamArchivesByUserID :one
SELECT count(*)::int
FROM khatam_plans
WHERE user_id = $1
  AND status = 'completed'
  AND completed_at IS NOT NULL;

-- name: GetKhatamArchiveByUserID :one
SELECT
    kp.id,
    kp.name,
    kp.start_position,
    kp.start_source,
    kp.start_date,
    kp.completed_at,
    kp.total_days,
    kp.total_reading_seconds,
    kp.adjustment_count,
    COALESCE(s.name_simple, '') AS starting_surah_name,
    (
        SELECT count(DISTINCT page_number)::int
        FROM plan_schedules archive_schedule
        JOIN reading_sessions archive_session ON archive_session.schedule_id = archive_schedule.id
        CROSS JOIN LATERAL generate_series(
            LEAST(
                (archive_session.start_position->>'page')::int,
                COALESCE((archive_session.end_position->>'page')::int, (archive_session.start_position->>'page')::int)
            ),
            GREATEST(
                (archive_session.start_position->>'page')::int,
                COALESCE((archive_session.end_position->>'page')::int, (archive_session.start_position->>'page')::int)
            )
        ) AS page_series(page_number)
        WHERE archive_schedule.plan_id = kp.id
          AND page_number BETWEEN 1 AND 604
    ) AS pages_read
FROM khatam_plans kp
LEFT JOIN quran.surahs s ON s.id = (kp.start_position->>'surah')::smallint
WHERE kp.id = $1
  AND kp.user_id = $2
  AND kp.status = 'completed'
  AND kp.completed_at IS NOT NULL;

-- name: GetKhatamArchiveDetailRowsByUserID :many
-- pages_read is a per-plan scalar, so it is computed once in the archive CTE and
-- carried on every row, instead of re-running the correlated page-series
-- subquery once per (schedule × session) row the way the old shape did.
WITH archive AS (
    SELECT
        kp.id,
        kp.name,
        kp.start_position,
        kp.start_source,
        kp.start_date,
        kp.completed_at,
        kp.total_days,
        kp.total_reading_seconds,
        kp.adjustment_count,
        COALESCE(s.name_simple, '') AS starting_surah_name,
        (
            SELECT count(DISTINCT page_number)::int
            FROM plan_schedules archive_schedule
            JOIN reading_sessions archive_session ON archive_session.schedule_id = archive_schedule.id
            CROSS JOIN LATERAL generate_series(
                LEAST(
                    (archive_session.start_position->>'page')::int,
                    COALESCE((archive_session.end_position->>'page')::int, (archive_session.start_position->>'page')::int)
                ),
                GREATEST(
                    (archive_session.start_position->>'page')::int,
                    COALESCE((archive_session.end_position->>'page')::int, (archive_session.start_position->>'page')::int)
                )
            ) AS page_series(page_number)
            WHERE archive_schedule.plan_id = kp.id
              AND page_number BETWEEN 1 AND 604
        ) AS pages_read
    FROM khatam_plans kp
    LEFT JOIN quran.surahs s ON s.id = (kp.start_position->>'surah')::smallint
    WHERE kp.id = $1
      AND kp.user_id = $2
      AND kp.status = 'completed'
      AND kp.completed_at IS NOT NULL
)
SELECT
    a.id AS archive_id,
    a.name AS archive_name,
    a.start_position AS archive_start_position,
    a.start_source AS archive_start_source,
    a.start_date AS archive_start_date,
    a.completed_at AS archive_completed_at,
    a.total_days AS archive_total_days,
    a.total_reading_seconds AS archive_total_reading_seconds,
    a.adjustment_count AS archive_adjustment_count,
    a.starting_surah_name AS archive_starting_surah_name,
    a.pages_read AS archive_pages_read,
    ps.id AS schedule_id,
    ps.day_number,
    ps.scheduled_date,
    ps.start_position AS schedule_start_position,
    ps.end_position AS schedule_end_position,
    ps.status AS schedule_status,
    rs.id AS session_id,
    rs.start_position AS session_start_position,
    rs.end_position AS session_end_position,
    rs.started_at AS session_started_at,
    rs.ended_at AS session_ended_at,
    rs.duration_seconds AS session_duration_seconds
FROM archive a
LEFT JOIN plan_schedules ps ON ps.plan_id = a.id
LEFT JOIN reading_sessions rs ON rs.schedule_id = ps.id
ORDER BY ps.scheduled_date ASC NULLS LAST, ps.day_number ASC NULLS LAST, rs.started_at ASC NULLS LAST, rs.created_at ASC NULLS LAST;

-- name: ExportKhatamArchiveHistoryByUserID :many
SELECT
    kp.id AS archive_id,
    kp.name AS archive_name,
    kp.start_position AS archive_start_position,
    kp.start_source AS archive_start_source,
    kp.start_date AS archive_start_date,
    kp.completed_at AS archive_completed_at,
    kp.total_days AS archive_total_days,
    kp.total_reading_seconds AS archive_total_reading_seconds,
    kp.adjustment_count AS archive_adjustment_count,
    COALESCE(s.name_simple, '') AS archive_starting_surah_name,
    (
        SELECT count(DISTINCT page_number)::int
        FROM plan_schedules archive_schedule
        JOIN reading_sessions archive_session ON archive_session.schedule_id = archive_schedule.id
        CROSS JOIN LATERAL generate_series(
            LEAST(
                (archive_session.start_position->>'page')::int,
                COALESCE((archive_session.end_position->>'page')::int, (archive_session.start_position->>'page')::int)
            ),
            GREATEST(
                (archive_session.start_position->>'page')::int,
                COALESCE((archive_session.end_position->>'page')::int, (archive_session.start_position->>'page')::int)
            )
        ) AS page_series(page_number)
        WHERE archive_schedule.plan_id = kp.id
          AND page_number BETWEEN 1 AND 604
    ) AS archive_pages_read,
    ps.id AS schedule_id,
    ps.day_number,
    ps.scheduled_date,
    ps.start_position AS schedule_start_position,
    ps.end_position AS schedule_end_position,
    ps.status AS schedule_status,
    rs.id AS session_id,
    rs.start_position AS session_start_position,
    rs.end_position AS session_end_position,
    rs.started_at AS session_started_at,
    rs.ended_at AS session_ended_at,
    rs.duration_seconds AS session_duration_seconds
FROM khatam_plans kp
LEFT JOIN quran.surahs s ON s.id = (kp.start_position->>'surah')::smallint
LEFT JOIN plan_schedules ps ON ps.plan_id = kp.id
LEFT JOIN reading_sessions rs ON rs.schedule_id = ps.id
WHERE kp.user_id = $1
  AND kp.status = 'completed'
  AND kp.completed_at IS NOT NULL
ORDER BY kp.completed_at DESC, kp.id DESC, ps.scheduled_date ASC NULLS LAST, ps.day_number ASC NULLS LAST, rs.started_at ASC NULLS LAST, rs.created_at ASC NULLS LAST;

-- name: IncrementKhatamPlanAdjustmentCount :exec
UPDATE khatam_plans
SET adjustment_count = CASE
        WHEN adjustment_count IS NULL THEN NULL
        ELSE adjustment_count + 1
    END,
    updated_at = now()
WHERE id = $1;

-- name: RecordKhatamPlanSmartRecovery :exec
UPDATE khatam_plans
SET smart_recovery_count = smart_recovery_count + 1,
    last_smart_recovery_at = now(),
    updated_at = now()
WHERE id = $1;

-- name: FindKhatamSchedulesForRecap :many
SELECT
    ps.id AS schedule_id,
    ps.plan_id,
    kp.name AS plan_name,
    kp.total_days AS plan_total_days,
    kp.start_date AS plan_start_date,
    ps.day_number,
    ps.scheduled_date,
    ps.start_position,
    sr.encrypted_content,
    sr.encryption_iv,
    sr.feeling_emoji,
    sr.feeling_label
FROM plan_schedules ps
JOIN khatam_plans kp ON kp.id = ps.plan_id
LEFT JOIN schedule_reflections sr ON sr.schedule_id = ps.id
WHERE kp.user_id = $1
  AND ps.scheduled_date BETWEEN $2 AND $3
ORDER BY ps.scheduled_date ASC, ps.day_number ASC;

-- name: FindKhatamSessionsForRecap :many
-- Sesi baca pekan itu untuk recap, DIPISAH PER SCOPE.
--
-- Sesi personal dan grup hidup di baris yang berbeda dan tidak bisa disatukan
-- lewat satu JOIN: constraint chk_reading_sessions_scope_target memaksa sesi
-- personal punya schedule_id (dan relay_slot_id NULL), sedangkan sesi grup
-- punya relay_slot_id (dan schedule_id NULL). Karena itu dipakai UNION ALL —
-- hasilnya tetap SATU query, bukan dua round-trip, dan cabang grup hanya
-- dijalankan untuk rentang tanggal yang diminta.
--
-- Tanggal sesi grup diambil dari group_relay_slots.scheduled_date (porsi yang
-- dijadwalkan), bukan dari started_at, supaya sesi yang dikerjakan lewat tengah
-- malam tetap menempel ke hari porsi itu.
--
-- Hanya porsi MILIK USER ($1) yang diambil: `assignee_id` adalah pemegang
-- porsi. Aktivitas anggota lain tidak ikut terkirim.
--
-- scope dikembalikan sebagai teks agar adapter bisa menandai tiap sesi.
--
-- Kolom schedule_* membawa identitas jadwal yang menaungi sesi, supaya recap
-- bisa mengelompokkan sesi per JADWAL (bukan per sesi mentah):
--   * personal: schedule_day_number dari plan_schedules; nama plan & surah
--     tetap diambil lewat query schedule terpisah (FindKhatamSchedulesForRecap).
--   * grup: relay_slot_id, day_number, grup, dan rentang surah/ayat dari
--     group_relay_slots — porsi grup memang tidak punya plan_schedules.
SELECT
    rs.id AS session_id,
    rs.scope,
    ps.scheduled_date,
    ps.id AS schedule_id,
    ps.day_number AS schedule_day_number,
    NULL::uuid AS relay_slot_id,
    NULL::text AS group_name,
    NULL::int AS slot_start_surah,
    NULL::int AS slot_start_ayah,
    NULL::int AS slot_end_surah,
    NULL::int AS slot_end_ayah,
    rs.start_position,
    rs.end_position,
    rs.started_at,
    rs.ended_at,
    rs.duration_seconds
FROM reading_sessions rs
JOIN plan_schedules ps ON ps.id = rs.schedule_id
JOIN khatam_plans kp ON kp.id = ps.plan_id
WHERE kp.user_id = $1
  AND rs.scope = 'personal'
  AND ps.scheduled_date BETWEEN $2 AND $3

UNION ALL

SELECT
    rs.id AS session_id,
    rs.scope,
    grs.scheduled_date,
    NULL::uuid AS schedule_id,
    grs.day_number AS schedule_day_number,
    grs.id AS relay_slot_id,
    kg.name AS group_name,
    grs.start_surah AS slot_start_surah,
    grs.start_ayah AS slot_start_ayah,
    grs.end_surah AS slot_end_surah,
    grs.end_ayah AS slot_end_ayah,
    rs.start_position,
    rs.end_position,
    rs.started_at,
    rs.ended_at,
    rs.duration_seconds
FROM group_relay_slots grs
JOIN reading_sessions rs ON rs.relay_slot_id = grs.id
JOIN khatam_groups kg ON kg.id = grs.group_id
WHERE grs.assignee_id = $1
  AND grs.scheduled_date BETWEEN $2 AND $3
  AND rs.scope = 'group'

ORDER BY scheduled_date ASC, started_at ASC;

-- name: FindActivePlanLastPageByUserID :one
SELECT
    kp.id AS plan_id,
    COALESCE(
        GREATEST(
            MAX((ps.end_position->>'page')::int) FILTER (WHERE ps.status = 'completed'),
            MAX((rs.end_position->>'page')::int)
        ),
        0
    )::int AS last_page
FROM khatam_plans kp
LEFT JOIN plan_schedules ps ON ps.plan_id = kp.id
LEFT JOIN reading_sessions rs ON rs.schedule_id = ps.id
WHERE kp.user_id = $1 AND kp.status = 'active'
GROUP BY kp.id;

-- name: FindActivePlanLastPagesByUserIDs :many
SELECT
    kp.user_id,
    kp.id AS plan_id,
    COALESCE(
        GREATEST(
            MAX((ps.end_position->>'page')::int) FILTER (WHERE ps.status = 'completed'),
            MAX((rs.end_position->>'page')::int)
        ),
        0
    )::int AS last_page
FROM khatam_plans kp
LEFT JOIN plan_schedules ps ON ps.plan_id = kp.id
LEFT JOIN reading_sessions rs ON rs.schedule_id = ps.id
WHERE kp.user_id = ANY($1::uuid[]) AND kp.status = 'active'
GROUP BY kp.user_id, kp.id;


-- name: FindPlanExcludedRangesByPlanID :many
SELECT id, plan_id, start_date, end_date, haid_cycle_id, created_at
FROM plan_excluded_days
WHERE plan_id = $1
ORDER BY start_date ASC;

-- name: FindPlanExcludedRangesByUserID :many
SELECT pe.id, pe.plan_id, pe.start_date, pe.end_date
FROM plan_excluded_days pe
JOIN khatam_plans kp ON kp.id = pe.plan_id
WHERE kp.user_id = $1
ORDER BY pe.start_date ASC;

-- name: FindActivePlanExcludedRangesByUserID :many
SELECT pe.id, pe.plan_id, pe.start_date, pe.end_date
FROM plan_excluded_days pe
JOIN khatam_plans kp ON kp.id = pe.plan_id
WHERE kp.user_id = $1
  AND kp.status = 'active'
ORDER BY pe.start_date ASC;

-- name: CreatePlanExcludedRange :one
INSERT INTO plan_excluded_days (id, plan_id, start_date, end_date, haid_cycle_id)
VALUES ($1, $2, $3, $4, sqlc.narg('haid_cycle_id'))
RETURNING id, start_date, end_date;

-- name: UpdatePlanExcludedRange :exec
UPDATE plan_excluded_days
SET start_date = $2,
    end_date = $3
WHERE id = $1
  AND plan_id = $4;

-- name: DeletePlanExcludedRange :exec
DELETE FROM plan_excluded_days
WHERE id = $1
  AND plan_id = $2;

-- name: DeleteUntouchedSchedulesInExcludedRanges :exec
DELETE FROM plan_schedules ps
WHERE ps.plan_id = $1
  AND (ps.status IS NULL OR ps.status = 'missed')
  AND EXISTS (
      SELECT 1 FROM plan_excluded_days pe
      WHERE pe.plan_id = ps.plan_id
        AND ps.scheduled_date BETWEEN pe.start_date AND pe.end_date
  )
  AND NOT EXISTS (SELECT 1 FROM reading_sessions rs WHERE rs.schedule_id = ps.id)
  AND NOT EXISTS (SELECT 1 FROM schedule_reflections sr WHERE sr.schedule_id = ps.id);
