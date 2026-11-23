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

// versesAssigned ke satuan ayat untuk seorang assignee di seluruh porsi grup.
// Dipakai mengukur "beban" (berapa banyak ayat) yang jatuh ke satu orang.
func versesAssigned(t *testing.T, store *memStore, groupID, userID string) int {
	t.Helper()
	total := 0
	for _, rec := range store.slots[groupID] {
		if rec.AssigneeID == nil || *rec.AssigneeID != userID {
			continue
		}
		start, err := quranpkg.GlobalVerseIndex(rec.StartSurah, rec.StartAyah)
		if err != nil {
			t.Fatalf("global start: %v", err)
		}
		end, err := quranpkg.GlobalVerseIndex(rec.EndSurah, rec.EndAyah)
		if err != nil {
			t.Fatalf("global end: %v", err)
		}
		total += end - start + 1
	}
	return total
}

// slotOf mengembalikan porsi milik satu hari (untuk asersi tak tersentuh).
func slotOf(t *testing.T, store *memStore, groupID, slotID string) repository.RelaySlotRecord {
	t.Helper()
	for _, rec := range store.slots[groupID] {
		if rec.ID == slotID {
			return rec
		}
	}
	t.Fatalf("porsi %s tidak ditemukan", slotID)
	return repository.RelaySlotRecord{}
}

// TestLeaveThenJoin_BalancesLoadForRemainingMember mengunci kekhawatiran inti:
// saat A keluar lalu N bergabung, anggota lama B TIDAK boleh jadi menanggung
// ayat baru yang berlebihan. Recalc harus mengembalikan beban B ke sekitar
// "bagi rata" antar-anggota aktif (B & N), bukan menyisakan seluruh sisa ke B.
//
// Skenario (hari ini = 2026-09-12):
//   - A, B anggota sejak awal; 4 porsi besok+ dibagi 2 (2 slot/orang).
//   - A keluar → porsi A yang belum selesai jadi open_for_relay.
//   - N join → recalc membagi ulang sisa porsi BESOK+ ke anggota aktif (B, N).
func TestLeaveThenJoin_BalancesLoadForRemainingMember(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, code := seedJoinable(t, store, "u-host") // host = u-host

	// Anggota A dan B ikut sejak awal.
	for _, id := range []string{"u-A", "u-B"} {
		store.members[groupID] = append(store.members[groupID], repository.MemberRow{
			UserID: id, Role: grouventity.MemberRoleMember,
			MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: id,
		})
	}

	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	// Empat porsi besok ke depan (hari ini 2026-09-12). A dapat slot 1 & 2,
	// B dapat slot 3 & 4 — hasil pembagian awal yang wajar.
	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 13), 1, 1, 2, 100, grouventity.RelaySlotScheduled, "u-A"),
		slot(groupID, 2, day(2026, 9, 14), 2, 101, 3, 100, grouventity.RelaySlotScheduled, "u-A"),
		slot(groupID, 3, day(2026, 9, 15), 3, 101, 5, 100, grouventity.RelaySlotScheduled, "u-B"),
		slot(groupID, 4, day(2026, 9, 16), 5, 101, 8, 100, grouventity.RelaySlotScheduled, "u-B"),
	}

	// A keluar; porsinya (belum selesai) dibuka agar bisa diambil siapa saja.
	if err := svc.Leave(ctx, groupID, "u-A"); err != nil {
		t.Fatalf("Leave A: %v", err)
	}

	// N bergabung → memicu recalc.
	if _, err := svc.Join(ctx, JoinInput{UserID: "u-N", Code: code}); err != nil {
		t.Fatalf("Join N: %v", err)
	}

	// Beban B tidak boleh lagi seluruh sisa; ia berbagi dengan N.
	loadB := versesAssigned(t, store, groupID, "u-B")
	loadN := versesAssigned(t, store, groupID, "u-N")

	if loadB == 0 || loadN == 0 {
		t.Fatalf("B & N harus sama-sama kebagian: B=%d, N=%d", loadB, loadN)
	}
	// Selisih wajar: allocator membagi sisa ayat; beda maksimum 1 ayat per slot.
	if diff := loadB - loadN; diff > 4 || diff < -4 {
		t.Fatalf("beban B (%d) vs N (%d) terlalu timpang — B seperti menanggung jatah A", loadB, loadN)
	}
}

