package repository

import (
	"context"
	"time"

	grouventity "qurafy-services/internal/group/entity"
)

// GroupRecord adalah view persistence sebuah grup untuk keputusan usecase
// (memuat field yang tidak muncul di payload, seperti host, timezone, status).
type GroupRecord = groupRecord

// MemberRecord adalah view persistence seorang anggota.
type MemberRecord = memberRecord

// RelaySlotRecord adalah view persistence satu porsi estafet.
type RelaySlotRecord = relaySlotRecord

// RelaySlotListFilter menyatukan filter papan giliran berpaginasi (§3.20.4).
// Semua field opsional; nol-value berarti "tanpa filter" — jadi filter kosong
// mereproduksi perilaku lama (seluruh papan, urut terlama → terbaru).
type RelaySlotListFilter struct {
	// Status menyaring kolom status ('scheduled'|'taken'|'done'|'missed');
	// nil = semua status.
	Status *string
	// OnDate menyaring porsi tepat pada satu tanggal giliran; nil = semua tanggal.
	OnDate *time.Time
	// OpenOnly membatasi ke porsi terbuka (open_for_relay), terlepas dari assignee.
	OpenOnly bool
	// MineUserID membatasi ke porsi yang MASIH dipegang user ini (assignee_id),
	// untuk filter "Bagian saya". String kosong = tanpa filter.
	MineUserID string
	// NewestFirst membalik urutan menjadi terbaru → terlama. false (bawaan) =
	// terlama → terbaru, sesuai urutan papan sejak awal.
	NewestFirst bool
	// ViewerID + ExcludePastMineBefore bekerja berpasangan: bila keduanya diset,
	// porsi LAMPAU (scheduled_date < ExcludePastMineBefore) yang MASIH dipegang
	// ViewerID disembunyikan dari hasil & total. Dipakai papan "terbuka"
	// (?status=open): porsi lampau milik pemanggil sudah tampil di Giliranku,
	// jadi tak perlu "dibantu sendiri". Porsi lampau TANPA pemegang atau milik
	// orang lain TETAP tampil — merekalah yang bisa membantunya. Karena aturannya
	// bergantung pemanggil, pengecualian dikerjakan DI QUERY (bukan setelah fetch)
	// agar pagination.totalItems tetap akurat. nol-value = tanpa pengecualian.
	ViewerID              string
	ExcludePastMineBefore *time.Time
}

// RelaySlotUpdate adalah satu perubahan porsi saat rekalkulasi komposisi.
type RelaySlotUpdate = relaySlotUpdate

// MemberReadingStats adalah agregat bacaan satu anggota: total porsi dipegang,
// porsi tuntas, dan jumlah ayat dibaca. Satu baris per pemegang porsi — dipakai
// rincian analitik (contributions) tanpa menarik seluruh papan.
type MemberReadingStats struct {
	AssigneeID string
	Taken      int
	Done       int
	VersesRead int
}

// InviteRecord adalah view persistence satu undangan.
type InviteRecord = inviteRecord

// MemberRow adalah anggota + nama tampil untuk payload.
type MemberRow = memberRow

// PendingInviteRow adalah satu undangan pending + konteks grup/host (§6.17).
type PendingInviteRow = pendingInviteRow

// PendingMemberRow adalah anggota yang diundang tapi belum menekan Terima (ACC).
// Dipakai saat start grup untuk memberi tahu host siapa yang masih pending.
type PendingMemberRow = pendingMemberRow

