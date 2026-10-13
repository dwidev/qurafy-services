package usecase

import (
	"context"
	"testing"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
)

// TestDeriveArchiveStatus mengunci aturan §8: 'left' menang bila pemanggil
// keluar; lalu status grup (archived/completed); selain itu 'active'.
func TestDeriveArchiveStatus(t *testing.T) {
	cases := []struct {
		name       string
		group      grouventity.GroupStatus
		membership grouventity.MembershipStatus
		percent    int
		want       grouventity.ArchiveStatus
	}{
		{"keluar menang atas arsip", grouventity.GroupStatusArchived, grouventity.MembershipLeft, 40, grouventity.ArchiveStatusLeft},
		{"keluar menang atas selesai", grouventity.GroupStatusCompleted, grouventity.MembershipLeft, 100, grouventity.ArchiveStatusLeft},
		{"arsip", grouventity.GroupStatusArchived, grouventity.MembershipActive, 30, grouventity.ArchiveStatusArchived},
		{"selesai", grouventity.GroupStatusCompleted, grouventity.MembershipActive, 100, grouventity.ArchiveStatusCompleted},
		{"masih aktif", grouventity.GroupStatusActive, grouventity.MembershipActive, 10, grouventity.ArchiveStatusActive},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := deriveArchiveStatus(tc.group, tc.membership, tc.percent); got != tc.want {
				t.Fatalf("deriveArchiveStatus = %q, mau %q", got, tc.want)
			}
		})
	}
}

// TestHistory_ListsOnlyParticipatedGroups memastikan riwayat hanya memuat grup
// yang pernah diikuti pemanggil, urut sesuai repositori.
func TestHistory_ListsOnlyParticipatedGroups(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	store.history["u-host"] = []string{"grp-seed"}

	rows, err := svc.History(ctx, "u-host")
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(rows) != 1 || rows[0].Group.ID != "grp-seed" {
		t.Fatalf("riwayat = %+v, mau satu grup grp-seed", rows)
	}
	if rows[0].Status != grouventity.ArchiveStatusActive {
		t.Fatalf("status = %q, mau active", rows[0].Status)
	}

	// Pengguna tanpa riwayat → array kosong, bukan error.
	empty, err := svc.History(ctx, "u-stranger")
	if err != nil {
		t.Fatalf("History kosong: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("mau array kosong, dapat %d", len(empty))
	}
}

// TestHistory_RejectsEmptyUser memastikan pemanggil tanpa identitas ditolak.
func TestHistory_RejectsEmptyUser(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)

	if _, err := svc.History(context.Background(), ""); err != apperror.ErrUnauthorized {
		t.Fatalf("err = %v, mau UNAUTHORIZED", err)
	}
}

// TestHistorySummary_CountsAllMembersIncludingLeft memastikan memberCount pada
// kartu riwayat menghitung semua yang pernah ikut (aktif + keluar), bukan hanya
// anggota aktif.
func TestHistorySummary_CountsAllMembersIncludingLeft(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	// Satu anggota masih aktif, satu sudah keluar.
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-active", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-active",
	})
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-left", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipLeft, JoinedAt: time.Now(), Name: "u-left",
	})
	store.slots[groupID] = []repository.RelaySlotRecord{
		slotDone(groupID, day(2026, 9, 5), "u-host"),
		{GroupID: groupID, ScheduledDate: day(2026, 9, 6), Status: grouventity.RelaySlotScheduled, StartSurah: 1, StartAyah: 1, EndSurah: 1, EndAyah: 1},
	}
	store.history["u-host"] = []string{groupID}

	rows, err := svc.History(ctx, "u-host")
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("mau 1 kartu, dapat %d", len(rows))
	}
	if rows[0].MemberCount != 3 {
		t.Fatalf("memberCount = %d, mau 3 (host + aktif + keluar)", rows[0].MemberCount)
	}
	if rows[0].PortionsDone != 1 || rows[0].PortionsTotal != 2 {
		t.Fatalf("porsi = %d/%d, mau 1/2", rows[0].PortionsDone, rows[0].PortionsTotal)
	}
}

