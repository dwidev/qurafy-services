package usecase

import (
	"context"
	"testing"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
)

// addActiveMember menaruh anggota AKTIF langsung di store (mis. mensimulasikan
// pengguna yang sudah bergabung di grup lain — partial unique index global).
func addActiveMember(store *memStore, groupID, userID, name string) {
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID:           userID,
		Role:             grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive,
		Name:             name,
	})
	store.users[userID] = name
}

// membershipOf mengembalikan status keanggotaan userID di grup, atau "" bila tak
// ada baris.
func membershipOf(store *memStore, groupID, userID string) grouventity.MembershipStatus {
	for _, row := range store.members[groupID] {
		if row.UserID == userID {
			return row.MembershipStatus
		}
	}
	return ""
}

// TestCreateGroup_AutoJoinActivatesInvitees memastikan autoJoin:true membuat
// undangan langsung AKTIF (bukan pending) dan terhitung di memberCount.
func TestCreateGroup_AutoJoinActivatesInvitees(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID:    "u-host",
		Name:          "Khatam",
		Mode:          "estafet",
		TargetDate:    day(2026, 10, 6),
		Timezone:      "UTC",
		InviteUserIDs: []string{"u-a", "u-b"},
		AutoJoin:      true,
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	if group.MemberCount != 3 { // host + 2 aktif
		t.Fatalf("memberCount = %d, mau 3", group.MemberCount)
	}
	for _, id := range []string{"u-a", "u-b"} {
		if got := membershipOf(store, group.ID, id); got != grouventity.MembershipActive {
			t.Fatalf("%s harus aktif, dapat %q", id, got)
		}
	}
}

// TestCreateGroup_DefaultInvitesStayPending memastikan tanpa autoJoin undangan
// tetap pending (perilaku lama tak berubah).
func TestCreateGroup_DefaultInvitesStayPending(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID:    "u-host",
		Name:          "Khatam",
		Mode:          "estafet",
		TargetDate:    day(2026, 10, 6),
		Timezone:      "UTC",
		InviteUserIDs: []string{"u-a"},
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	if group.MemberCount != 1 { // hanya host yang aktif
		t.Fatalf("memberCount = %d, mau 1", group.MemberCount)
	}
	if got := membershipOf(store, group.ID, "u-a"); got != grouventity.MembershipPending {
		t.Fatalf("u-a harus pending, dapat %q", got)
	}
}

// TestCreateGroup_AutoJoinSkipsUserAlreadyInGroup memastikan kandidat yang sudah
// aktif di grup lain DILEWATI: grup tetap dibuat, undangan lain tetap diproses,
// dan kandidat itu tak jadi anggota di sini.
func TestCreateGroup_AutoJoinSkipsUserAlreadyInGroup(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	// u-busy sudah aktif di grup lain.
	other := seedGroupWithHost(t, store, "u-other-host", day(2026, 10, 6))
	addActiveMember(store, other, "u-busy", "Sibuk")

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID:    "u-host",
		Name:          "Khatam",
		Mode:          "estafet",
		TargetDate:    day(2026, 10, 6),
		Timezone:      "UTC",
		InviteUserIDs: []string{"u-busy", "u-free"},
		AutoJoin:      true,
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	if got := membershipOf(store, group.ID, "u-free"); got != grouventity.MembershipActive {
		t.Fatalf("u-free harus aktif, dapat %q", got)
	}
	if got := membershipOf(store, group.ID, "u-busy"); got != "" {
		t.Fatalf("u-busy harus dilewati (tak jadi anggota), dapat %q", got)
	}
	if group.MemberCount != 2 { // host + u-free
		t.Fatalf("memberCount = %d, mau 2", group.MemberCount)
	}
}

// TestCreateGroup_AutoJoinOverCapacityRejectsAll memastikan autoJoin yang
// melebihi kapasitas paket menolak SELURUH create (grup tidak dibuat).
func TestCreateGroup_AutoJoinOverCapacityRejectsAll(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree) // cap 5 anggota
	ctx := context.Background()

	// host + 5 undangan = 6 > 5.
	_, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID:    "u-host",
		Name:          "Khatam",
		Mode:          "estafet",
		TargetDate:    day(2026, 10, 6),
		Timezone:      "UTC",
		InviteUserIDs: []string{"u-1", "u-2", "u-3", "u-4", "u-5"},
		AutoJoin:      true,
	})
	if code := apperror.As(err).Code; code != "GROUP_FULL" {
		t.Fatalf("err = %v (code %s), mau GROUP_FULL", err, code)
	}
	if len(store.groups) != 0 {
		t.Fatalf("grup tak boleh dibuat saat over-capacity, dapat %d grup", len(store.groups))
	}
}

// TestCreateGroup_AutoJoinExactlyAtCapacityAllowed memastikan tepat di batas
// kapasitas tetap boleh (host + 4 = 5).
func TestCreateGroup_AutoJoinExactlyAtCapacityAllowed(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree) // cap 5
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID:    "u-host",
		Name:          "Khatam",
		Mode:          "estafet",
		TargetDate:    day(2026, 10, 6),
		Timezone:      "UTC",
		InviteUserIDs: []string{"u-1", "u-2", "u-3", "u-4"},
		AutoJoin:      true,
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	if group.MemberCount != 5 {
		t.Fatalf("memberCount = %d, mau 5", group.MemberCount)
	}
}

// TestCreateGroup_AutoJoinDoesNotDuplicatePending memastikan anggota yang
// di-auto-join TIDAK sekaligus dibuatkan undangan pending (tak ada baris ganda).
func TestCreateGroup_AutoJoinDoesNotDuplicatePending(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID:    "u-host",
		Name:          "Khatam",
		Mode:          "estafet",
		TargetDate:    day(2026, 10, 6),
		Timezone:      "UTC",
		InviteUserIDs: []string{"u-a"},
		AutoJoin:      true,
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	count := 0
	for _, row := range store.members[group.ID] {
		if row.UserID == "u-a" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("u-a harus punya tepat 1 baris keanggotaan, dapat %d", count)
	}
}

// TestSearchUsers_ExcludesUserInActiveGroup memastikan pencarian undangan tidak
// menawarkan pengguna yang sedang aktif di grup mana pun.
func TestSearchUsers_ExcludesUserInActiveGroup(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	// Dua kandidat terdaftar; satu sudah aktif di grup lain.
	store.users["u-free"] = "Bebas"
	store.users["u-busy"] = "Sibuk"
	other := seedGroupWithHost(t, store, "u-other-host", day(2026, 10, 6))
	addActiveMember(store, other, "u-busy", "Sibuk")

	results, err := svc.SearchUsers(ctx, "u-me", "i", nil)
	if err != nil {
		t.Fatalf("SearchUsers: %v", err)
	}

	for _, r := range results {
		if r.ID == "u-busy" {
			t.Fatalf("u-busy (aktif di grup lain) tidak boleh ditawarkan: %+v", results)
		}
	}

	seenFree := false
	for _, r := range results {
		if r.ID == "u-free" {
			seenFree = true
		}
	}
	if !seenFree {
		t.Fatalf("u-free harus tetap muncul: %+v", results)
	}
}