// GroupRepository adalah akses storage untuk grup khatam.
type GroupRepository interface {
	Create(ctx context.Context, hostUserID, name string, mode grouventity.GroupMode, timezone string, startDate, targetDate time.Time, isScheduled bool) (GroupRecord, error)
	FindByID(ctx context.Context, id string) (GroupRecord, bool, error)
	// LockForUpdate membaca grup dengan row lock, dipakai saat cek kuota/join
	// agar cap anggota atomik (GROUP_FULL).
	LockForUpdate(ctx context.Context, id string) (GroupRecord, bool, error)
	CountActiveHostedBy(ctx context.Context, userID string) (int, error)
	Start(ctx context.Context, id string) (GroupRecord, bool, error)
	UpdateIdentity(ctx context.Context, id string, name *string, targetDate *time.Time) (GroupRecord, error)
	SetStatus(ctx context.Context, id string, status grouventity.GroupStatus) error
	TouchActivity(ctx context.Context, id string) error
	ListIdleActive(ctx context.Context, before time.Time, limit int) ([]GroupRecord, error)
	// ListActiveStartedGroups mengembalikan grup yang sedang berjalan (active +
	// is_started), sumber scan group job notifikasi (group-notifications.md §11.2).
	ListActiveStartedGroups(ctx context.Context, limit int) ([]GroupRecord, error)
	// CompleteIfFinished menandai grup 'completed' bila seluruh porsinya sudah
	// 'done' dan grup masih 'active'. Transisi sekali jalan: nilai kedua true
	// hanya pada pemanggilan yang benar-benar mengubah status (E0,
	// khatam-group.md §10.4) — dipakai sebagai penanda "baru saja selesai".
	CompleteIfFinished(ctx context.Context, id string) (bool, error)
	// Delete menghapus grup secara permanen. Anggota, porsi relay, dan undangan
	// ikut terhapus lewat ON DELETE CASCADE. bool false = grup tidak ada.
	Delete(ctx context.Context, id string) (bool, error)
}

// MemberRepository adalah akses storage untuk keanggotaan grup.
type MemberRepository interface {
	Create(ctx context.Context, groupID, userID string, role grouventity.MemberRole, progressVisible bool) (MemberRecord, error)
	// CreatePending menambah undangan pending (belum jadi anggota aktif).
	CreatePending(ctx context.Context, groupID, userID string, progressVisible bool, invitedAt time.Time) (MemberRecord, error)
	FindActiveByUser(ctx context.Context, userID string) (MemberRecord, bool, error)
	Find(ctx context.Context, groupID, userID string) (MemberRecord, bool, error)
	ListActive(ctx context.Context, groupID string) ([]MemberRow, error)
	// ListActiveByGroupIDs mengambil roster BANYAK grup dalam satu query, lalu
	// mengelompokkannya per group_id. Tab riwayat memakainya agar jumlah query
	// tidak tumbuh mengikuti jumlah grup (N+1). Daftar kosong = map kosong,
	// tanpa menyentuh database.
	ListActiveByGroupIDs(ctx context.Context, groupIDs []string) (map[string][]MemberRow, error)
	CountActive(ctx context.Context, groupID string) (int, error)
	SetVisibility(ctx context.Context, groupID, userID string, visible bool) error
	Leave(ctx context.Context, groupID, userID string) error
	PromoteOldestToHost(ctx context.Context, groupID string) error
	ReassignHost(ctx context.Context, groupID, newHostUserID string) error
	ListActiveUserIDs(ctx context.Context, groupID string) ([]string, error)
	// ListActiveUserIDsExcept mengembalikan anggota aktif kecuali satu user.
	// Dipakai fan-out "anggota baru bergabung" (§10.3) yang mengecualikan anggota
	// baru — exclude dilakukan di database, bukan dengan menarik semua ID lalu
	// memfilter di memori.
	ListActiveUserIDsExcept(ctx context.Context, groupID, excludeUserID string) ([]string, error)
	// ListActiveUserIDsAmong, dari sekumpulan kandidat, mengembalikan yang SEDANG
	// aktif di grup mana pun. Dipakai autoJoin create: kandidat yang sudah punya
	// grup aktif dilewati (satu grup aktif per pengguna, §1).
	ListActiveUserIDsAmong(ctx context.Context, userIDs []string) ([]string, error)
	// ListPendingInvitations mengembalikan undangan pending pemanggil yang belum
	// kedaluwarsa (invited_at > before).
	ListPendingInvitations(ctx context.Context, userID string, before time.Time) ([]PendingInviteRow, error)
	// AcceptPending mengubah pending → active. bool false = tak ada baris pending
	// (sudah diterima/ditolak/kedaluwarsa). Atomik.
	AcceptPending(ctx context.Context, groupID, userID string) (MemberRecord, bool, error)
	// RejectPending menandai pending → left. Dipakai juga saat menolak.
	RejectPending(ctx context.Context, groupID, userID string) error
	// ExpirePending menandai semua undangan pending yang lewat tenggat → left.
	ExpirePending(ctx context.Context, before time.Time) error
	// ListPending mengembalikan anggota pending (belum ACC) sebuah grup + nama &
	// gambar tampil. Dipakai start grup untuk memberi tahu host siapa yang belum.
	ListPending(ctx context.Context, groupID string) ([]PendingMemberRow, error)
}

