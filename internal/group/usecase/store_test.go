package usecase

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
)

// memStore adalah implementasi in-memory seluruh port repository grup. Dipakai
// tes usecase untuk menguji aturan end-to-end tanpa database: atomisitas join,
// privasi consent, rekalkulasi porsi, dan turunan status riwayat.
type memStore struct {
	mu       sync.Mutex
	groups   map[string]repository.GroupRecord
	members  map[string][]repository.MemberRow // groupID → members
	users    map[string]string                 // userID → display name
	images   map[string]string                 // userID → URL foto profil (boleh absen)
	slots    map[string][]repository.RelaySlotRecord
	sessions map[string][]repository.SessionRecord // groupID → sessions
	invites  map[string]repository.InviteRecord
	history  map[string][]string // userID → groupIDs (riwayat)

	// listSlotsErr, bila diisi, membuat ListByGroup gagal. Dipakai untuk menguji
	// jalur best-effort: rekalkulasi porsi yang gagal tidak boleh menggagalkan
	// aksi pemanggil, tetapi harus tercatat.
	listSlotsErr error

	// failSlotsOnce, bila true, membuat ListByGroup gagal TEPAT SEKALI lalu
	// kembali normal. Berguna ketika hanya satu pemanggil spesifik (misalnya
	// rekalkulasi porsi) yang harus gagal, sementara pemanggil lain di alur yang
	// sama (misalnya penyusunan tampilan grup) tetap berjalan.
	failSlotsOnce bool

	// countHeldErr, bila diisi, membuat CountHeldByStatus (agregat progres
	// pribadi) gagal. Dipakai menguji jalur best-effort myProgressPercent.
	countHeldErr error

	// progressErr, bila diisi, membuat ProgressByAssignee (agregat progres
	// per-anggota untuk roster) gagal. Dipakai menguji jalur error roster.
	progressErr error

	// readCalls menghitung berapa kali tiap method BACA dipanggil. Dipakai tes
	// regresi N+1: jumlah panggilan tidak boleh tumbuh mengikuti jumlah grup.
	// Hanya method baca yang dicatat, supaya hitungannya mencerminkan round-trip
	// query pada jalur riwayat.
	readCalls map[string]int

	seq int
}

// recordCall menambah hitungan satu method baca. Aman dipanggil berkali-kali.
func (m *memStore) recordCall(method string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.readCalls == nil {
		m.readCalls = map[string]int{}
	}
	m.readCalls[method]++
}

// totalReadCalls menjumlahkan seluruh panggilan method baca yang tercatat.
func (m *memStore) totalReadCalls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	total := 0
	for _, n := range m.readCalls {
		total += n
	}
	return total
}

// resetReadCalls mengosongkan hitungan, dipakai untuk memisahkan pengukuran
// antar-skenario dalam satu tes.
func (m *memStore) resetReadCalls() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.readCalls = map[string]int{}
}

// readCall mengembalikan berapa kali satu method baca dipanggil. Dipakai tes
// regresi N+1 yang menargetkan satu method tertentu (mis. FindByGroup sesi),
// bukan total seluruh round-trip. Diambil di bawah mutex karena recordCall
// menulis dari goroutine yang sama dengan pembacaan.
func (m *memStore) readCall(method string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.readCalls[method]
}

func newMemStore() *memStore {
	return &memStore{
		groups:   map[string]repository.GroupRecord{},
		members:  map[string][]repository.MemberRow{},
		users:    map[string]string{},
		images:   map[string]string{},
		slots:    map[string][]repository.RelaySlotRecord{},
		sessions: map[string][]repository.SessionRecord{},
		invites:  map[string]repository.InviteRecord{},
		history:  map[string][]string{},
	}
}

func (m *memStore) nextID(prefix string) string {
	m.seq++
	return prefix + "-" + itoa(m.seq)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}

// --- GroupRepository ---

func (m *memStore) FindByID(ctx context.Context, id string) (repository.GroupRecord, bool, error) {
	rec, ok := m.groups[id]
	return rec, ok, nil
}

func (m *memStore) LockForUpdate(ctx context.Context, id string) (repository.GroupRecord, bool, error) {
	return m.FindByID(ctx, id)
}

func (m *memStore) CountActiveHostedBy(ctx context.Context, userID string) (int, error) {
	count := 0
	for _, g := range m.groups {
		if g.HostUserID == userID && g.Status == grouventity.GroupStatusActive {
			count++
		}
	}
	return count, nil
}

func (m *memStore) Start(ctx context.Context, id string) (repository.GroupRecord, bool, error) {
	rec, ok := m.groups[id]
	if !ok || rec.IsStarted {
		return repository.GroupRecord{}, false, nil
	}
	rec.IsStarted = true
	m.groups[id] = rec
	return rec, true, nil
}

func (m *memStore) UpdateIdentity(ctx context.Context, id string, name *string, targetDate *time.Time) (repository.GroupRecord, error) {
	rec := m.groups[id]
	if name != nil {
		rec.Name = *name
	}
	if targetDate != nil {
		rec.TargetDate = *targetDate
	}
	m.groups[id] = rec
	return rec, nil
}

func (m *memStore) SetStatus(ctx context.Context, id string, status grouventity.GroupStatus) error {
	rec := m.groups[id]
	rec.Status = status
	m.groups[id] = rec
	return nil
}

func (m *memStore) TouchActivity(ctx context.Context, id string) error {
	rec := m.groups[id]
	rec.LastActivity = time.Now()
	m.groups[id] = rec
	return nil
}

