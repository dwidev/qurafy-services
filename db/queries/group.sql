-- Khatam Groups (Khatam Bareng, mode estafet). Wire shape & aturan:
-- docs/features/khatam-group.md. Semua waktu & tanggal dihitung di TZ host grup.

-- ---------------------------------------------------------------------------
-- Groups
-- ---------------------------------------------------------------------------

-- name: CreateKhatamGroup :one
INSERT INTO khatam_groups (
    host_user_id, name, mode, host_timezone, start_date, target_date, is_scheduled,
    range_start_surah, range_start_ayah
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: FindKhatamGroupByID :one
SELECT * FROM khatam_groups WHERE id = $1;

-- name: FindKhatamGroupByIDForUpdate :one
SELECT * FROM khatam_groups WHERE id = $1 FOR UPDATE;

-- name: ListKhatamGroupIDsByHost :many
SELECT g.id FROM khatam_groups g
WHERE g.host_user_id = $1
  AND g.status = 'active';

-- name: CountActiveGroupsHostedByUser :one
SELECT count(*) FROM khatam_groups
WHERE host_user_id = $1
  AND status = 'active';

-- name: StartKhatamGroup :one
UPDATE khatam_groups
SET is_started = true, updated_at = now()
WHERE id = $1 AND is_started = false
RETURNING *;

-- name: StartKhatamGroupAt :one
UPDATE khatam_groups
SET is_started = true,
    start_date = sqlc.arg('start_date'),
    updated_at = now(),
    last_activity_at = now()
WHERE id = sqlc.arg('id') AND is_started = false
RETURNING *;

-- name: UpdateKhatamGroupIdentity :one
UPDATE khatam_groups
SET name = COALESCE(sqlc.narg('name'), name),
    target_date = COALESCE(sqlc.narg('target_date'), target_date),
    updated_at = now(),
    last_activity_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: SetKhatamGroupStatus :exec
UPDATE khatam_groups
SET status = $2, updated_at = now()
WHERE id = $1;

-- name: TouchKhatamGroupActivity :exec
UPDATE khatam_groups
SET last_activity_at = now(), updated_at = now()
WHERE id = $1;

-- name: ListActiveStartedGroups :many
-- Sumber scan group job notifikasi (group-notifications.md §11.2): semua grup
-- yang sedang berjalan. `is_started` memastikan grup di ruang tunggu (belum
-- dibagikan porsi) tidak ikut discan — belum ada giliran yang bisa diumumkan.
SELECT * FROM khatam_groups
WHERE status = 'active'
  AND is_started = true
ORDER BY id
LIMIT $1;

-- name: CompleteKhatamGroupIfFinished :one
-- Transisi sekali jalan menuju 'completed' (E0, khatam-group.md §10.4).
-- Hanya menulis bila grup masih 'active', PUNYA minimal satu porsi, dan tak ada
-- porsi yang belum 'done' — sehingga tick berulang atau dua sesi bersamaan
-- tidak menghasilkan dua transisi. Syarat "ada minimal satu porsi" penting:
-- tanpa itu, grup yang belum pernah di-start (nol porsi) akan ikut ditandai
-- selesai karena NOT EXISTS-nya kosong.
--
-- Transisi ikut melepas slot grup aktif tiap anggota (active_slot=false) agar
-- mereka bisa membuat/bergabung grup baru, tanpa mengubah membership_status
-- sehingga roster & progres riwayat tetap utuh. Undangan pending dibuang (D8).
WITH closed AS (
    UPDATE khatam_groups g
    SET status = 'completed', updated_at = now()
    WHERE g.id = sqlc.arg('id')
      AND g.status = 'active'
      AND EXISTS (
          SELECT 1 FROM group_relay_slots s
          WHERE s.group_id = g.id
      )
      AND NOT EXISTS (
          SELECT 1 FROM group_relay_slots s
          WHERE s.group_id = g.id AND s.status <> 'done'
      )
    RETURNING g.id
), cleared AS (
    UPDATE group_members m
    SET active_slot = false
    WHERE m.group_id IN (SELECT id FROM closed)
      AND m.membership_status = 'active'
), dropped AS (
    DELETE FROM group_members m
    WHERE m.group_id IN (SELECT id FROM closed)
      AND m.membership_status = 'pending'
)
SELECT EXISTS (SELECT 1 FROM closed) AS completed;

-- name: CompleteKhatamGroupAtTargetDate :one
-- Penutupan lazy saat targetDate sudah lewat (D5): grup berhenti 'active' walau
-- masih ada porsi missed, supaya tidak menggantung selamanya di slot grup aktif.
-- Efek samping sama dengan CompleteKhatamGroupIfFinished: slot dilepas, pending
-- dibuang. Tanpa syarat "semua porsi done".
WITH closed AS (
    UPDATE khatam_groups g
    SET status = 'completed', updated_at = now()
    WHERE g.id = sqlc.arg('id')
      AND g.status = 'active'
      AND g.target_date < sqlc.arg('today')
    RETURNING g.id
), cleared AS (
    UPDATE group_members m
    SET active_slot = false
    WHERE m.group_id IN (SELECT id FROM closed)
      AND m.membership_status = 'active'
), dropped AS (
    DELETE FROM group_members m
    WHERE m.group_id IN (SELECT id FROM closed)
      AND m.membership_status = 'pending'
)
SELECT EXISTS (SELECT 1 FROM closed) AS completed;

-- name: DeleteKhatamGroup :execrows
-- Hapus permanen satu grup. group_members, group_relay_slots, dan group_invites
-- ikut terhapus lewat ON DELETE CASCADE, jadi anggota otomatis keluar dan seluruh
-- porsi estafet hilang. Rencana khatam pribadi anggota TIDAK disentuh.
DELETE FROM khatam_groups WHERE id = $1;

-- ---------------------------------------------------------------------------
-- Members
-- ---------------------------------------------------------------------------

-- name: CreateGroupMember :one
INSERT INTO group_members (group_id, user_id, role, progress_visible)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: CreatePendingMember :one
INSERT INTO group_members (group_id, user_id, role, progress_visible, membership_status, invited_at)
VALUES ($1, $2, 'member', $3, 'pending', $4)
RETURNING *;

-- name: FindActiveMembership :one
-- "Grup aktif" = keanggotaan aktif DAN masih memegang slot aktif. Grup yang
-- sudah completed menyimpan barisnya sebagai active (roster/progres utuh),
-- tetapi active_slot=false sehingga tidak lagi muncul di /groups/me.
SELECT * FROM group_members
WHERE user_id = $1 AND membership_status = 'active' AND active_slot;

-- name: ListUserIDsWithActiveMembership :many
-- Dari sekumpulan userID kandidat, kembalikan yang SEDANG aktif di grup mana pun.
-- Dipakai saat autoJoin: kandidat yang sudah punya grup aktif dilewati (satu grup
-- aktif per pengguna, §1) alih-alih melanggar partial unique index.
SELECT user_id FROM group_members
WHERE user_id = ANY(sqlc.arg('user_ids')::uuid[])
  AND membership_status = 'active'
  AND active_slot;

-- name: FindMembership :one
SELECT * FROM group_members
WHERE group_id = $1 AND user_id = $2;

-- name: ListActiveMembersByGroup :many
SELECT * FROM group_members
WHERE group_id = $1 AND membership_status = 'active'
ORDER BY joined_at ASC;

-- name: CountActiveMembers :one
SELECT count(*) FROM group_members
WHERE group_id = $1 AND membership_status = 'active';

-- name: ListPendingInvitationsForUser :many
SELECT m.id, m.group_id, m.user_id, m.role, m.progress_visible, m.membership_status,
       m.joined_at, m.invited_at, m.left_at, g.name AS group_name, g.mode AS group_mode,
       g.target_date, g.host_user_id, h.name AS host_name
FROM group_members m
JOIN khatam_groups g ON g.id = m.group_id
JOIN users h ON h.id = g.host_user_id
WHERE m.user_id = $1
  AND m.membership_status = 'pending'
  AND (m.invited_at IS NULL OR m.invited_at > $2)
ORDER BY m.invited_at DESC;

-- name: FindPendingMembership :one
SELECT * FROM group_members
WHERE group_id = $1 AND user_id = $2 AND membership_status = 'pending';

-- name: AcceptMembership :one
UPDATE group_members
SET membership_status = 'active', joined_at = now(), invited_at = NULL, active_slot = true
WHERE group_id = $1 AND user_id = $2 AND membership_status = 'pending'
RETURNING *;

-- name: ReactivateMembership :one
-- Anggota yang pernah keluar (membership_status='left') bergabung lagi lewat
-- kode: baris keanggotaan yang SAMA diangkat kembali jadi aktif. Wajib UPDATE
-- (bukan INSERT) karena UNIQUE(group_id, user_id) tetap menyimpan baris 'left'.
UPDATE group_members
SET membership_status = 'active', joined_at = now(), left_at = NULL, invited_at = NULL, active_slot = true
WHERE group_id = $1 AND user_id = $2 AND membership_status = 'left'
RETURNING *;

-- name: RejectMembership :exec
UPDATE group_members
SET membership_status = 'left', left_at = now()
WHERE group_id = $1 AND user_id = $2 AND membership_status = 'pending';

-- name: ExpirePendingInvitations :exec
UPDATE group_members
SET membership_status = 'left', left_at = now()
WHERE membership_status = 'pending'
  AND invited_at IS NOT NULL
  AND invited_at <= $1;

-- name: UpdateMemberVisibility :exec
UPDATE group_members
SET progress_visible = $3
WHERE group_id = $1 AND user_id = $2;

-- name: LeaveGroup :exec
UPDATE group_members
SET membership_status = 'left', left_at = now(), active_slot = false
WHERE group_id = $1 AND user_id = $2 AND membership_status = 'active';

-- name: PromoteOldestMemberToHost :exec
UPDATE group_members gm
SET role = 'host'
WHERE gm.group_id = sqlc.arg('group_id') AND gm.user_id = (
    SELECT sub.user_id FROM group_members sub
    WHERE sub.group_id = sqlc.arg('group_id') AND sub.membership_status = 'active'
    ORDER BY sub.joined_at ASC
    LIMIT 1
);

-- name: ReassignGroupHost :exec
UPDATE khatam_groups SET host_user_id = $2, updated_at = now() WHERE id = $1;

-- name: ListUserIDsInGroup :many
SELECT user_id FROM group_members
WHERE group_id = $1 AND membership_status = 'active';

-- name: ListUserIDsInGroupExcept :many
-- Anggota aktif kecuali satu user — dipakai fan-out "anggota baru bergabung"
-- (§10.3) yang mengecualikan anggota baru. Exclude dilakukan di database, bukan
-- dengan menarik semua ID lalu memfilter di memori.
SELECT user_id FROM group_members
WHERE group_id = $1 AND membership_status = 'active' AND user_id <> $2;

-- ---------------------------------------------------------------------------
-- Member roster with display name (for payloads). Name comes from users.
-- ---------------------------------------------------------------------------

-- name: ListActiveMemberRows :many
-- Foto profil ikut dibawa: roster grup menampilkan avatar tiap anggota, dan
-- kolomnya nullable (pengguna Google tanpa foto), jadi klien menerima NULL.
SELECT m.id, m.user_id, m.role, m.progress_visible, m.membership_status,
       m.joined_at, m.invited_at, m.left_at, u.name AS display_name,
       u.image AS display_image
FROM group_members m
JOIN users u ON u.id = m.user_id
WHERE m.group_id = $1 AND m.membership_status IN ('active', 'pending')
ORDER BY m.joined_at ASC;

-- name: FindMemberRow :many
SELECT m.id, m.user_id, m.role, m.progress_visible, m.membership_status,
       m.joined_at, m.invited_at, m.left_at, u.name AS display_name
FROM group_members m
JOIN users u ON u.id = m.user_id
WHERE m.group_id = $1 AND m.membership_status IN ('active', 'pending')
ORDER BY m.joined_at ASC
LIMIT sqlc.arg('limit');

-- name: ListPendingMemberRows :many
-- Anggota yang diundang tapi BELUM menekan Terima (ACC). Dipakai saat host
-- memulai grup: kalau masih ada yang pending, start ditolak dan daftar ini
-- dikirim ke klien agar host bisa memutuskan force start (drop mereka) atau
-- menunggu.
SELECT m.id, m.user_id, m.membership_status, m.invited_at,
       u.name AS display_name, u.image AS display_image
FROM group_members m
JOIN users u ON u.id = m.user_id
WHERE m.group_id = $1 AND m.membership_status = 'pending'
ORDER BY m.invited_at ASC NULLS FIRST;

-- name: DeletePendingMembers :execrows
-- Force start: hapus PERMANEN baris anggota yang masih pending. Mereka tidak
-- pernah jadi anggota aktif sehingga tidak punya porsi; tidak ada data porsi
-- yang perlu dibersihkan. Boleh join lagi via kode selama window terbuka.
DELETE FROM group_members
WHERE group_id = $1 AND membership_status = 'pending';

-- ---------------------------------------------------------------------------
-- Relay slots
-- ---------------------------------------------------------------------------

-- name: CreateRelaySlots :exec
INSERT INTO group_relay_slots (
    group_id, assignee_id, day_number, scheduled_date, slot_start, slot_end,
    start_surah, start_ayah, end_surah, end_ayah, status, open_for_relay
)
SELECT
    sqlc.arg('group_id'),
    (a->>'assignee_id')::uuid,
    (a->>'day_number')::int,
    (a->>'scheduled_date')::date,
    NULLIF(a->>'slot_start', '')::time,
    NULLIF(a->>'slot_end', '')::time,
    (a->>'start_surah')::int,
    (a->>'start_ayah')::int,
    (a->>'end_surah')::int,
    (a->>'end_ayah')::int,
    a->>'status',
    (a->>'open_for_relay')::boolean
FROM jsonb_array_elements(sqlc.arg('slots')::jsonb) AS a;

-- name: ReassignRelaySlots :exec
UPDATE group_relay_slots AS s
SET assignee_id    = (a->>'assignee_id')::uuid,
    start_surah    = (a->>'start_surah')::int,
    start_ayah     = (a->>'start_ayah')::int,
    end_surah      = (a->>'end_surah')::int,
    end_ayah       = (a->>'end_ayah')::int,
    open_for_relay = (a->>'open_for_relay')::boolean,
    status         = a->>'status',
    completed_at   = NULL,
    updated_at     = now()
FROM jsonb_array_elements(sqlc.arg('slots')::jsonb) AS a
WHERE s.id = (a->>'id')::uuid
  AND s.group_id = sqlc.arg('group_id')
  AND s.status <> 'done';

-- name: DeleteFutureRelaySlots :execrows
-- Menghapus porsi BELUM SELESAI yang jatuh SETELAH tanggal tertentu, dipakai
-- saat grid porsi dibangun ulang ketika komposisi anggota berubah (BR-GROUP-10).
-- Porsi 'done' (kontribusi historis) TIDAK pernah dihapus.
--
-- Porsi yang SUDAH PUNYA sesi baca juga tidak pernah dihapus, apa pun statusnya.
-- Status bukan penanda aman untuk dibuang: porsi hanya menjadi 'done' ketika
-- sesi menutup SELURUH ayatnya, jadi pembacaan sebagian meninggalkan sesi
-- sungguhan pada porsi yang masih 'scheduled'/'taken'. Menghapusnya dulu
-- menghilangkan sesi itu lewat ON DELETE CASCADE sementara rollup harian tetap
-- menyimpan detiknya — total analytics lalu menunjuk bacaan yang tak ada lagi.
-- Keberadaan sesi, bukan status, yang menentukan porsi itu aman dibuang.
DELETE FROM group_relay_slots s
WHERE s.group_id = sqlc.arg('group_id')
  AND s.scheduled_date > sqlc.arg('after_date')::date
  AND s.status <> 'done'
  AND NOT EXISTS (
      SELECT 1 FROM reading_sessions rs WHERE rs.relay_slot_id = s.id
  );

-- name: ListRelaySlotsByGroup :many
SELECT * FROM group_relay_slots
WHERE group_id = $1
ORDER BY day_number ASC, slot_start ASC NULLS FIRST, start_surah, start_ayah;

-- name: ListRelaySlotsPaged :many
-- Satu halaman papan giliran LENGKAP dengan identitas pemegangnya: nama & foto
-- profil di-JOIN langsung dari users pada assignee_id, jadi tak perlu query
-- roster terpisah per halaman (bukan N+1). LEFT JOIN: porsi tanpa pemegang
-- (belum diambil) tetap ikut dengan kolom identitas NULL.
--
-- JANGAN ganti JOIN ini menjadi lewat group_members ("hanya anggota"). Alasannya:
--   (a) assignee_id FK-nya ke users, dan porsi 'done' milik anggota yang sudah
--       keluar TIDAK dilepas (Leave hanya melepas status scheduled/taken, lihat
--       OpenSlotsByAssignee) — jadi pemegang historis bisa bukan lagi anggota
--       aktif. Menyaring ke anggota aktif akan menghilangkan nama porsi 'done'
--       sah milik kolega yang sudah keluar.
--   (b) Soal performa: planner sudah memakai users_pkey. Saat users kecil ia
--       memilih Hash Join; begitu users membesar ia otomatis beralih ke
--       Nested Loop + Memoize + Index Scan users_pkey (bukan scan penuh).
--       Menambah join ke group_members tak mempercepat apa pun (dibuktikan
--       EXPLAIN: plan identik, bahkan sedikit lebih lambat).
SELECT s.id, s.group_id, s.assignee_id, s.day_number, s.scheduled_date,
       s.slot_start, s.slot_end, s.start_surah, s.start_ayah, s.end_surah,
       s.end_ayah, s.status, s.open_for_relay, s.completed_at, s.created_at,
       s.updated_at,
       u.name AS assignee_name, u.image AS assignee_image
FROM group_relay_slots s
LEFT JOIN users u ON u.id = s.assignee_id
WHERE s.group_id = sqlc.arg('group_id')
  AND (sqlc.narg('status')::text IS NULL OR s.status = sqlc.narg('status'))
  AND (sqlc.narg('date')::date IS NULL OR s.scheduled_date = sqlc.narg('date'))
  AND (NOT sqlc.arg('open_only')::boolean OR s.open_for_relay)
  AND (sqlc.narg('mine_user_id')::uuid IS NULL OR s.assignee_id = sqlc.narg('mine_user_id'))
  -- Papan "terbuka": sembunyikan porsi LAMPAU milik pemanggil sendiri
  -- (scheduled_date < cut-off) — ia sudah tampil di Giliranku, dan "membantu
  -- diri sendiri" tak masuk akal. Porsi lampau TANPA pemegang (assignee NULL)
  -- maupun milik orang lain TETAP tampil: merekalah yang bisa membantunya.
  -- IS DISTINCT FROM dipakai agar assignee_id NULL tetap lolos predikat ini.
  AND (
      sqlc.narg('exclude_past_mine_before')::date IS NULL
      OR s.assignee_id IS DISTINCT FROM sqlc.narg('viewer_id')::uuid
      OR s.scheduled_date >= sqlc.narg('exclude_past_mine_before')::date
  )
ORDER BY
  CASE WHEN sqlc.arg('newest_first')::boolean THEN s.day_number END DESC,
  CASE WHEN sqlc.arg('newest_first')::boolean THEN s.slot_start END DESC NULLS LAST,
  CASE WHEN sqlc.arg('newest_first')::boolean THEN s.start_surah END DESC,
  CASE WHEN sqlc.arg('newest_first')::boolean THEN s.start_ayah END DESC,
  s.day_number ASC,
  s.slot_start ASC NULLS FIRST,
  s.start_surah, s.start_ayah
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountRelaySlots :one
-- Cermin persis predikat ListRelaySlotsPaged (jumlah filter di query, supaya
-- pagination.totalItems cocok dengan halaman). Lihat catatan di sana soal
-- exclude_past_mine_before/viewer_id.
SELECT count(*) FROM group_relay_slots
WHERE group_id = sqlc.arg('group_id')
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'))
  AND (sqlc.narg('date')::date IS NULL OR scheduled_date = sqlc.narg('date'))
  AND (NOT sqlc.arg('open_only')::boolean OR open_for_relay)
  AND (sqlc.narg('mine_user_id')::uuid IS NULL OR assignee_id = sqlc.narg('mine_user_id'))
  AND (
      sqlc.narg('exclude_past_mine_before')::date IS NULL
      OR assignee_id IS DISTINCT FROM sqlc.narg('viewer_id')::uuid
      OR scheduled_date >= sqlc.narg('exclude_past_mine_before')::date
  );

-- name: FindRelaySlotByID :one
SELECT * FROM group_relay_slots WHERE id = $1 AND group_id = $2;

-- name: ListOpenRelaySlots :many
-- "Terbuka" = open_for_relay, terlepas dari assignee: porsi lewat tenggat tetap
-- memegang pemilik aslinya namun boleh diambil siapa saja sampai ada yang take.
SELECT * FROM group_relay_slots
WHERE group_id = $1 AND open_for_relay
ORDER BY day_number ASC, slot_start ASC NULLS FIRST, start_surah, start_ayah
LIMIT $2;

-- name: ListSlotsScheduledOnDate :many
-- Scan "giliran hari ini" (group-notifications.md §10.1): porsi satu grup yang
-- terjadwal pada tanggal tertentu dan belum tuntas. `assignee_id IS NOT NULL`
-- memastikan hanya porsi yang punya pemegang yang diumumkan — porsi tanpa
-- pemegang (belum diambil) tidak punya "giliran" untuk diberitahukan.
SELECT * FROM group_relay_slots
WHERE group_id = $1
  AND scheduled_date = $2::date
  AND status IN ('scheduled', 'taken')
  AND assignee_id IS NOT NULL
ORDER BY day_number ASC, slot_start ASC NULLS FIRST;

-- name: ListOverdueSlotsBefore :many
-- Scan "porsi dibuka untuk relay" (group-notifications.md §10.2): porsi satu
-- grup yang sudah lewat tanggalnya dan belum tuntas. Dedup key di lapisan
-- notifikasi mencegah dobel-notif untuk slot yang sama lintas tick.
SELECT * FROM group_relay_slots
WHERE group_id = $1
  AND scheduled_date < $2::date
  AND status <> 'done'
ORDER BY day_number ASC, slot_start ASC NULLS FIRST;

-- name: CountOpenRelaySlots :one
SELECT count(*) FROM group_relay_slots
WHERE group_id = $1 AND open_for_relay;

-- name: CountOpenRelaySlotsForViewer :one
-- Porsi terbuka yang "bisa DIBANTU" pemanggil: porsi terbuka, KECUALI porsi lampau
-- (scheduled_date < cut-off) yang masih dipegang pemanggil sendiri — ia sudah
-- tampil di Giliranku, jadi tak perlu dibantu sendiri. Predikat ini CERMIN PERSIS
-- papan ?status=open (ListRelaySlotsPaged), supaya badge (openRelayCount) dan
-- daftar tak pernah berbeda. Porsi tanpa pemegang / milik orang lain tetap dihitung.
SELECT count(*) FROM group_relay_slots
WHERE group_id = sqlc.arg('group_id')
  AND open_for_relay
  AND (
      sqlc.narg('exclude_past_mine_before')::date IS NULL
      OR assignee_id IS DISTINCT FROM sqlc.narg('viewer_id')::uuid
      OR scheduled_date >= sqlc.narg('exclude_past_mine_before')::date
  );

-- name: ExistsOpenRelaySlotAfter :one
-- Ada-tidaknya porsi terbuka (open_for_relay) yang jatuh SETELAH tanggal tertentu.
-- Cermin hasOpenFutureSlot (regenerate, §6.6b): sumber flag canRegenerateRelay di
-- Detail. EXISTS, bukan count/list — satu boolean, tak menarik papan.
SELECT EXISTS (
    SELECT 1 FROM group_relay_slots
    WHERE group_id = sqlc.arg('group_id')
      AND open_for_relay
      AND scheduled_date > sqlc.arg('after')::date
);

-- name: TakeRelaySlot :one
-- Ambil porsi terbuka. `open_for_relay` menandai boleh-diambil siapa saja; porsi
-- lewat tenggat tetap memegang assignee aslinya, jadi predikatnya TIDAK menuntut
-- assignee NULL — cukup open, dan bukan porsi yang sudah dipegang pengambil ini.
UPDATE group_relay_slots
SET assignee_id = $3, status = 'taken', open_for_relay = false, updated_at = now()
WHERE id = $1 AND group_id = $2
  AND open_for_relay = true AND assignee_id IS DISTINCT FROM $3
RETURNING *;

-- name: SettleRelayDeadlines :exec
-- Gabungan MarkPastMissed + OpenMissed dalam SATU statement atomik: porsi
-- 'scheduled' yang lewat hari gilirannya langsung jadi 'missed' sekaligus dibuka
-- untuk relay, dan porsi 'missed' yang belum terbuka ikut dibuka. Menutup celah
-- versi dua-statement di mana 'missed' belum sempat di-open bila request
-- sebelumnya terputus di antara keduanya. Idempoten: porsi done/taken dan
-- porsi yang sudah settle tak disentuh.
UPDATE group_relay_slots
SET status = 'missed', open_for_relay = true, updated_at = now()
WHERE group_id = $1 AND scheduled_date < $2
  AND (
      status = 'scheduled'
      OR (status = 'missed' AND open_for_relay = false)
  );

-- name: OpenSlotsByAssignee :exec
-- Membuka porsi yang belum selesai milik satu anggota (mis. anggota keluar,
-- §3.A.4). Porsi 'done' tidak disentuh: kontribusi historis tetap tercatat.
--
-- 'missed' ikut disertakan: porsi lewat tenggat milik anggota keluar juga harus
-- dilepas assignee-nya. Tanpa ini, porsi sudah open_for_relay tapi assignee-nya
-- tetap menunjuk orang yang sudah bukan anggota — tampil seolah "masih milik"
-- orang yang sudah keluar, padahal seharusnya murni terbuka untuk relay.
UPDATE group_relay_slots
SET open_for_relay = true, assignee_id = NULL, updated_at = now()
WHERE group_id = $1 AND assignee_id = $2
  AND status IN ('scheduled', 'taken', 'missed');

-- name: CountRelaySlotsByStatus :many
SELECT status, count(*) AS total FROM group_relay_slots
WHERE group_id = $1
GROUP BY status;

-- name: CountMyRelaySlots :one
-- Progres PRIBADI satu anggota dihitung di database: total porsi yang
-- pernah/sedang dipegangnya + berapa yang sudah 'done'. Satu baris hasil
-- (bukan daftar porsi), jadi biayanya tetap O(1) di wire walau grup punya
-- ribuan porsi. Dipakai response POST sesi (myProgressPercent) agar konsisten
-- dengan progressByUser tanpa menarik seluruh papan.
--
-- count(*) tanpa baris → 0/0 (agregat selalu mengembalikan satu baris), jadi
-- "belum pernah memegang porsi" dikenali dari total = 0 oleh pemanggil.
SELECT
    count(*)::bigint AS total,
    count(*) FILTER (WHERE status = 'done')::bigint AS done
FROM group_relay_slots
WHERE group_id = $1 AND assignee_id = $2;

-- name: CountRelaySlotsByAssignee :many
-- Progres SELURUH anggota satu grup, satu baris per pemegang porsi (bukan satu
-- baris per porsi). Dipakai roster/progres per-anggota (Detail, /groups/me,
-- HistoryDetail): jumlah barisnya sebanyak anggota, bukan sebanyak porsi, jadi
-- biayanya tetap kecil walau papan panjang.
--
-- Anggota yang belum pernah memegang porsi sengaja TIDAK muncul di sini —
-- pemanggil menerjemahkan "tidak ada baris" menjadi progressPercent null, bukan
-- 0 (BR-GROUP-1, §6.0.2). Agregat ini menghitung angka APA ADANYA; penyaringan
-- consent/host tetap dilakukan usecase saat merakit roster.
SELECT
    assignee_id,
    count(*)::bigint AS total,
    count(*) FILTER (WHERE status = 'done')::bigint AS done
FROM group_relay_slots
WHERE group_id = $1 AND assignee_id IS NOT NULL
GROUP BY assignee_id;

-- name: CountRelaySlotsByAssigneeForGroupIDs :many
-- Varian batch dari CountRelaySlotsByAssignee untuk BANYAK grup: satu query
-- mengembalikan progres per-anggota untuk seluruh grup riwayat. Satu baris per
-- (grup, anggota), sehingga tab riwayat tidak perlu menarik seluruh papan tiap
-- grup dan jumlah query tidak tumbuh mengikuti jumlah grup.
SELECT
    group_id,
    assignee_id,
    count(*)::bigint AS total,
    count(*) FILTER (WHERE status = 'done')::bigint AS done
FROM group_relay_slots
WHERE group_id = ANY(sqlc.arg('group_ids')::uuid[]) AND assignee_id IS NOT NULL
GROUP BY group_id, assignee_id;

-- name: SumMemberReadingStatsByAssignee :many
-- Agregat per anggota untuk rincian analitik (contributions + memberDetails):
-- total porsi yang dipegang, porsi tuntas, dan jumlah ayat yang dibaca. Satu
-- baris per pemegang porsi (bukan per porsi), jadi biaya wire tetap kecil walau
-- papan panjang. Jumlah ayat dihitung lewat global index verses (ve.id - vs.id),
-- sama persis dengan verseCount di aplikasi. LEFT JOIN (bukan JOIN) supaya porsi
-- yang ayatnya tak ditemukan di verses tetap dihitung taken/done-nya, dengan
-- verses_read 0 — konsisten dengan verseCount nil di aplikasi.
SELECT
    s.assignee_id,
    count(*)::bigint AS taken,
    count(*) FILTER (WHERE s.status = 'done')::bigint AS done,
    COALESCE(SUM(
        CASE WHEN vs.id IS NULL OR ve.id IS NULL THEN 0
             ELSE GREATEST(ve.id - vs.id + 1, 0)
        END
    ), 0)::bigint AS verses_read
FROM group_relay_slots s
LEFT JOIN quran.verses vs ON vs.surah_id = s.start_surah AND vs.verse_number = s.start_ayah
LEFT JOIN quran.verses ve ON ve.surah_id = s.end_surah AND ve.verse_number = s.end_ayah
WHERE s.group_id = $1 AND s.assignee_id IS NOT NULL
GROUP BY s.assignee_id;

-- name: ListDoneDatesByGroup :many
-- Tanggal unik yang punya ≥1 porsi tuntas, urut naik — sumber rentetan (streak)
-- tanpa harus menarik seluruh papan.
SELECT DISTINCT scheduled_date
FROM group_relay_slots
WHERE group_id = $1 AND status = 'done'
ORDER BY scheduled_date ASC;

-- name: CountDoneAndEarliestByGroup :one
-- Jumlah porsi tuntas + tanggal tuntas paling awal — sumber rata-rata porsi per
-- hari tanpa menarik seluruh papan.
SELECT
    count(*)::bigint AS done,
    min(scheduled_date)::date AS earliest
FROM group_relay_slots
WHERE group_id = $1 AND status = 'done';

-- name: ListMyPendingRelaySlots :many
-- Porsi MILIK satu anggota yang belum tuntas dan tanggalnya <= hari ini, urut
-- paling terlambat dulu. Sumber MySlots di layar Detail. Filter assignee
-- dikerjakan DI QUERY (bukan setelah fetch), sehingga server hanya mengambil
-- giliran satu orang — bukan papan seluruh grup.
SELECT * FROM group_relay_slots
WHERE group_id = $1
  AND assignee_id = $2
  AND status <> 'done'
  AND scheduled_date <= $3
ORDER BY scheduled_date ASC, day_number ASC, slot_start ASC NULLS FIRST;

-- name: ListBoardRelaySlotsOnOrAfter :many
-- Potongan papan giliran Detail: porsi MILIK ORANG LAIN yang tanggalnya >= hari
-- ini (termasuk hari ini), urut kronologis, dibatasi LIMIT.
--
-- SEMUA status ikut, termasuk 'done' — papan Detail menampilkan giliran apa
-- adanya (yang tuntas hari ini tetap tampil sebagai konteks), berbeda dari
-- MySlots yang hanya "yang masih harus kubaca".
--
-- Porsi pemanggil dikecualikan DI QUERY ($2), bukan setelah fetch. Kalau tidak,
-- pemanggil dengan giliran padat akan memenuhi kuota LIMIT dengan porsinya
-- sendiri dan giliran anggota lain tak pernah terambil. Porsi pemanggil yang
-- lampau/hari ini disajikan sebagai MySlots; yang mendatang lewat query
-- ListMyUpcomingRelaySlots.
--
-- LEFT JOIN users: identitas pemegang (nama & foto) menempel di baris, agar
-- porsi 'done' milik pemegang yang SUDAH KELUAR tetap bisa menampilkan namanya
-- (roster aktif tak lagi memuatnya). Sama seperti ListRelaySlotsPaged.
SELECT s.id, s.group_id, s.assignee_id, s.day_number, s.scheduled_date,
       s.slot_start, s.slot_end, s.start_surah, s.start_ayah, s.end_surah,
       s.end_ayah, s.status, s.open_for_relay, s.completed_at, s.created_at,
       s.updated_at,
       u.name AS assignee_name, u.image AS assignee_image
FROM group_relay_slots s
LEFT JOIN users u ON u.id = s.assignee_id
WHERE s.group_id = $1
  AND (s.assignee_id IS NULL OR s.assignee_id <> $2)
  AND s.scheduled_date >= $3
ORDER BY s.scheduled_date ASC, s.day_number ASC, s.slot_start ASC NULLS FIRST
LIMIT $4;

-- name: ListMyUpcomingRelaySlots :many
-- Porsi MILIK satu anggota yang bertanggal > hari ini, urut kronologis,
-- dibatasi LIMIT. Pelengkap potongan papan Detail saat giliran grup masih
-- kurang: porsi pemanggil yang akan datang adalah bagian papan giliran.
--
-- SEMUA status ikut (termasuk 'done'): aturan versi lama memang hanya soal
-- tanggal untuk pelengkap ini. Filter assignee dikerjakan DI QUERY. LEFT JOIN
-- users agar identitas pemegang menempel di baris (konsisten dengan query
-- papan lain) — walau di sini pemegangnya selalu pemanggil sendiri.
SELECT s.id, s.group_id, s.assignee_id, s.day_number, s.scheduled_date,
       s.slot_start, s.slot_end, s.start_surah, s.start_ayah, s.end_surah,
       s.end_ayah, s.status, s.open_for_relay, s.completed_at, s.created_at,
       s.updated_at,
       u.name AS assignee_name, u.image AS assignee_image
FROM group_relay_slots s
LEFT JOIN users u ON u.id = s.assignee_id
WHERE s.group_id = $1
  AND s.assignee_id = $2
  AND s.scheduled_date > $3
ORDER BY s.scheduled_date ASC, s.day_number ASC, s.slot_start ASC NULLS FIRST
LIMIT $4;

-- name: FindRelaySlotByIDForUpdate :one
-- Baca porsi dengan row lock, dipakai saat menutup porsi (sesi baca grup)
-- agar dua sesi yang menutup bersamaan terserialisasi.
SELECT * FROM group_relay_slots WHERE id = $1 AND group_id = $2 FOR UPDATE;

-- name: MarkRelaySlotDone :one
-- Penulis status 'done' satu-satunya (BR-GROUP-11): porsi baru tuntas bila
-- sesi baca tervalidasi menutup SELURUH ayat porsi. Atomik & idempoten —
-- porsi yang sudah 'done' tak disentuh, jadi pemanggilan ulang aman.
--
-- 'missed' ikut disertakan: porsi lewat tenggat masih dipegang pemilik aslinya
-- (open_for_relay tak melepas assignee) dan pemilik itu TETAP boleh menuntaskan
-- lewat POST sesi — sampai ada yang men-take. Tanpa 'missed' di sini, porsi
-- lewat tenggat yang berhasil dibaca sampai akhir tak pernah berubah jadi
-- 'done', sehingga mobile terus menyajikannya sebagai "bisa dibaca" dan
-- menyimpan ulang memicu validasi kelanjutan posisi.
--
-- open_for_relay ikut di-set false: porsi 'done' tak pernah bisa diambil lagi.
-- Tanpa ini, porsi 'missed' yang sudah open lalu dituntaskan akan tertinggal
-- open_for_relay=true (status done + open) — bocor ke response relay-slots
-- ?status=open dan tombol "Ambil" pada porsi yang sudah selesai.
UPDATE group_relay_slots
SET status = 'done', completed_at = now(), open_for_relay = false, updated_at = now()
WHERE id = $1 AND group_id = $2 AND status IN ('scheduled', 'taken', 'missed')
RETURNING *;

-- name: InsertGroupReadingSession :one
-- Sesi baca anggota grup. scope='group', terikat group_id + relay_slot_id,
-- tanpa schedule_id (porsi relay bukan plan_schedules). BR-GROUP-12.
INSERT INTO reading_sessions (
    id, scope, group_id, relay_slot_id, schedule_id, start_position, end_position,
    started_at, ended_at, duration_seconds, request_id, reading_source, created_at
) VALUES (
    $1, 'group', $2, $3, NULL, $4, $5, $6, $7, $8, $9, $10, now()
)
RETURNING *;

-- name: FindGroupReadingSessionsByGroup :many
-- Riwayat sesi baca grup, seluruh anggota (consent disaring di usecase).
SELECT *
FROM reading_sessions
WHERE group_id = $1
ORDER BY started_at ASC, created_at ASC;

-- name: FindGroupReadingSessionsByGroupRange :many
-- Sesi baca grup dalam rentang waktu [started_at), dipakai analitik grup
-- (prayer distribution, aktivitas mingguan, calendar) supaya tidak menarik
-- seluruh sesi sejak grup berdiri. `started_at` NOT NULL di schema.
SELECT *
FROM reading_sessions
WHERE group_id = $1
  AND started_at >= $2::timestamptz
  AND started_at <  $3::timestamptz
ORDER BY started_at ASC, created_at ASC;

-- name: FindGroupReadingSessionsBySlot :many
-- Sesi satu porsi relay, urut waktu. Dipakai validasi kelanjutan posisi:
-- startPosition sesi baru harus ≥ akhir sesi sebelumnya untuk porsi ini.
SELECT *
FROM reading_sessions
WHERE group_id = $1 AND relay_slot_id = $2
ORDER BY started_at ASC, created_at ASC;

-- name: ListMemberReadings :many
SELECT s.id, s.assignee_id, s.day_number, s.scheduled_date, s.slot_start, s.slot_end,
       s.start_surah, s.start_ayah, s.end_surah, s.end_ayah, s.status,
       s.completed_at
FROM group_relay_slots s
WHERE s.group_id = $1 AND s.assignee_id = ANY($2::uuid[])
ORDER BY s.scheduled_date ASC, s.slot_start ASC NULLS FIRST;

-- ---------------------------------------------------------------------------
-- Invites
-- ---------------------------------------------------------------------------

-- name: CreateGroupInvite :one
INSERT INTO group_invites (group_id, code, token_hash, expires_at)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: FindActiveInviteByGroup :one
SELECT * FROM group_invites
WHERE group_id = $1
ORDER BY created_at DESC
LIMIT 1;

-- name: FindInviteByCode :one
SELECT * FROM group_invites WHERE code = $1;

-- name: CloseGroupInvite :one
UPDATE group_invites
SET is_closed = true, closed_at = now()
WHERE id = $1 AND is_closed = false
RETURNING *;

-- name: ReopenGroupInvite :one
UPDATE group_invites
SET is_closed = false, closed_at = NULL
WHERE id = $1 AND is_closed = true
RETURNING *;

-- ---------------------------------------------------------------------------
-- User search (invite manual)
-- ---------------------------------------------------------------------------

-- name: SearchUsersForInvite :many
-- Kandidat undang manual. Dikecualikan: pemanggil + ID yang diminta klien, DAN
-- pengguna yang sedang menempati slot grup aktif (satu grup aktif per pengguna,
-- §1) — mereka tak akan bisa bergabung, jadi jangan ditawarkan.
--
-- Memakai active_slot, bukan membership_status: anggota grup completed tetap
-- berstatus 'active' demi roster/progres, tetapi active_slot=false sehingga
-- mereka sudah bebas bergabung dengan grup baru.
SELECT u.id, u.name, u.image
FROM users u
WHERE u.name ILIKE '%' || sqlc.arg('query') || '%'
  AND u.id <> ALL(sqlc.arg('exclude_ids')::uuid[])
  AND NOT EXISTS (
      SELECT 1 FROM group_members m
      WHERE m.user_id = u.id AND m.membership_status = 'active' AND m.active_slot
  )
ORDER BY u.name ASC
LIMIT sqlc.arg('limit');

-- ---------------------------------------------------------------------------
-- Analytics (collective progress points & member contributions)
-- ---------------------------------------------------------------------------

-- name: ListGroupProgressPoints :many
SELECT scheduled_date,
       count(*) FILTER (WHERE status = 'done') AS done
FROM group_relay_slots
WHERE group_id = $1 AND scheduled_date >= $2 AND scheduled_date <= $3
GROUP BY scheduled_date
ORDER BY scheduled_date ASC;

-- name: CountRelaySlotsSummary :one
-- Satu baris agregat SELURUH grup (bukan per halaman): total porsi, yang sudah
-- 'done', dan yang terbuka untuk relay. Dipakai header papan giliran ("X bagian ·
-- Y selesai"); sengaja TIDAK mengikuti filter papan (status/date/mine).
SELECT
    count(*)::bigint AS total,
    count(*) FILTER (WHERE status = 'done')::bigint AS done,
    count(*) FILTER (WHERE open_for_relay)::bigint AS open
FROM group_relay_slots
WHERE group_id = $1;

-- ---------------------------------------------------------------------------
-- History (groups the user participated in, other than the active one)
-- ---------------------------------------------------------------------------

-- name: ListGroupHistoryForUser :many
SELECT g.*, m.membership_status, m.role AS member_role
FROM group_members m
JOIN khatam_groups g ON g.id = m.group_id
WHERE m.user_id = $1
  AND (m.membership_status = 'left' OR g.status IN ('completed', 'archived'))
ORDER BY g.updated_at DESC;

-- name: FindGroupHistoryForUser :one
SELECT g.*, m.membership_status, m.role AS member_role
FROM group_members m
JOIN khatam_groups g ON g.id = m.group_id
WHERE m.user_id = $1 AND g.id = $2;

-- name: ListGroupMembersAll :many
-- Semua anggota yang pernah ikut (aktif maupun keluar), untuk layar Detail
-- riwayat (§6.16). Urut roster (joined_at), bukan peringkat (BR-GROUP-3).
-- Undangan pending dikecualikan: yang belum di-ACC bukan peserta.
SELECT m.user_id, u.name, m.role, m.progress_visible, m.membership_status, m.joined_at
FROM group_members m
JOIN users u ON u.id = m.user_id
WHERE m.group_id = $1 AND m.membership_status <> 'pending'
ORDER BY m.joined_at ASC;

-- ---------------------------------------------------------------------------
-- Batch varian untuk tab riwayat (hindari N+1: satu query untuk banyak grup).
-- Semuanya membawa group_id + ORDER BY group_id ... agar hasilnya bisa
-- dikelompokkan di memori tanpa mengubah urutan di dalam tiap grup.
-- ---------------------------------------------------------------------------

-- name: ListActiveMemberRowsByGroupIDs :many
-- Roster aktif + pending untuk BANYAK grup sekaligus. Bentuk kolom mengikuti
-- ListActiveMemberRows supaya mapping-nya sama.
SELECT m.group_id, m.id, m.user_id, m.role, m.progress_visible, m.membership_status,
       m.joined_at, m.invited_at, m.left_at, u.name AS display_name,
       u.image AS display_image
FROM group_members m
JOIN users u ON u.id = m.user_id
WHERE m.group_id = ANY(sqlc.arg('group_ids')::uuid[])
  AND m.membership_status IN ('active', 'pending')
ORDER BY m.group_id, m.joined_at ASC;

-- name: ListGroupMembersAllByGroupIDs :many
-- Semua anggota yang pernah ikut (aktif + keluar) untuk BANYAK grup, untuk kartu
-- riwayat. Bentuk kolom mengikuti ListGroupMembersAll.
SELECT m.group_id, m.user_id, u.name, m.role, m.progress_visible,
       m.membership_status, m.joined_at
FROM group_members m
JOIN users u ON u.id = m.user_id
WHERE m.group_id = ANY(sqlc.arg('group_ids')::uuid[])
  AND m.membership_status <> 'pending'
ORDER BY m.group_id, m.joined_at ASC;

-- name: ListRelaySlotsByGroupIDs :many
-- Seluruh porsi untuk BANYAK grup sekaligus (dipakai progres per-anggota pada
-- kartu riwayat).
SELECT * FROM group_relay_slots
WHERE group_id = ANY(sqlc.arg('group_ids')::uuid[])
ORDER BY group_id, day_number ASC, slot_start ASC NULLS FIRST, start_surah, start_ayah;

-- name: CountRelaySlotsByStatusForGroupIDs :many
-- Jumlah porsi per status untuk BANYAK grup, satu query. Melayani sekaligus
-- total porsi dan porsi tuntas pada kartu riwayat.
SELECT group_id, status, count(*) AS total
FROM group_relay_slots
WHERE group_id = ANY(sqlc.arg('group_ids')::uuid[])
GROUP BY group_id, status;
