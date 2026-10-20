package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
)

// fakePlanManager merekam panggilan jeda untuk pengujian seam.
type fakePlanManager struct {
	calls int
	err   error
}

func (f *fakePlanManager) PauseActivePlan(ctx context.Context, userID string) error {
	f.calls++
	return f.err
}

// seedJoinable membuat grup + undangan terbuka untuk pengujian join.
func seedJoinable(t *testing.T, store *memStore, hostID string) (groupID, code string) {
	t.Helper()
	groupID = "grp-join"
	start := day(2026, 9, 10) // dalam window 7 hari dari clock 2026-09-12
	store.groups[groupID] = repository.GroupRecord{
		ID: groupID, HostUserID: hostID, Name: "Joinable",
		Mode: grouventity.GroupModeEstafet, HostTimezone: "UTC",
		StartDate: start, TargetDate: day(2026, 10, 6),
		Status: grouventity.GroupStatusActive, LastActivity: time.Now(),
	}
	store.users[hostID] = hostID
	store.members[groupID] = []repository.MemberRow{{
		UserID: hostID, Role: grouventity.MemberRoleHost,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: hostID,
	}}
	code = "JN2K3M"
	store.invites["inv-join"] = repository.InviteRecord{
		ID: "inv-join", GroupID: groupID, Code: code,
		ExpiresAt: start.AddDate(0, 0, 7),
	}
	return groupID, code
}

// TestJoin_HappyPathAddsMember memastikan join menambah anggota dan mengembalikan
// grup terbaru.
func TestJoin_HappyPathAddsMember(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, code := seedJoinable(t, store, "u-host")

	res, err := svc.Join(ctx, JoinInput{UserID: "u-new", Code: code})
	if err != nil {
		t.Fatalf("Join: %v", err)
	}
	if res.Group.ID != groupID {
		t.Fatalf("grup = %q, mau %q", res.Group.ID, groupID)
	}
	if res.PortionsRecalculated {
		t.Fatalf("lobby (belum start) tidak boleh recalc")
	}
	count, _ := store.CountActive(ctx, groupID)
	if count != 2 {
		t.Fatalf("anggota = %d, mau 2", count)
	}
}

// TestJoin_NormalizesCodeCaseAndSpace memastikan kode ditrim & di-upper sebelum
// dicocokkan.
func TestJoin_NormalizesCodeCaseAndSpace(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	_, code := seedJoinable(t, store, "u-host")

	if _, err := svc.Join(context.Background(), JoinInput{UserID: "u-new", Code: "  " + lower(code) + " "}); err != nil {
		t.Fatalf("kode dinormalisasi harus cocok, dapat: %v", err)
	}
}

// TestJoin_RejectsWhenAlreadyInActiveGroup memastikan satu pengguna hanya boleh
// punya satu keanggotaan aktif (§1).
func TestJoin_RejectsWhenAlreadyInActiveGroup(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, code := seedJoinable(t, store, "u-host")
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-busy", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-busy",
	})

	_, err := svc.Join(ctx, JoinInput{UserID: "u-busy", Code: code})
	if err == nil {
		t.Fatal("harus menolak: pengguna sudah di grup aktif")
	}
}

// TestJoin_RejectsEmptyUser memastikan pemanggil tanpa identitas ditolak.
func TestJoin_RejectsEmptyUser(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)
	if _, err := svc.Join(context.Background(), JoinInput{Code: "X"}); err != apperror.ErrUnauthorized {
		t.Fatalf("err = %v, mau UNAUTHORIZED", err)
	}
}

// TestJoin_RejectsEmptyCode memastikan kode kosong = tidak ditemukan.
func TestJoin_RejectsEmptyCode(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)
	if _, err := svc.Join(context.Background(), JoinInput{UserID: "u", Code: "   "}); err != apperror.ErrInviteCodeNotFound {
		t.Fatalf("err = %v, mau INVITE_CODE_NOT_FOUND", err)
	}
}

// TestJoin_RejectsClosedInvite memastikan undangan tertutup ditolak (409).
func TestJoin_RejectsClosedInvite(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	_, code := seedJoinable(t, store, "u-host")
	inv := store.invites["inv-join"]
	inv.IsClosed = true
	store.invites["inv-join"] = inv

	if _, err := svc.Join(context.Background(), JoinInput{UserID: "u-new", Code: code}); err != apperror.ErrInviteClosed {
		t.Fatalf("err = %v, mau INVITE_CLOSED", err)
	}
}