// TestHistory_QueryCountDoesNotScaleWithGroups mengunci perbaikan N+1: jalur
// riwayat dulu menjalankan ~5 query PER grup, jadi layar dengan sepuluh grup
// menembakkan puluhan query. Sejak bahan tiap kartu diambil lewat query batch,
// jumlah panggilan read harus SAMA untuk 3 grup maupun 8 grup.
func TestHistory_QueryCountDoesNotScaleWithGroups(t *testing.T) {
	// seed mempopulasi store dengan n grup riwayat milik "u-host", lengkap
	// dengan roster dan porsi agar setiap kartu benar-benar dirakit.
	seed := func(t *testing.T, store *memStore, n int) {
		t.Helper()
		for i := 0; i < n; i++ {
			groupID := "grp-h" + itoa(i)
			host := "u-host"
			store.groups[groupID] = repository.GroupRecord{
				ID:           groupID,
				HostUserID:   host,
				Name:         "Riwayat " + itoa(i),
				Mode:         grouventity.GroupModeEstafet,
				HostTimezone: "UTC",
				StartDate:    day(2026, 9, 12),
				TargetDate:   day(2026, 10, 6),
				Status:       grouventity.GroupStatusCompleted,
				LastActivity: time.Now(),
			}
			store.members[groupID] = []repository.MemberRow{
				{UserID: host, Role: grouventity.MemberRoleHost, MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: host},
				{UserID: "u-left", Role: grouventity.MemberRoleMember, MembershipStatus: grouventity.MembershipLeft, JoinedAt: time.Now(), Name: "u-left"},
			}
			store.slots[groupID] = []repository.RelaySlotRecord{
				slotDone(groupID, day(2026, 9, 5), host),
				{GroupID: groupID, ScheduledDate: day(2026, 9, 6), Status: grouventity.RelaySlotScheduled, StartSurah: 1, StartAyah: 1, EndSurah: 1, EndAyah: 1},
			}
			store.history["u-host"] = append(store.history["u-host"], groupID)
		}
	}

	// measure menjalankan History sekali dan melaporkan jumlah panggilan read.
	measure := func(n int) int {
		svc, store := newTestService(entitlement.TierFree)
		seed(t, store, n)

		if _, err := svc.History(context.Background(), "u-host"); err != nil {
			t.Fatalf("History(%d grup): %v", n, err)
		}

		return store.totalReadCalls()
	}

	small := measure(3)
	large := measure(8)

	if small != large {
		t.Fatalf("jumlah read naik mengikuti jumlah grup: 3 grup = %d panggilan, 8 grup = %d panggilan (N+1)", small, large)
	}
}

