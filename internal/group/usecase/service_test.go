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

// tierFor membuat provider tier tetap untuk tes.
type tierFor struct{ tier entitlement.Tier }

func (t tierFor) Tier(context.Context, string) (entitlement.Tier, error) { return t.tier, nil }

// newTestService merakit Service dengan memStore in-memory & clock tetap.
func newTestService(tier entitlement.Tier) (*Service, *memStore) {
	store := newMemStore()
	svc := New(
		memGroupRepo{store},
		store,
		memRelayRepo{store},
		memSessionRepo{store},
		memInviteRepo{store},
		store,
		store,
		store,
	).WithTierProvider(tierFor{tier: tier})

	// Clock tetap: 2026-09-12 08:00 UTC.
	svc.clock = func() time.Time { return time.Date(2026, 9, 12, 8, 0, 0, 0, time.UTC) }

	return svc, store
}

func day(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func TestCreateGroup_HappyPath(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)

	group, err := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host",
		Name:       "Khatam Keluarga",
		Mode:       "estafet",
		TargetDate: day(2026, 10, 6),
		Timezone:   "Asia/Jakarta",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	if group.IsStarted {
		t.Error("grup baru harus di ruang tunggu (isStarted=false)")
	}
	if !group.IsHost {
		t.Error("pembuat harus host")
	}
	if group.MemberCount != 1 {
		t.Errorf("memberCount = %d, mau 1", group.MemberCount)
	}
	if group.Mode != grouventity.GroupModeEstafet {
		t.Errorf("mode = %q, mau estafet", group.Mode)
	}
}

func TestCreateGroup_RejectsEmptyName(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)

	_, err := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host",
		Name:       "   ",
		Mode:       "estafet",
		TargetDate: day(2026, 10, 6),
	})
	if err != apperror.ErrGroupNameRequired {
		t.Fatalf("err = %v, mau GROUP_NAME_REQUIRED", err)
	}
}

func TestCreateGroup_RejectsPastTargetDate(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)

	_, err := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host",
		Name:       "Grup",
		Mode:       "estafet",
		TargetDate: day(2026, 9, 1), // sebelum hari ini (12 Sep)
	})
	if err != apperror.ErrGroupTargetDateInvalid {
		t.Fatalf("err = %v, mau GROUP_TARGET_DATE_INVALID", err)
	}
}

func TestCreateGroup_RejectsUnsupportedMode(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)

	_, err := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host",
		Name:       "Grup",
		Mode:       "bersama",
		TargetDate: day(2026, 10, 6),
	})
	if err != apperror.ErrGroupModeUnsupported {
		t.Fatalf("err = %v, mau GROUP_MODE_UNSUPPORTED", err)
	}
}

func TestCreateGroup_FreeHostLimitOne(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)

	// Host Free sudah mengelola 1 grup (dengan keanggotaan aktifnya sendiri).
	seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	_, err := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host",
		Name:       "Grup Kedua",
		Mode:       "estafet",
		TargetDate: day(2026, 10, 6),
	})
	if err != apperror.ErrGroupHostLimitExceeded {
		t.Fatalf("err = %v, mau GROUP_HOST_LIMIT_EXCEEDED", err)
	}
}

// seedGroupWithHost menanam satu grup + anggota host langsung di store (untuk
// menguji kuota tanpa melewati CreateGroup).
func seedGroupWithHost(t *testing.T, store *memStore, hostID string, target time.Time) string {
	t.Helper()
	groupID := "grp-seed"
	store.groups[groupID] = repository.GroupRecord{
		ID:           groupID,
		HostUserID:   hostID,
		Name:         "Seed",
		Mode:         grouventity.GroupModeEstafet,
		HostTimezone: "UTC",
		StartDate:    day(2026, 9, 12),
		TargetDate:   target,
		Status:       grouventity.GroupStatusActive,
		LastActivity: time.Now(),
	}
	store.users[hostID] = hostID
	store.members[groupID] = []repository.MemberRow{{
		UserID:           hostID,
		Role:             grouventity.MemberRoleHost,
		MembershipStatus: grouventity.MembershipActive,
		JoinedAt:         time.Now(),
		Name:             hostID,
		Image:            store.imageOf(hostID),
	}}
	return groupID
}