// RelaySlotRepository adalah akses storage untuk porsi estafet.
type RelaySlotRepository interface {
	CreateMany(ctx context.Context, groupID string, slots []RelaySlotRecord) error
	ListByGroup(ctx context.Context, groupID string) ([]RelaySlotRecord, error)
	// ListByGroupIDs & CountsByStatusForGroupIDs adalah varian batch untuk tab
	// riwayat: satu query untuk banyak grup, dikelompokkan per group_id. Daftar
	// kosong = map kosong, tanpa menyentuh database.
	//
	// Catatan: progres per-anggota TIDAK lagi lewat ListByGroupIDs — tab riwayat
	// memakai ProgressByAssigneeForGroupIDs (agregat per pemegang porsi). Varian
	// ini tetap ada untuk kebutuhan lain yang benar-benar butuh barisnya.
	ListByGroupIDs(ctx context.Context, groupIDs []string) (map[string][]RelaySlotRecord, error)
	CountsByStatusForGroupIDs(ctx context.Context, groupIDs []string) (map[string]map[grouventity.RelaySlotStatus]int, error)
	// ListPaged mengembalikan porsi satu halaman. Filter dikerjakan DI QUERY
	// (bukan setelah fetch) supaya paginasi & total akurat. Lihat
	// RelaySlotListFilter untuk arti tiap filter.
	ListPaged(ctx context.Context, groupID string, filter RelaySlotListFilter, limit, offset int) ([]RelaySlotRecord, int, error)
	// CountSummary mengembalikan agregat SELURUH grup (total porsi, yang 'done',
	// yang terbuka) lewat satu query — dipakai header papan giliran. Tak mengikuti
	// filter papan (status/date/mine).
	CountSummary(ctx context.Context, groupID string) (grouventity.RelaySlotsSummary, error)
	FindByID(ctx context.Context, groupID, slotID string) (RelaySlotRecord, bool, error)
	// Take mengklaim porsi secara atomik. bool false = sudah diambil orang lain.
	Take(ctx context.Context, groupID, slotID, userID string) (RelaySlotRecord, bool, error)
	ListOpen(ctx context.Context, groupID string, limit int) ([]RelaySlotRecord, error)
	// ListSlotHoldersByGroup mengembalikan peta slotID → assigneeID untuk porsi
	// satu grup yang PUNYA pemegang. Dipakai GroupSessionHistory untuk
	// mengatribusikan sesi ke anggotanya tanpa menarik seluruh kolom porsi —
	// hanya id + assignee, dan filter assignee_id IS NOT NULL di database.
	ListSlotHoldersByGroup(ctx context.Context, groupID string) (map[string]string, error)
	// ListMyPendingOnOrBefore mengembalikan porsi MILIK satu anggota yang belum
	// 'done' dan tanggalnya <= before (hari ini), urut paling terlambat dulu.
	// Sumber MySlots; filter assignee dikerjakan di query.
	ListMyPendingOnOrBefore(ctx context.Context, groupID, assigneeID string, before time.Time) ([]RelaySlotRecord, error)
	// ListBoardOnOrAfter mengembalikan porsi MILIK ORANG LAIN (bukan viewerID)
	// yang belum 'done' bertanggal >= onOrAfter (hari ini), urut kronologis,
	// dibatasi limit. Sumber potongan papan giliran Detail; porsi pemanggil
	// dikecualikan di query agar kuota tidak dipenuhi gilirannya sendiri.
	ListBoardOnOrAfter(ctx context.Context, groupID, viewerID string, onOrAfter time.Time, limit int) ([]RelaySlotRecord, error)
	// ListMyUpcomingAfter mengembalikan porsi MILIK satu anggota, belum 'done',
	// bertanggal > after, urut kronologis, dibatasi limit. Pelengkap papan saat
	// giliran grup kurang; filter assignee dikerjakan di query.
	ListMyUpcomingAfter(ctx context.Context, groupID, assigneeID string, after time.Time, limit int) ([]RelaySlotRecord, error)
	// ListSlotsScheduledOnDate mengembalikan porsi satu grup yang terjadwal pada
	// tanggal tertentu dan belum tuntas, dengan pemegang (assignee) — sumber scan
	// "giliran hari ini" (group-notifications.md §10.1).
	ListSlotsScheduledOnDate(ctx context.Context, groupID string, onDate time.Time) ([]RelaySlotRecord, error)
	// ListOverdueSlotsBefore mengembalikan porsi satu grup yang sudah lewat
	// tanggalnya dan belum tuntas — sumber scan "porsi dibuka untuk relay"
	// (group-notifications.md §10.2).
	ListOverdueSlotsBefore(ctx context.Context, groupID string, before time.Time) ([]RelaySlotRecord, error)
	CountOpen(ctx context.Context, groupID string) (int, error)
	// CountOpenForViewer menghitung porsi terbuka yang "bisa DIBANTU" viewer:
	// porsi terbuka, KECUALI porsi lampau (scheduled_date < before) yang masih
	// dipegang viewer sendiri. `before` = hari ini di zona host. Cermin persis
	// papan ?status=open, jadi badge (openRelayCount) & daftar tak pernah beda.
	// Untuk angka total grup (analitik/notifikasi) pakai CountOpen.
	CountOpenForViewer(ctx context.Context, groupID, viewerID string, before time.Time) (int, error)
	// ExistsOpenAfter melaporkan apakah ada porsi terbuka (open_for_relay) pada
	// tanggal > after — cermin hasOpenFutureSlot (§6.6b), sumber flag
	// canRegenerateRelay. Satu boolean lewat EXISTS, bukan tarikan papan.
	ExistsOpenAfter(ctx context.Context, groupID string, after time.Time) (bool, error)
	// SettleRelayDeadlines menandai porsi lewat hari giliran sebagai 'missed'
	// sekaligus membukanya untuk relay (BR-GROUP-9), dalam SATU statement atomik.
	// Idempoten: porsi done/taken dan yang sudah settle tak disentuh. Menutup
	// celah versi dua-statement (MarkPastMissed + OpenMissed terpisah) di mana
	// porsi 'missed' bisa belum sempat di-open.
	SettleRelayDeadlines(ctx context.Context, groupID string, before time.Time) error
	// OpenSlotsByAssignee melepas & membuka porsi yang belum selesai milik satu
	// anggota (mis. anggota keluar, §3.A.4). Porsi 'done' tak disentuh (historis);
	// porsi 'scheduled'/'taken'/'missed' dilepas assignee-nya dan dibuka untuk relay.
	OpenSlotsByAssignee(ctx context.Context, groupID, assigneeID string) error
	// ReassignRemaining menulis ulang porsi yang belum selesai setelah komposisi
	// grup berubah (BR-GROUP-10). Atomik: seluruh update dalam satu transaksi
	// supaya papan tidak pernah memperlihatkan pembagian separuh jalan.
	ReassignRemaining(ctx context.Context, groupID string, updates []RelaySlotUpdate) error
	// ReplaceFutureSlots membangun ulang grid porsi untuk SELURUH tanggal setelah
	// afterDate: menghapus porsi belum-selesai di rentang itu lalu menyisipkan
	// newSlots, semuanya dalam satu transaksi. Porsi 'done' dan porsi pada/sebelum
	// afterDate tidak disentuh; porsi 'scheduled' & 'taken' masa depan dihapus
	// (slot masa depan belum punya bacaan berjalan). Dipakai saat jumlah anggota
	// berubah sehingga jumlah porsi per hari harus mengikuti komposisi terkini
	// (BR-GROUP-10).
	ReplaceFutureSlots(ctx context.Context, groupID string, afterDate time.Time, newSlots []RelaySlotRecord) error
	CountByStatus(ctx context.Context, groupID string) (map[grouventity.RelaySlotStatus]int, error)
	// CountHeldByStatus menghitung progres PRIBADI satu anggota di database:
	// berapa porsi yang pernah/sedang dipegangnya dan berapa yang sudah 'done'.
	// Satu baris hasil, bukan daftar porsi — biaya tetap walau grup punya
	// ribuan porsi (dipakai myProgressPercent di response POST sesi).
	//
	// total = 0 berarti anggota belum pernah memegang porsi (pemanggil
	// menerjemahkannya menjadi null, bukan 0).
	CountHeldByStatus(ctx context.Context, groupID, assigneeID string) (total, done int, err error)
	// ProgressByAssignee menghitung progres SELURUH anggota satu grup dalam satu
	// agregat: satu baris per pemegang porsi (kunci = userID), berisi persentase
	// porsi tuntas. Anggota yang belum pernah memegang porsi TIDAK ada di peta,
	// sehingga pemanggil mengirim null (bukan 0) untuknya — sama dengan
	// progressByUser, tapi tanpa menarik seluruh papan.
	ProgressByAssignee(ctx context.Context, groupID string) (map[string]int, error)
	// ProgressByAssigneeForGroupIDs adalah varian batch ProgressByAssignee untuk
	// BANYAK grup, dikelompokkan per group_id. Daftar kosong = map kosong, tanpa
	// menyentuh database.
	ProgressByAssigneeForGroupIDs(ctx context.Context, groupIDs []string) (map[string]map[string]int, error)
	// MemberReadingStats mengembalikan agregat bacaan SELURUH anggota satu grup
	// (total/done/ayat per pemegang porsi) dalam satu query — sumber contributions
	// & memberDetails tanpa menarik seluruh papan.
	MemberReadingStats(ctx context.Context, groupID string) (map[string]MemberReadingStats, error)
	// ListDoneDates mengembalikan tanggal unik dengan ≥1 porsi tuntas, urut naik —
	// sumber rentetan (streak) tanpa menarik seluruh papan.
	ListDoneDates(ctx context.Context, groupID string) ([]time.Time, error)
	// CountDoneAndEarliest mengembalikan jumlah porsi tuntas + tanggal tuntas
	// paling awal — sumber rata-rata porsi/hari tanpa menarik seluruh papan.
	CountDoneAndEarliest(ctx context.Context, groupID string) (done int, earliest time.Time, err error)
	ListReadingsByAssignees(ctx context.Context, groupID string, assignees []string) ([]RelaySlotRecord, error)
	ListProgressPoints(ctx context.Context, groupID string, from, to time.Time) ([]ProgressPointRecord, error)
	// MarkDone menandai porsi tuntas (BR-GROUP-11). Atomik & idempoten: porsi
	// berstatus scheduled|taken|missed yang diubah; bool false bila porsi tak
	// ada atau sudah tuntas (pemanggilan ulang aman). 'missed' disertakan karena
	// porsi lewat tenggat masih dipegang pemilik aslinya dan boleh dituntaskan
	// lewat POST sesi sampai ada yang men-take. open_for_relay ikut di-set false:
	// porsi tuntas tak pernah bisa diambil lagi.
	MarkDone(ctx context.Context, groupID, slotID string) (RelaySlotRecord, bool, error)
	// FindByIDForUpdate membaca porsi dengan row lock, dipakai saat menutup.
	FindByIDForUpdate(ctx context.Context, groupID, slotID string) (RelaySlotRecord, bool, error)
}