// TestHistory_DoesNotMixUpDataAcrossGroups adalah kunci perbaikan N+1: bahan
// semua grup kini diambil dalam satu query batch lalu dibagi per group_id, jadi
// kesalahan pengelompokan (porsi grup B muncul di kartu grup A) adalah mode
// kegagalan yang paling mungkin. Tiap grup sengaja diberi angka yang BERBEDA
// supaya tertukar sekecil apa pun langsung terlihat — hal yang tak akan tertangkap
// oleh tes satu-grup.
func TestHistory_DoesNotMixUpDataAcrossGroups(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	// seedGroup menanam satu grup riwayat milik "u-host" dengan jumlah anggota,
	// porsi tuntas, dan porsi total yang ditentukan; status grup pun berbeda.
	seedGroup := func(groupID string, status grouventity.GroupStatus, extraMembers, donePortions, totalPortions int) {
		store.groups[groupID] = repository.GroupRecord{
			ID:           groupID,
			HostUserID:   "u-host",
			Name:         "Grup " + groupID,
			Mode:         grouventity.GroupModeEstafet,
			HostTimezone: "UTC",
			StartDate:    day(2026, 9, 12),
			TargetDate:   day(2026, 10, 6),
			Status:       status,
			LastActivity: time.Now(),
		}

		// 1 host + extraMembers anggota aktif.
		members := []repository.MemberRow{{
			UserID: "u-host", Role: grouventity.MemberRoleHost,
			MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-host",
		}}
		for i := 0; i < extraMembers; i++ {
			members = append(members, repository.MemberRow{
				UserID: "u-" + groupID + "-" + itoa(i), Role: grouventity.MemberRoleMember,
				MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(),
				Name: "u-" + groupID + "-" + itoa(i),
			})
		}
		store.members[groupID] = members

		slots := make([]repository.RelaySlotRecord, 0, totalPortions)
		for i := 0; i < totalPortions; i++ {
			slotStatus := grouventity.RelaySlotScheduled
			if i < donePortions {
				slotStatus = grouventity.RelaySlotDone
			}
			slots = append(slots, repository.RelaySlotRecord{
				GroupID: groupID, AssigneeID: ptr("u-host"),
				ScheduledDate: day(2026, 9, 5), Status: slotStatus,
				StartSurah: 1, StartAyah: i + 1, EndSurah: 1, EndAyah: i + 1,
			})
		}
		store.slots[groupID] = slots

		store.history["u-host"] = append(store.history["u-host"], groupID)
	}

	seedGroup("grp-a", grouventity.GroupStatusCompleted, 2, 3, 4) // 3 anggota, 3/4 porsi
	seedGroup("grp-b", grouventity.GroupStatusArchived, 5, 1, 2)  // 6 anggota, 1/2 porsi
	seedGroup("grp-c", grouventity.GroupStatusActive, 0, 0, 5)    // 1 anggota, 0/5 porsi

	cards, err := svc.History(ctx, "u-host")
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(cards) != 3 {
		t.Fatalf("kartu = %d, mau 3", len(cards))
	}

	// Indekskan per ID grup supaya urutan tak jadi bagian dari asersi ini.
	byID := map[string]grouventity.GroupArchiveSummary{}
	for _, c := range cards {
		byID[c.Group.ID] = c
	}

	want := map[string]struct {
		memberCount   int
		portionsDone  int
		portionsTotal int
		status        grouventity.ArchiveStatus
	}{
		"grp-a": {memberCount: 3, portionsDone: 3, portionsTotal: 4, status: grouventity.ArchiveStatusCompleted},
		"grp-b": {memberCount: 6, portionsDone: 1, portionsTotal: 2, status: grouventity.ArchiveStatusArchived},
		"grp-c": {memberCount: 1, portionsDone: 0, portionsTotal: 5, status: grouventity.ArchiveStatusActive},
	}

	for groupID, w := range want {
		card, ok := byID[groupID]
		if !ok {
			t.Fatalf("kartu %s hilang dari riwayat", groupID)
		}
		if card.MemberCount != w.memberCount {
			t.Errorf("%s: memberCount = %d, mau %d — data antar-grup tertukar?", groupID, card.MemberCount, w.memberCount)
		}
		if card.PortionsDone != w.portionsDone || card.PortionsTotal != w.portionsTotal {
			t.Errorf("%s: porsi = %d/%d, mau %d/%d — data antar-grup tertukar?",
				groupID, card.PortionsDone, card.PortionsTotal, w.portionsDone, w.portionsTotal)
		}
		if card.Status != w.status {
			t.Errorf("%s: status = %q, mau %q", groupID, card.Status, w.status)
		}
		if card.Group.Name != "Grup "+groupID {
			t.Errorf("%s: nama = %q — record grup tertukar", groupID, card.Group.Name)
		}
	}
}