func TestStart_DistributesAllVerses(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)

	group, err := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host",
		Name:       "Khatam",
		Mode:       "estafet",
		TargetDate: day(2026, 10, 6),
		Timezone:   "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	// Tambah 4 anggota lagi langsung (5 total) agar pembagian terasa.
	for _, id := range []string{"u-2", "u-3", "u-4", "u-5"} {
		store.members[group.ID] = append(store.members[group.ID], repository.MemberRow{
			UserID:           id,
			Role:             grouventity.MemberRoleMember,
			MembershipStatus: grouventity.MembershipActive,
			JoinedAt:         time.Now(),
			Name:             id,
		})
	}

	started, err := svc.Start(context.Background(), group.ID, "u-host", StartOptions{})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !started.IsStarted {
		t.Error("grup harus isStarted=true setelah start")
	}

	slots, _ := store.ListByGroup(context.Background(), group.ID)
	totalVerses := 0
	for _, rec := range slots {
		count := verseCount(rec)
		if count == nil {
			t.Fatalf("porsi %s tanpa verseCount", rec.ID)
		}
		totalVerses += *count
	}
	if totalVerses != TotalVerses {
		t.Fatalf("total ayat = %d, mau %d (BR-GROUP-10)", totalVerses, TotalVerses)
	}
}

func TestStart_RejectsNonHost(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	group, _ := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	store.members[group.ID] = append(store.members[group.ID], repository.MemberRow{
		UserID: "u-2", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-2",
	})

	_, err := svc.Start(context.Background(), group.ID, "u-2", StartOptions{})
	if err != apperror.ErrGroupHostOnly {
		t.Fatalf("err = %v, mau GROUP_HOST_ONLY", err)
	}
}

func TestStart_RejectsAlreadyStarted(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)
	group, _ := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	if _, err := svc.Start(context.Background(), group.ID, "u-host", StartOptions{}); err != nil {
		t.Fatalf("Start pertama: %v", err)
	}

	_, err := svc.Start(context.Background(), group.ID, "u-host", StartOptions{})
	if err != apperror.ErrGroupAlreadyStarted {
		t.Fatalf("err = %v, mau GROUP_ALREADY_STARTED", err)
	}
}

func TestJoin_FreeCapacity(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	group, _ := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	invite, _, _ := store.findLatestInvite(context.Background(), group.ID)

	// Isi sampai 5 (host + 4), lalu join ke-6 harus penuh.
	for i := 0; i < 4; i++ {
		id := "u-" + itoa(i)
		store.members[group.ID] = append(store.members[group.ID], repository.MemberRow{
			UserID: id, Role: grouventity.MemberRoleMember,
			MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: id,
		})
	}

	_, err := svc.Join(context.Background(), JoinInput{UserID: "u-extra", Code: invite.Code})
	if err != apperror.ErrGroupFull {
		t.Fatalf("err = %v, mau GROUP_FULL", err)
	}
}

func TestJoin_UnknownCode(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)

	_, err := svc.Join(context.Background(), JoinInput{UserID: "u-x", Code: "ZZZZ99"})
	if err != apperror.ErrInviteCodeNotFound {
		t.Fatalf("err = %v, mau INVITE_CODE_NOT_FOUND", err)
	}
}

// TestGenerateInviteCode_Format mengunci bentuk kode undangan: 6 karakter,
// tanpa prefix, dan hanya memakai alfabet base32 yang bebas huruf/angka rancu.
func TestGenerateInviteCode_Format(t *testing.T) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	allowed := map[rune]bool{}
	for _, r := range alphabet {
		allowed[r] = true
	}

	for i := 0; i < 200; i++ {
		code, token, err := generateInviteCode()
		if err != nil {
			t.Fatalf("generateInviteCode: %v", err)
		}
		if len(code) != 6 {
			t.Fatalf("panjang kode = %d (%q), mau 6", len(code), code)
		}
		for _, r := range code {
			if !allowed[r] {
				t.Fatalf("kode %q memuat karakter di luar alfabet: %q", code, r)
			}
		}
		if token == "" {
			t.Fatal("token tidak boleh kosong")
		}
	}
}

// TestPrivacy_HiddenMemberGatedFromOthers memastikan anggota yang secara sadar
// MENYEMBUNYIKAN progresnya (progress_visible=false) tampil hasConsent=false &
// progressPercent null bagi anggota biasa lain. Pemanggil bukan host.
func TestPrivacy_HiddenMemberGatedFromOthers(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	group, _ := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	store.members[group.ID] = append(store.members[group.ID], repository.MemberRow{
		UserID: "u-viewer", Role: grouventity.MemberRoleMember, ProgressVisible: true,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-viewer",
	})
	// u-shy menyembunyikan progresnya (bukan bawaan lagi).
	store.members[group.ID] = append(store.members[group.ID], repository.MemberRow{
		UserID: "u-shy", Role: grouventity.MemberRoleMember, ProgressVisible: false,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-shy",
	})

	detail, err := svc.Detail(context.Background(), group.ID, "u-viewer")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	for _, m := range detail.Group.Members {
		if m.ID == "u-shy" {
			if m.HasConsent {
				t.Error("anggota yang menyembunyikan progres harus hasConsent=false")
			}
			if m.ProgressPercent != nil {
				t.Errorf("progressPercent harus null saat disembunyikan, dapat %v", *m.ProgressPercent)
			}
		}
	}
}

