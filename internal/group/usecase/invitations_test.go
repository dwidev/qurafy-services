package usecase

import (
	"context"
	"testing"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
)

// createWithInvites membuat grup Free dengan sejumlah pengguna diundang, lalu
// mengembalikan service, store, dan id grup.
func createWithInvites(t *testing.T, invites ...string) (*Service, *memStore, string) {
	t.Helper()

	svc, store := newTestService(entitlement.TierFree)
	group, err := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID:    "u-host",
		Name:          "Khatam",
		TargetDate:    day(2026, 10, 6),
		Timezone:      "UTC",
		InviteUserIDs: invites,
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	return svc, store, group.ID
}

// TestInvitations_CreateMakesPendingNotActive: undangan awal tidak menjadi
// anggota aktif; host menunggu ACC.
func TestInvitations_CreateMakesPendingNotActive(t *testing.T) {
	svc, store, groupID := createWithInvites(t, "u-a")

	// u-a tidak boleh bisa akses Detail (belum anggota).
	if _, err := svc.Detail(context.Background(), groupID, "u-a"); err != apperror.ErrGroupNotMember {
		t.Fatalf("Detail pending = %v, mau GROUP_NOT_MEMBER", err)
	}

	// Tapi ia punya satu undangan pending.
	invites, err := svc.ListInvitations(context.Background(), "u-a")
	if err != nil {
		t.Fatalf("ListInvitations: %v", err)
	}
	if len(invites) != 1 || invites[0].GroupID != groupID {
		t.Fatalf("undangan = %+v, mau 1 untuk %s", invites, groupID)
	}
	if invites[0].HostName != store.users["u-host"] && store.users["u-host"] != "" {
		t.Fatalf("hostName = %q", invites[0].HostName)
	}
}

// TestInvitations_AcceptBecomesMember: ACC mengubah pending → anggota aktif yang
// bisa mengakses Detail.
func TestInvitations_AcceptBecomesMember(t *testing.T) {
	svc, store, groupID := createWithInvites(t, "u-a")

	group, err := svc.AcceptInvitation(context.Background(), groupID, "u-a")
	if err != nil {
		t.Fatalf("AcceptInvitation: %v", err)
	}
	if group.MemberCount != 2 {
		t.Fatalf("memberCount = %d, mau 2 (host + a)", group.MemberCount)
	}

	// Dari sudut pandang si penerima, barisnya sendiri bertanda isMe.
	var me *grouventity.GroupMember
	for i := range group.Members {
		if group.Members[i].IsMe {
			me = &group.Members[i]
		}
	}
	if me == nil || me.ID != "u-a" {
		t.Fatalf("anggota baru harus isMe di payload penerima")
	}

	if count, _ := store.CountActive(context.Background(), groupID); count != 2 {
		t.Fatalf("anggota aktif = %d, mau 2", count)
	}

	// Sekarang bisa akses Detail.
	if _, err := svc.Detail(context.Background(), groupID, "u-a"); err != nil {
		t.Fatalf("Detail setelah ACC: %v", err)
	}

	// Undangan hilang dari daftar.
	invites, _ := svc.ListInvitations(context.Background(), "u-a")
	if len(invites) != 0 {
		t.Fatalf("undangan harus kosong setelah ACC, dapat %d", len(invites))
	}
}

// TestInvitations_AcceptRejectedWhenFull: pending tidak memesan slot; bila grup
// sudah penuh saat ACC, ditolak GROUP_FULL.
func TestInvitations_AcceptRejectedWhenFull(t *testing.T) {
	// Cap Free = 5. Host + 4 undangan = penuh tepat saat keempat ACC.
	svc, store, groupID := createWithInvites(t, "u-a", "u-b", "u-c", "u-d", "u-extra")

	for _, id := range []string{"u-a", "u-b", "u-c", "u-d"} {
		if _, err := svc.AcceptInvitation(context.Background(), groupID, id); err != nil {
			t.Fatalf("ACC %s: %v", id, err)
		}
	}

	// Penuh: host + 4 = 5.
	count, _ := store.CountActive(context.Background(), groupID)
	if count != 5 {
		t.Fatalf("anggota aktif = %d, mau 5", count)
	}

	// u-extra menangkap undangan, tapi ACC ditolak.
	if _, err := svc.AcceptInvitation(context.Background(), groupID, "u-extra"); err != apperror.ErrGroupFull {
		t.Fatalf("ACC saat penuh = %v, mau GROUP_FULL", err)
	}

	// Tetap pending (bukan anggota), boleh dicoba lagi kelak.
	if _, err := svc.Detail(context.Background(), groupID, "u-extra"); err != apperror.ErrGroupNotMember {
		t.Fatalf("u-extra tak boleh jadi anggota, dapat %v", err)
	}
}