// SessionRecord adalah view persistence satu sesi baca grup.
type SessionRecord struct {
	ID              string
	GroupID         string
	SlotID          string
	Start           *grouventity.VersePosition
	End             *grouventity.VersePosition
	StartedAt       time.Time
	EndedAt         *time.Time
	DurationSeconds int
	RequestID       *string
	CreatedAt       time.Time
}

// SessionRepository adalah akses storage sesi baca grup (scope='group').
type SessionRepository interface {
	Create(ctx context.Context, session SessionRecord) (SessionRecord, error)
	FindByGroup(ctx context.Context, groupID string) ([]SessionRecord, error)
	// FindByGroupRange mengembalikan sesi grup dalam rentang [from, to) pada
	// started_at — dipakai analitik grup agar tak menarik seluruh sesi sejak
	// grup berdiri.
	FindByGroupRange(ctx context.Context, groupID string, from, to time.Time) ([]SessionRecord, error)
	FindBySlot(ctx context.Context, groupID, slotID string) ([]SessionRecord, error)
}

// ProgressPointRecord adalah satu titik progres kolektif harian.
type ProgressPointRecord struct {
	Date string
	Done int
}

// InviteRepository adalah akses storage untuk undangan.
type InviteRepository interface {
	Create(ctx context.Context, groupID, code, tokenHash string, expiresAt time.Time) (InviteRecord, error)
	FindLatestByGroup(ctx context.Context, groupID string) (InviteRecord, bool, error)
	FindByCode(ctx context.Context, code string) (InviteRecord, bool, error)
	Close(ctx context.Context, inviteID string) (InviteRecord, bool, error)
	Reopen(ctx context.Context, inviteID string) (InviteRecord, bool, error)
}

