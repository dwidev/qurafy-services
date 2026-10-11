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

// slotCountOnDate menghitung berapa porsi grup yang jatuh pada satu tanggal.
func slotCountOnDate(store *memStore, groupID string, date time.Time) int {
	count := 0
	for _, rec := range store.slots[groupID] {
		if sameDay(rec.ScheduledDate, date) {
			count++
		}
	}
	return count
}

// activeAdd menyisipkan anggota aktif langsung ke store (tanpa alur undangan).
func activeAdd(store *memStore, groupID string, ids ...string) {
	for _, id := range ids {
		store.members[groupID] = append(store.members[groupID], repository.MemberRow{
			UserID: id, Role: grouventity.MemberRoleMember,
			MembershipStatus: grouventity.MembershipActive,
			JoinedAt:         time.Now(), Name: id,
		})
	}
}

// TestGridRebuild_GrowsDailyPortionsWithMembers mengunci laporan inti:
// grup dimulai dengan 3 anggota (3 porsi/hari), lalu komposisinya berubah sampai
// 5 anggota. Setelah itu porsi BESOK ke depan HARUS mengikuti komposisi terkini
// (5 porsi/hari) — bukan tetap 3 seperti saat dibuat.
//
// Urutan peristiwa meniru laporan: 3 orang → 1 keluar → orang yang sama masuk
// lagi → 2 anggota baru → total 5.
func TestGridRebuild_GrowsDailyPortionsWithMembers(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()

	groupID, code := seedJoinable(t, store, "u-host")
	activeAdd(store, groupID, "u-2")

	// Start: host + u-2 + u-3 = 3 anggota → grid 3 porsi/hari.
	activeAdd(store, groupID, "u-3")
	if _, err := svc.Start(ctx, groupID, "u-host", StartOptions{}); err != nil {
		t.Fatalf("Start: %v", err)
	}

	tomorrow := day(2026, 9, 13)
	if got := slotCountOnDate(store, groupID, tomorrow); got != 3 {
		t.Fatalf("awal: porsi besok = %d, mau 3", got)
	}

	// u-3 keluar.
	if err := svc.Leave(ctx, groupID, "u-3"); err != nil {
		t.Fatalf("Leave u-3: %v", err)
	}
	// u-3 masuk lagi.
	if _, err := svc.Join(ctx, JoinInput{UserID: "u-3", Code: code}); err != nil {
		t.Fatalf("Join u-3 lagi: %v", err)
	}
	// Dua anggota baru.
	for _, id := range []string{"u-4", "u-5"} {
		if _, err := svc.Join(ctx, JoinInput{UserID: id, Code: code}); err != nil {
			t.Fatalf("Join %s: %v", id, err)
		}
	}

	// Total anggota aktif = 5.
	if count, _ := store.CountActive(ctx, groupID); count != 5 {
		t.Fatalf("total anggota = %d, mau 5", count)
	}

	// Porsi besok ke depan harus 5/hari — inilah perbaikan yang diminta.
	if got := slotCountOnDate(store, groupID, tomorrow); got != 5 {
		t.Fatalf("porsi besok = %d, mau 5 (mengikuti komposisi terkini)", got)
	}

	// Dan setiap anggota harus kebagian porsi masa depan.
	future := rangesByTime(t, store, groupID, tomorrow, false)
	seen := map[string]bool{}
	for _, r := range future {
		if r.AssigneeID != nil {
			seen[*r.AssigneeID] = true
		}
	}
	for _, id := range []string{"u-host", "u-2", "u-3", "u-4", "u-5"} {
		if !seen[id] {
			t.Errorf("anggota %s tidak kebagian porsi masa depan", id)
		}
	}

	// Seluruh mushaf tetap tercakup tepat sekali: porsi hari ini + hari lampau +
	// masa depan harus membentuk 1..6236 tanpa celah.
	all := rangesByTime(t, store, groupID, day(2026, 1, 1), true)
	assertContiguousFrom(t, "grid-rebuild-5", all, 1, quranpkg.TotalVerses)
}