// TestPrivacy_SelfSeesOwnProgressWhenHidden mengunci aturan lewat endpoint Detail
// yang sesungguhnya: anggota yang menyembunyikan progresnya sendiri TETAP melihat
// progressPercent-nya sendiri. Consent membatasi apa yang orang LAIN lihat, bukan
// apa yang kita lihat tentang diri kita. Regresi: dulu angkanya null untuk diri
// sendiri juga.
func TestPrivacy_SelfSeesOwnProgressWhenHidden(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	group, _ := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	// u-self menyembunyikan progresnya, dan memegang porsi yang sudah tuntas.
	store.members[group.ID] = append(store.members[group.ID], repository.MemberRow{
		UserID: "u-self", Role: grouventity.MemberRoleMember, ProgressVisible: false,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-self",
	})
	store.slots[group.ID] = append(store.slots[group.ID],
		slotDone(group.ID, day(2026, 9, 12), "u-self"))

	// Grup harus sudah mulai agar roster progres dihitung (rosterProgress
	// mengembalikan nil saat belum start / ruang tunggu).
	g := store.groups[group.ID]
	g.IsStarted = true
	store.groups[group.ID] = g

	detail, err := svc.Detail(context.Background(), group.ID, "u-self")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}

	var found bool
	for _, m := range detail.Group.Members {
		if m.ID != "u-self" {
			continue
		}
		found = true
		if m.HasConsent {
			t.Error("hasConsent diri sendiri harus tetap false (tak dipaksa true)")
		}
		if m.ProgressPercent == nil {
			t.Fatal("pemanggil harus melihat progressPercent-nya sendiri walau menyembunyikannya")
		}
		if *m.ProgressPercent != 100 {
			t.Errorf("progressPercent diri sendiri = %d, mau 100", *m.ProgressPercent)
		}
	}
	if !found {
		t.Fatalf("anggota u-self tak ada di roster, dapat %+v", detail.Group.Members)
	}
}

// TestPrivacy_NewMemberVisibleByDefault memastikan anggota yang BARU bergabung
// (via CreateGroup untuk host, dan via Join untuk anggota) tampil TERLIHAT
// secara bawaan — tidak ada yang disembunyikan sampai ia memilih menyembunyikan.
func TestPrivacy_NewMemberVisibleByDefault(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	// Host sebagai anggota pertama: bawaan terlihat.
	if !memberVisible(store, group.ID, "u-host") {
		t.Fatalf("host harus terlihat secara bawaan")
	}

	// Anggota kedua via Join: bawaan terlihat.
	invite, err := svc.InviteInfo(ctx, group.ID, "u-host")
	if err != nil {
		t.Fatalf("InviteInfo: %v", err)
	}
	if _, err := svc.Join(ctx, JoinInput{UserID: "u-anggota", Code: invite.Code}); err != nil {
		t.Fatalf("Join: %v", err)
	}

	if !memberVisible(store, group.ID, "u-anggota") {
		t.Fatalf("anggota baru harus TERLIHAT secara bawaan")
	}
}

// memberVisible melaporkan consent tersimpan seorang anggota (via ListActive,
// yang membawa progress_visible).
func memberVisible(store *memStore, groupID, userID string) bool {
	for _, row := range store.members[groupID] {
		if row.UserID == userID && row.MembershipStatus == grouventity.MembershipActive {
			return row.ProgressVisible
		}
	}
	return false
}

func TestTakeSlot_Atomic(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	group, _ := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	store.members[group.ID] = append(store.members[group.ID], repository.MemberRow{
		UserID: "u-2", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-2",
	})

	// Porsi terbuka buatan.
	slotID := "slot-open"
	store.slots[group.ID] = []repository.RelaySlotRecord{{
		ID: slotID, GroupID: group.ID, DayNumber: 1, ScheduledDate: day(2026, 9, 12),
		StartSurah: 1, StartAyah: 1, EndSurah: 1, EndAyah: 7,
		Status: grouventity.RelaySlotScheduled, OpenForRelay: true,
	}}

	if _, err := svc.TakeSlot(context.Background(), group.ID, slotID, "u-host"); err != nil {
		t.Fatalf("Take pertama: %v", err)
	}

	_, err := svc.TakeSlot(context.Background(), group.ID, slotID, "u-2")
	if err != apperror.ErrRelaySlotAlreadyTaken {
		t.Fatalf("err = %v, mau RELAY_SLOT_ALREADY_TAKEN", err)
	}
}