// UserSearchRepository mencari pengguna untuk undang manual.
type UserSearchRepository interface {
	SearchForInvite(ctx context.Context, query string, excludeIDs []string, limit int) ([]UserSearchRecord, error)
}

// HistoryRepository membaca riwayat grup yang pernah diikuti pemanggil.
type HistoryRepository interface {
	ListHistoryForUser(ctx context.Context, userID string) ([]HistoryRow, error)
	FindHistoryForUser(ctx context.Context, groupID, userID string) (HistoryRow, bool, error)
	ListHistoryMembers(ctx context.Context, groupID string) ([]MemberRow, error)
	// ListHistoryMembersByGroupIDs mengembalikan semua anggota (aktif + keluar)
	// untuk BANYAK grup, dikelompokkan per group_id. Kartu riwayat memakainya
	// untuk menghitung memberCount tanpa satu query per grup (N+1). Daftar
	// kosong = map kosong, tanpa menyentuh database.
	ListHistoryMembersByGroupIDs(ctx context.Context, groupIDs []string) (map[string][]MemberRow, error)
}

// HistoryRow adalah satu grup riwayat + status keanggotaan pemanggil.
type HistoryRow struct {
	GroupID          string
	Group            GroupRecord
	MembershipStatus grouventity.MembershipStatus
	MemberRole       grouventity.MemberRole
}

