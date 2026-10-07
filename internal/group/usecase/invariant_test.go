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

// ---------------------------------------------------------------------------
// Invariant keterurutan ayat (BR-GROUP-10).
//
// Inti jaminan fitur khatam: porsi-porsi estafet, bila diurutkan menurut waktu
// giliran, HARUS membentuk rentang ayat yang MENYAMBUNG TEPAT — tanpa celah,
// tanpa tumpang tindih, mulai dari ayat pembuka yang dibagi hingga tepat ayat
// 6236. Tidak ada pengacakan: satu kursor "pos" hanya bergerak maju.
//
// Helper di bawah mengunci invariant itu sekali, lalu dipakai ulang oleh semua
// skenario (pembagian awal, recalc join, recalc keluar, recalc berulang, dst).
// ---------------------------------------------------------------------------

// slotRange adalah rentang ayat global satu porsi, hasil konversi (surah, ayat)
// → ordinal global.
type slotRange struct {
	ID                 string
	Start              int
	End                int
	ScheduledDate      time.Time
	Status             grouventity.RelaySlotStatus
	AssigneeID         *string
	OpenForRelay       bool
	RawStartS, RawEndA int
	RawStartA, RawEndS int
}

// rangeOf mengubah satu record porsi menjadi rentang ordinal global.
func rangeOf(t *testing.T, rec repository.RelaySlotRecord) slotRange {
	t.Helper()
	start, err := quranpkg.GlobalVerseIndex(rec.StartSurah, rec.StartAyah)
	if err != nil {
		t.Fatalf("start global porsi %s: %v", rec.ID, err)
	}
	end, err := quranpkg.GlobalVerseIndex(rec.EndSurah, rec.EndAyah)
	if err != nil {
		t.Fatalf("end global porsi %s: %v", rec.ID, err)
	}
	if end < start {
		t.Fatalf("porsi %s terbalik: start %d > end %d", rec.ID, start, end)
	}
	return slotRange{
		ID: rec.ID, Start: start, End: end,
		ScheduledDate: rec.ScheduledDate, Status: rec.Status,
		AssigneeID: rec.AssigneeID, OpenForRelay: rec.OpenForRelay,
		RawStartS: rec.StartSurah, RawStartA: rec.StartAyah,
		RawEndS: rec.EndSurah, RawEndA: rec.EndAyah,
	}
}

// assertContiguousFrom memeriksa bahwa porsi-porsi (yang sudah diurutkan waktu)
// membentuk deretan tanpa celah/tumpang mulai dari `expectStart` hingga tepat
// `expectEndInclusive`. Bila expectStart <= 0, mulai dari ayat 1.
func assertContiguousFrom(t *testing.T, label string, ranges []slotRange, expectStart, expectEndInclusive int) {
	t.Helper()
	if len(ranges) == 0 {
		t.Fatalf("%s: tidak ada porsi untuk diperiksa", label)
	}
	if expectStart < 1 {
		expectStart = 1
	}

	// Urutan papan harus monoton: setiap slot mulai di akhir slot sebelumnya + 1.
	if ranges[0].Start != expectStart {
		t.Fatalf("%s: porsi pertama mulai %d, mau %d", label, ranges[0].Start, expectStart)
	}
	prevEnd := expectStart - 1
	for i, r := range ranges {
		if r.Start != prevEnd+1 {
			t.Fatalf("%s: porsi ke-%d (%s) mulai %d, mau %d — CELAH atau TUMPANG TINDIH",
				label, i, r.ID, r.Start, prevEnd+1)
		}
		if r.End < r.Start {
			t.Fatalf("%s: porsi %s rentang terbalik %d..%d", label, r.ID, r.Start, r.End)
		}
		prevEnd = r.End
	}
	if prevEnd != expectEndInclusive {
		t.Fatalf("%s: porsi terakhir berakhir %d, mau %d", label, prevEnd, expectEndInclusive)
	}
}