// TestGridRebuild_KeepsTodayAndDoneIntact memastikan rebuild TIDAK menyentuh
// porsi hari ini maupun porsi 'done' lampau, apa pun perubahan komposisi.
func TestGridRebuild_KeepsTodayAndDoneIntact(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()

	groupID, code := seedJoinable(t, store, "u-host")
	activeAdd(store, groupID, "u-2")
	if _, err := svc.Start(ctx, groupID, "u-host", StartOptions{}); err != nil {
		t.Fatalf("Start: %v", err)
	}

	today := day(2026, 9, 12)
	yesterday := day(2026, 9, 11)

	// Start membuat grid dari HARI INI ke depan, jadi tak ada porsi lampau.
	// Sisipkan satu porsi 'done' di hari kemarin untuk menguji perlindungannya;
	// ayatnya di luar rentang (dipakai sebagai penanda historis).
	doneRec := slot(groupID, 0, yesterday, 114, 1, 114, 6, grouventity.RelaySlotDone, "u-host")
	store.slots[groupID] = append(store.slots[groupID], doneRec)

	// Rekam porsi hari ini & done SEBELUM perubahan komposisi.
	todayBefore := map[string]repository.RelaySlotRecord{}
	doneBefore := map[string]repository.RelaySlotRecord{}
	for _, rec := range store.slots[groupID] {
		switch {
		case sameDay(rec.ScheduledDate, today):
			todayBefore[rec.ID] = rec
		case rec.Status == grouventity.RelaySlotDone:
			doneBefore[rec.ID] = rec
		}
	}
	if len(todayBefore) == 0 || len(doneBefore) == 0 {
		t.Fatalf("prasyarat gagal: today=%d done=%d", len(todayBefore), len(doneBefore))
	}

	// Tambah 2 anggota → memicu rebuild.
	for _, id := range []string{"u-3", "u-4"} {
		if _, err := svc.Join(ctx, JoinInput{UserID: id, Code: code}); err != nil {
			t.Fatalf("Join %s: %v", id, err)
		}
	}

	// Porsi hari ini harus masih ada, pemegang & ayatnya sama.
	for id, before := range todayBefore {
		after, ok, _ := store.findRelaySlot(ctx, groupID, id)
		if !ok {
			t.Fatalf("porsi hari ini %s hilang setelah rebuild", id)
		}
		if after.StartSurah != before.StartSurah || after.StartAyah != before.StartAyah ||
			after.EndSurah != before.EndSurah || after.EndAyah != before.EndAyah {
			t.Fatalf("porsi hari ini %s berubah ayat: %+v → %+v", id, before, after)
		}
		if !sameAssignee(after.AssigneeID, before.AssigneeID) {
			t.Fatalf("porsi hari ini %s berubah pemegang", id)
		}
	}

	// Porsi done harus utuh.
	for id, before := range doneBefore {
		after, ok, _ := store.findRelaySlot(ctx, groupID, id)
		if !ok {
			t.Fatalf("porsi done %s hilang setelah rebuild", id)
		}
		if after.Status != grouventity.RelaySlotDone {
			t.Fatalf("porsi done %s status berubah jadi %s", id, after.Status)
		}
		if after.StartSurah != before.StartSurah || after.EndAyah != before.EndAyah {
			t.Fatalf("porsi done %s berubah ayat: %+v → %+v", id, before, after)
		}
	}
}

