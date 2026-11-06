-- Calendar queries — semua read-only, owner-scoped, filter tanggal di SQL.

-- name: CalendarFindActivePlanByUser :one
SELECT id, user_id, name, start_date, target_date, status, paused_until
FROM khatam_plans
WHERE user_id = $1 AND status = 'active'
LIMIT 1;

-- name: CalendarListPersonalSchedules :many
-- Rentang jadwal personal + sesi paling awal (startedAt), paling akhir
-- (endedAt), dan TOTAL detik baca. LEFT JOIN karena jadwal tanpa sesi tetap
-- harus muncul.
--
-- duration_seconds dijumlahkan langsung dari kolom, bukan dihitung dari
-- (ended_at - started_at): selisih timestamp ikut menghitung jeda di antara
-- sesi dan bisa membengkak bila satu sesi lupa ditutup.
SELECT
    ps.id,
    ps.plan_id,
    ps.day_number,
    ps.scheduled_date,
    ps.start_position,
    ps.end_position,
    ps.status,
    MIN(rs.started_at)               AS first_started_at,
    MAX(rs.ended_at)                 AS last_ended_at,
    COALESCE(SUM(rs.duration_seconds), 0)::INTEGER AS total_duration_seconds
FROM plan_schedules ps
JOIN khatam_plans kp ON kp.id = ps.plan_id
LEFT JOIN reading_sessions rs ON rs.schedule_id = ps.id AND rs.scope = 'personal'
WHERE kp.user_id = $1
  AND ps.scheduled_date >= $2
  AND ps.scheduled_date <= $3
  AND kp.status = 'active'
GROUP BY ps.id;

-- name: CalendarListGroupSlots :many
-- Porsi grup yang relevan untuk kalender: milikku ATAU terbuka.
-- Filter: grup aktif, anggota aktif ATAU punya porsi done (BR-CAL-2).
SELECT
    grs.id,
    grs.group_id,
    grs.assignee_id,
    grs.day_number,
    grs.scheduled_date,
    grs.slot_start,
    grs.slot_end,
    grs.start_surah,
    grs.start_ayah,
    grs.end_surah,
    grs.end_ayah,
    grs.status,
    grs.open_for_relay,
    grs.completed_at
FROM group_relay_slots grs
JOIN khatam_groups kg ON kg.id = grs.group_id
WHERE kg.status = 'active'
  AND grs.scheduled_date >= $2
  AND grs.scheduled_date <= $3
  AND (
      grs.assignee_id = $1
      OR grs.open_for_relay = true
  )
  AND EXISTS (
      SELECT 1 FROM group_members gm
      WHERE gm.group_id = kg.id AND gm.user_id = $1
      AND (
          gm.membership_status = 'active'
          OR EXISTS (
              SELECT 1 FROM group_relay_slots done
              WHERE done.group_id = kg.id
                AND done.assignee_id = $1
                AND done.status = 'done'
          )
      )
  );

-- name: CalendarListPauses :many
SELECT pp.id, pp.plan_id, pp.sequence, pp.start_date, pp.end_date
FROM plan_pauses pp
JOIN khatam_plans kp ON kp.id = pp.plan_id
WHERE kp.user_id = $1 AND kp.status = 'active'
  AND pp.end_date >= $2
  AND pp.start_date <= $3;

-- name: CalendarListDailyStats :many
SELECT activity_date, scope, total_duration_seconds, total_pages_read, total_verses_read, is_target_met
FROM user_daily_reading_stats
WHERE user_id = $1 AND activity_date >= $2 AND activity_date <= $3
ORDER BY activity_date;

-- name: CalendarListHabitEntries :many
-- Every active manual habit for every date from its local creation date onward,
-- left-joined to that date's entry. Dates before the habit existed are skipped,
-- and a date with no entry still yields a row (value 0). The done flag is decided
-- in SQL (same rule as ListHabitStreaks); the usecase only labels missed/pending
-- from the date. derived_tilawah is excluded: its "entries" are synthesized from
-- reading sessions, already shown as plan schedules / stats.
SELECT
    h.id AS habit_id,
    d.entry_date::date AS entry_date,
    h.title,
    h.icon_key,
    h.mode,
    h.target,
    COALESCE(e.value, 0)::int AS value,
    CASE
        WHEN h.mode = 'done' THEN COALESCE(e.value, 0) >= 1
        WHEN h.mode = 'increment' AND h.target IS NOT NULL THEN COALESCE(e.value, 0) >= h.target
        WHEN h.mode = 'increment' AND h.target IS NULL THEN COALESCE(e.value, 0) > 0
        ELSE false
    END AS is_done
FROM generate_series(sqlc.arg(from_date)::date, sqlc.arg(to_date)::date, '1 day') AS d(entry_date)
JOIN habits h
    ON h.user_id = $1
   AND h.status = 'active'
   AND h.source = 'manual'
   AND (h.created_at AT TIME ZONE sqlc.arg(tz)::text)::date <= d.entry_date::date
LEFT JOIN habit_entries e
    ON e.habit_id = h.id
   AND e.entry_date = d.entry_date::date
ORDER BY d.entry_date, h.is_pinned DESC, h.created_at ASC;

-- name: CalendarListGroupInfos :many
-- Info grup aktif yang user ikuti (aktif atau punya porsi done).
-- target_start_*/target_end_* nullable (mode bersama belum dipakai) — dipakai
-- untuk menurunkan dailyTargetPages di usecase, bukan disimpan sebagai kolom.
SELECT
    kg.id AS group_id,
    kg.name,
    kg.is_started,
    kg.host_timezone,
    kg.start_date,
    kg.target_date,
    kg.target_start_surah,
    kg.target_start_ayah,
    kg.target_end_surah,
    kg.target_end_ayah,
    (SELECT COUNT(*) FROM group_members gm2 WHERE gm2.group_id = kg.id AND gm2.membership_status = 'active') AS member_count,
    (SELECT COUNT(*) FROM group_relay_slots s WHERE s.group_id = kg.id) AS slot_count
FROM khatam_groups kg
JOIN group_members gm ON gm.group_id = kg.id AND gm.user_id = $1
WHERE kg.status = 'active'
  AND (
      gm.membership_status = 'active'
      OR EXISTS (
          SELECT 1 FROM group_relay_slots done
          WHERE done.group_id = kg.id
            AND done.assignee_id = $1
            AND done.status = 'done'
      )
  );
