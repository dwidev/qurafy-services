package usecase

import (
	"context"
	"testing"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/entitlement"
)

// Tes di berkas ini mengunci keputusan: progres per-anggota TIDAK lagi dihitung
// dengan menarik seluruh papan grup (ListByGroup), melainkan lewat agregat
// database (ProgressByAssignee / ProgressByAssigneeForGroupIDs). Yang dijaga
// bukan sekadar angkanya benar, tetapi juga BENTUK AKSES-nya: jalur roster tidak
// boleh memanggil ListByGroup, dan jalur batch riwayat tidak boleh memanggil
// ListByGroupIDs. Kalau kelak seseorang mengembalikan pola lama, tes ini gagal.

// seedLopsidedBoard menanam grup berjalan dengan papan yang TIDAK seimbang:
// setiap anggota memegang beberapa porsi dengan jumlah tuntas berbeda-beda.
// Tujuannya agar salah hitung per-user (mis. tertukar antar anggota) pasti
// ketahuan, bukan kebetulan lolos karena semua sama.
func seedLopsidedBoard(t *testing.T, store *memStore, groupID string) {
	t.Helper()

	const members = 6
	const perMember = 4

	var slots []repository.RelaySlotRecord
	dayNum := 1
	for m := 0; m < members; m++ {
		userID := "u-" + string(rune('a'+m))
		store.members[groupID] = append(store.members[groupID], repository.MemberRow{
			UserID:           userID,
			Role:             grouventity.MemberRoleMember,
			MembershipStatus: grouventity.MembershipActive,
			Name:             userID,
			ProgressVisible:  true,
		})
		for p := 0; p < perMember; p++ {
			status := grouventity.RelaySlotScheduled
			// Anggota ke-m menuntaskan tepat m porsi → progres berbeda tiap orang.
			if p < m {
				status = grouventity.RelaySlotDone
			}
			slots = append(slots, slot(
				groupID, dayNum, day(2026, 9, 11+dayNum), 1, dayNum, 1, dayNum+1, status, userID,
			))
			dayNum++
		}
	}
	store.slots[groupID] = slots

	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g
}

// TestProgressAggregate_RosterAvoidsFullBoard mengunci: penyusunan tampilan grup
// (jalur /groups/me) menghitung progres per-anggota lewat agregat dan TIDAK
// menarik seluruh papan.
func TestProgressAggregate_RosterAvoidsFullBoard(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	seedLopsidedBoard(t, store, groupID)

	store.resetReadCalls()
	group, err := svc.groupViewFor(ctx, store.groups[groupID], "u-host")
	if err != nil {
		t.Fatalf("groupViewFor: %v", err)
	}

	if n := store.readCalls["ListByGroup"]; n != 0 {
		t.Fatalf("roster memanggil ListByGroup %d kali; harusnya agregat ProgressByAssignee", n)
	}
	if n := store.readCalls["ProgressByAssignee"]; n != 1 {
		t.Fatalf("roster memanggil ProgressByAssignee %d kali, mau tepat 1", n)
	}

	// Angka tetap sama dengan oracle papan penuh.
	assertRosterProgress(t, group.Members, progressByUser(store.slots[groupID]))
}

// TestProgressAggregate_HistoryBatchAvoidsFullBoard mengunci: tab riwayat
// (banyak grup) memakai agregat batch, bukan menarik papan tiap grup.
func TestProgressAggregate_HistoryBatchAvoidsFullBoard(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	seedLopsidedBoard(t, store, groupID)
	store.history["u-host"] = []string{groupID}

	store.resetReadCalls()
	if _, err := svc.History(ctx, "u-host"); err != nil {
		t.Fatalf("History: %v", err)
	}

	if n := store.readCalls["ListByGroupIDs"]; n != 0 {
		t.Fatalf("History memanggil ListByGroupIDs %d kali; harusnya agregat batch", n)
	}
	if n := store.readCalls["ProgressByAssigneeForGroupIDs"]; n != 1 {
		t.Fatalf("History memanggil ProgressByAssigneeForGroupIDs %d kali, mau tepat 1", n)
	}
}

// TestProgressAggregate_HistoryDetailAvoidsFullBoard mengunci: HistoryDetail
// (satu grup) memakai agregat satu-grup, dan tidak menyentuh varian batch.
func TestProgressAggregate_HistoryDetailAvoidsFullBoard(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	seedLopsidedBoard(t, store, groupID)
	store.history["u-host"] = []string{groupID}

	store.resetReadCalls()
	if _, err := svc.HistoryDetail(ctx, groupID, "u-host"); err != nil {
		t.Fatalf("HistoryDetail: %v", err)
	}

	if n := store.readCalls["ListByGroup"]; n != 0 {
		t.Fatalf("HistoryDetail memanggil ListByGroup %d kali; harusnya agregat", n)
	}
	if n := store.readCalls["ListByGroupIDs"]; n != 0 {
		t.Fatalf("HistoryDetail memanggil ListByGroupIDs %d kali; jalur satu grup harus agregat satu-grup", n)
	}
	if n := store.readCalls["ProgressByAssignee"]; n != 1 {
		t.Fatalf("HistoryDetail memanggil ProgressByAssignee %d kali, mau tepat 1", n)
	}
}

