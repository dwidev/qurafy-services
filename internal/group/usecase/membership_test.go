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

// TestMemberGroup_RejectsNonMember memastikan bukan anggota → 403, grup tak ada
// → 404.
func TestMemberGroup_RejectsNonMember(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	if _, err := svc.memberGroup(ctx, groupID, "u-outside"); err != apperror.ErrGroupNotMember {
		t.Fatalf("err = %v, mau GROUP_NOT_MEMBER", err)
	}
	if _, err := svc.memberGroup(ctx, "grp-missing", "u-host"); err != apperror.ErrGroupNotFound {
		t.Fatalf("err = %v, mau GROUP_NOT_FOUND", err)
	}
	if _, err := svc.memberGroup(ctx, groupID, ""); err != apperror.ErrUnauthorized {
		t.Fatalf("err = %v, mau UNAUTHORIZED", err)
	}
}

// TestHostGroup_RejectsNonHost memastikan anggota biasa tidak lolos sebagai host.
func TestHostGroup_RejectsNonHost(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-member", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-member",
	})

	if _, err := svc.hostGroup(ctx, groupID, "u-member"); err != apperror.ErrGroupHostOnly {
		t.Fatalf("err = %v, mau GROUP_HOST_ONLY", err)
	}
}

// TestMemberGroup_RejectsLeftMember memastikan anggota yang sudah keluar tidak
// dianggap anggota.
func TestMemberGroup_RejectsLeftMember(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-left", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipLeft, JoinedAt: time.Now(), Name: "u-left",
	})

	if _, err := svc.memberGroup(ctx, groupID, "u-left"); err != apperror.ErrGroupNotMember {
		t.Fatalf("err = %v, mau GROUP_NOT_MEMBER (sudah keluar)", err)
	}
}

// TestLeave_LastMemberArchivesGroup memastikan anggota terakhir keluar → grup
// diarsipkan (data tidak dihapus).
func TestLeave_LastMemberArchivesGroup(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	if err := svc.Leave(ctx, groupID, "u-host"); err != nil {
		t.Fatalf("Leave: %v", err)
	}
	if store.groups[groupID].Status != grouventity.GroupStatusArchived {
		t.Fatalf("grup kosong harus diarsipkan, status = %q", store.groups[groupID].Status)
	}
}

// TestLeave_NonHostDoesNotTransferHost memastikan anggota biasa keluar tidak
// memindahkan kepemilikan.
func TestLeave_NonHostDoesNotTransferHost(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-member", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-member",
	})

	if err := svc.Leave(ctx, groupID, "u-member"); err != nil {
		t.Fatalf("Leave: %v", err)
	}
	if store.groups[groupID].HostUserID != "u-host" {
		t.Fatalf("host tidak boleh berpindah, dapat %q", store.groups[groupID].HostUserID)
	}
}

// TestLeave_OpensLeavingMembersUnfinishedSlots mengunci §3.A.4: porsi anggota
// keluar yang BELUM selesai dibuka (open_for_relay=true, assignee dilepas) agar
// bisa diambil anggota lain — bukan tersisa terikat dan tampil "tersembunyi".
// Termasuk porsi 'missed' (lewat tenggat). Porsi 'done' tetap utuh (kontribusi
// historis), porsi anggota lain tak tersentuh.
func TestLeave_OpensLeavingMembersUnfinishedSlots(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-leaver", Role: grouventity.MemberRoleMember, ProgressVisible: true,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-leaver",
	})

	// Porsi milik u-leaver: scheduled, taken, missed, dan satu done.
	scheduled := slot(groupID, 1, day(2026, 9, 12), 1, 1, 1, 100, grouventity.RelaySlotScheduled, "u-leaver")
	running := slot(groupID, 2, day(2026, 9, 13), 1, 101, 1, 200, grouventity.RelaySlotTaken, "u-leaver")
	missed := slot(groupID, 3, day(2026, 9, 11), 1, 201, 1, 300, grouventity.RelaySlotMissed, "u-leaver")
	done := slot(groupID, 4, day(2026, 9, 14), 1, 301, 1, 400, grouventity.RelaySlotDone, "u-leaver")
	// Porsi anggota lain harus tak tersentuh.
	other := slot(groupID, 5, day(2026, 9, 15), 1, 401, 1, 500, grouventity.RelaySlotScheduled, "u-host")
	store.slots[groupID] = []repository.RelaySlotRecord{scheduled, running, missed, done, other}

	if err := svc.Leave(ctx, groupID, "u-leaver"); err != nil {
		t.Fatalf("Leave: %v", err)
	}

	byID := map[string]repository.RelaySlotRecord{}
	for _, s := range store.slots[groupID] {
		byID[s.ID] = s
	}

	for _, id := range []string{scheduled.ID, running.ID, missed.ID} {
		s := byID[id]
		if !s.OpenForRelay {
			t.Fatalf("porsi %s (belum selesai) harus open_for_relay", id)
		}
		if s.AssigneeID != nil {
			t.Fatalf("porsi %s harus lepas assignee, dapat %v", id, *s.AssigneeID)
		}
	}

	if d := byID[done.ID]; d.OpenForRelay || d.AssigneeID == nil {
		t.Fatalf("porsi done harus utuh (tetap terikat & tidak terbuka), dapat %+v", d)
	}
	if o := byID[other.ID]; o.OpenForRelay || o.AssigneeID == nil {
		t.Fatalf("porsi anggota lain tak boleh disentuh, dapat %+v", o)
	}
}

