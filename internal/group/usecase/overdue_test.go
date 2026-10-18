package usecase

import (
	"context"
	"testing"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/entitlement"
)

// Perilaku porsi LEWAT TENGGAT (BR-GROUP-9): porsi yang lewat hari gilirannya
// TETAP memegang pemilik aslinya (muncul di mySlots-nya dengan isOverdue:true)
// DAN terbuka untuk diambil anggota lain sampai ada yang men-take. Begitu
// di-take, kepemilikan pindah dan porsi hilang dari mySlots pemilik lama.

// seedOverdueGroup menyiapkan grup berjalan dengan satu porsi lewat tenggat
// (kemarin, 2026-09-11) milik u-host, ditambah anggota u-other.
func seedOverdueGroup(t *testing.T) (*Service, *memStore, string) {
	t.Helper()

	svc, store := newTestService(entitlement.TierFree)
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-other", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, Name: "u-other",
		ProgressVisible: true,
	})

	// Porsi kemarin, masih 'missed' tapi belum dibuka — settleRelayDeadlines akan
	// menandai selesai & membukanya (tanpa melepas pemilik).
	overdue := slot(groupID, 1, day(2026, 9, 11), 1, 1, 1, 50, grouventity.RelaySlotScheduled, "u-host")
	overdue.ID = "slot-overdue"
	store.slots[groupID] = []repository.RelaySlotRecord{overdue}

	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	return svc, store, groupID
}

// TestOverdue_StaysInOwnerMySlots: porsi lewat tenggat tetap milik pemilik asli
// — muncul di mySlots-nya, isMe:true, isOverdue:true.
func TestOverdue_StaysInOwnerMySlots(t *testing.T) {
	svc, _, groupID := seedOverdueGroup(t)

	detail, err := svc.Detail(context.Background(), groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}

	var own *grouventity.RelaySlot
	for i := range detail.MySlots {
		if detail.MySlots[i].ID == "slot-overdue" {
			own = &detail.MySlots[i]
		}
	}
	if own == nil {
		t.Fatalf("porsi lewat tenggat harus tetap ada di mySlots pemilik, dapat %+v", detail.MySlots)
	}
	if !own.IsMe {
		t.Fatal("porsi lewat tenggat milik pemilik harus isMe:true")
	}
	if !own.IsOverdue {
		t.Fatal("porsi lewat tenggat harus isOverdue:true")
	}
}

// TestOverdue_TakeableByOther: anggota lain bisa mengambil porsi lewat tenggat;
// setelah diambil, kepemilikan pindah dan porsi hilang dari mySlots pemilik lama.
func TestOverdue_TakeableByOther(t *testing.T) {
	svc, store, groupID := seedOverdueGroup(t)
	ctx := context.Background()

	// u-other melihatnya di papan porsi terbuka.
	before, err := svc.Detail(ctx, groupID, "u-other")
	if err != nil {
		t.Fatalf("Detail (u-other): %v", err)
	}
	if before.OpenRelayCount == 0 {
		t.Fatal("porsi lewat tenggat harus terhitung terbuka bagi anggota lain")
	}

	// u-other mengambilnya.
	if _, err := svc.TakeSlot(ctx, groupID, "slot-overdue", "u-other"); err != nil {
		t.Fatalf("TakeSlot: %v", err)
	}

	// Porsi sekarang milik u-other.
	row := store.slots[groupID][0]
	if row.AssigneeID == nil || *row.AssigneeID != "u-other" {
		t.Fatalf("setelah take, assignee = %v, mau u-other", row.AssigneeID)
	}
	if row.OpenForRelay {
		t.Fatal("setelah take, porsi tak lagi terbuka")
	}

	// Hilang dari mySlots pemilik lama.
	after, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail (u-host): %v", err)
	}
	for _, s := range after.MySlots {
		if s.ID == "slot-overdue" {
			t.Fatal("porsi yang sudah di-take orang lain tak boleh ada di mySlots pemilik lama")
		}
	}
}