// snapshotSlots mengambil salinan porsi sebuah grup dalam urutan stabil
// (menurut ID) untuk dibandingkan sebelum/sesudah operasi.
func snapshotSlots(t *testing.T, store *memStore, groupID string) map[string]repository.RelaySlotRecord {
	t.Helper()
	out := map[string]repository.RelaySlotRecord{}
	for _, rec := range store.slots[groupID] {
		out[rec.ID] = rec
	}
	return out
}

// assertUnchanged memastikan porsi `id` identik (ayat, pemegang, status, open)
// antara snapshot `before` dan keadaan sekarang.
func assertUnchanged(t *testing.T, store *memStore, groupID, id string, before map[string]repository.RelaySlotRecord) {
	t.Helper()
	old, ok := before[id]
	if !ok {
		t.Fatalf("snapshot tidak punya porsi %s", id)
	}
	var now *repository.RelaySlotRecord
	for i := range store.slots[groupID] {
		if store.slots[groupID][i].ID == id {
			now = &store.slots[groupID][i]
			break
		}
	}
	if now == nil {
		t.Fatalf("porsi %s hilang", id)
	}
	if now.StartSurah != old.StartSurah || now.StartAyah != old.StartAyah ||
		now.EndSurah != old.EndSurah || now.EndAyah != old.EndAyah {
		t.Fatalf("porsi %s ayatnya berubah: %+v → %+v", id, old, *now)
	}
	if now.Status != old.Status {
		t.Fatalf("porsi %s statusnya berubah: %s → %s", id, old.Status, now.Status)
	}
	if now.OpenForRelay != old.OpenForRelay {
		t.Fatalf("porsi %s open_for_relay berubah: %v → %v", id, old.OpenForRelay, now.OpenForRelay)
	}
	if (now.AssigneeID == nil) != (old.AssigneeID == nil) {
		t.Fatalf("porsi %s kepemilikan berubah: %v → %v", id, old.AssigneeID, now.AssigneeID)
	}
	if now.AssigneeID != nil && old.AssigneeID != nil && *now.AssigneeID != *old.AssigneeID {
		t.Fatalf("porsi %s pemegang berubah: %s → %s", id, *old.AssigneeID, *now.AssigneeID)
	}
}

// rangesByTime mengambil porsi grup yang HANYA tidak-selesai & HANYA mulai dari
// tanggal tertentu (inklusif), diurutkan menurut waktu giliran.
func rangesByTime(t *testing.T, store *memStore, groupID string, fromDate time.Time, includeDone bool) []slotRange {
	t.Helper()
	recs := append([]repository.RelaySlotRecord(nil), store.slots[groupID]...)
	sortByTime(recs)

	out := make([]slotRange, 0, len(recs))
	for _, rec := range recs {
		if rec.ScheduledDate.Before(fromDate) {
			continue
		}
		if !includeDone && rec.Status == grouventity.RelaySlotDone {
			continue
		}
		out = append(out, rangeOf(t, rec))
	}
	return out
}

// ---------------------------------------------------------------------------
// A. Pembagian awal: 6236 ayat tersambung tanpa celah/tumpang.
// ---------------------------------------------------------------------------

