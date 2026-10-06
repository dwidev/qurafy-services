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