// TestHistory_LeftMemberWinsOverArchivedStatus mengunci prioritas turunan
// status (§8) pada jalur batch: pemanggil yang sudah KELUAR tetap berstatus
// "left" walau grupnya kebetulan completed/archived, sedangkan anggota yang
// masih aktif mewarisi status grupnya.
func TestHistory_LeftMemberWinsOverArchivedStatus(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	// Group completed + anggota "u-x" sudah keluar.
	seedGroupWithStatus(t, store, "grp-done", "u-x", grouventity.GroupStatusCompleted)
	store.members["grp-done"][0].MembershipStatus = grouventity.MembershipLeft
	// Grup completed + anggota "u-y" masih aktif.
	seedGroupWithStatus(t, store, "grp-done2", "u-y", grouventity.GroupStatusCompleted)

	store.history["u-x"] = []string{"grp-done"}
	store.history["u-y"] = []string{"grp-done2"}

	left, err := svc.History(ctx, "u-x")
	if err != nil {
		t.Fatalf("History(u-x): %v", err)
	}
	if left[0].Status != grouventity.ArchiveStatusLeft {
		t.Fatalf("anggota keluar status = %q, mau left (menang atas completed)", left[0].Status)
	}

	active, err := svc.History(ctx, "u-y")
	if err != nil {
		t.Fatalf("History(u-y): %v", err)
	}
	if active[0].Status != grouventity.ArchiveStatusCompleted {
		t.Fatalf("anggota aktif status = %q, mau completed", active[0].Status)
	}
}

// TestHistory_ProgressIsPerMemberPerGroup memastikan progres per-anggota pada
// kartu dihitung dari porsi MILIK GRUP ITU. Kalau bahan batch tertukar antar
// grup, angka progres anggota akan salah walau totalnya kebetulan mirip.
func TestHistory_ProgressIsPerMemberPerGroup(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	// grp-a: "u-target" memegang 2 porsi, 2 tuntas → 100%.
	store.groups["grp-a"] = repository.GroupRecord{
		ID: "grp-a", HostUserID: "u-target", Name: "A", Mode: grouventity.GroupModeEstafet,
		HostTimezone: "UTC", StartDate: day(2026, 9, 12), TargetDate: day(2026, 10, 6),
		Status: grouventity.GroupStatusCompleted, LastActivity: time.Now(),
	}
	store.members["grp-a"] = []repository.MemberRow{{
		UserID: "u-target", Role: grouventity.MemberRoleHost, ProgressVisible: true,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-target",
	}}
	store.slots["grp-a"] = []repository.RelaySlotRecord{
		{GroupID: "grp-a", AssigneeID: ptr("u-target"), ScheduledDate: day(2026, 9, 5), Status: grouventity.RelaySlotDone, StartSurah: 1, StartAyah: 1, EndSurah: 1, EndAyah: 1},
		{GroupID: "grp-a", AssigneeID: ptr("u-target"), ScheduledDate: day(2026, 9, 6), Status: grouventity.RelaySlotDone, StartSurah: 1, StartAyah: 2, EndSurah: 1, EndAyah: 2},
	}

	// grp-b: "u-target" juga host, tapi cuma 1 dari 4 porsi tuntas → 25%.
	store.groups["grp-b"] = repository.GroupRecord{
		ID: "grp-b", HostUserID: "u-target", Name: "B", Mode: grouventity.GroupModeEstafet,
		HostTimezone: "UTC", StartDate: day(2026, 9, 12), TargetDate: day(2026, 10, 6),
		Status: grouventity.GroupStatusCompleted, LastActivity: time.Now(),
	}
	store.members["grp-b"] = []repository.MemberRow{{
		UserID: "u-target", Role: grouventity.MemberRoleHost, ProgressVisible: true,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-target",
	}}
	store.slots["grp-b"] = []repository.RelaySlotRecord{
		{GroupID: "grp-b", AssigneeID: ptr("u-target"), ScheduledDate: day(2026, 9, 5), Status: grouventity.RelaySlotDone, StartSurah: 1, StartAyah: 1, EndSurah: 1, EndAyah: 1},
		{GroupID: "grp-b", AssigneeID: ptr("u-target"), ScheduledDate: day(2026, 9, 6), Status: grouventity.RelaySlotScheduled, StartSurah: 1, StartAyah: 2, EndSurah: 1, EndAyah: 2},
		{GroupID: "grp-b", AssigneeID: ptr("u-target"), ScheduledDate: day(2026, 9, 7), Status: grouventity.RelaySlotScheduled, StartSurah: 1, StartAyah: 3, EndSurah: 1, EndAyah: 3},
		{GroupID: "grp-b", AssigneeID: ptr("u-target"), ScheduledDate: day(2026, 9, 8), Status: grouventity.RelaySlotScheduled, StartSurah: 1, StartAyah: 4, EndSurah: 1, EndAyah: 4},
	}

	// "u-target" adalah host di kedua grup, jadi progres anggota terbuka.
	store.history["u-target"] = []string{"grp-a", "grp-b"}

	cards, err := svc.History(ctx, "u-target")
	if err != nil {
		t.Fatalf("History: %v", err)
	}

	percentByGroup := map[string]int{}
	for _, c := range cards {
		if len(c.Group.Members) != 1 {
			t.Fatalf("%s: anggota kartu = %d, mau 1", c.Group.ID, len(c.Group.Members))
		}
		if c.Group.Members[0].ProgressPercent == nil {
			t.Fatalf("%s: progressPercent nil, mau terisi (host melihat progres)", c.Group.ID)
		}
		percentByGroup[c.Group.ID] = *c.Group.Members[0].ProgressPercent
	}

	if percentByGroup["grp-a"] != 100 {
		t.Errorf("grp-a progres = %d, mau 100", percentByGroup["grp-a"])
	}
	if percentByGroup["grp-b"] != 25 {
		t.Errorf("grp-b progres = %d, mau 25 — porsi antar-grup tertukar?", percentByGroup["grp-b"])
	}
	// Progres kolektif juga harus milik grup masing-masing.
	for _, c := range cards {
		wantPercent := 0
		switch c.Group.ID {
		case "grp-a":
			wantPercent = 100
		case "grp-b":
			wantPercent = 25
		}
		if c.Group.CollectiveProgressPercent != wantPercent {
			t.Errorf("%s: progres kolektif = %d, mau %d", c.Group.ID, c.Group.CollectiveProgressPercent, wantPercent)
		}
	}
}