func (m *memStore) ListActiveStartedGroups(ctx context.Context, limit int) ([]repository.GroupRecord, error) {
	out := make([]repository.GroupRecord, 0)
	for _, g := range m.groups {
		if g.Status == grouventity.GroupStatusActive && g.IsStarted {
			out = append(out, g)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

// CompleteIfFinished meniru query CompleteKhatamGroupIfFinished: menandai grup
// 'completed' hanya bila ia masih 'active', PUNYA minimal satu porsi, dan tak
// ada porsi berstatus selain 'done'. Mengembalikan true hanya pada transisi
// yang benar-benar terjadi — sama seperti rows > 0 pada implementasi Postgres.
func (m *memStore) CompleteIfFinished(ctx context.Context, id string) (bool, error) {
	rec, ok := m.groups[id]
	if !ok || rec.Status != grouventity.GroupStatusActive {
		return false, nil
	}
	slots := m.slots[id]
	if len(slots) == 0 {
		// Belum pernah di-start: bukan "selesai".
		return false, nil
	}
	for _, s := range slots {
		if s.Status != grouventity.RelaySlotDone {
			return false, nil
		}
	}
	rec.Status = grouventity.GroupStatusCompleted
	m.groups[id] = rec

	// D8: undangan pending dibuang saat grup tuntas.
	members := m.members[id]
	kept := members[:0]
	for _, row := range members {
		if row.MembershipStatus != grouventity.MembershipPending {
			kept = append(kept, row)
		}
	}
	m.members[id] = kept

	return true, nil
}

// CompleteIfTargetDatePassed meniru query CompleteKhatamGroupAtTargetDate:
// menutup grup active yang targetDate-nya sudah lewat, walau masih ada porsi
// missed. true hanya pada transisi yang benar-benar terjadi.
func (m *memStore) CompleteIfTargetDatePassed(ctx context.Context, id string, today time.Time) (bool, error) {
	rec, ok := m.groups[id]
	if !ok || rec.Status != grouventity.GroupStatusActive {
		return false, nil
	}
	if !rec.TargetDate.Before(today) {
		return false, nil
	}
	rec.Status = grouventity.GroupStatusCompleted
	m.groups[id] = rec

	// D8: undangan pending dibuang saat grup ditutup.
	members := m.members[id]
	kept := members[:0]
	for _, row := range members {
		if row.MembershipStatus != grouventity.MembershipPending {
			kept = append(kept, row)
		}
	}
	m.members[id] = kept

	return true, nil
}

func (m *memStore) Delete(ctx context.Context, id string) (bool, error) {
	if _, ok := m.groups[id]; !ok {
		return false, nil
	}

	// Cascade: anggota, porsi, undangan, dan SESI BACA GRUP ikut terhapus.
	// Sesi ikut hilang karena reading_sessions punya FK ON DELETE CASCADE ke
	// khatam_groups(id) & group_relay_slots(id) (migrasi 0031). Statistik pribadi
	// (user_daily_reading_stats/user_reading_streaks) TIDAK disentuh di sini —
	// tabelnya terikat ke users(id), bukan grup.
	delete(m.groups, id)
	delete(m.members, id)
	delete(m.slots, id)
	delete(m.sessions, id)
	for inviteID, inv := range m.invites {
		if inv.GroupID == id {
			delete(m.invites, inviteID)
		}
	}
	for userID, groupIDs := range m.history {
		kept := groupIDs[:0]
		for _, gid := range groupIDs {
			if gid != id {
				kept = append(kept, gid)
			}
		}
		m.history[userID] = kept
	}

	return true, nil
}

// imageOf mengembalikan foto profil userID sebagai *string, nil bila tak ada —
// meniru kolom users.image yang nullable.
func (m *memStore) imageOf(userID string) *string {
	url, ok := m.images[userID]
	if !ok {
		return nil
	}
	return &url
}

// --- MemberRepository ---

func (m *memStore) Create(ctx context.Context, groupID, userID string, role grouventity.MemberRole, progressVisible bool) (repository.MemberRecord, error) {
	name := m.users[userID]
	if name == "" {
		name = userID
		m.users[userID] = name
	}
	m.members[groupID] = append(m.members[groupID], repository.MemberRow{
		UserID:           userID,
		Role:             role,
		ProgressVisible:  progressVisible,
		MembershipStatus: grouventity.MembershipActive,
		JoinedAt:         time.Now(),
		Name:             name,
		Image:            m.imageOf(userID),
	})
	return repository.MemberRecord{UserID: userID, GroupID: groupID, Role: role}, nil
}

func (m *memStore) FindActiveByUser(ctx context.Context, userID string) (repository.MemberRecord, bool, error) {
	for gid, members := range m.members {
		rec, ok := m.groups[gid]
		if !ok || rec.Status != grouventity.GroupStatusActive {
			continue
		}
		for _, row := range members {
			if row.UserID == userID && row.MembershipStatus == grouventity.MembershipActive {
				return repository.MemberRecord{UserID: userID, GroupID: gid, Role: row.Role, MembershipStatus: row.MembershipStatus}, true, nil
			}
		}
	}
	return repository.MemberRecord{}, false, nil
}

func (m *memStore) Find(ctx context.Context, groupID, userID string) (repository.MemberRecord, bool, error) {
	for _, row := range m.members[groupID] {
		if row.UserID == userID {
			return repository.MemberRecord{
				UserID:           userID,
				GroupID:          groupID,
				Role:             row.Role,
				MembershipStatus: row.MembershipStatus,
				InvitedAt:        row.InvitedAt,
			}, true, nil
		}
	}
	return repository.MemberRecord{}, false, nil
}

// ListActive mencerminkan query roster nyata: mengembalikan anggota AKTIF dan
// undangan PENDING (host melihat keduanya di roster).
func (m *memStore) ListActive(ctx context.Context, groupID string) ([]repository.MemberRow, error) {
	m.recordCall("ListActive")
	out := make([]repository.MemberRow, 0)
	for _, row := range m.members[groupID] {
		if row.MembershipStatus == grouventity.MembershipActive || row.MembershipStatus == grouventity.MembershipPending {
			out = append(out, row)
		}
	}
	return out, nil
}

// ListActiveByGroupIDs mencerminkan query batch nyata: satu panggilan untuk
// banyak grup, dibagi per group_id. Karena itu ia mencatat SATU panggilan
// berapa pun jumlah grupnya — itulah properti yang dijaga tes N+1. Isinya
// disusun langsung dari map (tanpa lewat ListActive) supaya tidak ikut
// tertambah sebagai panggilan per grup.
func (m *memStore) ListActiveByGroupIDs(ctx context.Context, groupIDs []string) (map[string][]repository.MemberRow, error) {
	m.recordCall("ListActiveByGroupIDs")
	out := make(map[string][]repository.MemberRow, len(groupIDs))
	for _, groupID := range groupIDs {
		rows := make([]repository.MemberRow, 0)
		for _, row := range m.members[groupID] {
			if row.MembershipStatus == grouventity.MembershipActive || row.MembershipStatus == grouventity.MembershipPending {
				rows = append(rows, row)
			}
		}
		out[groupID] = rows
	}
	return out, nil
}

// CountActive mencerminkan CountActiveMembers nyata: hanya anggota AKTIF.
// Undangan pending tidak dihitung (pending tidak memesan slot).
func (m *memStore) CountActive(ctx context.Context, groupID string) (int, error) {
	count := 0
	for _, row := range m.members[groupID] {
		if row.MembershipStatus == grouventity.MembershipActive {
			count++
		}
	}
	return count, nil
}

func (m *memStore) CreatePending(ctx context.Context, groupID, userID string, progressVisible bool, invitedAt time.Time) (repository.MemberRecord, error) {
	name := m.users[userID]
	if name == "" {
		name = userID
		m.users[userID] = name
	}
	invited := invitedAt
	m.members[groupID] = append(m.members[groupID], repository.MemberRow{
		UserID:           userID,
		Role:             grouventity.MemberRoleMember,
		ProgressVisible:  progressVisible,
		MembershipStatus: grouventity.MembershipPending,
		JoinedAt:         invitedAt,
		InvitedAt:        &invited,
		Name:             name,
		Image:            m.imageOf(userID),
	})
	return repository.MemberRecord{UserID: userID, GroupID: groupID, MembershipStatus: grouventity.MembershipPending, InvitedAt: &invited}, nil
}

func (m *memStore) ListPendingInvitations(ctx context.Context, userID string, before time.Time) ([]repository.PendingInviteRow, error) {
	out := make([]repository.PendingInviteRow, 0)
	for gid, members := range m.members {
		for _, row := range members {
			if row.UserID != userID || row.MembershipStatus != grouventity.MembershipPending {
				continue
			}
			if row.InvitedAt != nil && !row.InvitedAt.After(before) {
				continue
			}
			rec := m.groups[gid]
			invited := time.Now()
			if row.InvitedAt != nil {
				invited = *row.InvitedAt
			}
			out = append(out, repository.PendingInviteRow{
				GroupID:    gid,
				GroupName:  rec.Name,
				Mode:       string(rec.Mode),
				TargetDate: rec.TargetDate,
				HostID:     rec.HostUserID,
				HostName:   m.users[rec.HostUserID],
				InvitedAt:  invited,
			})
		}
	}
	return out, nil
}

func (m *memStore) AcceptPending(ctx context.Context, groupID, userID string) (repository.MemberRecord, bool, error) {
	members := m.members[groupID]
	for i := range members {
		if members[i].UserID == userID && members[i].MembershipStatus == grouventity.MembershipPending {
			members[i].MembershipStatus = grouventity.MembershipActive
			members[i].JoinedAt = time.Now()
			members[i].InvitedAt = nil
			m.members[groupID] = members
			return repository.MemberRecord{UserID: userID, GroupID: groupID, MembershipStatus: grouventity.MembershipActive}, true, nil
		}
	}
	return repository.MemberRecord{}, false, nil
}

// ReactivateLeft mengangkat keanggotaan 'left' kembali aktif memakai baris
// yang sama — cerminan query ReactivateMembership.
func (m *memStore) ReactivateLeft(ctx context.Context, groupID, userID string) (repository.MemberRecord, bool, error) {
	members := m.members[groupID]
	for i := range members {
		if members[i].UserID == userID && members[i].MembershipStatus == grouventity.MembershipLeft {
			members[i].MembershipStatus = grouventity.MembershipActive
			members[i].JoinedAt = time.Now()
			m.members[groupID] = members
			return repository.MemberRecord{UserID: userID, GroupID: groupID, MembershipStatus: grouventity.MembershipActive}, true, nil
		}
	}
	return repository.MemberRecord{}, false, nil
}

func (m *memStore) RejectPending(ctx context.Context, groupID, userID string) error {
	members := m.members[groupID]
	for i := range members {
		if members[i].UserID == userID && members[i].MembershipStatus == grouventity.MembershipPending {
			members[i].MembershipStatus = grouventity.MembershipLeft
		}
	}
	m.members[groupID] = members
	return nil
}

// ListPending mengembalikan anggota berstatus pending (belum ACC) sebuah grup.
func (m *memStore) ListPending(ctx context.Context, groupID string) ([]repository.PendingMemberRow, error) {
	out := []repository.PendingMemberRow{}
	for _, row := range m.members[groupID] {
		if row.MembershipStatus != grouventity.MembershipPending {
			continue
		}
		out = append(out, repository.PendingMemberRow{
			UserID: row.UserID, Name: row.Name, InvitedAt: row.InvitedAt,
		})
	}
	return out, nil
}

// DeletePendingTx menghapus permanen baris pending sebuah grup.
func (m *memStore) DeletePendingTx(ctx context.Context, groupID string) (int, error) {
	members := m.members[groupID]
	kept := members[:0]
	removed := 0
	for _, row := range members {
		if row.MembershipStatus == grouventity.MembershipPending {
			removed++
			continue
		}
		kept = append(kept, row)
	}
	m.members[groupID] = kept
	return removed, nil
}

func (m *memStore) ExpirePending(ctx context.Context, before time.Time) error {
	for gid, members := range m.members {
		for i := range members {
			if members[i].MembershipStatus == grouventity.MembershipPending && members[i].InvitedAt != nil && !members[i].InvitedAt.After(before) {
				members[i].MembershipStatus = grouventity.MembershipLeft
			}
		}
		m.members[gid] = members
	}
	return nil
}

func (m *memStore) SetVisibility(ctx context.Context, groupID, userID string, visible bool) error {
	members := m.members[groupID]
	for i := range members {
		if members[i].UserID == userID {
			members[i].ProgressVisible = visible
		}
	}
	m.members[groupID] = members
	return nil
}

func (m *memStore) Leave(ctx context.Context, groupID, userID string) error {
	members := m.members[groupID]
	for i := range members {
		if members[i].UserID == userID {
			members[i].MembershipStatus = grouventity.MembershipLeft
		}
	}
	m.members[groupID] = members
	return nil
}

func (m *memStore) PromoteOldestToHost(ctx context.Context, groupID string) error {
	members := m.members[groupID]
	var oldest *int
	for i := range members {
		if members[i].MembershipStatus != grouventity.MembershipActive {
			continue
		}
		if oldest == nil || members[i].JoinedAt.Before(members[*oldest].JoinedAt) {
			idx := i
			oldest = &idx
		}
	}
	if oldest != nil {
		members[*oldest].Role = grouventity.MemberRoleHost
		m.members[groupID] = members
		rec := m.groups[groupID]
		rec.HostUserID = members[*oldest].UserID
		m.groups[groupID] = rec
	}
	return nil
}

func (m *memStore) ReassignHost(ctx context.Context, groupID, newHostUserID string) error {
	rec := m.groups[groupID]
	rec.HostUserID = newHostUserID
	m.groups[groupID] = rec
	return nil
}

func (m *memStore) ListActiveUserIDs(ctx context.Context, groupID string) ([]string, error) {
	rows, _ := m.ListActive(ctx, groupID)
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.UserID)
	}
	return out, nil
}

func (m *memStore) ListActiveUserIDsExcept(ctx context.Context, groupID, excludeUserID string) ([]string, error) {
	rows, _ := m.ListActive(ctx, groupID)
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.UserID == excludeUserID {
			continue
		}
		out = append(out, row.UserID)
	}
	return out, nil
}

