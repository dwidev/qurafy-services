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

// addPending menambahkan undangan pending (belum ACC) ke store pengujian.
func addPending(t *testing.T, store *memStore, groupID, userID, name string) {
	t.Helper()
	invited := time.Now()
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID:           userID,
		Role:             grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipPending,
		InvitedAt:        &invited,
		Name:             name,
	})
	store.users[userID] = name
}

// TestStart_RejectsWhenMembersPending memastikan start normal (non-force)
// ditolak saat masih ada anggota yang belum ACC, dan daftar pending dikirim di
// payload error supaya host tahu siapa saja.
func TestStart_RejectsWhenMembersPending(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	addPending(t, store, groupID, "u-b", "Budi")
	addPending(t, store, groupID, "u-c", "Citra")

	_, err := svc.Start(ctx, groupID, "u-host", StartOptions{})
	appErr := apperror.As(err)
	if appErr == nil || appErr.Code != "GROUP_MEMBERS_PENDING" {
		t.Fatalf("err = %v, mau GROUP_MEMBERS_PENDING", err)
	}
	if appErr.HTTPStatus != 409 {
		t.Fatalf("status = %d, mau 409", appErr.HTTPStatus)
	}

	// Payload memuat kedua anggota pending dengan userId & nama.
	raw, ok := appErr.Data["pendingMembers"]
	if !ok {
		t.Fatalf("payload tidak punya pendingMembers: %+v", appErr.Data)
	}
	list, ok := raw.([]pendingMemberView)
	if !ok {
		t.Fatalf("pendingMembers bertipe %T, mau []pendingMemberView", raw)
	}
	if len(list) != 2 {
		t.Fatalf("pending = %d, mau 2", len(list))
	}
	ids := map[string]string{}
	for _, p := range list {
		ids[p.UserID] = p.Name
	}
	if ids["u-b"] != "Budi" || ids["u-c"] != "Citra" {
		t.Fatalf("nama pending salah: %+v", ids)
	}

	// Grup belum boleh berjalan.
	if rec := store.groups[groupID]; rec.IsStarted {
		t.Fatal("grup tidak boleh berjalan saat start ditolak")
	}
}

// TestStart_ForceDropsPendingPermanently memastikan force start menghapus
// PERMANEN baris pending, grup berjalan, dan mereka yang di-drop tidak dapat
// porsi.
func TestStart_ForceDropsPendingPermanently(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	addPending(t, store, groupID, "u-b", "Budi")
	addPending(t, store, groupID, "u-c", "Citra")

	if _, err := svc.Start(ctx, groupID, "u-host", StartOptions{Force: true}); err != nil {
		t.Fatalf("force start: %v", err)
	}

	// Baris pending benar-benar hilang (hard delete), bukan sekadar jadi 'left'.
	for _, row := range store.members[groupID] {
		if row.UserID == "u-b" || row.UserID == "u-c" {
			t.Fatalf("baris %s harus terhapus permanen, masih ada sebagai %s", row.UserID, row.MembershipStatus)
		}
	}

	// Grup berjalan.
	if rec := store.groups[groupID]; !rec.IsStarted {
		t.Fatal("grup harus berjalan setelah force start")
	}

	// Porsi tidak boleh dipegang siapa pun yang di-drop.
	for _, rec := range store.slots[groupID] {
		if rec.AssigneeID != nil && (*rec.AssigneeID == "u-b" || *rec.AssigneeID == "u-c") {
			t.Fatalf("porsi %s dipegang anggota yang di-drop: %s", rec.ID, *rec.AssigneeID)
		}
	}

	// Hanya host yang aktif → seluruh porsi (yang ada) milik host.
	for _, rec := range store.slots[groupID] {
		if rec.AssigneeID == nil || *rec.AssigneeID != "u-host" {
			t.Fatalf("porsi %s harus milik host, dapat %v", rec.ID, rec.AssigneeID)
		}
	}
}

// TestStart_ForceWithoutPendingIsNormalStart memastikan force:true saat semua
// sudah siap = start biasa (tidak error, tetap jalan).
func TestStart_ForceWithoutPendingIsNormalStart(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	if _, err := svc.Start(ctx, groupID, "u-host", StartOptions{Force: true}); err != nil {
		t.Fatalf("force start tanpa pending harus sukses: %v", err)
	}
	if rec := store.groups[groupID]; !rec.IsStarted {
		t.Fatal("grup harus berjalan")
	}
}

// TestStart_NoPendingNoForceSucceeds memastikan perilaku lama tetap: tanpa
// pending dan tanpa force, start sukses seperti sebelumnya.
func TestStart_NoPendingNoForceSucceeds(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	if _, err := svc.Start(ctx, groupID, "u-host", StartOptions{}); err != nil {
		t.Fatalf("start tanpa pending: %v", err)
	}
	if rec := store.groups[groupID]; !rec.IsStarted {
		t.Fatal("grup harus berjalan")
	}
}

// TestStart_ForceThenDroppedMemberCanRejoin memastikan anggota yang di-drop bisa
// bergabung lagi via kode (barisnya hilang → CreateMember jalan lagi).
func TestStart_ForceThenDroppedMemberCanRejoin(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, code := seedJoinable(t, store, "u-host")

	addPending(t, store, groupID, "u-b", "Budi")

	if _, err := svc.Start(ctx, groupID, "u-host", StartOptions{Force: true}); err != nil {
		t.Fatalf("force start: %v", err)
	}

	// u-b yang di-drop join lagi via kode → jadi anggota aktif.
	if _, err := svc.Join(ctx, JoinInput{UserID: "u-b", Code: code}); err != nil {
		t.Fatalf("rejoin setelah di-drop harus sukses: %v", err)
	}

	found := false
	for _, row := range store.members[groupID] {
		if row.UserID == "u-b" && row.MembershipStatus == grouventity.MembershipActive {
			found = true
		}
	}
	if !found {
		t.Fatal("u-b harus jadi anggota aktif setelah rejoin")
	}
}

// TestStart_PendingMemberNotCountedInPortions memastikan anggota pending (belum
// ACC) tidak pernah kebagian porsi — baik saat start normal maupun force.
func TestStart_PendingMemberNotCountedInPortions(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	addPending(t, store, groupID, "u-b", "Budi")

	// Force start (drop pending), lalu pastikan tak ada porsi untuk u-b.
	if _, err := svc.Start(ctx, groupID, "u-host", StartOptions{Force: true}); err != nil {
		t.Fatalf("force start: %v", err)
	}
	for _, rec := range store.slots[groupID] {
		if rec.AssigneeID != nil && *rec.AssigneeID == "u-b" {
			t.Fatalf("pending u-b tidak boleh dapat porsi %s", rec.ID)
		}
	}
}