// TestHistory_PreservesRepoOrder memastikan urutan kartu mengikuti urutan baris
// dari repositori (paling baru dulu) — bukan urutan map batch, yang iterasi-nya
// acak di Go.
func TestHistory_PreservesRepoOrder(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	for _, id := range []string{"grp-1", "grp-2", "grp-3", "grp-4"} {
		store.groups[id] = repository.GroupRecord{
			ID: id, HostUserID: "u-host", Name: id, Mode: grouventity.GroupModeEstafet,
			HostTimezone: "UTC", StartDate: day(2026, 9, 12), TargetDate: day(2026, 10, 6),
			Status: grouventity.GroupStatusCompleted, LastActivity: time.Now(),
		}
		store.members[id] = []repository.MemberRow{{
			UserID: "u-host", Role: grouventity.MemberRoleHost,
			MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-host",
		}}
	}

	// Urutan sengaja TERBALIK dari urutan ID supaya kalau kode mengurutkan
	// sendiri (atau ikut map) hasilnya beda.
	store.history["u-host"] = []string{"grp-4", "grp-3", "grp-2", "grp-1"}

	cards, err := svc.History(ctx, "u-host")
	if err != nil {
		t.Fatalf("History: %v", err)
	}

	want := []string{"grp-4", "grp-3", "grp-2", "grp-1"}
	if len(cards) != len(want) {
		t.Fatalf("kartu = %d, mau %d", len(cards), len(want))
	}
	for i, id := range want {
		if cards[i].Group.ID != id {
			t.Fatalf("kartu[%d] = %s, mau %s (urutan repo tidak dijaga)", i, cards[i].Group.ID, id)
		}
	}
}

