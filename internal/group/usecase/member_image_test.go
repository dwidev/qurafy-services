package usecase

import (
	"context"
	"testing"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/entitlement"
)

// TestRoster_CarriesMemberImage mengunci kontrak wire baru: roster grup membawa
// foto profil tiap anggota (image), supaya aplikasi mobile bisa menampilkan
// avatar. Sebelumnya field ini tak ada di GroupMember.
func TestRoster_CarriesMemberImage(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	// Host punya foto; anggota kedua tidak — kolomnya nullable. Foto disemai
	// SEBELUM grup dibuat agar baris roster meniru hasil JOIN users.image.
	store.images["u-host"] = "https://cdn.example/host.png"
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID:           "u-nophoto",
		Role:             grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive,
		Name:             "Tanpa Foto",
	})

	detail, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}

	host := memberByID(t, detail.Group.Members, "u-host")
	if host.Image == nil || *host.Image != "https://cdn.example/host.png" {
		t.Fatalf("host image = %v, mau URL foto", host.Image)
	}

	// Anggota tanpa foto: image harus null (nil), BUKAN string kosong.
	noPhoto := memberByID(t, detail.Group.Members, "u-nophoto")
	if noPhoto.Image != nil {
		t.Fatalf("image tanpa foto = %v, mau nil", *noPhoto.Image)
	}

	// /groups/me memakai jalur groupViewFor — harus membawa foto yang sama.
	me, err := svc.Me(ctx, "u-host")
	if err != nil {
		t.Fatalf("Me: %v", err)
	}
	if me.Group == nil {
		t.Fatal("Me harus mengembalikan grup")
	}
	if got := memberByID(t, me.Group.Members, "u-host"); got.Image == nil || *got.Image != "https://cdn.example/host.png" {
		t.Fatalf("me roster host image = %v, mau URL foto", got.Image)
	}
}

// TestSearchUsers_CarriesImage memastikan hasil pencarian undang manual membawa
// foto profil kandidat, nil bila tak ada.
func TestSearchUsers_CarriesImage(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	store.users["u-host"] = "Host"
	store.users["u-a"] = "Aisyah"
	store.images["u-a"] = "https://cdn.example/a.png"
	store.users["u-b"] = "Bilal"

	got, err := svc.SearchUsers(context.Background(), "u-host", "u", nil)
	if err != nil {
		t.Fatalf("SearchUsers: %v", err)
	}

	byID := map[string]*string{}
	for _, r := range got {
		byID[r.ID] = r.Image
	}

	if img, ok := byID["u-a"]; !ok || img == nil || *img != "https://cdn.example/a.png" {
		t.Fatalf("u-a image = %v, mau URL foto", img)
	}
	if img, ok := byID["u-b"]; !ok || img != nil {
		t.Fatalf("u-b image = %v, mau nil", img)
	}
}

func memberByID(t *testing.T, members []grouventity.GroupMember, userID string) grouventity.GroupMember {
	t.Helper()
	for _, m := range members {
		if m.ID == userID {
			return m
		}
	}
	t.Fatalf("anggota %s tidak ditemukan di roster", userID)
	return grouventity.GroupMember{}
}