// ListActiveUserIDsAmong meniru "aktif di grup mana pun" (partial unique index
// global pada group_members.user_id).
func (m *memStore) ListActiveUserIDsAmong(ctx context.Context, userIDs []string) ([]string, error) {
	want := make(map[string]bool, len(userIDs))
	for _, id := range userIDs {
		want[id] = true
	}
	seen := map[string]bool{}
	out := []string{}
	for gid, rows := range m.members {
		rec, ok := m.groups[gid]
		if !ok || rec.Status != grouventity.GroupStatusActive {
			continue
		}
		for _, row := range rows {
			if row.MembershipStatus == grouventity.MembershipActive && want[row.UserID] && !seen[row.UserID] {
				seen[row.UserID] = true
				out = append(out, row.UserID)
			}
		}
	}
	return out, nil
}

// --- RelaySlotRepository ---

func (m *memStore) CreateMany(ctx context.Context, groupID string, slots []repository.RelaySlotRecord) error {
	for i := range slots {
		slots[i].ID = m.nextID("slot")
		slots[i].GroupID = groupID
	}
	m.slots[groupID] = append(m.slots[groupID], slots...)
	return nil
}

func (m *memStore) ListByGroup(ctx context.Context, groupID string) ([]repository.RelaySlotRecord, error) {
	m.recordCall("ListByGroup")
	if m.listSlotsErr != nil {
		return nil, m.listSlotsErr
	}
	if m.failSlotsOnce {
		m.failSlotsOnce = false
		return nil, errors.New("relay slots unavailable")
	}
	out := append([]repository.RelaySlotRecord(nil), m.slots[groupID]...)
	sortSlots(out)
	return out, nil
}

