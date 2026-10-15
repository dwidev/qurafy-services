package usecase

import (
	"context"
	"testing"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/entitlement"
	quranpkg "qurafy-services/pkg/quran"
)

// TestJoin_NewMemberGetsPortionsAfterRecalc membuktikan anggota baru pada grup
// berjalan menerima bagian setelah rekalkulasi, dan seluruh mushaf tetap tercakup
// tepat sekali (BR-GROUP-10).
func TestJoin_NewMemberGetsPortionsAfterRecalc(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, code := seedJoinable(t, store, "u-host")

	if _, err := svc.Start(ctx, groupID, "u-host", StartOptions{}); err != nil {
		t.Fatalf("Start: %v", err)
	}

	res, err := svc.Join(ctx, JoinInput{UserID: "u-new", Code: code})
	if err != nil {
		t.Fatalf("Join: %v", err)
	}
	if !res.PortionsRecalculated {
		t.Fatalf("recalc harus true")
	}

	slots, _ := store.ListByGroup(ctx, groupID)
	gotNew := false
	total := 0
	prevEnd := 0
	for _, s := range slots {
		if s.AssigneeID != nil && *s.AssigneeID == "u-new" {
			gotNew = true
		}
		st, _ := quranpkg.GlobalVerseIndex(s.StartSurah, s.StartAyah)
		en, _ := quranpkg.GlobalVerseIndex(s.EndSurah, s.EndAyah)
		if st != prevEnd+1 {
			t.Fatalf("porsi tidak kontigu: mulai %d setelah %d", st, prevEnd)
		}
		prevEnd = en
		total += en - st + 1
	}
	if !gotNew {
		t.Fatalf("anggota baru harus mendapat porsi")
	}
	if total != quranpkg.TotalVerses {
		t.Fatalf("total ayat = %d, mau %d", total, quranpkg.TotalVerses)
	}
}

