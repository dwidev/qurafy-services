package usecase

import (
	"context"
	"testing"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/entitlement"
)

// Rule under test: khusus host melihat SEMUA progres anggota — tidak ada yang
// disembunyikan. Anggota biasa tetap terikat consent (BR-GROUP-1). Ini berlaku
// di seluruh endpoint yang menyimpan progres: Detail, relay-slots, Analytics,
// dan riwayat grup.

// seedHostVisibilityGroup menyiapkan grup berisi host + satu anggota tanpa
// consent ("u-shy") yang memegang satu porsi tuntas.
func seedHostVisibilityGroup(t *testing.T) (*Service, *memStore, string) {
	t.Helper()

	svc, store := newTestService(entitlement.TierFree)
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-shy", Role: grouventity.MemberRoleMember, ProgressVisible: false,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: shyDisplayName,
	})
	hostSlot := slotDone(groupID, day(2026, 9, 12), "u-host")
	hostSlot.ID = "slot-host"
	shySlot := slotDone(groupID, day(2026, 9, 13), "u-shy")
	shySlot.ID = "slot-shy"
	store.slots[groupID] = []repository.RelaySlotRecord{hostSlot, shySlot}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	return svc, store, groupID
}

// shyDisplayName adalah nama tampil anggota tanpa consent pada seed di atas;
// wire membawa nama ini (bukan userID) sebagai holderName.
const shyDisplayName = "Ustadz Shy"

// TestHostSeesAll_DetailMembers: host melihat anggota tanpa consent dengan
// isHidden:false dan nama pemegangnya.
func TestHostSeesAll_DetailMembers(t *testing.T) {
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

	// Anggota biasa: porsi u-shy tersembunyi.
	if visibleSlotFor(memberView.RelaySlots, shyDisplayName) != nil {
		t.Fatalf("anggota biasa: porsi u-shy harus tersembunyi")
	}
	if !hasHiddenSlot(memberView.RelaySlots) {
		t.Fatalf("anggota biasa: harus ada porsi isHidden, dapat %+v", memberView.RelaySlots)
	}

	// Host: porsi u-shy terlihat dengan nama.
	visible := visibleSlotFor(hostView.RelaySlots, shyDisplayName)
	if visible == nil {
		t.Fatalf("host: porsi u-shy harus terlihat dengan nama, dapat %+v", hostView.RelaySlots)
	}
}

// TestHostSeesAll_RelaySlotsBoard: papan penuh juga membuka nama pemegang untuk host.
func TestHostSeesAll_RelaySlotsBoard(t *testing.T) {
	svc, _, groupID := seedHostVisibilityGroup(t)

	hostSlots, _, err := svc.RelaySlots(context.Background(), groupID, "u-host", pagParams(20, 1), "", nil)
	if err != nil {
		t.Fatalf("RelaySlots: %v", err)
	}

	if visibleSlotFor(hostSlots, shyDisplayName) == nil {
		t.Fatalf("host harus melihat pemegang di papan, dapat %+v", hostSlots)
	}
	if hasHiddenSlot(hostSlots) {
		t.Fatalf("host tidak boleh punya porsi hidden di papan")
	}
}

// TestHostSeesAll_Analytics: analytics host membawa readings & angka anggota
// tanpa consent; hasConsent tetap nilai asli.
func TestHostSeesAll_Analytics(t *testing.T) {
	svc, _, groupID := seedHostVisibilityGroup(t)

	analytic, err := svc.Analytics(context.Background(), groupID, "u-host")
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
	if len(shy.Readings) == 0 || shy.PortionsDone == 0 || shy.VersesRead == 0 {
		t.Fatalf("host harus melihat rincian u-shy, dapat %+v", shy)
	}
	if shy.Member.HasConsent {
		t.Fatal("hasConsent harus tetap nilai asli (false) meski angka terlihat")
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

// TestNonHost_StillGated memastikan anggota biasa tetap tidak melihat nama
// pemegang tanpa consent — BR-GROUP-1 tidak longgar untuk non-host.
func TestNonHost_StillGated(t *testing.T) {
	svc, store, groupID := seedHostVisibilityGroup(t)
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-other", Role: grouventity.MemberRoleMember, ProgressVisible: true,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-other",
	})

	detail, err := svc.Detail(context.Background(), groupID, "u-other")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}

	if visibleSlotFor(detail.RelaySlots, shyDisplayName) != nil {
		t.Fatalf("non-host: nama pemegang tanpa consent tidak boleh terlihat")
	}
	if !hasHiddenSlot(detail.RelaySlots) {
		t.Fatalf("non-host: porsi tanpa consent harus tetap tersembunyi, dapat %+v", detail.RelaySlots)
	}
}

// visibleSlotFor mengembalikan porsi pertama yang menampilkan pemegang dengan
// nama tertentu (porsi terlihat), atau nil.
func visibleSlotFor(slots []grouventity.RelaySlot, holderName string) *grouventity.RelaySlot {
	for i := range slots {
		if slots[i].HolderName != nil && *slots[i].HolderName == holderName {
			return &slots[i]
		}
	}
	return nil
}

// hasHiddenSlot melaporkan ada tidaknya porsi bertanda isHidden.
func hasHiddenSlot(slots []grouventity.RelaySlot) bool {
	for i := range slots {
		if slots[i].IsHidden {
			return true
		}
	}
	return false
}
