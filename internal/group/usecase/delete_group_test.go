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

// TestDeleteGroup_HardDeletesAllActivity membuktikan hard delete menghapus grup,
// seluruh anggota, porsi relay, dan undangan sekaligus.
func TestDeleteGroup_HardDeletesAllActivity(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	// Isi grup: anggota tambahan, porsi, undangan.
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-2", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-2",
	})
	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 12), 1, 1, 1, 100, grouventity.RelaySlotRunning, "u-host"),
	}
	store.invites["inv-x"] = repository.InviteRecord{ID: "inv-x", GroupID: groupID, Code: "GRP-XXXX"}

	if err := svc.DeleteGroup(ctx, groupID, "u-host", true); err != nil {
		t.Fatalf("DeleteGroup: %v", err)
	}

	if _, ok := store.groups[groupID]; ok {
		t.Fatalf("grup harus terhapus")
	}
	if len(store.members[groupID]) != 0 {
		t.Fatalf("anggota harus ikut terhapus, sisa %d", len(store.members[groupID]))
	}
	if len(store.slots[groupID]) != 0 {
		t.Fatalf("porsi harus ikut terhapus, sisa %d", len(store.slots[groupID]))
	}
	if _, ok := store.invites["inv-x"]; ok {
		t.Fatalf("undangan harus ikut terhapus")
	}
}

// TestDeleteGroup_RequiresConfirmation memastikan tanpa confirm ditolak dan
// tidak menghapus apa pun.
func TestDeleteGroup_RequiresConfirmation(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	err := svc.DeleteGroup(ctx, groupID, "u-host", false)
	if err == nil {
		t.Fatal("tanpa confirm harus ditolak")
	}
	if _, ok := store.groups[groupID]; !ok {
		t.Fatalf("grup tidak boleh terhapus tanpa confirm")
	}
}

// TestDeleteGroup_HostOnly memastikan anggota biasa tidak bisa menghapus grup.
func TestDeleteGroup_HostOnly(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-member", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-member",
	})

	if err := svc.DeleteGroup(ctx, groupID, "u-member", true); err != apperror.ErrGroupHostOnly {
		t.Fatalf("err = %v, mau GROUP_HOST_ONLY", err)
	}
	if _, ok := store.groups[groupID]; !ok {
		t.Fatalf("grup tidak boleh terhapus oleh non-host")
	}
}

// TestDeleteGroup_RejectsNonMember memastikan orang di luar grup ditolak.
func TestDeleteGroup_RejectsNonMember(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	if err := svc.DeleteGroup(context.Background(), groupID, "u-outside", true); err != apperror.ErrGroupNotMember {
		t.Fatalf("err = %v, mau GROUP_NOT_MEMBER", err)
	}
}

// TestDeleteGroup_RejectsMissingGroup memastikan grup tak ada → 404.
func TestDeleteGroup_RejectsMissingGroup(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)

	if err := svc.DeleteGroup(context.Background(), "grp-ghost", "u-host", true); err != apperror.ErrGroupNotFound {
		t.Fatalf("err = %v, mau GROUP_NOT_FOUND", err)
	}
}

// TestDeleteGroup_AnyStatus memastikan host boleh menghapus grup pada status apa
// pun: lobby, berjalan, arsip, selesai.
func TestDeleteGroup_AnyStatus(t *testing.T) {
	statuses := []grouventity.GroupStatus{
		grouventity.GroupStatusActive,
		grouventity.GroupStatusArchived,
		grouventity.GroupStatusCompleted,
	}

	for _, status := range statuses {
		t.Run(string(status), func(t *testing.T) {
			svc, store := newTestService(entitlement.TierFree)
			groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
			g := store.groups[groupID]
			g.Status = status
			store.groups[groupID] = g

			if err := svc.DeleteGroup(context.Background(), groupID, "u-host", true); err != nil {
				t.Fatalf("status %s: DeleteGroup: %v", status, err)
			}
			if _, ok := store.groups[groupID]; ok {
				t.Fatalf("status %s: grup harus terhapus", status)
			}
		})
	}
}

// TestDeleteGroup_FreesActiveMembershipForRejoin memastikan setelah grup dihapus,
// anggota yang tadinya aktif bisa bergabung ke grup lain (aturan satu grup aktif
// tidak lagi terhalang keanggotaan lama).
func TestDeleteGroup_FreesActiveMembershipForRejoin(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	if err := svc.DeleteGroup(ctx, groupID, "u-host", true); err != nil {
		t.Fatalf("DeleteGroup: %v", err)
	}

	// u-host sekarang tanpa keanggotaan aktif → boleh membuat grup baru.
	if _, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "Baru", TargetDate: day(2026, 10, 6), Timezone: "UTC",
	}); err != nil {
		t.Fatalf("setelah hapus, harus bisa membuat grup baru: %v", err)
	}
}

// TestDeleteGroup_DoesNotTouchPersonalPlanSeam memastikan hard delete tidak
// memanggil seam jeda rencana pribadi (rencana anggota dibiarkan apa adanya).
func TestDeleteGroup_DoesNotTouchPersonalPlanSeam(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	pm := &fakePlanManager{}
	svc = svc.WithPersonalPlanManager(pm)
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	if err := svc.DeleteGroup(context.Background(), groupID, "u-host", true); err != nil {
		t.Fatalf("DeleteGroup: %v", err)
	}
	if pm.calls != 0 {
		t.Fatalf("hard delete tidak boleh menyentuh rencana pribadi, dipanggil %d kali", pm.calls)
	}
}