// TestOverdue_OwnerCannotRetakeOwnSlot: pemilik asli tak bisa "take" porsinya
// sendiri yang masih ia pegang (open_for_relay IS DISTINCT FROM pengambil).
func TestOverdue_OwnerCannotRetakeOwnSlot(t *testing.T) {
	svc, store, groupID := seedOverdueGroup(t)
	ctx := context.Background()

	// Buka tenggat lebih dulu agar porsi jadi open_for_relay.
	if _, err := svc.Detail(ctx, groupID, "u-host"); err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if !store.slots[groupID][0].OpenForRelay {
		t.Fatal("prasyarat: porsi lewat tenggat harus terbuka")
	}

	_, err := svc.TakeSlot(ctx, groupID, "slot-overdue", "u-host")
	if err == nil {
		t.Fatal("pemilik asli tak boleh men-take porsi yang sudah ia pegang")
	}
}

// TestOverdue_StillAssignedAfterSettle: memastikan settleRelayDeadlines membuka
// porsi TANPA melepas assignee (kontrak SettleRelayDeadlines).
func TestOverdue_StillAssignedAfterSettle(t *testing.T) {
	svc, store, groupID := seedOverdueGroup(t)
	ctx := context.Background()

	if _, err := svc.Detail(ctx, groupID, "u-host"); err != nil {
		t.Fatalf("Detail: %v", err)
	}

	row := store.slots[groupID][0]
	if row.Status != grouventity.RelaySlotMissed {
		t.Fatalf("status = %s, mau missed", row.Status)
	}
	if !row.OpenForRelay {
		t.Fatal("porsi lewat tenggat harus terbuka")
	}
	if row.AssigneeID == nil || *row.AssigneeID != "u-host" {
		t.Fatalf("assignee harus tetap u-host, dapat %v", row.AssigneeID)
	}
}

// TestBuildRelaySlot_NormalizesOpenForRelay mengunci aturan tampilan tombol
// "Ambil" (isOpenForRelay) di read model:
//   - porsi 'done' tak pernah open, walau open_for_relay di DB masih true
//     (bisa terjadi setelah porsi missed yang open dituntaskan);
//   - porsi milik pemanggil (isMe) tak pernah open — "membantu diri sendiri"
//     tak masuk akal — walau di DB open_for_relay true (lewat tenggat).
//
// Kolom open_for_relay TIDAK diubah; hanya field isOpenForRelay yang
// dinormalkan. Anggota lain tetap melihat isOpenForRelay:true untuk porsi
// lewat tenggat yang masih dipegang pemilik aslinya.
func TestBuildRelaySlot_NormalizesOpenForRelay(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)
	loc := time.UTC

	// (1) done + open_for_relay=true → isOpenForRelay harus false.
	done := slot("g", 1, day(2026, 9, 11), 1, 1, 1, 100, grouventity.RelaySlotDone, "u-other")
	done.OpenForRelay = true
	if got := svc.buildRelaySlot(done, "u-host", slotHolder{}, loc); got.IsOpenForRelay {
		t.Fatalf("porsi done harus isOpenForRelay=false, dapat %+v", got)
	}

	// (2) porsi lewat tenggat milik PEMANGGIL → isOpenForRelay harus false untuk
	// pemiliknya sendiri, walau open_for_relay true.
	mine := slot("g", 2, day(2026, 9, 11), 1, 101, 1, 200, grouventity.RelaySlotMissed, "u-host")
	mine.OpenForRelay = true
	if got := svc.buildRelaySlot(mine, "u-host", slotHolder{}, loc); got.IsOpenForRelay {
		t.Fatalf("porsi milik pemanggil harus isOpenForRelay=false, dapat %+v", got)
	}
	if got := svc.buildRelaySlot(mine, "u-host", slotHolder{}, loc); !got.IsMe {
		t.Fatalf("porsi milik pemanggil harus isMe=true, dapat %+v", got)
	}

	// (3) porsi lewat tenggat milik ORANG LAIN → tetap isOpenForRelay=true bagi
	// pemanggil, supaya tombol "Ambil" muncul untuk mereka.
	other := slot("g", 3, day(2026, 9, 11), 1, 201, 1, 300, grouventity.RelaySlotMissed, "u-other")
	other.OpenForRelay = true
	if got := svc.buildRelaySlot(other, "u-host", slotHolder{}, loc); !got.IsOpenForRelay {
		t.Fatalf("porsi milik orang lain harus tetap isOpenForRelay=true, dapat %+v", got)
	}
	if got := svc.buildRelaySlot(other, "u-host", slotHolder{}, loc); got.IsMe {
		t.Fatalf("porsi milik orang lain tidak boleh isMe=true, dapat %+v", got)
	}
}