// TestJoin_RecalcProtectsTodaySlot mengunci aturan "mulai dari porsi besok":
// saat anggota baru join di grup yang sudah berjalan, porsi HARI INI tidak
// boleh berubah pemiliknya maupun ayatnya — supaya anggota yang sedang membaca
// hari ini tidak kehilangan gilirannya.
func TestJoin_RecalcProtectsTodaySlot(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, code := seedJoinable(t, store, "u-host")

	if _, err := svc.Start(ctx, groupID, "u-host", StartOptions{}); err != nil {
		t.Fatalf("Start: %v", err)
	}

	// Cari porsi hari ini (2026-09-12) dan rekam pemegang + ayatnya.
	before, _ := store.ListByGroup(ctx, groupID)
	today := day(2026, 9, 12)
	var todaySlot repository.RelaySlotRecord
	found := false
	for _, s := range before {
		if s.ScheduledDate.Equal(today) {
			todaySlot = s
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("porsi hari ini tidak ditemukan di antara %d porsi", len(before))
	}
	origAssignee := todaySlot.AssigneeID
	origStart, origEnd := todaySlot.StartSurah, todaySlot.EndAyah

	if _, err := svc.Join(ctx, JoinInput{UserID: "u-new", Code: code}); err != nil {
		t.Fatalf("Join: %v", err)
	}

	after, _ := store.ListByGroup(ctx, groupID)
	var afterSlot repository.RelaySlotRecord
	for _, s := range after {
		if s.ID == todaySlot.ID {
			afterSlot = s
			break
		}
	}
	if afterSlot.ID == "" {
		t.Fatalf("porsi hari ini hilang setelah join")
	}
	if (origAssignee == nil) != (afterSlot.AssigneeID == nil) ||
		(origAssignee != nil && *origAssignee != *afterSlot.AssigneeID) {
		t.Fatalf("pemegang porsi hari ini berubah: %v → %v", origAssignee, afterSlot.AssigneeID)
	}
	if afterSlot.StartSurah != origStart || afterSlot.EndAyah != origEnd {
		t.Fatalf("ayat porsi hari ini berubah: %d:%d → %d:%d",
			origStart, origEnd, afterSlot.StartSurah, afterSlot.EndAyah)
	}
	if afterSlot.Status != grouventity.RelaySlotScheduled {
		t.Fatalf("status porsi hari ini berubah jadi %q", afterSlot.Status)
	}
}

// TestRelaySlots_PaginationMeta memastikan meta paginasi konsisten dengan total.
func TestRelaySlots_PaginationMeta(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	slots := make([]repository.RelaySlotRecord, 0, 25)
	for i := 1; i <= 25; i++ {
		slots = append(slots, slot(groupID, i, day(2026, 9, 12).AddDate(0, 0, i), 1, i, 1, i+1, grouventity.RelaySlotScheduled, "u-host"))
	}
	store.slots[groupID] = slots
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	page1, meta, _, err := svc.RelaySlots(ctx, groupID, "u-host", pagParams(10, 1), RelaySlotsOptions{Status: "all"})
	if err != nil {
		t.Fatalf("RelaySlots: %v", err)
	}
	if len(page1) != 10 {
		t.Fatalf("halaman 1 = %d, mau 10", len(page1))
	}
	if meta.TotalItems != 25 {
		t.Fatalf("totalItems = %d, mau 25", meta.TotalItems)
	}

	page3, _, _, err := svc.RelaySlots(ctx, groupID, "u-host", pagParams(10, 3), RelaySlotsOptions{Status: "all"})
	if err != nil {
		t.Fatalf("RelaySlots hal 3: %v", err)
	}
	if len(page3) != 5 {
		t.Fatalf("halaman 3 = %d, mau 5 (sisa)", len(page3))
	}
}

// TestRelaySlots_FilterOpenPaginatesInQuery mengunci bug: filter status=open
// dulu diterapkan SETELAH fetch, sehingga porsi terbuka yang berada di luar
// halaman pertama hasil query "semua" tak pernah tampil — halaman kosong
// meski porsi terbuka ada. Filter harus dikerjakan di query, dan total harus
// menghitung hanya porsi terbuka.
func TestRelaySlots_FilterOpenPaginatesInQuery(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	// 25 porsi terjadwal; hanya 2 yang terbuka, dan keduanya jauh (index 20 & 24
	// dalam urutan waktu) — di luar halaman pertama berukuran 10.
	slots := make([]repository.RelaySlotRecord, 0, 25)
	for i := 1; i <= 25; i++ {
		rec := slot(groupID, i, day(2026, 9, 12).AddDate(0, 0, i), 1, i, 1, i+1, grouventity.RelaySlotScheduled, "u-host")
		if i == 20 || i == 24 {
			rec.Status = grouventity.RelaySlotMissed
			rec.OpenForRelay = true
			rec.AssigneeID = nil
		}
		slots = append(slots, rec)
	}
	store.slots[groupID] = slots
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	page1, meta, _, err := svc.RelaySlots(ctx, groupID, "u-host", pagParams(10, 1), RelaySlotsOptions{Status: "open"})
	if err != nil {
		t.Fatalf("RelaySlots open: %v", err)
	}
	if len(page1) != 2 {
		t.Fatalf("halaman open = %d, mau 2 porsi terbuka", len(page1))
	}
	if meta.TotalItems != 2 {
		t.Fatalf("totalItems open = %d, mau 2 (bukan 25)", meta.TotalItems)
	}
	for _, s := range page1 {
		if !s.IsOpenForRelay {
			t.Fatalf("porsi %s tidak terbuka tapi ikut terkirim", s.ID)
		}
		if s.Member != nil {
			t.Fatalf("porsi terbuka %s tidak boleh punya pemegang", s.ID)
		}
	}
}

// TestMe_ReturnsArchivedGroupForActiveMember memastikan anggota aktif tetap bisa
// melihat grupnya walau grup berstatus arsip (perlu untuk layar riwayat/restore).
func TestMe_ReturnsArchivedGroupForActiveMember(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	g := store.groups[groupID]
	g.Status = grouventity.GroupStatusArchived
	store.groups[groupID] = g

	view, err := svc.Me(context.Background(), "u-host")
	if err != nil {
		t.Fatalf("Me: %v", err)
	}
	if view.Group == nil || !view.Group.IsArchived {
		t.Fatalf("anggota aktif harus melihat grup arsip dengan isArchived=true: %+v", view.Group)
	}
}

// failingRecalcStore menyuntik kegagalan pada ReassignRemaining untuk menguji
// perilaku saat rekalkulasi pasca-join gagal. Ia dipasang sebagai port relay.
type failingRecalcStore struct {
	*memStore
	fail bool
}

func (f *failingRecalcStore) ReassignRemaining(ctx context.Context, groupID string, updates []repository.RelaySlotUpdate) error {
	if f.fail {
		return context.DeadlineExceeded
	}

	return f.memStore.ReassignRemaining(ctx, groupID, updates)
}

// ReplaceFutureSlots ikut gagal saat fail=true: fase rebuild grid juga harus
// best-effort, sama seperti reassign.
func (f *failingRecalcStore) ReplaceFutureSlots(ctx context.Context, groupID string, afterDate time.Time, newSlots []repository.RelaySlotRecord) error {
	if f.fail {
		return context.DeadlineExceeded
	}

	return f.memStore.ReplaceFutureSlots(ctx, groupID, afterDate, newSlots)
}

// FindByID meneruskan ke store (RelaySlotRepository butuh method ini).
func (f *failingRecalcStore) FindByID(ctx context.Context, groupID, slotID string) (repository.RelaySlotRecord, bool, error) {
	return f.memStore.findRelaySlot(ctx, groupID, slotID)
}

func (f *failingRecalcStore) FindByIDForUpdate(ctx context.Context, groupID, slotID string) (repository.RelaySlotRecord, bool, error) {
	return f.memStore.findRelaySlot(ctx, groupID, slotID)
}

func (f *failingRecalcStore) MarkDone(ctx context.Context, groupID, slotID string) (repository.RelaySlotRecord, bool, error) {
	return f.memStore.MarkDone(ctx, groupID, slotID)
}

// TestJoin_RecalcFailureKeepsJoinButFlagsFalse mengunci perilaku: bila
// rekalkulasi gagal, join tetap sah (anggota ditambahkan) tetapi
// portionsRecalculated=false dan tidak ada error. Ini keputusan sadar
// (best-effort): papan grup diturunkan ulang pada pembacaan berikutnya. Bila
// kelak rekalkulasi dijadikan fatal, tes ini harus diperbarui.
func TestJoin_RecalcFailureKeepsJoinButFlagsFalse(t *testing.T) {
	store := newMemStore()
	fs := &failingRecalcStore{memStore: store, fail: true}
	svc := New(
		memGroupRepo{store}, store, fs, memSessionRepo{store}, memInviteRepo{store},
		store, store, store,
	).WithTierProvider(tierFor{tier: entitlement.TierFree})
	svc.clock = func() time.Time { return time.Date(2026, 9, 12, 8, 0, 0, 0, time.UTC) }

	ctx := context.Background()
	groupID, code := seedJoinable(t, store, "u-host")
	if _, err := svc.Start(ctx, groupID, "u-host", StartOptions{}); err != nil {
		t.Fatalf("Start: %v", err)
	}

	res, err := svc.Join(ctx, JoinInput{UserID: "u-new", Code: code})
	if err != nil {
		t.Fatalf("join tidak boleh gagal karena recalc best-effort: %v", err)
	}
	if res.PortionsRecalculated {
		t.Fatalf("recalc gagal harus melaporkan false")
	}
	if count, _ := store.CountActive(ctx, groupID); count != 2 {
		t.Fatalf("anggota harus tetap bertambah meski recalc gagal: %d", count)
	}
}

func TestJoin_CapacityBoundaryAtCap(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, code := seedJoinable(t, store, "u-host")

	// Tambah 3 anggota lain → total 4 (host + 3).
	for i := 0; i < 3; i++ {
		store.members[groupID] = append(store.members[groupID], repository.MemberRow{
			UserID: "u-" + itoa(i), Role: grouventity.MemberRoleMember,
			MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-" + itoa(i),
		})
	}

	// Join ke-5 → tepat kapasitas, boleh.
	if _, err := svc.Join(ctx, JoinInput{UserID: "u-fifth", Code: code}); err != nil {
		t.Fatalf("join ke-5 harus boleh: %v", err)
	}
	// Join ke-6 → penuh.
	if _, err := svc.Join(ctx, JoinInput{UserID: "u-sixth", Code: code}); err == nil {
		t.Fatalf("join ke-6 harus ditolak (penuh)")
	}
}