// TestInvariant_InitialDistributionContiguous banyak kombinasi anggota×hari
// tetap menghasilkan 6236 ayat bersambung.
func TestInvariant_InitialDistributionContiguous(t *testing.T) {
	cases := []struct {
		name    string
		members int
		days    int
	}{
		{"1 anggota 1 hari", 1, 1},
		{"1 anggota 30 hari", 1, 30},
		{"2 anggota 30 hari", 2, 30},
		{"5 anggota 100 hari", 5, 100},
		{"50 anggota 7 hari", 50, 7},
		{"10 anggota 3 hari", 10, 3},
		{"3 anggota 1 hari", 3, 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ids := make([]string, 0, tc.members)
			for i := 0; i < tc.members; i++ {
				ids = append(ids, "u-"+itoa(i))
			}
			start := date(2026, 1, 1)
			target := start.AddDate(0, 0, tc.days-1)

			portions := buildRelayPortions(ids, start, target, time.UTC)
			if len(portions) == 0 {
				t.Fatal("pembagian kosong")
			}

			ranges := make([]slotRange, 0, len(portions))
			for _, p := range portions {
				startIdx, err := quranpkg.GlobalVerseIndex(p.StartSurah, p.StartAyah)
				if err != nil {
					t.Fatalf("start: %v", err)
				}
				endIdx, err := quranpkg.GlobalVerseIndex(p.EndSurah, p.EndAyah)
				if err != nil {
					t.Fatalf("end: %v", err)
				}
				ranges = append(ranges, slotRange{ID: p.AssigneeID, Start: startIdx, End: endIdx})
			}
			// Porsi buildRelayPortions sudah dalam urutan hari→slot (monoton).
			assertContiguousFrom(t, tc.name, ranges, 1, quranpkg.TotalVerses)
		})
	}
}

// ---------------------------------------------------------------------------
// B. Recalc setelah 1 anggota bergabung di tengah jalan.
// ---------------------------------------------------------------------------

// TestInvariant_RecalcAfterJoinContiguous memastikan setelah anggota baru join,
// porsi besok ke atas tetap bersambung dari ayat awal porsi terbuka sampai 6236.
func TestInvariant_RecalcAfterJoinContiguous(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, code := seedJoinable(t, store, "u-host")

	// Host + 2 anggota awal.
	for _, id := range []string{"u-1", "u-2"} {
		store.members[groupID] = append(store.members[groupID], repository.MemberRow{
			UserID: id, Role: grouventity.MemberRoleMember,
			MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: id,
		})
	}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	// Porsi: 1 lampau(done), 1 HARI INI, 4 besok+ (hari ini = 2026-09-12).
	startGlobal, _ := quranpkg.GlobalVerseIndex(4, 1) // awal porsi besok pertama
	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 11), 1, 1, 2, 100, grouventity.RelaySlotDone, "u-host"),
		slot(groupID, 2, day(2026, 9, 12), 2, 101, 3, 100, grouventity.RelaySlotRunning, "u-1"),
		slot(groupID, 3, day(2026, 9, 13), 4, 1, 6, 50, grouventity.RelaySlotScheduled, "u-2"),
		slot(groupID, 4, day(2026, 9, 14), 6, 51, 10, 50, grouventity.RelaySlotScheduled, "u-host"),
		slot(groupID, 5, day(2026, 9, 15), 10, 51, 20, 50, grouventity.RelaySlotScheduled, "u-1"),
		slot(groupID, 6, day(2026, 9, 16), 20, 51, 114, 6, grouventity.RelaySlotScheduled, "u-2"),
	}

	if _, err := svc.Join(ctx, JoinInput{UserID: "u-new", Code: code}); err != nil {
		t.Fatalf("Join: %v", err)
	}

	// Porsi besok+ harus bersambung dari startGlobal (= 4:1) sampai 6236.
	rest := rangesByTime(t, store, groupID, day(2026, 9, 13), false)
	assertContiguousFrom(t, "recalc-after-join", rest, startGlobal, quranpkg.TotalVerses)

	// Porsi hari ini & lampau tidak boleh berubah.
	// (sudah dicek detail di TestLeaveThenJoin_ProtectsTodayAndPastSlots)
}

// ---------------------------------------------------------------------------
// C. Recalc setelah anggota keluar (porsi jadi open) + anggota baru join.
// ---------------------------------------------------------------------------

