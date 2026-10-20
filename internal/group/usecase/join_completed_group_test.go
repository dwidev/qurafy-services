package usecase

import (
	"context"
	"testing"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
)

// Grup 'completed' sudah menuntaskan bacaannya: anggota baru tak punya porsi
// untuk dikerjakan, jadi join harus ditolak walau undangan masih terbuka.
// Efek praktisnya kecil (undangan kedaluwarsa 7 hari), tapi tanpa penjagaan ini
// sebuah undangan yang belum kedaluwarsa masih bisa menyusupkan anggota ke grup
// yang sudah selesai.
func TestJoin_RejectsCompletedGroup(t *testing.T) {
	for _, status := range []grouventity.GroupStatus{
		grouventity.GroupStatusCompleted,
		grouventity.GroupStatusArchived,
	} {
		t.Run(string(status), func(t *testing.T) {
			svc, store := newTestService(entitlement.TierFree)
			ctx := context.Background()

			groupID, code := seedJoinable(t, store, "u-host")
			g := store.groups[groupID]
			g.Status = status
			store.groups[groupID] = g

			if _, err := svc.Join(ctx, JoinInput{UserID: "u-new", Code: code}); err != apperror.ErrInviteClosed {
				t.Fatalf("join ke grup %q = %v, mau INVITE_CLOSED", status, err)
			}

			// Tidak ada anggota baru yang tersisipkan.
			count, _ := store.CountActive(ctx, groupID)
			if count != 1 {
				t.Fatalf("anggota grup %q = %d, mau tetap 1 (host saja)", status, count)
			}
		})
	}
}

// Grup 'active' tetap menerima join — penjagaan baru tidak boleh terlalu ketat.
func TestJoin_AcceptsActiveGroup(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	_, code := seedJoinable(t, store, "u-host")

	if _, err := svc.Join(ctx, JoinInput{UserID: "u-new", Code: code}); err != nil {
		t.Fatalf("join ke grup active: %v", err)
	}
}

// Undangan pending pada grup 'completed' juga ditolak saat diterima — jalur
// ACC kedua di samping Join.
func TestAcceptInvitation_RejectsCompletedGroup(t *testing.T) {
	svc, store, groupID := createWithInvites(t, "u-a")
	ctx := context.Background()

	g := store.groups[groupID]
	g.Status = grouventity.GroupStatusCompleted
	store.groups[groupID] = g

	if _, err := svc.AcceptInvitation(ctx, groupID, "u-a"); err != apperror.ErrInviteClosed {
		t.Fatalf("accept pada grup completed = %v, mau INVITE_CLOSED", err)
	}

	// Undangan tetap pending, anggota tetap host saja.
	count, _ := store.CountActive(ctx, groupID)
	if count != 1 {
		t.Fatalf("anggota = %d, mau tetap 1 (host saja)", count)
	}
}

// acceptsNewMembers adalah gerbang murni: hanya 'active' yang lolos. Dikunci
// terpisah supaya kalau kelak ada status baru (mis. mode Bersama), perilakunya
// sadar-diri, bukan warisan default.
func TestAcceptsNewMembers(t *testing.T) {
	cases := map[grouventity.GroupStatus]bool{
		grouventity.GroupStatusActive:    true,
		grouventity.GroupStatusCompleted: false,
		grouventity.GroupStatusArchived:  false,
	}
	for status, want := range cases {
		if got := acceptsNewMembers(status); got != want {
			t.Errorf("acceptsNewMembers(%q) = %v, mau %v", status, got, want)
		}
	}

	// Status tak dikenal (mis. kosong) ditolak — default aman: jangan terima
	// anggota bila statusnya tak dipahami.
	if acceptsNewMembers("") {
		t.Errorf("acceptsNewMembers(\"\") = true, mau false")
	}
}
