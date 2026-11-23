package usecase

import (
	"context"
	"testing"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
)

// markCompleted menyiapkan grup seed sebagai completed dengan sertakan satu
// porsi done hanya bila test membutuhkannya. Membership host dibiarkan aktif:
// itulah bentuk data yang dipertahankan setelah tuntas (D1).
func markCompleted(store *memStore, groupID string) {
	rec := store.groups[groupID]
	rec.Status = grouventity.GroupStatusCompleted
	store.groups[groupID] = rec
}

func TestMe_CompletedGroupIsNotActive(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	markCompleted(store, groupID)

	view, err := svc.Me(context.Background(), "u-host")
	if err != nil {
		t.Fatalf("Me: %v", err)
	}
	if view.Group != nil {
		t.Fatalf("grup completed tidak boleh muncul di /me: %+v", view.Group)
	}
}

func TestCreateGroup_AfterCompletedGroup(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	markCompleted(store, groupID)

	group, err := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host",
		Name:       "Grup Baru",
		Mode:       "estafet",
		TargetDate: day(2026, 10, 20),
		Timezone:   "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup setelah grup tuntas: %v", err)
	}
	if group.ID == groupID {
		t.Fatal("grup baru tidak boleh memakai id grup lama")
	}
}

func TestLeave_CompletedGroupRejected(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	markCompleted(store, groupID)

	if err := svc.Leave(context.Background(), groupID, "u-host"); err != apperror.ErrGroupNotActive {
		t.Fatalf("Leave grup completed = %v, mau GROUP_NOT_ACTIVE", err)
	}

	// Membership tidak boleh berubah: roster & progres riwayat tetap utuh.
	if got := store.members[groupID][0].MembershipStatus; got != grouventity.MembershipActive {
		t.Fatalf("membership berubah jadi %q, mau tetap active", got)
	}
}

func TestCompletedGroup_RejectsWrites(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	markCompleted(store, groupID)
	ctx := context.Background()

	name := "Nama Baru"
	if _, err := svc.UpdateSettings(ctx, groupID, "u-host", &name, nil); err != apperror.ErrGroupNotActive {
		t.Fatalf("UpdateSettings = %v, mau GROUP_NOT_ACTIVE", err)
	}

	if _, err := svc.CloseInvite(ctx, groupID, "u-host"); err != apperror.ErrGroupNotActive {
		t.Fatalf("CloseInvite = %v, mau GROUP_NOT_ACTIVE", err)
	}

	if _, err := svc.RegenerateRelay(ctx, groupID, "u-host"); err != apperror.ErrGroupNotActive {
		t.Fatalf("RegenerateRelay = %v, mau GROUP_NOT_ACTIVE", err)
	}
}

func TestMe_TargetDatePassedClosesGroup(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	// clock test = 12 Sep 2026; target 10 Sep sudah lewat.
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 9, 10))
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID:           "u-pending",
		Role:             grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipPending,
		JoinedAt:         store.groups[groupID].StartDate,
		Name:             "u-pending",
	})

	view, err := svc.Me(context.Background(), "u-host")
	if err != nil {
		t.Fatalf("Me: %v", err)
	}
	if view.Group != nil {
		t.Fatalf("/me harus kosong setelah grup ditutup: %+v", view.Group)
	}
	if got := store.groups[groupID].Status; got != grouventity.GroupStatusCompleted {
		t.Fatalf("status grup = %q, mau completed", got)
	}

	// D8: undangan pending dibuang saat grup ditutup.
	for _, m := range store.members[groupID] {
		if m.MembershipStatus == grouventity.MembershipPending {
			t.Fatalf("pending %s masih ada setelah grup ditutup", m.UserID)
		}
	}
}

func TestCreateGroup_ClosesTargetDatePassedGroupFirst(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	// Target 10 Sep, clock 12 Sep: grup belum pernah dibaca lewat /me.
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 9, 10))

	group, err := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host",
		Name:       "Grup Baru",
		Mode:       "estafet",
		TargetDate: day(2026, 10, 20),
		Timezone:   "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup harus menutup grup lama lebih dulu: %v", err)
	}
	if group.ID == groupID {
		t.Fatal("harus membuat grup baru, bukan memakai grup lama")
	}
	if got := store.groups[groupID].Status; got != grouventity.GroupStatusCompleted {
		t.Fatalf("grup lama = %q, mau completed", got)
	}
}

func TestRestore_AllDoneReturnsCompleted(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	g := store.groups[groupID]
	g.Status = grouventity.GroupStatusArchived
	store.groups[groupID] = g
	store.slots[groupID] = []repository.RelaySlotRecord{{
		ID:            "slot-1",
		GroupID:       groupID,
		AssigneeID:    strPtr("u-host"),
		ScheduledDate: day(2026, 9, 12),
		Status:        grouventity.RelaySlotDone,
	}}

	group, err := svc.Restore(context.Background(), groupID, "u-host")
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if group.Status != grouventity.GroupStatusCompleted {
		t.Fatalf("status setelah restore = %q, mau completed (D7)", group.Status)
	}
	if got := store.groups[groupID].Status; got != grouventity.GroupStatusCompleted {
		t.Fatalf("status tersimpan = %q, mau completed", got)
	}
}

// TestSearchUsers_IncludesCompletedGroupMember memastikan anggota grup completed
// bisa diundang lagi. Mereka tetap membership_status='active' (roster utuh),
// tetapi active_slot=false sehingga tidak lagi menempati slot grup aktif.
func TestSearchUsers_IncludesCompletedGroupMember(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	groupID := seedGroupWithHost(t, store, "u-done", day(2026, 10, 6))
	markCompleted(store, groupID)

	results, err := svc.SearchUsers(context.Background(), "u-me", "done", nil)
	if err != nil {
		t.Fatalf("SearchUsers: %v", err)
	}

	for _, r := range results {
		if r.ID == "u-done" {
			return
		}
	}
	t.Fatalf("anggota grup completed harus muncul di pencarian: %+v", results)
}