// TestGridRebuild_SkipsWhenRunningPortionExists memastikan rebuild DIBATALKAN
// bila ada porsi masa depan yang sedang dibaca (status running): grid lama
// dipertahankan, hanya di-reassign, agar tak merampas bacaan berjalan.
func TestGridRebuild_SkipsWhenRunningPortionExists(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()

	groupID, code := seedJoinable(t, store, "u-host")
	activeAdd(store, groupID, "u-2")
	if _, err := svc.Start(ctx, groupID, "u-host", StartOptions{}); err != nil {
		t.Fatalf("Start: %v", err)
	}

	// Jadikan porsi BESOK sebagai running — ada yang sedang membaca.
	tomorrow := day(2026, 9, 13)
	slots := store.slots[groupID]
	var runningID string
	for i := range slots {
		if sameDay(slots[i].ScheduledDate, tomorrow) {
			slots[i].Status = grouventity.RelaySlotRunning
			runningID = slots[i].ID
			break
		}
	}
	store.slots[groupID] = slots
	if runningID == "" {
		t.Fatal("tidak ada porsi besok untuk dijadikan running")
	}

	beforeCount := len(store.slots[groupID])

	// Tambah anggota → memicu recalc, tapi rebuild harus dibatalkan.
	if _, err := svc.Join(ctx, JoinInput{UserID: "u-3", Code: code}); err != nil {
		t.Fatalf("Join u-3: %v", err)
	}

	// Jumlah porsi tidak berubah (tidak ada delete+create grid baru).
	if after := len(store.slots[groupID]); after != beforeCount {
		t.Fatalf("grid berubah padahal ada porsi running: %d → %d", beforeCount, after)
	}
	// Porsi running tetap ada & masih running.
	rec, ok, _ := store.findRelaySlot(ctx, groupID, runningID)
	if !ok {
		t.Fatalf("porsi running %s hilang", runningID)
	}
	if rec.Status != grouventity.RelaySlotRunning {
		t.Fatalf("porsi running %s status berubah jadi %s", runningID, rec.Status)
	}
}

// TestGridRebuild_NoUsersNoRebuild memastikan recalc pada grup tanpa anggota
// aktif tidak membangun ulang apa pun.
func TestGridRebuild_NoUsersNoRebuild(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()

	groupID := "grp-nobody"
	store.groups[groupID] = repository.GroupRecord{
		ID: groupID, HostUserID: "u-host", Status: grouventity.GroupStatusActive,
		StartDate: day(2026, 9, 12), TargetDate: day(2026, 10, 6), IsStarted: true,
	}
	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 13), 1, 1, 1, 7, grouventity.RelaySlotScheduled, ""),
	}

	if err := svc.recalculatePortions(ctx, store.groups[groupID]); err != nil {
		t.Fatalf("recalculatePortions: %v", err)
	}
	if len(store.slots[groupID]) != 1 {
		t.Fatalf("tanpa anggota aktif, grid tak boleh berubah")
	}
}

// TestGridRebuild_ShrinksAndRegrowsWithMembers mengunci arah TURUN: saat anggota
// berkurang, porsi harian harus menyusut kembali mengikuti komposisi terkini —
// bukan hanya bisa tumbuh. Lalu saat bertambah lagi, ia naik lagi. Ini menutup
// celah yang tak dicakup tes "dua join berturut-turut" (yang keduanya naik).
func TestGridRebuild_ShrinksAndRegrowsWithMembers(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()

	groupID, code := seedJoinable(t, store, "u-host")
	activeAdd(store, groupID, "u-2", "u-3", "u-4")

	// Start dengan 4 anggota → 4 porsi/hari.
	if _, err := svc.Start(ctx, groupID, "u-host", StartOptions{}); err != nil {
		t.Fatalf("Start: %v", err)
	}

	tomorrow := day(2026, 9, 13)
	if got := slotCountOnDate(store, groupID, tomorrow); got != 4 {
		t.Fatalf("awal: porsi besok = %d, mau 4", got)
	}

	// Dua anggota keluar → 2 anggota tersisa → grid harus menyusut ke 2/hari.
	if err := svc.Leave(ctx, groupID, "u-3"); err != nil {
		t.Fatalf("Leave u-3: %v", err)
	}
	if err := svc.Leave(ctx, groupID, "u-4"); err != nil {
		t.Fatalf("Leave u-4: %v", err)
	}
	if err := svc.recalculatePortions(ctx, store.groups[groupID]); err != nil {
		t.Fatalf("recalc setelah keluar: %v", err)
	}
	if got := slotCountOnDate(store, groupID, tomorrow); got != 2 {
		t.Fatalf("setelah 2 keluar: porsi besok = %d, mau 2 (menyusut)", got)
	}

	// Dua anggota masuk lagi → naik kembali ke 4/hari.
	for _, id := range []string{"u-5", "u-6"} {
		if _, err := svc.Join(ctx, JoinInput{UserID: id, Code: code}); err != nil {
			t.Fatalf("Join %s: %v", id, err)
		}
	}
	if got := slotCountOnDate(store, groupID, tomorrow); got != 4 {
		t.Fatalf("setelah 2 masuk: porsi besok = %d, mau 4 (naik lagi)", got)
	}

	// Mushaf tetap utuh di setiap keadaan.
	all := rangesByTime(t, store, groupID, day(2026, 1, 1), true)
	assertContiguousFrom(t, "grid-shrink-regrow", all, 1, quranpkg.TotalVerses)
}