// TestInvariant_RecalcAfterLeaveAndJoinContiguous menutup skenario campuran:
// A keluar (porsinya terbuka) lalu N join — porsi besok+ tetap bersambung.
func TestInvariant_RecalcAfterLeaveAndJoinContiguous(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, code := seedJoinable(t, store, "u-host")

	for _, id := range []string{"u-A", "u-B"} {
		store.members[groupID] = append(store.members[groupID], repository.MemberRow{
			UserID: id, Role: grouventity.MemberRoleMember,
			MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: id,
		})
	}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	startGlobal, _ := quranpkg.GlobalVerseIndex(6, 1)
	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 12), 1, 1, 5, 120, grouventity.RelaySlotRunning, "u-host"), // hari ini
		slot(groupID, 2, day(2026, 9, 13), 6, 1, 10, 60, grouventity.RelaySlotScheduled, "u-A"),
		slot(groupID, 3, day(2026, 9, 14), 10, 61, 20, 60, grouventity.RelaySlotScheduled, "u-B"),
		slot(groupID, 4, day(2026, 9, 15), 20, 61, 40, 60, grouventity.RelaySlotScheduled, "u-A"),
		slot(groupID, 5, day(2026, 9, 16), 40, 61, 114, 6, grouventity.RelaySlotScheduled, "u-B"),
	}

	if err := svc.Leave(ctx, groupID, "u-A"); err != nil {
		t.Fatalf("Leave A: %v", err)
	}
	if _, err := svc.Join(ctx, JoinInput{UserID: "u-N", Code: code}); err != nil {
		t.Fatalf("Join N: %v", err)
	}

	rest := rangesByTime(t, store, groupID, day(2026, 9, 13), false)
	assertContiguousFrom(t, "recalc-after-leave-join", rest, startGlobal, quranpkg.TotalVerses)

	// u-A yang sudah keluar tidak boleh lagi memegang porsi masa depan.
	for _, r := range rest {
		if r.AssigneeID != nil && *r.AssigneeID == "u-A" {
			t.Fatalf("porsi masa depan %s masih dipegang anggota keluar u-A", r.ID)
		}
	}
}

// ---------------------------------------------------------------------------
// D. Recalc berulang (join → recalc → join lagi → recalc) tidak melenceng.
// ---------------------------------------------------------------------------

// TestInvariant_RecalcRepeatedNoDrift memastikan dua kali recalc berturut-turut
// (dua join berurutan) tetap menghasilkan pembagian bersambung dan mantap —
// tidak ada pergeseran (drift) ayat antar-recalc.
func TestInvariant_RecalcRepeatedNoDrift(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()
	groupID, code := seedJoinable(t, store, "u-host")

	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-1", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-1",
	})
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 12), 1, 1, 5, 100, grouventity.RelaySlotRunning, "u-host"),
		slot(groupID, 2, day(2026, 9, 13), 6, 1, 20, 50, grouventity.RelaySlotScheduled, "u-host"),
		slot(groupID, 3, day(2026, 9, 14), 20, 51, 50, 50, grouventity.RelaySlotScheduled, "u-1"),
		slot(groupID, 4, day(2026, 9, 15), 50, 51, 114, 6, grouventity.RelaySlotScheduled, "u-1"),
	}

	startGlobal, _ := quranpkg.GlobalVerseIndex(6, 1)

	// Join pertama.
	if _, err := svc.Join(ctx, JoinInput{UserID: "u-2", Code: code}); err != nil {
		t.Fatalf("Join 1: %v", err)
	}
	rest1 := rangesByTime(t, store, groupID, day(2026, 9, 13), false)
	assertContiguousFrom(t, "recalc-1", rest1, startGlobal, quranpkg.TotalVerses)

	// Join kedua; ayat hari ini & lampau tetap, sisanya dibagi ulang lagi.
	if _, err := svc.Join(ctx, JoinInput{UserID: "u-3", Code: code}); err != nil {
		t.Fatalf("Join 2: %v", err)
	}
	rest2 := rangesByTime(t, store, groupID, day(2026, 9, 13), false)
	assertContiguousFrom(t, "recalc-2", rest2, startGlobal, quranpkg.TotalVerses)

	// Titik mulai porsi besok pertama harus sama pada kedua recalc (tidak drift).
	if rest1[0].Start != rest2[0].Start {
		t.Fatalf("titik mulai bergeser antar-recalc: %d → %d", rest1[0].Start, rest2[0].Start)
	}
}