// ListByGroupIDs mencerminkan query batch porsi: satu panggilan untuk banyak
// grup, dibagi per group_id (satu hitungan, bukan satu per grup).
func (m *memStore) ListByGroupIDs(ctx context.Context, groupIDs []string) (map[string][]repository.RelaySlotRecord, error) {
	m.recordCall("ListByGroupIDs")
	if m.listSlotsErr != nil {
		return nil, m.listSlotsErr
	}
	out := make(map[string][]repository.RelaySlotRecord, len(groupIDs))
	for _, groupID := range groupIDs {
		rows := append([]repository.RelaySlotRecord(nil), m.slots[groupID]...)
		sortSlots(rows)
		out[groupID] = rows
	}
	return out, nil
}

func (m *memStore) ListPaged(ctx context.Context, groupID string, filter repository.RelaySlotListFilter, limit, offset int) ([]repository.RelaySlotRecord, int, error) {
	all, _ := m.ListByGroup(ctx, groupID)
	filtered := make([]repository.RelaySlotRecord, 0, len(all))
	for _, rec := range all {
		if filter.Status != nil && string(rec.Status) != *filter.Status {
			continue
		}
		if filter.OnDate != nil && !sameDate(rec.ScheduledDate, *filter.OnDate) {
			continue
		}
		// Terbuka = OpenForRelay (termasuk porsi lewat tenggat yang masih
		// memegang pemilik aslinya), sejalan dengan ListRelaySlotsPaged.
		if filter.OpenOnly && !rec.OpenForRelay {
			continue
		}
		// "Bagian saya" = porsi yang MASIH dipegang pemanggil (assignee_id).
		if filter.MineUserID != "" {
			if rec.AssigneeID == nil || *rec.AssigneeID != filter.MineUserID {
				continue
			}
		}
		// Papan "terbuka": porsi LAMPAU yang masih dipegang pemanggil sendiri
		// disembunyikan (cermin predikat exclude_past_mine_before/viewer_id).
		// Porsi tanpa pemegang / milik orang lain tetap lolos.
		if filter.ExcludePastMineBefore != nil && filter.ViewerID != "" {
			if rec.AssigneeID != nil && *rec.AssigneeID == filter.ViewerID &&
				rec.ScheduledDate.Before(startOfDay(*filter.ExcludePastMineBefore)) {
				continue
			}
		}
		filtered = append(filtered, rec)
	}

	// Cermin ORDER BY SQL: day_number & slot_start (terlama → terbaru), lalu
	// surah/ayah; sort "newest" membalik urutannya.
	sort.SliceStable(filtered, func(i, j int) bool {
		a, b := filtered[i], filtered[j]
		if a.DayNumber != b.DayNumber {
			if filter.NewestFirst {
				return a.DayNumber > b.DayNumber
			}
			return a.DayNumber < b.DayNumber
		}
		if !slotStartEqual(a.SlotStart, b.SlotStart) {
			if filter.NewestFirst {
				return slotStart(a.SlotStart) > slotStart(b.SlotStart)
			}
			return slotStart(a.SlotStart) < slotStart(b.SlotStart)
		}
		if a.StartSurah != b.StartSurah {
			if filter.NewestFirst {
				return a.StartSurah > b.StartSurah
			}
			return a.StartSurah < b.StartSurah
		}
		if filter.NewestFirst {
			return a.StartAyah > b.StartAyah
		}
		return a.StartAyah < b.StartAyah
	})

	total := len(filtered)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return filtered[offset:end], total, nil
}

// slotStart mengembalikan menit slot_start untuk perbandingan; nil → -1
// (cermin NULLS FIRST: porsi tanpa jam tampil lebih dulu saat urut menaik).
func slotStart(t *time.Time) int {
	if t == nil {
		return -1
	}
	return t.Hour()*60 + t.Minute()
}

func slotStartEqual(a, b *time.Time) bool {
	return (a == nil) == (b == nil) && slotStart(a) == slotStart(b)
}

func (m *memStore) findRelaySlot(ctx context.Context, groupID, slotID string) (repository.RelaySlotRecord, bool, error) {
	for _, rec := range m.slots[groupID] {
		if rec.ID == slotID {
			return rec, true, nil
		}
	}
	return repository.RelaySlotRecord{}, false, nil
}

func (m *memStore) Take(ctx context.Context, groupID, slotID, userID string) (repository.RelaySlotRecord, bool, error) {
	slots := m.slots[groupID]
	for i := range slots {
		if slots[i].ID != slotID {
			continue
		}
		// Terbuka = open_for_relay. Assignee boleh sudah ada (porsi lewat tenggat
		// tetap memegang pemiliknya) — asal bukan porsi yang sudah dipegang
		// pengambil ini (open_for_relay IS DISTINCT FROM pengambil).
		if !slots[i].OpenForRelay {
			return repository.RelaySlotRecord{}, false, nil
		}
		if slots[i].AssigneeID != nil && *slots[i].AssigneeID == userID {
			return repository.RelaySlotRecord{}, false, nil
		}
		uid := userID
		slots[i].AssigneeID = &uid
		slots[i].Status = grouventity.RelaySlotTaken
		slots[i].OpenForRelay = false
		m.slots[groupID] = slots
		return slots[i], true, nil
	}
	return repository.RelaySlotRecord{}, false, nil
}

func (m *memStore) ListOpen(ctx context.Context, groupID string, limit int) ([]repository.RelaySlotRecord, error) {
	out := make([]repository.RelaySlotRecord, 0)
	for _, rec := range m.slots[groupID] {
		// Terbuka = open_for_relay (termasuk porsi lewat tenggat yang masih
		// memegang pemilik aslinya), sejalan dengan ListOpenRelaySlots.
		if rec.OpenForRelay {
			out = append(out, rec)
		}
	}
	return out, nil
}

func (m *memStore) ListSlotsScheduledOnDate(ctx context.Context, groupID string, onDate time.Time) ([]repository.RelaySlotRecord, error) {
	out := make([]repository.RelaySlotRecord, 0)
	day := startOfDay(onDate)
	for _, rec := range m.slots[groupID] {
		if startOfDay(rec.ScheduledDate).Equal(day) &&
			(rec.Status == grouventity.RelaySlotScheduled || rec.Status == grouventity.RelaySlotTaken) &&
			rec.AssigneeID != nil {
			out = append(out, rec)
		}
	}
	return out, nil
}

func (m *memStore) ListOverdueSlotsBefore(ctx context.Context, groupID string, before time.Time) ([]repository.RelaySlotRecord, error) {
	out := make([]repository.RelaySlotRecord, 0)
	day := startOfDay(before)
	for _, rec := range m.slots[groupID] {
		if startOfDay(rec.ScheduledDate).Before(day) && rec.Status != grouventity.RelaySlotDone {
			out = append(out, rec)
		}
	}
	return out, nil
}