// TestJoin_RejectsExpiredWindow memastikan join lewat window 7 hari ditolak.
func TestJoin_RejectsExpiredWindow(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	_, code := seedJoinable(t, store, "u-host")
	// Geser start ke 10 hari lalu (clock tetap 2026-09-12).
	g := store.groups["grp-join"]
	g.StartDate = day(2026, 9, 2)
	store.groups["grp-join"] = g

	if _, err := svc.Join(context.Background(), JoinInput{UserID: "u-new", Code: code}); err != apperror.ErrInviteClosed {
		t.Fatalf("err = %v, mau INVITE_CLOSED (window lewat)", err)
	}
}

// TestJoin_RecalculatesWhenGroupStarted memastikan anggota baru pada grup yang
// sudah berjalan menandai portionsRecalculated=true.
func TestJoin_RecalculatesWhenGroupStarted(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, code := seedJoinable(t, store, "u-host")

	// Mulai grup: porsi dibagi untuk host saja.
	if _, err := svc.Start(ctx, groupID, "u-host", StartOptions{}); err != nil {
		t.Fatalf("Start: %v", err)
	}

	res, err := svc.Join(ctx, JoinInput{UserID: "u-new", Code: code})
	if err != nil {
		t.Fatalf("Join: %v", err)
	}
	if !res.PortionsRecalculated {
		t.Fatalf("grup berjalan harus recalc porsi")
	}
}

// TestJoin_PauseSeamInvoked memastikan personalPlanAction=pause memanggil port
// khatam.
func TestJoin_PauseSeamInvoked(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	pm := &fakePlanManager{}
	svc = svc.WithPersonalPlanManager(pm)
	_, code := seedJoinable(t, store, "u-host")

	if _, err := svc.Join(context.Background(), JoinInput{UserID: "u-new", Code: code, PersonalPlanAction: "pause"}); err != nil {
		t.Fatalf("Join: %v", err)
	}
	if pm.calls != 1 {
		t.Fatalf("port jeda dipanggil %d kali, mau 1", pm.calls)
	}
}

// TestJoin_PauseSeamFailureSurfacesError memastikan kegagalan kuota jeda
// membatalkan join dengan error aslinya.
func TestJoin_PauseSeamFailureSurfacesError(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	pm := &fakePlanManager{err: apperror.ErrPauseQuotaExceeded}
	svc = svc.WithPersonalPlanManager(pm)
	groupID, code := seedJoinable(t, store, "u-host")

	_, err := svc.Join(context.Background(), JoinInput{UserID: "u-new", Code: code, PersonalPlanAction: "pause"})
	if !errors.Is(err, apperror.ErrPauseQuotaExceeded) {
		t.Fatalf("err = %v, mau PAUSE_QUOTA_EXCEEDED", err)
	}
	// Join dibatalkan: anggota tidak ditambahkan.
	if count, _ := store.CountActive(context.Background(), groupID); count != 1 {
		t.Fatalf("join gagal tapi anggota bertambah: %d", count)
	}
}

// TestJoin_KeepDoesNotPause memastikan personalPlanAction=keep tidak memanggil
// port jeda.
func TestJoin_KeepDoesNotPause(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	pm := &fakePlanManager{}
	svc = svc.WithPersonalPlanManager(pm)
	_, code := seedJoinable(t, store, "u-host")

	if _, err := svc.Join(context.Background(), JoinInput{UserID: "u-new", Code: code, PersonalPlanAction: "keep"}); err != nil {
		t.Fatalf("Join: %v", err)
	}
	if pm.calls != 0 {
		t.Fatalf("keep tidak boleh memanggil port jeda, dipanggil %d kali", pm.calls)
	}
}

// TestJoin_WithoutSeamStillWorks memastikan join tetap jalan bila seam jeda tak
// diwiring.
func TestJoin_WithoutSeamStillWorks(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	_, code := seedJoinable(t, store, "u-host")

	if _, err := svc.Join(context.Background(), JoinInput{UserID: "u-new", Code: code, PersonalPlanAction: "pause"}); err != nil {
		t.Fatalf("join tanpa seam harus no-op, dapat: %v", err)
	}
}

// TestInviteInfo_CreatesWhenMissing memastikan Info undangan membuat undangan
// bila belum ada.
func TestInviteInfo_CreatesWhenMissing(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	info, err := svc.InviteInfo(context.Background(), groupID, "u-host")
	if err != nil {
		t.Fatalf("InviteInfo: %v", err)
	}
	if info.Code == "" || info.InviteLink == "" {
		t.Fatalf("undangan harus punya kode & tautan: %+v", info)
	}
	if info.IsClosed {
		t.Fatalf("undangan baru harus terbuka")
	}
}