// TestProgressAggregate_DetailBoardBounded mengunci: papan giliran Detail
// (relaySlots/openRelayCount/mySlots) diambil lewat query ber-LIMIT & ber-agregat,
// bukan dengan menarik seluruh papan.
func TestProgressAggregate_DetailBoardBounded(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	seedLopsidedBoard(t, store, groupID)

	store.resetReadCalls()
	if _, err := svc.Detail(ctx, groupID, "u-host"); err != nil {
		t.Fatalf("Detail: %v", err)
	}

	// Tidak ada satu pun penyedot papan penuh di jalur Detail.
	if n := store.readCalls["ListByGroup"]; n != 0 {
		t.Fatalf("Detail memanggil ListByGroup %d kali; papan harus dibatasi di query", n)
	}

	// Bagian-bagian papan yang SELALU dibutuhkan, masing-masing sekali.
	// openRelayCount kini lewat CountOpenForViewer (viewer-aware, cermin papan
	// ?status=open), bukan CountOpen (total grup, dipakai analitik/notifikasi).
	// ExistsOpenAfter menyuplai flag canRegenerateRelay — hanya untuk host, dan
	// tetap satu EXISTS murah (bukan papan penuh).
	for _, method := range []string{
		"ProgressByAssignee",
		"ListBoardOnOrAfter",
		"ListMyPendingOnOrBefore",
		"CountOpenForViewer",
		"ExistsOpenAfter",
	} {
		if n := store.readCalls[method]; n != 1 {
			t.Errorf("Detail memanggil %s %d kali, mau tepat 1", method, n)
		}
	}

	// ListMyUpcomingAfter bersifat PELENGKAP: hanya jalan bila papan giliran
	// masih kurang setelah porsi anggota lain. Karena itu ia boleh 0 atau 1 kali,
	// tetapi TIDAK boleh lebih — itu tanda logika kuota bocor (dipanggil ulang
	// per anggota).
	if n := store.readCalls["ListMyUpcomingAfter"]; n > 1 {
		t.Errorf("Detail memanggil ListMyUpcomingAfter %d kali; pelengkap harus paling banyak sekali", n)
	}
}

// TestProgressAggregate_RosterProgressMatchesOracle membandingkan angka agregat
// dengan oracle papan penuh, memastikan pemindahan rumus ke database tidak
// mengubah arti angka.
func TestProgressAggregate_RosterProgressMatchesOracle(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	seedLopsidedBoard(t, store, groupID)

	got, err := svc.relaySlots.ProgressByAssignee(ctx, groupID)
	if err != nil {
		t.Fatalf("ProgressByAssignee: %v", err)
	}
	want := progressByUser(store.slots[groupID])

	if len(got) != len(want) {
		t.Fatalf("jumlah anggota berprogres = %d, mau %d", len(got), len(want))
	}
	for userID, w := range want {
		if got[userID] != w {
			t.Fatalf("progres %s = %d, mau %d", userID, got[userID], w)
		}
	}

	// Anggota tanpa porsi TIDAK boleh muncul (→ null di wire), bukan 0.
	if _, ok := got["u-tanpa-porsi"]; ok {
		t.Fatalf("anggota tanpa porsi tak boleh ada di peta progres")
	}
}

// assertRosterProgress membandingkan progres roster dengan peta harapan: anggota
// di peta harus membawa angka itu; anggota di luar peta harus null.
func assertRosterProgress(t *testing.T, members []grouventity.GroupMember, want map[string]int) {
	t.Helper()
	seen := 0
	for i := range members {
		w, ok := want[members[i].ID]
		if !ok {
			if members[i].ProgressPercent != nil {
				t.Fatalf("anggota %s tanpa porsi harus progres null, dapat %d", members[i].ID, *members[i].ProgressPercent)
			}
			continue
		}
		seen++
		if members[i].ProgressPercent == nil {
			t.Fatalf("anggota %s harus punya progres %d, dapat null", members[i].ID, w)
		}
		if *members[i].ProgressPercent != w {
			t.Fatalf("progres %s = %d, mau %d", members[i].ID, *members[i].ProgressPercent, w)
		}
	}
	if seen == 0 {
		t.Fatalf("tak ada anggota roster yang dicek; seed mungkin tidak terpakai")
	}
}