// CountOpen mencerminkan agregat COUNT(*) porsi terbuka. Mencatat CountOpen
// (bukan ListOpen) supaya tes bisa membedakan "menghitung di database" dari
// "menarik barisnya lalu menghitung di memori".
func (m *memStore) CountOpen(ctx context.Context, groupID string) (int, error) {
	m.recordCall("CountOpen")
	count := 0
	for _, rec := range m.slots[groupID] {
		if rec.OpenForRelay {
			count++
		}
	}
	return count, nil
}

// CountOpenForViewer mencerminkan agregat CountOpenRelaySlotsForViewer: porsi
// terbuka "yang bisa dibantu" viewer — porsi terbuka, kecuali lampau yang masih
// dipegang viewer sendiri. Mencatat pemanggilannya seperti CountOpen.
func (m *memStore) CountOpenForViewer(ctx context.Context, groupID, viewerID string, before time.Time) (int, error) {
	m.recordCall("CountOpenForViewer")
	count := 0
	for _, rec := range m.slots[groupID] {
		if !rec.OpenForRelay {
			continue
		}
		if rec.AssigneeID != nil && *rec.AssigneeID == viewerID &&
			rec.ScheduledDate.Before(startOfDay(before)) {
			continue
		}
		count++
	}
	return count, nil
}

// ExistsOpenAfter mencerminkan query EXISTS ExistsOpenRelaySlotAfter: ada porsi
// terbuka (open_for_relay) pada tanggal > after. Sumber flag canRegenerateRelay.
func (m *memStore) ExistsOpenAfter(ctx context.Context, groupID string, after time.Time) (bool, error) {
	m.recordCall("ExistsOpenAfter")
	for _, rec := range m.slots[groupID] {
		if rec.OpenForRelay && rec.ScheduledDate.After(startOfDay(after)) {
			return true, nil
		}
	}
	return false, nil
}

// CountSummary mencerminkan agregat CountRelaySlotsSummary: satu baris hitung
// atas SELURUH porsi grup (total/done/open). Mencatat CountSummary supaya tes
// bisa memastikan ringkasan dihitung di DB, bukan di memori dari satu halaman.
func (m *memStore) CountSummary(ctx context.Context, groupID string) (grouventity.RelaySlotsSummary, error) {
	m.recordCall("CountSummary")
	var summary grouventity.RelaySlotsSummary
	for _, rec := range m.slots[groupID] {
		summary.TotalSlots++
		if rec.Status == grouventity.RelaySlotDone {
			summary.DoneSlots++
		}
		if rec.OpenForRelay {
			summary.OpenSlots++
		}
	}
	return summary, nil
}

func (m *memStore) SettleRelayDeadlines(ctx context.Context, groupID string, before time.Time) error {
	slots := m.slots[groupID]
	for i := range slots {
		if !slots[i].ScheduledDate.Before(startOfDay(before)) {
			continue
		}
		// 'scheduled' → 'missed' + open; 'missed' belum open → open. Pemilik asli
		// TIDAK dilepas (sampai ada yang men-take, BR-GROUP-9).
		if slots[i].Status == grouventity.RelaySlotScheduled {
			slots[i].Status = grouventity.RelaySlotMissed
			slots[i].OpenForRelay = true
		} else if slots[i].Status == grouventity.RelaySlotMissed && !slots[i].OpenForRelay {
			slots[i].OpenForRelay = true
		}
	}
	m.slots[groupID] = slots
	return nil
}

func (m *memStore) OpenSlotsByAssignee(ctx context.Context, groupID, assigneeID string) error {
	slots := m.slots[groupID]
	for i := range slots {
		if slots[i].AssigneeID == nil || *slots[i].AssigneeID != assigneeID {
			continue
		}
		if slots[i].Status == grouventity.RelaySlotScheduled ||
			slots[i].Status == grouventity.RelaySlotTaken ||
			slots[i].Status == grouventity.RelaySlotMissed {
			slots[i].OpenForRelay = true
			slots[i].AssigneeID = nil
		}
	}
	m.slots[groupID] = slots
	return nil
}

func (m *memStore) ReassignRemaining(ctx context.Context, groupID string, updates []repository.RelaySlotUpdate) error {
	byID := map[string]repository.RelaySlotUpdate{}
	for _, u := range updates {
		byID[u.ID] = u
	}
	slots := m.slots[groupID]
	for i := range slots {
		if slots[i].Status == grouventity.RelaySlotDone {
			continue
		}
		u, ok := byID[slots[i].ID]
		if !ok {
			continue
		}
		slots[i].AssigneeID = u.AssigneeID
		slots[i].StartSurah = u.StartSurah
		slots[i].StartAyah = u.StartAyah
		slots[i].EndSurah = u.EndSurah
		slots[i].EndAyah = u.EndAyah
		slots[i].OpenForRelay = u.OpenForRelay
		slots[i].Status = u.Status
	}
	m.slots[groupID] = slots
	return nil
}

// ReplaceFutureSlots meniru DeleteFutureRelaySlots + CreateRelaySlots dalam satu
// transaksi: buang porsi belum-selesai SETELAH afterDate, lalu sisipkan baru.
// Porsi 'done' (historis) dipertahankan, dan porsi yang sudah punya sesi baca
// juga dipertahankan apa pun statusnya — membaca sebagian meninggalkan sesi
// sungguhan pada porsi yang masih 'scheduled'/'taken', dan menghapusnya akan
// membuang sesi itu lewat cascade.
func (m *memStore) ReplaceFutureSlots(ctx context.Context, groupID string, afterDate time.Time, newSlots []repository.RelaySlotRecord) error {
	after := startOfDay(afterDate)

	hasSession := make(map[string]bool)
	for _, rec := range m.sessions[groupID] {
		hasSession[rec.SlotID] = true
	}

	kept := make([]repository.RelaySlotRecord, 0, len(m.slots[groupID]))
	for _, rec := range m.slots[groupID] {
		remove := rec.ScheduledDate.After(after) &&
			rec.Status != grouventity.RelaySlotDone &&
			!hasSession[rec.ID]
		if !remove {
			kept = append(kept, rec)
			continue
		}

		// Cascade: porsi yang benar-benar dibuang ikut membuang sesinya.
		sessions := m.sessions[groupID][:0]
		for _, session := range m.sessions[groupID] {
			if session.SlotID != rec.ID {
				sessions = append(sessions, session)
			}
		}
		m.sessions[groupID] = sessions
	}
	m.slots[groupID] = kept

	for i := range newSlots {
		newSlots[i].ID = m.nextID("slot")
		newSlots[i].GroupID = groupID
	}
	m.slots[groupID] = append(m.slots[groupID], newSlots...)

	return nil
}

// ProgressByAssignee mencerminkan agregat CountRelaySlotsByAssignee: progres
// per-anggota (kunci = userID) dihitung tanpa mengembalikan daftar porsinya.
// Anggota tanpa porsi sengaja tidak ada di peta (pemanggil mengirim null).
func (m *memStore) ProgressByAssignee(ctx context.Context, groupID string) (map[string]int, error) {
	m.recordCall("ProgressByAssignee")
	if m.progressErr != nil {
		return nil, m.progressErr
	}
	return progressByUser(m.slots[groupID]), nil
}