// TestCloseInvite_RejectsExpiredWindow memastikan menutup undangan setelah window
// lewat ditolak dengan INVITE_WINDOW_EXPIRED.
func TestCloseInvite_RejectsExpiredWindow(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	g := store.groups[groupID]
	g.StartDate = day(2026, 9, 1) // > 7 hari sebelum clock 2026-09-12
	store.groups[groupID] = g

	if _, err := svc.CloseInvite(context.Background(), groupID, "u-host"); err != apperror.ErrInviteWindowExpired {
		t.Fatalf("err = %v, mau INVITE_WINDOW_EXPIRED", err)
	}
}

// TestCloseInvite_RejectsDoubleClose memastikan menutup dua kali ditolak.
func TestCloseInvite_RejectsDoubleClose(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	if _, err := svc.CloseInvite(context.Background(), groupID, "u-host"); err != nil {
		t.Fatalf("Close pertama: %v", err)
	}
	if _, err := svc.CloseInvite(context.Background(), groupID, "u-host"); err != apperror.ErrInviteAlreadyClosed {
		t.Fatalf("err = %v, mau INVITE_ALREADY_CLOSED", err)
	}
}

// lower menurunkan kode tanpa mengimpor strings di permukaan tes.
func lower(s string) string {
	out := []rune(s)
	for i, r := range out {
		if r >= 'A' && r <= 'Z' {
			out[i] = r + ('a' - 'A')
		}
	}
	return string(out)
}

// TestJoin_LeftMemberRejoinsWithoutDuplicate mengunci perbaikan bug 500:
// pengguna yang pernah keluar (membership_status='left') bergabung lagi lewat
// kode harus menghidupkan ulang baris yang SAMA, bukan INSERT baris kedua yang
// melanggar UNIQUE(group_id, user_id). Regresi: dulu error 23505 → 500.
func TestJoin_LeftMemberRejoinsWithoutDuplicate(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, code := seedJoinable(t, store, "u-host")

	// u-old pernah anggota, lalu keluar; baris 'left' tetap ada di tabel.
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-old", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipLeft, JoinedAt: time.Now(), Name: "u-old",
	})

	res, err := svc.Join(ctx, JoinInput{UserID: "u-old", Code: code})
	if err != nil {
		t.Fatalf("rejoin anggota yang keluar harus sukses, dapat: %v", err)
	}
	if res.Group.ID != groupID {
		t.Fatalf("grup = %q, mau %q", res.Group.ID, groupID)
	}

	// Harus tepat SATU baris untuk u-old, dan statusnya aktif lagi.
	var rows int
	for _, m := range store.members[groupID] {
		if m.UserID == "u-old" {
			rows++
			if m.MembershipStatus != grouventity.MembershipActive {
				t.Fatalf("status u-old = %q, mau active", m.MembershipStatus)
			}
		}
	}
	if rows != 1 {
		t.Fatalf("baris keanggotaan u-old = %d, mau tepat 1 (tanpa duplikat)", rows)
	}

	count, _ := store.CountActive(ctx, groupID)
	if count != 2 { // host + u-old
		t.Fatalf("anggota aktif = %d, mau 2", count)
	}
}

// TestJoin_AlreadyActiveRejectedNoDuplicate memastikan anggota yang sudah aktif
// join lagi ditolak dengan error yang jelas (bukan 500) dan tidak menggandakan
// baris keanggotaan. Aturan "satu grup aktif" (§1) menanganinya di pre-check.
func TestJoin_AlreadyActiveRejectedNoDuplicate(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, code := seedJoinable(t, store, "u-host")

	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-here", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-here",
	})

	if _, err := svc.Join(ctx, JoinInput{UserID: "u-here", Code: code}); err == nil {
		t.Fatal("join ulang anggota aktif harus ditolak, bukan sukses diam-diam")
	}

	var rows int
	for _, m := range store.members[groupID] {
		if m.UserID == "u-here" {
			rows++
		}
	}
	if rows != 1 {
		t.Fatalf("baris keanggotaan u-here = %d, mau tepat 1", rows)
	}
}

// TestJoin_LeftRejoinRunningGroupTriggersRecalc memastikan reaktivasi anggota
// pada grup yang sudah berjalan memicu rekalkulasi porsi, sama seperti anggota
// baru — supaya pembagian ayat ikut mencakup dia.
func TestJoin_LeftRejoinRunningGroupTriggersRecalc(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()
	groupID, code := seedJoinable(t, store, "u-host")

	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-old", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipLeft, JoinedAt: time.Now(), Name: "u-old",
	})

	res, err := svc.Join(ctx, JoinInput{UserID: "u-old", Code: code})
	if err != nil {
		t.Fatalf("rejoin: %v", err)
	}
	if !res.PortionsRecalculated {
		t.Fatal("rejoin pada grup berjalan harus memicu rekalkulasi porsi")
	}
}