func TestTakeSlot_NotOpen(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	group, _ := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	slotID := "slot-closed"
	assignee := "u-other"
	store.slots[group.ID] = []repository.RelaySlotRecord{{
		ID: slotID, GroupID: group.ID, DayNumber: 1, ScheduledDate: day(2026, 9, 12),
		StartSurah: 1, StartAyah: 1, EndSurah: 1, EndAyah: 7, AssigneeID: &assignee,
		Status: grouventity.RelaySlotRunning, OpenForRelay: false,
	}}

	_, err := svc.TakeSlot(context.Background(), group.ID, slotID, "u-host")
	if err != apperror.ErrRelaySlotAlreadyTaken {
		t.Fatalf("err = %v, mau RELAY_SLOT_ALREADY_TAKEN", err)
	}
}

func TestInvite_CloseAndReopen(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)
	group, _ := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})

	closed, err := svc.CloseInvite(context.Background(), group.ID, "u-host")
	if err != nil {
		t.Fatalf("CloseInvite: %v", err)
	}
	if !closed.IsClosed || closed.ClosedAt == nil {
		t.Error("undangan harus tertutup dengan closedAt terisi")
	}

	reopened, err := svc.ReopenInvite(context.Background(), group.ID, "u-host")
	if err != nil {
		t.Fatalf("ReopenInvite: %v", err)
	}
	if reopened.IsClosed {
		t.Error("undangan harus terbuka lagi")
	}
}

func TestLeave_ReassignsHostToOldest(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	group, _ := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	// Anggota tertua setelah host.
	store.members[group.ID] = append(store.members[group.ID], repository.MemberRow{
		UserID: "u-oldest", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive,
		JoinedAt:         time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), Name: "u-oldest",
	})
	store.members[group.ID] = append(store.members[group.ID], repository.MemberRow{
		UserID: "u-newer", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive,
		JoinedAt:         time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC), Name: "u-newer",
	})

	if err := svc.Leave(context.Background(), group.ID, "u-host"); err != nil {
		t.Fatalf("Leave: %v", err)
	}

	if store.groups[group.ID].HostUserID != "u-oldest" {
		t.Errorf("host baru = %q, mau u-oldest", store.groups[group.ID].HostUserID)
	}
}

func TestUpdateSettings_RejectsEmptyName(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)
	group, _ := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	empty := "  "

	_, err := svc.UpdateSettings(context.Background(), group.ID, "u-host", &empty, nil)
	if err != apperror.ErrGroupNameRequired {
		t.Fatalf("err = %v, mau GROUP_NAME_REQUIRED", err)
	}
}

func TestMe_NoGroupReturnsNil(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)

	view, err := svc.Me(context.Background(), "u-alone")
	if err != nil {
		t.Fatalf("Me: %v", err)
	}
	if view.Group != nil {
		t.Errorf("tanpa grup, Group harus nil, dapat %+v", view.Group)
	}
}

func TestMe_ReturnsActiveGroup(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)
	group, _ := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host", Name: "Khatam Keluarga", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})

	view, err := svc.Me(context.Background(), "u-host")
	if err != nil {
		t.Fatalf("Me: %v", err)
	}
	if view.Group == nil || view.Group.ID != group.ID {
		t.Fatalf("Me harus mengembalikan grup aktif, dapat %+v", view.Group)
	}
}

// TestMe_ReturnsFullRoster memastikan GET /groups/me mengirim roster PENUH di
// group.members (bukan cuplikan). Free dibatasi 5 anggota, jadi pakai Pro.
func TestMe_ReturnsFullRoster(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	for i := 0; i < 9; i++ { // total 10 anggota, jauh di atas cuplikan 5
		store.members[group.ID] = append(store.members[group.ID], repository.MemberRow{
			UserID: "u-" + itoa(i), Role: grouventity.MemberRoleMember,
			MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-" + itoa(i),
		})
	}

	view, err := svc.Me(ctx, "u-host")
	if err != nil {
		t.Fatalf("Me: %v", err)
	}
	if view.Group == nil {
		t.Fatal("grup nil")
	}
	if len(view.Group.Members) != 10 {
		t.Fatalf("roster /me = %d, mau 10 (penuh)", len(view.Group.Members))
	}
}

func TestRestore_RejectsNotArchived(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)
	group, _ := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})

	_, err := svc.Restore(context.Background(), group.ID, "u-host")
	if err != apperror.ErrGroupNotArchived {
		t.Fatalf("err = %v, mau GROUP_NOT_ARCHIVED", err)
	}
}