// TestInvitations_RejectRemoves: tolak → undangan hilang, tetap bukan anggota.
func TestInvitations_RejectRemoves(t *testing.T) {
	svc, _, groupID := createWithInvites(t, "u-a")

	if err := svc.RejectInvitation(context.Background(), groupID, "u-a"); err != nil {
		t.Fatalf("RejectInvitation: %v", err)
	}

	invites, _ := svc.ListInvitations(context.Background(), "u-a")
	if len(invites) != 0 {
		t.Fatalf("undangan harus kosong setelah tolak, dapat %d", len(invites))
	}

	// Tolak dua kali → tidak ada undangan lagi.
	if err := svc.RejectInvitation(context.Background(), groupID, "u-a"); err != apperror.ErrInvitationNotFound {
		t.Fatalf("tolak ulang = %v, mau INVITATION_NOT_FOUND", err)
	}
}

// TestInvitations_AcceptUnknownRejected: ACC tanpa undangan → INVITATION_NOT_FOUND.
func TestInvitations_AcceptUnknownRejected(t *testing.T) {
	svc, _, groupID := createWithInvites(t)

	if _, err := svc.AcceptInvitation(context.Background(), groupID, "u-stranger"); err != apperror.ErrInvitationNotFound {
		t.Fatalf("ACC tanpa undangan = %v, mau INVITATION_NOT_FOUND", err)
	}
}

// TestInvitations_ExpiredAfterSevenDays: undangan lewat 7 hari dianggap
// kedaluwarsa — ACC ditolak & hilang dari daftar.
func TestInvitations_ExpiredAfterSevenDays(t *testing.T) {
	svc, _, groupID := createWithInvites(t, "u-a")

	// Majukan clock 8 hari.
	svc.clock = func() time.Time { return time.Date(2026, 9, 20, 8, 0, 0, 0, time.UTC) }

	if _, err := svc.AcceptInvitation(context.Background(), groupID, "u-a"); err != apperror.ErrInvitationNotFound {
		t.Fatalf("ACC kedaluwarsa = %v, mau INVITATION_NOT_FOUND", err)
	}

	invites, _ := svc.ListInvitations(context.Background(), "u-a")
	if len(invites) != 0 {
		t.Fatalf("undangan kedaluwarsa harus tersaring, dapat %d", len(invites))
	}
}

// TestInvitations_HostSeesPendingInRoster: pending tampil di roster host dengan
// membershipStatus pending, tanpa progres, dan tidak dihitung memberCount.
func TestInvitations_HostSeesPendingInRoster(t *testing.T) {
	svc, _, _ := createWithInvites(t, "u-a")

	view, err := svc.Me(context.Background(), "u-host")
	if err != nil {
		t.Fatalf("Me: %v", err)
	}
	if view.Group == nil {
		t.Fatalf("host harus punya grup aktif")
	}
	group := *view.Group

	if group.MemberCount != 1 {
		t.Fatalf("memberCount = %d, mau 1 (pending tidak dihitung)", group.MemberCount)
	}
	if len(group.Members) != 2 {
		t.Fatalf("roster = %d, mau 2 (host + pending)", len(group.Members))
	}

	var pending *grouventity.GroupMember
	for i := range group.Members {
		if group.Members[i].ID == "u-a" {
			pending = &group.Members[i]
		}
	}
	if pending == nil {
		t.Fatalf("pending harus tampil di roster host")
	}
	if pending.MembershipStatus != grouventity.MembershipPending {
		t.Fatalf("membershipStatus = %q, mau pending", pending.MembershipStatus)
	}
	if pending.ProgressPercent != nil {
		t.Fatalf("pending tak boleh punya progres")
	}
}

// TestInvitations_JoinCodeUpgradesPending: join via kode saat sudah ada undangan
// pending mengangkat baris yang sama (tidak membuat baris kedua / duplikat).
func TestInvitations_JoinCodeUpgradesPending(t *testing.T) {
	svc, store, groupID := createWithInvites(t, "u-a")

	// Ambil kode undangan grup.
	invite, ok, err := store.findLatestInvite(context.Background(), groupID)
	if err != nil || !ok {
		t.Fatalf("findLatestInvite: ok=%v err=%v", ok, err)
	}

	if _, err := svc.Join(context.Background(), JoinInput{Code: invite.Code, UserID: "u-a"}); err != nil {
		t.Fatalf("Join: %v", err)
	}

	count, _ := store.CountActive(context.Background(), groupID)
	if count != 2 {
		t.Fatalf("anggota aktif = %d, mau 2 (host + a)", count)
	}

	// Tak ada baris duplikat untuk u-a.
	rows := 0
	for _, row := range store.members[groupID] {
		if row.UserID == "u-a" {
			rows++
		}
	}
	if rows != 1 {
		t.Fatalf("baris u-a = %d, mau 1 (tak boleh duplikat)", rows)
	}
}