// TestHistory_EmptyResultIsNonNullSlice memastikan pemanggil tanpa riwayat
// menerima slice KOSONG, bukan nil — perbedaan yang terlihat di JSON (`[]` vs
// `null`). Ini juga jalur early-return yang menghindari query batch tanpa isi.
func TestHistory_EmptyResultIsNonNullSlice(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)

	cards, err := svc.History(context.Background(), "u-stranger")
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if cards == nil {
		t.Fatal("mau slice kosong, dapat nil")
	}
	if len(cards) != 0 {
		t.Fatalf("mau 0 kartu, dapat %d", len(cards))
	}
	// Tanpa riwayat, jalur batch tak boleh menyentuh database sama sekali.
	store.resetReadCalls()
	if _, err := svc.History(context.Background(), "u-stranger"); err != nil {
		t.Fatalf("History: %v", err)
	}
	if total := store.totalReadCalls(); total != 1 {
		t.Fatalf("read tanpa riwayat = %d, mau 1 (hanya ListHistoryForUser, tanpa batch)", total)
	}
}

// TestHistory_GroupWithNoPortionsIsZeroPercent mengunci pembagian nol pada jalur
// batch: grup tanpa porsi sama sekali harus 0/0 dengan progres 0, bukan panik
// divide-by-zero.
func TestHistory_GroupWithNoPortionsIsZeroPercent(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	seedGroupWithStatus(t, store, "grp-empty", "u-host", grouventity.GroupStatusActive)
	store.history["u-host"] = []string{"grp-empty"}

	cards, err := svc.History(ctx, "u-host")
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if cards[0].PortionsTotal != 0 || cards[0].PortionsDone != 0 {
		t.Fatalf("porsi = %d/%d, mau 0/0", cards[0].PortionsDone, cards[0].PortionsTotal)
	}
	if cards[0].Group.CollectiveProgressPercent != 0 {
		t.Fatalf("progres kolektif = %d, mau 0", cards[0].Group.CollectiveProgressPercent)
	}
}

// TestSummarizePortions menguji inti murni yang kini dipakai bersama jalur batch
// dan jalur satu-grup.
func TestSummarizePortions(t *testing.T) {
	cases := []struct {
		name      string
		counts    map[grouventity.RelaySlotStatus]int
		wantDone  int
		wantTotal int
	}{
		{"kosong", nil, 0, 0},
		{"semua tuntas", map[grouventity.RelaySlotStatus]int{grouventity.RelaySlotDone: 4}, 4, 4},
		{"sebagian", map[grouventity.RelaySlotStatus]int{grouventity.RelaySlotDone: 3, grouventity.RelaySlotScheduled: 1}, 3, 4},
		{"tak ada yang tuntas", map[grouventity.RelaySlotStatus]int{grouventity.RelaySlotScheduled: 2, grouventity.RelaySlotMissed: 3}, 0, 5},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			done, total := summarizePortions(tc.counts)
			if done != tc.wantDone || total != tc.wantTotal {
				t.Fatalf("summarizePortions = %d/%d, mau %d/%d", done, total, tc.wantDone, tc.wantTotal)
			}
		})
	}
}

// TestHistoryDetail_RejectsEmptyUser memastikan HistoryDetail menolak pemanggil
// tanpa identitas, sama seperti History.
func TestHistoryDetail_RejectsEmptyUser(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)

	_, err := svc.HistoryDetail(context.Background(), "grp-x", "")
	if err != apperror.ErrUnauthorized {
		t.Fatalf("err = %v, mau UNAUTHORIZED", err)
	}
}

// TestHistoryDetail_SingleGroupQueriesOnlyThatGroup memastikan jalur detail
// (satu grup) tetap memakai method non-batch: ia tak boleh ikut menarik seluruh
// grup pemanggil hanya untuk satu grup.
func TestHistoryDetail_SingleGroupQueriesOnlyThatGroup(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	store.history["u-host"] = []string{"grp-seed"}

	store.resetReadCalls()
	if _, err := svc.HistoryDetail(ctx, "grp-seed", "u-host"); err != nil {
		t.Fatalf("HistoryDetail: %v", err)
	}

	for _, batch := range []string{
		"ListActiveByGroupIDs",
		"ListHistoryMembersByGroupIDs",
		"ListByGroupIDs",
		"CountsByStatusForGroupIDs",
		"ProgressByAssigneeForGroupIDs",
	} {
		if n := store.readCalls[batch]; n != 0 {
			t.Errorf("HistoryDetail memanggil %s %d kali; jalur satu grup harus pakai method non-batch", batch, n)
		}
	}
}