// TestLeaveThenJoin_ProtectsTodayAndPastSlots memastikan recalc saat N join
// TIDAK menyentuh porsi hari ini/lampau maupun porsi 'done' — jadi pembaca
// hari ini dan kontribusi historis aman.
func TestLeaveThenJoin_ProtectsTodayAndPastSlots(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, code := seedJoinable(t, store, "u-host")

	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	store.members[groupID] = append(store.members[groupID],
		repository.MemberRow{UserID: "u-A", Role: grouventity.MemberRoleMember,
			MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-A"})

	// Hari ini = 2026-09-12.
	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 11), 1, 1, 2, 50, grouventity.RelaySlotDone, "u-A"),         // lampau, selesai
		slot(groupID, 2, day(2026, 9, 12), 2, 51, 2, 200, grouventity.RelaySlotTaken, "u-A"),      // HARI INI, berjalan
		slot(groupID, 3, day(2026, 9, 13), 2, 201, 4, 100, grouventity.RelaySlotScheduled, "u-A"), // besok
	}

	before := slotOf(t, store, groupID, groupID+"-slot-1")
	beforeToday := slotOf(t, store, groupID, groupID+"-slot-2")

	if _, err := svc.Join(ctx, JoinInput{UserID: "u-N", Code: code}); err != nil {
		t.Fatalf("Join N: %v", err)
	}

	after := slotOf(t, store, groupID, groupID+"-slot-1")
	afterToday := slotOf(t, store, groupID, groupID+"-slot-2")

	if after.StartSurah != before.StartSurah || after.EndSurah != before.EndSurah ||
		after.StartAyah != before.StartAyah || after.EndAyah != before.EndAyah {
		t.Fatalf("porsi 'done' lampau berubah: %+v → %+v", before, after)
	}
	if afterToday.StartSurah != beforeToday.StartSurah || afterToday.EndSurah != beforeToday.EndSurah {
		t.Fatalf("porsi HARI INI berubah: %+v → %+v", beforeToday, afterToday)
	}
	if afterToday.AssigneeID == nil || *afterToday.AssigneeID != "u-A" {
		t.Fatalf("pemegang porsi hari ini harus tetap u-A, dapat %v", afterToday.AssigneeID)
	}
}

// TestLeaveThenJoin_RecalcReclaimsFutureOpenSlots mengunci keputusan produk:
// porsi terbuka (open_for_relay) yang jatuh BESOK ke depan ikut dibagi ulang
// oleh recalc saat N join — jadi tidak "terbuka" lagi, melainkan langsung
// berpemilik baru lewat pembagian rata ke anggota aktif.
//
// Sejak grid dibangun ulang mengikuti komposisi anggota (mis. anggota berubah),
// slot lama diganti slot baru — jadi porsi diperiksa per-tanggal, bukan per-ID.
//
// Porsi terbuka HARI INI/lampau tetap terbuka (tidak disentuh) — lihat tes
// proteksi hari ini di atas.
func TestLeaveThenJoin_RecalcReclaimsFutureOpenSlots(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, code := seedJoinable(t, store, "u-host")

	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	// Porsi besok yang sudah terbuka: assignee NULL, open_for_relay true.
	open := slot(groupID, 1, day(2026, 9, 13), 1, 1, 3, 100, grouventity.RelaySlotScheduled, "")
	open.OpenForRelay = true
	kept := slot(groupID, 2, day(2026, 9, 14), 3, 101, 6, 100, grouventity.RelaySlotScheduled, "")
	kept.OpenForRelay = true
	store.slots[groupID] = []repository.RelaySlotRecord{open, kept}

	if _, err := svc.Join(ctx, JoinInput{UserID: "u-N", Code: code}); err != nil {
		t.Fatalf("Join N: %v", err)
	}

	// Seluruh porsi masa depan (>= besok) yang ada harus sudah punya pemegang dan
	// tidak lagi terbuka.
	future := rangesByTime(t, store, groupID, day(2026, 9, 13), true)
	if len(future) == 0 {
		t.Fatal("harus ada porsi masa depan setelah recalc")
	}
	for _, r := range future {
		if r.OpenForRelay {
			t.Fatalf("porsi masa depan %s masih terbuka setelah recalc", r.ID)
		}
		if r.AssigneeID == nil {
			t.Fatalf("porsi masa depan %s tanpa pemegang setelah recalc", r.ID)
		}
	}
}