// TestGridRebuild_CapsPortionsWhenMembersExceedDays mengunci gerbang
// portionsPerDay saat anggota > 2×hari: jumlah porsi per hari DIBATASI ke
// `2×hari`, bukan `jumlah anggota`. Konsekuensinya sebagian anggota tidak
// kebagian porsi pada hari itu dan berotasi antar hari — keputusan produk yang
// sengaja (lihat khatam-group.md §3.A.2). Tes ini mengunci agar tak ada yang
// diam-diam mengubahnya menjadi "satu porsi per anggota".
func TestGridRebuild_CapsPortionsWhenMembersExceedDays(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()

	groupID := "grp-crowded"
	// TargetDate hanya 3 hari (12,13,14 Sep) → D=3, batas = 2×3 = 6 porsi/hari.
	store.groups[groupID] = repository.GroupRecord{
		ID: groupID, HostUserID: "u-host", Status: grouventity.GroupStatusActive,
		StartDate: day(2026, 9, 12), TargetDate: day(2026, 9, 14),
		IsStarted: true, HostTimezone: "UTC",
	}
	// 10 anggota aktif — jauh melebihi batas 6/hari.
	ids := []string{"u-host"}
	for i := 1; i <= 9; i++ {
		ids = append(ids, "u-"+itoa(i))
	}
	activeAdd(store, groupID, ids[1:]...)

	// Grid awal meniru Start: 6 porsi/hari (batas), bukan 10.
	if got := portionsPerDay(len(ids), 3); got != 6 {
		t.Fatalf("prasyarat: portionsPerDay(10,3) = %d, mau 6", got)
	}

	// Beri porsi awal 1/hari agar meniru grid yang perlu tumbuh, lalu recalc.
	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 13), 1, 1, 2, 100, grouventity.RelaySlotScheduled, "u-host"),
		slot(groupID, 2, day(2026, 9, 14), 2, 101, 114, 6, grouventity.RelaySlotScheduled, "u-1"),
	}

	if err := svc.recalculatePortions(ctx, store.groups[groupID]); err != nil {
		t.Fatalf("recalculatePortions: %v", err)
	}

	// Porsi per hari dibatasi 6, bukan 10.
	if got := slotCountOnDate(store, groupID, day(2026, 9, 13)); got != 6 {
		t.Fatalf("porsi 13 Sep = %d, mau 6 (batas 2×D, bukan 10 anggota)", got)
	}
	if got := slotCountOnDate(store, groupID, day(2026, 9, 14)); got != 6 {
		t.Fatalf("porsi 14 Sep = %d, mau 6", got)
	}

	// Mushaf tetap utuh: 6 (13 Sep) + 6 (14 Sep) porsi menutupi 6236 tanpa celah.
	all := rangesByTime(t, store, groupID, day(2026, 1, 1), true)
	assertContiguousFrom(t, "grid-crowded", all, 1, quranpkg.TotalVerses)
}

// sameAssignee membandingkan dua pemegang porsi (nullable).
func sameAssignee(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