// --- helper lokal tes ---

// ptr mengembalikan pointer ke nilai; dipakai untuk AssigneeID porsi.
func ptr[T any](v T) *T { return &v }

// seedGroupWithStatus menanam satu grup dengan status tertentu dan satu anggota
// (userID) dengan keanggotaan sesuai yang diminta pemanggil tes.
func seedGroupWithStatus(t *testing.T, store *memStore, groupID, userID string, status grouventity.GroupStatus) {
	t.Helper()
	store.groups[groupID] = repository.GroupRecord{
		ID:           groupID,
		HostUserID:   userID,
		Name:         "Grup " + groupID,
		Mode:         grouventity.GroupModeEstafet,
		HostTimezone: "UTC",
		StartDate:    day(2026, 9, 12),
		TargetDate:   day(2026, 10, 6),
		Status:       status,
		LastActivity: time.Now(),
	}
	store.users[userID] = userID
	store.members[groupID] = []repository.MemberRow{{
		UserID: userID, Role: grouventity.MemberRoleHost,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: userID,
	}}
}

// TestHistoryDetail_RejectsNonParticipant memastikan bukan peserta tidak dapat
// melihat detail riwayat (403).
func TestHistoryDetail_RejectsNonParticipant(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	store.history["u-host"] = []string{groupID}

	_, err := svc.HistoryDetail(ctx, groupID, "u-stranger")
	if err != apperror.ErrNotGroupParticipant {
		t.Fatalf("err = %v, mau NOT_GROUP_PARTICIPANT", err)
	}
}

// TestHistoryDetail_ReturnsFullRoster memastikan detail riwayat membawa roster
// lengkap (bukan cuplikan 5) dan ringkasan.
func TestHistoryDetail_ReturnsFullRoster(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	for i := 0; i < 7; i++ { // total 8 anggota, melebihi preview 5
		store.members[groupID] = append(store.members[groupID], repository.MemberRow{
			UserID: "u-" + itoa(i), Role: grouventity.MemberRoleMember,
			MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-" + itoa(i),
		})
	}
	store.history["u-host"] = []string{groupID}

	detail, err := svc.HistoryDetail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("HistoryDetail: %v", err)
	}
	if len(detail.Group.Members) != 8 {
		t.Fatalf("roster = %d, mau 8 (lengkap, bukan cuplikan)", len(detail.Group.Members))
	}
	if detail.Summary.Group.ID != groupID {
		t.Fatalf("summary grup salah: %+v", detail.Summary.Group.ID)
	}
}

// TestHistoryList_CardStaysPreview memastikan kartu daftar riwayat
// (GroupArchiveSummary.Group.Members) tetap CUPLIKAN — bukan roster penuh —
// walau field-nya kini bernama `members` (§6.15).
func TestHistoryList_CardStaysPreview(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	for i := 0; i < 7; i++ { // total 8 anggota
		store.members[groupID] = append(store.members[groupID], repository.MemberRow{
			UserID: "u-" + itoa(i), Role: grouventity.MemberRoleMember,
			MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-" + itoa(i),
		})
	}
	store.history["u-host"] = []string{groupID}

	cards, err := svc.History(ctx, "u-host")
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(cards) != 1 {
		t.Fatalf("kartu = %d, mau 1", len(cards))
	}
	card := cards[0]
	if len(card.Group.Members) != memberPreviewLimit {
		t.Fatalf("cuplikan kartu = %d, mau %d", len(card.Group.Members), memberPreviewLimit)
	}
	if card.Group.MemberCount != 8 {
		t.Fatalf("memberCount = %d, mau 8 (total, bukan panjang cuplikan)", card.Group.MemberCount)
	}
}
