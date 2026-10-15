package usecase

import (
	"context"
	"testing"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/entitlement"
)

// Rule under test: di papan giliran (Detail.relaySlots & relay-slots), nama
// pemegang porsi SELALU tampil — tidak ada consent yang menyembunyikannya.
// Gerbang consent tetap berlaku di angka progres: roster, Analytics, dan riwayat
// membuka progres untuk host, dan menahannya bagi anggota biasa yang belum
// memberi consent (BR-GROUP-1).

// seedHostVisibilityGroup menyiapkan grup berisi host + satu anggota tanpa
// consent ("u-shy") yang memegang satu porsi tuntas, plus anggota ketiga tanpa
// consent ("u-shy2") yang memegang porsi lain — supaya dari sudut pandang
// u-shy ada porsi ORANG LAIN tanpa consent.
func seedHostVisibilityGroup(t *testing.T) (*Service, *memStore, string) {
	t.Helper()

	svc, store := newTestService(entitlement.TierFree)
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-shy", Role: grouventity.MemberRoleMember, ProgressVisible: false,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: shyDisplayName,
	})
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-shy2", Role: grouventity.MemberRoleMember, ProgressVisible: false,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: shy2DisplayName,
	})
	hostSlot := slotDone(groupID, day(2026, 9, 12), "u-host")
	hostSlot.ID = "slot-host"
	shySlot := slotDone(groupID, day(2026, 9, 13), "u-shy")
	shySlot.ID = "slot-shy"
	shy2Slot := slotDone(groupID, day(2026, 9, 14), "u-shy2")
	shy2Slot.ID = "slot-shy2"
	store.slots[groupID] = []repository.RelaySlotRecord{hostSlot, shySlot, shy2Slot}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	return svc, store, groupID
}

// shyDisplayName & shy2DisplayName adalah nama tampil anggota tanpa consent
// pada seed di atas; wire membawa nama ini (bukan userID) sebagai member.name.
const (
	shyDisplayName  = "Ustadz Shy"
	shy2DisplayName = "Ustadz Shy Dua"
)

// TestBoardAlwaysShowsHolderNames: papan giliran menampilkan nama pemegang porsi
// untuk SIAPA PUN — host maupun anggota biasa — tanpa gerbang consent. Porsi
// milik pemanggil sendiri tetap ditandai isMe.
func TestBoardAlwaysShowsHolderNames(t *testing.T) {
	svc, _, groupID := seedHostVisibilityGroup(t)
	ctx := context.Background()

	memberView, err := svc.Detail(ctx, groupID, "u-shy") // anggota biasa
	if err != nil {
		t.Fatalf("Detail (member): %v", err)
	}
	hostView, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail (host): %v", err)
	}

	// Anggota biasa (u-shy) melihat porsi ORANG LAIN tanpa consent (u-shy2)
	// dengan nama — papan giliran tidak menyembunyikan identitas.
	if visibleSlotFor(memberView.RelaySlots, shy2DisplayName) == nil {
		t.Fatalf("anggota biasa: porsi u-shy2 harus terlihat dengan nama di papan, dapat %+v", memberView.RelaySlots)
	}
	ownSlot := slotForMe(memberView.RelaySlots)
	if ownSlot == nil {
		t.Fatalf("anggota biasa: porsi miliknya harus ditandai isMe, dapat %+v", memberView.RelaySlots)
	}

	// Host melihat semua pemegang dengan nama.
	if visibleSlotFor(hostView.RelaySlots, shyDisplayName) == nil {
		t.Fatalf("host: porsi u-shy harus terlihat dengan nama, dapat %+v", hostView.RelaySlots)
	}

	// Progres per-anggota di roster MASIH bergerbang consent: host melihat angka
	// SELURUH anggota (walau tanpa consent); anggota biasa tetap terikat consent
	// untuk ORANG LAIN. Masing-masing memegang 1 porsi tuntas → 100%.
	assertMemberProgress(t, hostView.Group.Members, "u-host", 100)
	assertMemberProgress(t, hostView.Group.Members, "u-shy", 100)
	assertMemberProgress(t, hostView.Group.Members, "u-shy2", 100)
	// Sudut pandang anggota biasa (u-shy): dirinya SENDIRI tetap melihat
	// progresnya walau tanpa consent (consent membatasi pandangan orang lain,
	// bukan diri sendiri); u-shy2 (orang lain, tanpa consent) tetap null.
	assertMemberProgress(t, memberView.Group.Members, "u-shy", 100)
	assertMemberProgressNil(t, memberView.Group.Members, "u-shy2")
}

// TestHostSeesAll_RelaySlotsBoard: papan penuh menampilkan nama pemegang.
func TestHostSeesAll_RelaySlotsBoard(t *testing.T) {
	svc, _, groupID := seedHostVisibilityGroup(t)

	hostSlots, _, _, err := svc.RelaySlots(context.Background(), groupID, "u-host", pagParams(20, 1), RelaySlotsOptions{Status: ""})
	if err != nil {
		t.Fatalf("RelaySlots: %v", err)
	}

	if visibleSlotFor(hostSlots, shyDisplayName) == nil {
		t.Fatalf("host harus melihat pemegang di papan, dapat %+v", hostSlots)
	}
}