// ProgressByAssigneeForGroupIDs mencerminkan varian batch-nya: satu panggilan
// untuk banyak grup, dikelompokkan per group_id.
func (m *memStore) ProgressByAssigneeForGroupIDs(ctx context.Context, groupIDs []string) (map[string]map[string]int, error) {
	m.recordCall("ProgressByAssigneeForGroupIDs")
	if m.progressErr != nil {
		return nil, m.progressErr
	}
	out := make(map[string]map[string]int, len(groupIDs))
	for _, groupID := range groupIDs {
		out[groupID] = progressByUser(m.slots[groupID])
	}
	return out, nil
}

// MemberReadingStats mencerminkan agregat DB per-anggota (total/done/ayat).
// verseCount dipakai supaya jawabannya identik dengan perhitungan papan penuh.
func (m *memStore) MemberReadingStats(ctx context.Context, groupID string) (map[string]repository.MemberReadingStats, error) {
	m.recordCall("MemberReadingStats")
	out := map[string]repository.MemberReadingStats{}
	for _, rec := range m.slots[groupID] {
		if rec.AssigneeID == nil {
			continue
		}
		id := *rec.AssigneeID
		stat := out[id]
		stat.AssigneeID = id
		stat.Taken++
		if rec.Status == grouventity.RelaySlotDone {
			stat.Done++
		}
		if v := verseCount(rec); v != nil {
			stat.VersesRead += *v
		}
		out[id] = stat
	}
	return out, nil
}