// UserSearchRecord adalah satu hasil pencarian pengguna.
type UserSearchRecord struct {
	ID   string
	Name string
	// Image adalah URL foto profil kandidat, nil bila tak ada. Klien memakainya
	// untuk avatar di daftar undang manual.
	Image *string
}

// GroupTx adalah operasi grup yang harus berjalan dalam satu transaksi (mis.
// pembuatan grup + anggota host pertama + porsi awal, atau join + cap atomik).
type GroupTx interface {
	CreateGroup(ctx context.Context, hostUserID, name string, mode grouventity.GroupMode, timezone string, startDate, targetDate time.Time, isScheduled bool) (GroupRecord, error)
	CreateMember(ctx context.Context, groupID, userID string, role grouventity.MemberRole, progressVisible bool) (MemberRecord, error)
	CreateRelaySlots(ctx context.Context, groupID string, slots []RelaySlotRecord) error
	LockGroup(ctx context.Context, id string) (GroupRecord, bool, error)
	// StartGroup menandai grup mulai (is_started=true) sekaligus menggeser
	// start_date ke hari ini. bool false = sudah mulai sebelumnya.
	StartGroup(ctx context.Context, id string, startDate time.Time) (GroupRecord, bool, error)
	// CountActiveTx menghitung anggota aktif DI DALAM transaksi, supaya cap
	// keanggotaan atomik terhadap row lock grup (GROUP_FULL, §5.2).
	CountActiveTx(ctx context.Context, groupID string) (int, error)
	// FindMembershipTx membaca keanggotaan (status apa pun) di dalam transaksi.
	FindMembershipTx(ctx context.Context, groupID, userID string) (MemberRecord, bool, error)
	// AcceptPendingTx mengubah undangan pending → aktif di dalam transaksi
	// (dipakai join via kode agar tidak menabrak baris pending yang sudah ada).
	AcceptPendingTx(ctx context.Context, groupID, userID string) (MemberRecord, bool, error)
	// ReactivateLeftTx mengangkat keanggotaan 'left' → 'active' memakai baris
	// yang sama di dalam transaksi (dipakai join via kode saat pengguna pernah
	// keluar agar tidak menabrak UNIQUE(group_id, user_id)).
	ReactivateLeftTx(ctx context.Context, groupID, userID string) (MemberRecord, bool, error)
	// DeletePendingTx menghapus PERMANEN baris anggota pending (belum ACC) sebuah
	// grup di dalam transaksi (force start). Mengembalikan jumlah baris terhapus.
	DeletePendingTx(ctx context.Context, groupID string) (int, error)
}

// TxManager membuka transaksi untuk operasi lintas tabel.
type TxManager interface {
	RunInTx(ctx context.Context, fn func(GroupTx) error) error
}