// TestRestore_HappyPath memastikan restore membuka grup arsip kembali aktif.
func TestRestore_HappyPath(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	g := store.groups[groupID]
	g.Status = grouventity.GroupStatusArchived
	store.groups[groupID] = g

	restored, err := svc.Restore(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if restored.IsArchived {
		t.Fatalf("grup harus kembali aktif")
	}
	if store.groups[groupID].Status != grouventity.GroupStatusActive {
		t.Fatalf("status = %q, mau active", store.groups[groupID].Status)
	}
}

// TestUpdateSettings_UpdatesNameAndTarget memastikan nama & targetDate berubah
// bila valid.
func TestUpdateSettings_UpdatesNameAndTarget(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	newName := "  Keluarga Baru  "
	newTarget := day(2026, 11, 1)

	group, err := svc.UpdateSettings(ctx, groupID, "u-host", &newName, &newTarget)
	if err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	if group.Name != "Keluarga Baru" {
		t.Fatalf("nama = %q, mau 'Keluarga Baru' (ter-trim)", group.Name)
	}
	if group.TargetDate != "2026-11-01" {
		t.Fatalf("targetDate = %q, mau 2026-11-01", group.TargetDate)
	}
}

// TestUpdateSettings_RejectsPastTarget memastikan targetDate lampau ditolak.
func TestUpdateSettings_RejectsPastTarget(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	past := day(2026, 9, 1)
	if _, err := svc.UpdateSettings(ctx, groupID, "u-host", nil, &past); err != apperror.ErrGroupTargetDateInvalid {
		t.Fatalf("err = %v, mau GROUP_TARGET_DATE_INVALID", err)
	}
}

// TestUpdateSettings_NoChangeReturnsCurrent memastikan tanpa perubahan, grup
// dikembalikan apa adanya (tidak error).
func TestUpdateSettings_NoChangeReturnsCurrent(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	group, err := svc.UpdateSettings(context.Background(), groupID, "u-host", nil, nil)
	if err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	if group.ID != groupID {
		t.Fatalf("grup = %q, mau %q", group.ID, groupID)
	}
}

// TestUpdatePrivacy_NonHostAllowed memastikan semua anggota (bukan host saja)
// boleh menyetel consent-nya sendiri.
func TestUpdatePrivacy_NonHostAllowed(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-member", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-member",
	})

	if err := svc.UpdatePrivacy(ctx, groupID, "u-member", true); err != nil {
		t.Fatalf("UpdatePrivacy: %v", err)
	}
	revealed := false
	for _, m := range store.members[groupID] {
		if m.UserID == "u-member" && m.ProgressVisible {
			revealed = true
		}
	}
	if !revealed {
		t.Fatalf("consent anggota harus tersimpan")
	}
}

// TestUpdatePrivacy_RejectsNonMember memastikan non-anggota ditolak.
func TestUpdatePrivacy_RejectsNonMember(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	if err := svc.UpdatePrivacy(context.Background(), groupID, "u-outside", true); err != apperror.ErrGroupNotMember {
		t.Fatalf("err = %v, mau GROUP_NOT_MEMBER", err)
	}
}