// TestHostSeesAll_Analytics: analytics host membawa angka anggota tanpa
// consent (rincian bacaan ada di endpoint relay per user); hasConsent tetap
// nilai asli.
func TestHostSeesAll_Analytics(t *testing.T) {
	svc, _, groupID := seedHostVisibilityGroup(t)

	analytic, err := svc.Analytics(context.Background(), groupID, "u-host", AnalyticsParams{})
	if err != nil {
		t.Fatalf("Analytics: %v", err)
	}

	var shy *grouventity.MemberDetail
	for i := range analytic.MemberDetails {
		if analytic.MemberDetails[i].Member.ID == "u-shy" {
			shy = &analytic.MemberDetails[i]
		}
	}
	if shy == nil {
		t.Fatal("u-shy harus ada di memberDetails")
	}
	if shy.PortionsDone == 0 || shy.VersesRead == 0 || shy.PortionsTaken == 0 {
		t.Fatalf("host harus melihat angka u-shy, dapat %+v", shy)
	}
	if shy.Member.HasConsent {
		t.Fatal("hasConsent harus tetap nilai asli (false) meski angka terlihat")
	}

	// Rincian bacaan kini lewat endpoint relay per user — host melihat penuh.
	relay, err := svc.MemberRelayAnalytics(context.Background(), groupID, "u-host", "u-shy")
	if err != nil {
		t.Fatalf("MemberRelayAnalytics: %v", err)
	}
	if len(relay.Readings) == 0 || relay.PortionsDone == 0 || relay.VersesRead == 0 {
		t.Fatalf("host harus melihat rincian porsi u-shy, dapat %+v", relay)
	}
}

// TestHostSeesAll_HistoryDetail: riwayat grup membuka nama/progres untuk host.
func TestHostSeesAll_HistoryDetail(t *testing.T) {
	svc, store, groupID := seedHostVisibilityGroup(t)

	// Arsipkan agar masuk riwayat.
	g := store.groups[groupID]
	g.Status = grouventity.GroupStatusArchived
	store.groups[groupID] = g

	// Riwayat: daftarkan grup ke host.
	store.history["u-host"] = append(store.history["u-host"], groupID)

	detail, err := svc.HistoryDetail(context.Background(), groupID, "u-host")
	if err != nil {
		t.Fatalf("HistoryDetail: %v", err)
	}

	var shy *grouventity.GroupMember
	for i := range detail.Group.Members {
		if detail.Group.Members[i].ID == "u-shy" {
			shy = &detail.Group.Members[i]
		}
	}
	if shy == nil || shy.HasConsent {
		t.Fatalf("host harus melihat anggota tanpa consent (hasConsent tetap false), dapat %+v", shy)
	}
}

// TestNonHost_SlotsVisibleOnBoard memastikan anggota biasa melihat nama pemegang
// di papan giliran tanpa gerbang consent — sedangkan angka progresnya tetap
// ditahan (assertMemberProgressNil di test papan di atas).
func TestNonHost_SlotsVisibleOnBoard(t *testing.T) {
	svc, store, groupID := seedHostVisibilityGroup(t)
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-other", Role: grouventity.MemberRoleMember, ProgressVisible: true,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-other",
	})

	detail, err := svc.Detail(context.Background(), groupID, "u-other")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}

	if visibleSlotFor(detail.RelaySlots, shyDisplayName) == nil {
		t.Fatalf("non-host: nama pemegang di papan giliran harus terlihat, dapat %+v", detail.RelaySlots)
	}

	// Angka progres anggota tanpa consent tetap ditahan bagi non-host.
	assertMemberProgressNil(t, detail.Group.Members, "u-shy")
}

// visibleSlotFor mengembalikan porsi pertama yang menampilkan pemegang dengan
// nama tertentu (porsi terlihat), atau nil.
func visibleSlotFor(slots []grouventity.RelaySlot, memberName string) *grouventity.RelaySlot {
	for i := range slots {
		if slots[i].Member != nil && slots[i].Member.Name == memberName {
			return &slots[i]
		}
	}
	return nil
}

// assertMemberProgress memastikan anggota userID ada di roster dengan
// progressPercent sama dengan want.
func assertMemberProgress(t *testing.T, members []grouventity.GroupMember, userID string, want int) {
	t.Helper()
	for i := range members {
		if members[i].ID != userID {
			continue
		}
		if members[i].ProgressPercent == nil {
			t.Fatalf("progressPercent %s harus terisi, dapat null", userID)
		}
		if *members[i].ProgressPercent != want {
			t.Fatalf("progressPercent %s = %d, mau %d", userID, *members[i].ProgressPercent, want)
		}
		return
	}
	t.Fatalf("anggota %s tak ditemukan di roster", userID)
}

// assertMemberProgressNil memastikan anggota userID ada di roster dengan
// progressPercent null (tersembunyi / tanpa consent bagi non-host).
func assertMemberProgressNil(t *testing.T, members []grouventity.GroupMember, userID string) {
	t.Helper()
	for i := range members {
		if members[i].ID != userID {
			continue
		}
		if members[i].ProgressPercent != nil {
			t.Fatalf("progressPercent %s harus null, dapat %d", userID, *members[i].ProgressPercent)
		}
		return
	}
	t.Fatalf("anggota %s tak ditemukan di roster", userID)
}

// slotForMe mengembalikan porsi pertama bertanda isMe (milik pemanggil), atau nil.
func slotForMe(slots []grouventity.RelaySlot) *grouventity.RelaySlot {
	for i := range slots {
		if slots[i].IsMe {
			return &slots[i]
		}
	}
	return nil
}