// ---------------------------------------------------------------------------
// E. Porsi yang menyeberang batas surah tetap urut & tercakup.
// ---------------------------------------------------------------------------

// TestInvariant_RecalcAcrossSurahBoundary memakai rentang target besar sehingga
// tiap porsi kecil dan banyak menyeberangi batas surah; invariant tetap berlaku.
func TestInvariant_RecalcAcrossSurahBoundary(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()
	groupID, code := seedJoinable(t, store, "u-host")

	for _, id := range []string{"u-1", "u-2", "u-3"} {
		store.members[groupID] = append(store.members[groupID], repository.MemberRow{
			UserID: id, Role: grouventity.MemberRoleMember,
			MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: id,
		})
	}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	// 60 porsi besok+ dari ayat 1..6236 (kasar), tiap porsi menyeberang surah.
	startGlobal := 1
	slots := make([]repository.RelaySlotRecord, 0, 61)
	slots = append(slots, slot(groupID, 1, day(2026, 9, 12), 1, 1, 1, 7, grouventity.RelaySlotRunning, "u-host"))
	// Bagi [1..6236] jadi 60 potongan; hari ke-(i+2).
	pos := 1
	perDay := quranpkg.TotalVerses / 60
	for i := 0; i < 60; i++ {
		startS, startA, _ := quranpkg.VerseFromGlobalIndex(pos)
		end := pos + perDay - 1
		if i == 59 {
			end = quranpkg.TotalVerses
		}
		endS, endA, _ := quranpkg.VerseFromGlobalIndex(end)
		slots = append(slots, slot(groupID, i+2, day(2026, 9, 13).AddDate(0, 0, i), startS, startA, endS, endA, grouventity.RelaySlotScheduled, "u-host"))
		pos = end + 1
	}
	store.slots[groupID] = slots

	if _, err := svc.Join(ctx, JoinInput{UserID: "u-new", Code: code}); err != nil {
		t.Fatalf("Join: %v", err)
	}

	rest := rangesByTime(t, store, groupID, day(2026, 9, 13), false)
	assertContiguousFrom(t, "recalc-across-surah", rest, startGlobal, quranpkg.TotalVerses)
}

// ---------------------------------------------------------------------------
// F. Recalc tidak menyentuh porsi done & hari ini/lampau (immutability).
// ---------------------------------------------------------------------------

// TestInvariant_RecalcDoesNotTouchPastAndDone merinci immutability pada
// skenario join: porsi status 'done' maupun jadwal hari ini ke belakang harus
// identik sebelum vs sesudah recalc.
func TestInvariant_RecalcDoesNotTouchPastAndDone(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, code := seedJoinable(t, store, "u-host")

	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 10), 1, 1, 2, 40, grouventity.RelaySlotDone, "u-host"),     // done lampau
		slot(groupID, 2, day(2026, 9, 11), 2, 41, 3, 40, grouventity.RelaySlotMissed, "u-host"),  // missed lampau
		slot(groupID, 3, day(2026, 9, 12), 3, 41, 5, 40, grouventity.RelaySlotRunning, "u-host"), // hari ini
		slot(groupID, 4, day(2026, 9, 13), 5, 41, 15, 40, grouventity.RelaySlotScheduled, "u-host"),
		slot(groupID, 5, day(2026, 9, 14), 15, 41, 114, 6, grouventity.RelaySlotScheduled, "u-host"),
	}

	before := snapshotSlots(t, store, groupID)

	if _, err := svc.Join(ctx, JoinInput{UserID: "u-new", Code: code}); err != nil {
		t.Fatalf("Join: %v", err)
	}

	for _, id := range []string{groupID + "-slot-1", groupID + "-slot-2", groupID + "-slot-3"} {
		assertUnchanged(t, store, groupID, id, before)
	}
}
