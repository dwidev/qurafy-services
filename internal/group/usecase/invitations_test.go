package usecase

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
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

// TestInvitations_AcceptRejectedWhenWindowExpired menutup celah: undangan pending
// TIDAK boleh jadi jalur pintas masuk setelah window join 7 hari lewat. Sebelum
// ini AcceptInvitation hanya memeriksa status grup + TTL undangan, sehingga
// anggota bisa menyusup lewat "Terima" padahal Join lewat kode sudah menolak —
// persis yang hendak dicegah window (komposisi terkunci). Dikunci di sini.
func TestInvitations_AcceptRejectedWhenWindowExpired(t *testing.T) {
	svc, store, groupID := createWithInvites(t, "u-a")

	// Window dihitung dari start_date grup: mundurkan start_date 8 hari
	// (clock 2026-09-12) supaya hari ini jatuh di luar window 7 hari.
	g := store.groups[groupID]
	g.StartDate = day(2026, 9, 4)
	store.groups[groupID] = g

	if !svc.joinWindowExpired(g) {
		t.Fatalf("prasyarat: record harus sudah lewat window")
	}

	if _, err := svc.AcceptInvitation(context.Background(), groupID, "u-a"); err == nil {
		t.Fatalf("ACC setelah window lewat harus ditolak")
	}

	// Tidak diam-diam jadi anggota aktif.
	if count, _ := store.CountActive(context.Background(), groupID); count != 1 {
		t.Fatalf("anggota aktif = %d, mau tetap 1 (host saja)", count)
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

// TestInvitations_AcceptRecalcFailureIsLoggedAndNonFatal menutup kontrak
// best-effort: bila rekalkulasi porsi gagal setelah anggota baru diterima,
// penerimaan tetap sukses (perilaku lama tidak berubah), tetapi kegagalan itu
// tidak lagi hilang tanpa jejak -- seorang anggota bisa duduk tanpa porsi, dan
// tanpa log tak seorang pun tahu.
func TestInvitations_AcceptRecalcFailureIsLoggedAndNonFatal(t *testing.T) {
	svc, store, groupID := createWithInvites(t, "u-a")

	// Bawa grup ke status berjalan tanpa lewat Start (yang menolak bila masih ada
	// undangan pending): tandai IsStarted dan beri satu porsi besok supaya
	// rekalkulasi benar-benar berjalan, bukan keluar lebih awal.
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g
	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 13), 1, 1, 114, 6, grouventity.RelaySlotScheduled, "u-host"),
	}

	var logBuf bytes.Buffer
	svc.WithLogger(slog.New(slog.NewTextHandler(&logBuf, nil)))

	// Paksa rekalkulasi gagal: panggilan ListByGroup PERTAMA sesudah ini berasal
	// dari recalculatePortions, sementara penyusunan tampilan grup di akhir alur
	// memanggil lagi dan harus tetap berhasil.
	store.mu.Lock()
	store.failSlotsOnce = true
	store.mu.Unlock()

	group, err := svc.AcceptInvitation(context.Background(), groupID, "u-a")
	if err != nil {
		t.Fatalf("recalc failure must not fail acceptance, got: %v", err)
	}
	if group.MemberCount != 2 {
		t.Fatalf("memberCount = %d, mau 2 (host + a)", group.MemberCount)
	}

	// Anggota benar-benar aktif meski rekalkulasi gagal.
	if count, _ := store.CountActive(context.Background(), groupID); count != 2 {
		t.Fatalf("anggota aktif = %d, mau 2", count)
	}

	if logged := logBuf.String(); !strings.Contains(logged, "recalculate portions after accept failed") {
		t.Errorf("expected recalc failure to be logged, log was: %q", logged)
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