// ListDoneDates mencerminkan DISTINCT tanggal bertuntas, urut naik.
func (m *memStore) ListDoneDates(ctx context.Context, groupID string) ([]time.Time, error) {
	m.recordCall("ListDoneDates")
	seen := map[string]bool{}
	out := make([]time.Time, 0)
	for _, rec := range m.slots[groupID] {
		if rec.Status != grouventity.RelaySlotDone {
			continue
		}
		d := startOfDay(rec.ScheduledDate)
		key := d.Format("2006-01-02")
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out, nil
}

// CountDoneAndEarliest mencerminkan agregat done + tanggal tuntas terawal.
func (m *memStore) CountDoneAndEarliest(ctx context.Context, groupID string) (int, time.Time, error) {
	m.recordCall("CountDoneAndEarliest")
	done := 0
	var earliest time.Time
	for _, rec := range m.slots[groupID] {
		if rec.Status != grouventity.RelaySlotDone {
			continue
		}
		done++
		d := startOfDay(rec.ScheduledDate)
		if earliest.IsZero() || d.Before(earliest) {
			earliest = d
		}
	}
	return done, earliest, nil
}

// ListMyPendingOnOrBefore mencerminkan query MySlots: hanya porsi milik satu
// assignee, belum tuntas, <= tanggal.
func (m *memStore) ListMyPendingOnOrBefore(ctx context.Context, groupID, assigneeID string, before time.Time) ([]repository.RelaySlotRecord, error) {
	m.recordCall("ListMyPendingOnOrBefore")
	return m.pendingOnOrBefore(groupID, before, assigneeID), nil
}

// ListBoardOnOrAfter mencerminkan potongan papan giliran: porsi MILIK ORANG
// LAIN (bukan viewerID), bertanggal >= hari ini, SEMUA status (termasuk done),
// urut kronologis, dibatasi limit.
func (m *memStore) ListBoardOnOrAfter(ctx context.Context, groupID, viewerID string, onOrAfter time.Time, limit int) ([]repository.RelaySlotRecord, error) {
	m.recordCall("ListBoardOnOrAfter")
	out := make([]repository.RelaySlotRecord, 0)
	for _, rec := range m.slots[groupID] {
		if rec.ScheduledDate.Before(onOrAfter) {
			continue
		}
		if rec.AssigneeID != nil && *rec.AssigneeID == viewerID {
			continue
		}
		out = append(out, rec)
	}
	sortByTime(out)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// ListMyUpcomingAfter mencerminkan pelengkap papan: porsi MILIK satu assignee,
// bertanggal > after, SEMUA status, dibatasi limit.
func (m *memStore) ListMyUpcomingAfter(ctx context.Context, groupID, assigneeID string, after time.Time, limit int) ([]repository.RelaySlotRecord, error) {
	m.recordCall("ListMyUpcomingAfter")
	out := make([]repository.RelaySlotRecord, 0)
	for _, rec := range m.slots[groupID] {
		if !rec.ScheduledDate.After(after) {
			continue
		}
		if rec.AssigneeID == nil || *rec.AssigneeID != assigneeID {
			continue
		}
		out = append(out, rec)
	}
	sortByTime(out)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// pendingOnOrBefore adalah inti bersama query MySlots: porsi belum 'done'
// dengan tanggal <= before, urut paling terlambat dulu (tanggal, hari, jam).
// assigneeID kosong = semua pemegang.
func (m *memStore) pendingOnOrBefore(groupID string, before time.Time, assigneeID string) []repository.RelaySlotRecord {
	out := make([]repository.RelaySlotRecord, 0)
	for _, rec := range m.slots[groupID] {
		if rec.Status == grouventity.RelaySlotDone {
			continue
		}
		if rec.ScheduledDate.After(before) {
			continue
		}
		if assigneeID != "" && (rec.AssigneeID == nil || *rec.AssigneeID != assigneeID) {
			continue
		}
		out = append(out, rec)
	}
	sortByTime(out)
	return out
}

func (m *memStore) CountByStatus(ctx context.Context, groupID string) (map[grouventity.RelaySlotStatus]int, error) {
	m.recordCall("CountByStatus")
	out := map[grouventity.RelaySlotStatus]int{}
	for _, rec := range m.slots[groupID] {
		out[rec.Status]++
	}
	return out, nil
}

// CountsByStatusForGroupIDs mencerminkan query batch sebaran status: satu
// panggilan untuk banyak grup, dikelompokkan per group_id.
func (m *memStore) CountsByStatusForGroupIDs(ctx context.Context, groupIDs []string) (map[string]map[grouventity.RelaySlotStatus]int, error) {
	m.recordCall("CountsByStatusForGroupIDs")
	out := make(map[string]map[grouventity.RelaySlotStatus]int, len(groupIDs))
	for _, groupID := range groupIDs {
		counts := map[grouventity.RelaySlotStatus]int{}
		for _, rec := range m.slots[groupID] {
			counts[rec.Status]++
		}
		out[groupID] = counts
	}
	return out, nil
}

// CountHeldByStatus mencerminkan agregat CountMyRelaySlots: total porsi yang
// dipegang assignee + berapa yang 'done', dihitung tanpa mengembalikan daftar
// porsinya. total=0 berarti assignee belum pernah memegang porsi.
func (m *memStore) CountHeldByStatus(ctx context.Context, groupID, assigneeID string) (int, int, error) {
	m.recordCall("CountHeldByStatus")
	if m.countHeldErr != nil {
		return 0, 0, m.countHeldErr
	}
	total := 0
	done := 0
	for _, rec := range m.slots[groupID] {
		if rec.AssigneeID == nil || *rec.AssigneeID != assigneeID {
			continue
		}
		total++
		if rec.Status == grouventity.RelaySlotDone {
			done++
		}
	}
	return total, done, nil
}

func (m *memStore) ListReadingsByAssignees(ctx context.Context, groupID string, assignees []string) ([]repository.RelaySlotRecord, error) {
	wanted := map[string]bool{}
	for _, a := range assignees {
		wanted[a] = true
	}
	out := make([]repository.RelaySlotRecord, 0)
	for _, rec := range m.slots[groupID] {
		if rec.AssigneeID != nil && wanted[*rec.AssigneeID] {
			out = append(out, rec)
		}
	}
	return out, nil
}

func (m *memStore) ListProgressPoints(ctx context.Context, groupID string, from, to time.Time) ([]repository.ProgressPointRecord, error) {
	byDate := map[string]int{}
	for _, rec := range m.slots[groupID] {
		if rec.Status != grouventity.RelaySlotDone {
			continue
		}
		key := rec.ScheduledDate.Format("2006-01-02")
		byDate[key]++
	}
	keys := make([]string, 0, len(byDate))
	for k := range byDate {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]repository.ProgressPointRecord, 0, len(keys))
	for _, k := range keys {
		out = append(out, repository.ProgressPointRecord{Date: k, Done: byDate[k]})
	}
	return out, nil
}

// --- InviteRepository ---

func (m *memStore) createInvite(ctx context.Context, groupID, code, tokenHash string, expiresAt time.Time) (repository.InviteRecord, error) {
	rec := repository.InviteRecord{ID: m.nextID("inv"), GroupID: groupID, Code: code, ExpiresAt: expiresAt}
	m.invites[rec.ID] = rec
	return rec, nil
}

func (m *memStore) findLatestInvite(ctx context.Context, groupID string) (repository.InviteRecord, bool, error) {
	for _, rec := range m.invites {
		if rec.GroupID == groupID {
			return rec, true, nil
		}
	}
	return repository.InviteRecord{}, false, nil
}

func (m *memStore) findInviteByCode(ctx context.Context, code string) (repository.InviteRecord, bool, error) {
	for _, rec := range m.invites {
		if rec.Code == code {
			return rec, true, nil
		}
	}
	return repository.InviteRecord{}, false, nil
}

func (m *memStore) closeInvite(ctx context.Context, inviteID string) (repository.InviteRecord, bool, error) {
	rec, ok := m.invites[inviteID]
	if !ok || rec.IsClosed {
		return repository.InviteRecord{}, false, nil
	}
	rec.IsClosed = true
	now := time.Now()
	rec.ClosedAt = &now
	m.invites[inviteID] = rec
	return rec, true, nil
}

func (m *memStore) reopenInvite(ctx context.Context, inviteID string) (repository.InviteRecord, bool, error) {
	rec, ok := m.invites[inviteID]
	if !ok {
		return repository.InviteRecord{}, false, nil
	}
	rec.IsClosed = false
	rec.ClosedAt = nil
	m.invites[inviteID] = rec
	return rec, true, nil
}

// --- UserSearchRepository ---

func (m *memStore) SearchForInvite(ctx context.Context, query string, excludeIDs []string, limit int) ([]repository.UserSearchRecord, error) {
	excluded := map[string]bool{}
	for _, id := range excludeIDs {
		excluded[id] = true
	}
	// Tiru SQL: pengguna yang sedang aktif di grup mana pun tak ditawarkan.
	activeSomewhere, _ := m.ListActiveUserIDsAmong(ctx, keys(m.users))
	for _, id := range activeSomewhere {
		excluded[id] = true
	}

	out := make([]repository.UserSearchRecord, 0)
	for id, name := range m.users {
		if excluded[id] {
			continue
		}
		out = append(out, repository.UserSearchRecord{ID: id, Name: name, Image: m.imageOf(id)})
	}
	return out, nil
}

// keys mengembalikan semua kunci sebuah map string→string.
func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// --- HistoryRepository ---

func (m *memStore) ListHistoryForUser(ctx context.Context, userID string) ([]repository.HistoryRow, error) {
	m.recordCall("ListHistoryForUser")
	out := make([]repository.HistoryRow, 0)
	for _, gid := range m.history[userID] {
		rec, ok := m.groups[gid]
		if !ok {
			continue
		}
		membership := grouventity.MembershipLeft
		for _, row := range m.members[gid] {
			if row.UserID == userID && row.MembershipStatus == grouventity.MembershipActive {
				membership = grouventity.MembershipActive
			}
		}
		out = append(out, repository.HistoryRow{GroupID: gid, Group: rec, MembershipStatus: membership})
	}
	return out, nil
}

func (m *memStore) FindHistoryForUser(ctx context.Context, groupID, userID string) (repository.HistoryRow, bool, error) {
	rows, _ := m.ListHistoryForUser(ctx, userID)
	for _, row := range rows {
		if row.GroupID == groupID {
			return row, true, nil
		}
	}
	return repository.HistoryRow{}, false, nil
}

func (m *memStore) ListHistoryMembers(ctx context.Context, groupID string) ([]repository.MemberRow, error) {
	m.recordCall("ListHistoryMembers")
	out := append([]repository.MemberRow(nil), m.members[groupID]...)
	return out, nil
}

// ListHistoryMembersByGroupIDs mencerminkan query batch anggota riwayat: satu
// panggilan untuk banyak grup, dikelompokkan per group_id.
func (m *memStore) ListHistoryMembersByGroupIDs(ctx context.Context, groupIDs []string) (map[string][]repository.MemberRow, error) {
	m.recordCall("ListHistoryMembersByGroupIDs")
	out := make(map[string][]repository.MemberRow, len(groupIDs))
	for _, groupID := range groupIDs {
		out[groupID] = append([]repository.MemberRow(nil), m.members[groupID]...)
	}
	return out, nil
}

// --- TxManager ---

func (m *memStore) tx() repository.GroupTx { return &memTx{store: m} }

type memTx struct{ store *memStore }

func (t *memTx) CreateGroup(ctx context.Context, hostUserID, name string, mode grouventity.GroupMode, timezone string, startDate, targetDate time.Time, isScheduled bool, rangeStartSurah, rangeStartAyah int) (repository.GroupRecord, error) {
	rec := repository.GroupRecord{
		ID:              t.store.nextID("grp"),
		HostUserID:      hostUserID,
		Name:            name,
		Mode:            mode,
		HostTimezone:    timezone,
		StartDate:       startDate,
		TargetDate:      targetDate,
		IsScheduled:     isScheduled,
		RangeStartSurah: rangeStartSurah,
		RangeStartAyah:  rangeStartAyah,
		Status:          grouventity.GroupStatusActive,
		LastActivity:    time.Now(),
	}
	t.store.groups[rec.ID] = rec
	return rec, nil
}

func (t *memTx) CreateMember(ctx context.Context, groupID, userID string, role grouventity.MemberRole, progressVisible bool) (repository.MemberRecord, error) {
	return t.store.Create(ctx, groupID, userID, role, progressVisible)
}

func (t *memTx) CreateRelaySlots(ctx context.Context, groupID string, slots []repository.RelaySlotRecord) error {
	return t.store.CreateMany(ctx, groupID, slots)
}

func (t *memTx) LockGroup(ctx context.Context, id string) (repository.GroupRecord, bool, error) {
	return t.store.FindByID(ctx, id)
}

func (t *memTx) StartGroup(ctx context.Context, id string, startDate time.Time) (repository.GroupRecord, bool, error) {
	rec, ok := t.store.groups[id]
	if !ok || rec.IsStarted {
		return repository.GroupRecord{}, false, nil
	}
	rec.IsStarted = true
	rec.StartDate = startDate
	t.store.groups[id] = rec
	return rec, true, nil
}

func (t *memTx) CountActiveTx(ctx context.Context, groupID string) (int, error) {
	return t.store.CountActive(ctx, groupID)
}

func (t *memTx) FindMembershipTx(ctx context.Context, groupID, userID string) (repository.MemberRecord, bool, error) {
	return t.store.Find(ctx, groupID, userID)
}

func (t *memTx) AcceptPendingTx(ctx context.Context, groupID, userID string) (repository.MemberRecord, bool, error) {
	return t.store.AcceptPending(ctx, groupID, userID)
}

func (t *memTx) ReactivateLeftTx(ctx context.Context, groupID, userID string) (repository.MemberRecord, bool, error) {
	return t.store.ReactivateLeft(ctx, groupID, userID)
}

func (t *memTx) DeletePendingTx(ctx context.Context, groupID string) (int, error) {
	return t.store.DeletePendingTx(ctx, groupID)
}

func (m *memStore) RunInTx(ctx context.Context, fn func(repository.GroupTx) error) error {
	return fn(m.tx())
}

// --- helpers ---

func sortSlots(rows []repository.RelaySlotRecord) {
	sort.SliceStable(rows, func(i, j int) bool {
		if !sameDate(rows[i].ScheduledDate, rows[j].ScheduledDate) {
			return rows[i].ScheduledDate.Before(rows[j].ScheduledDate)
		}
		return slotMinute(rows[i]) < slotMinute(rows[j])
	})
}

func slotMinute(rec repository.RelaySlotRecord) int {
	if rec.SlotStart == nil {
		return -1
	}
	return rec.SlotStart.Hour()*60 + rec.SlotStart.Minute()
}

func sameDate(a, b time.Time) bool {
	return a.Year() == b.Year() && a.Month() == b.Month() && a.Day() == b.Day()
}

func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// --- Adapter: memStore sebagai gabungan port dengan nama metode bentrok ---
//
// GroupRepository.Create dan InviteRepository.Create sama-sama bernama Create
// tetapi berbentuk berbeda, jadi keduanya tidak bisa hidup langsung di satu
// tipe. Type kecil berikut memetakan tiap interface ke memStore.

type memGroupRepo struct{ *memStore }

func (r memGroupRepo) Create(ctx context.Context, hostUserID, name string, mode grouventity.GroupMode, timezone string, startDate, targetDate time.Time, isScheduled bool, rangeStartSurah, rangeStartAyah int) (repository.GroupRecord, error) {
	rec := repository.GroupRecord{
		ID:              r.nextID("grp"),
		HostUserID:      hostUserID,
		Name:            name,
		Mode:            mode,
		HostTimezone:    timezone,
		StartDate:       startDate,
		TargetDate:      targetDate,
		IsScheduled:     isScheduled,
		RangeStartSurah: rangeStartSurah,
		RangeStartAyah:  rangeStartAyah,
		Status:          grouventity.GroupStatusActive,
		LastActivity:    time.Now(),
	}
	r.groups[rec.ID] = rec
	return rec, nil
}

type memInviteRepo struct{ *memStore }

func (r memInviteRepo) Create(ctx context.Context, groupID, code, tokenHash string, expiresAt time.Time) (repository.InviteRecord, error) {
	return r.createInvite(ctx, groupID, code, tokenHash, expiresAt)
}

func (r memInviteRepo) FindLatestByGroup(ctx context.Context, groupID string) (repository.InviteRecord, bool, error) {
	return r.findLatestInvite(ctx, groupID)
}

func (r memInviteRepo) FindByCode(ctx context.Context, code string) (repository.InviteRecord, bool, error) {
	return r.findInviteByCode(ctx, code)
}

func (r memInviteRepo) Close(ctx context.Context, inviteID string) (repository.InviteRecord, bool, error) {
	return r.closeInvite(ctx, inviteID)
}

func (r memInviteRepo) Reopen(ctx context.Context, inviteID string) (repository.InviteRecord, bool, error) {
	return r.reopenInvite(ctx, inviteID)
}

// memRelayRepo memetakan RelaySlotRepository (FindByID-nya beda tanda tangan).
type memRelayRepo struct{ *memStore }

func (r memRelayRepo) FindByID(ctx context.Context, groupID, slotID string) (repository.RelaySlotRecord, bool, error) {
	return r.findRelaySlot(ctx, groupID, slotID)
}

func (r memRelayRepo) FindByIDForUpdate(ctx context.Context, groupID, slotID string) (repository.RelaySlotRecord, bool, error) {
	return r.findRelaySlot(ctx, groupID, slotID)
}

// MarkDone meniru MarkRelaySlotDone: scheduled|taken|missed → done, dan
// open_for_relay ikut di-set false (porsi tuntas tak bisa diambil lagi).
func (m *memStore) MarkDone(ctx context.Context, groupID, slotID string) (repository.RelaySlotRecord, bool, error) {
	slots := m.slots[groupID]
	for i := range slots {
		if slots[i].ID != slotID {
			continue
		}
		if slots[i].Status != grouventity.RelaySlotScheduled &&
			slots[i].Status != grouventity.RelaySlotTaken &&
			slots[i].Status != grouventity.RelaySlotMissed {
			return repository.RelaySlotRecord{}, false, nil
		}
		slots[i].Status = grouventity.RelaySlotDone
		slots[i].OpenForRelay = false
		now := time.Now()
		slots[i].CompletedAt = &now
		m.slots[groupID] = slots
		return slots[i], true, nil
	}
	return repository.RelaySlotRecord{}, false, nil
}

// memSessionRepo memetakan SessionRepository.
type memSessionRepo struct{ *memStore }

func (r memSessionRepo) Create(ctx context.Context, session repository.SessionRecord) (repository.SessionRecord, error) {
	r.sessions[session.GroupID] = append(r.sessions[session.GroupID], session)
	return session, nil
}

func (r memSessionRepo) FindByGroup(ctx context.Context, groupID string) ([]repository.SessionRecord, error) {
	r.recordCall("FindByGroup")
	return r.sessions[groupID], nil
}

func (r memSessionRepo) FindByGroupRange(ctx context.Context, groupID string, from, to time.Time) ([]repository.SessionRecord, error) {
	out := make([]repository.SessionRecord, 0)
	for _, rec := range r.sessions[groupID] {
		startedAt := rec.StartedAt
		if startedAt.IsZero() {
			startedAt = rec.CreatedAt
		}
		if !startedAt.Before(from) && startedAt.Before(to) {
			out = append(out, rec)
		}
	}
	return out, nil
}

func (r memSessionRepo) FindBySlot(ctx context.Context, groupID, slotID string) ([]repository.SessionRecord, error) {
	out := make([]repository.SessionRecord, 0)
	for _, rec := range r.sessions[groupID] {
		if rec.SlotID == slotID {
			out = append(out, rec)
		}
	}
	return out, nil
}
