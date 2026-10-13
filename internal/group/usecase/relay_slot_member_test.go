package usecase

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/entitlement"
)

// Object `member` pada papan giliran membawa identitas pemegang (id, nama, foto
// profil) agar klien bisa merender avatar — satu-satunya tempat nama pemegang
// dibawa ke klien. Berkas ini mengunci aturannya:
//
//   - Terisi saat identitas pemegang boleh tampil (porsi sendiri / host /
//     consent).
//   - null saat porsi belum dipegang ATAU pemegangnya tersembunyi (isHidden),
//     supaya identitas pemegang tanpa consent tidak bocor lewat object ini.
//   - Foto boleh null (pengguna tanpa foto) — bukan URL kosong.
//   - Untuk porsi sendiri tanpa nama, Name = "Kamu".
//
// Semua identitas di sini datang dari SATU halaman query (record membawa hasil
// JOIN users) tanpa query per-porsi; kalau record tak membawanya, ia jatuh ke
// roster yang sudah dimuat — keduanya diuji di bawah.

const (
	shyImageURL  = "https://cdn.example/shy.png"
	hostImageURL = "https://cdn.example/host.png"
)

// seedMemberObjectGroup menyiapkan grup dengan tiga porsi:
//   - porsi host (consent implisit: host melihat semua),
//   - porsi "u-shy" tanpa consent (tersembunyi dari anggota biasa),
//   - porsi belum dipegang (assignee NULL).
//
// Foto profil u-shy & host diisi di store agar object member bisa diverifikasi.
func seedMemberObjectGroup(t *testing.T) (*Service, *memStore, string) {
	t.Helper()

	svc, store := newTestService(entitlement.TierFree)
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	store.users["u-shy"] = shyDisplayName
	store.users["u-host"] = "Host Utama"
	store.images["u-shy"] = shyImageURL
	store.images["u-host"] = hostImageURL

	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-shy", Role: grouventity.MemberRoleMember, ProgressVisible: false,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: shyDisplayName,
		Image: store.imageOf("u-shy"),
	})

	hostSlot := slotDone(groupID, day(2026, 9, 12), "u-host")
	hostSlot.ID = "slot-host"
	hostSlot.Status = grouventity.RelaySlotScheduled

	shySlot := slotDone(groupID, day(2026, 9, 13), "u-shy")
	shySlot.ID = "slot-shy"
	shySlot.Status = grouventity.RelaySlotScheduled

	openSlot := slotDone(groupID, day(2026, 9, 14), "")
	openSlot.ID = "slot-open"
	openSlot.Status = grouventity.RelaySlotScheduled
	openSlot.OpenForRelay = true

	store.slots[groupID] = []repository.RelaySlotRecord{hostSlot, shySlot, openSlot}

	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	return svc, store, groupID
}

// TestRelaySlotMember_HostSeesIdentity mengunci bahwa host melihat object
// member terisi (id, nama, foto) untuk porsi siapa pun.
func TestRelaySlotMember_HostSeesIdentity(t *testing.T) {
	svc, _, groupID := seedMemberObjectGroup(t)
	ctx := context.Background()

	slots, _, err := svc.RelaySlots(ctx, groupID, "u-host", pagParams(20, 1), "", nil)
	if err != nil {
		t.Fatalf("RelaySlots: %v", err)
	}

	shy := slotByID(slots, "slot-shy")
	if shy == nil {
		t.Fatalf("porsi u-shy harus ada di papan, dapat %+v", slots)
	}
	if shy.Member == nil {
		t.Fatal("host: object member porsi u-shy harus terisi")
	}
	if shy.Member.ID != "u-shy" {
		t.Errorf("member.id = %q, mau u-shy", shy.Member.ID)
	}
	if shy.Member.Name != shyDisplayName {
		t.Errorf("member.name = %q, mau %q", shy.Member.Name, shyDisplayName)
	}
	if shy.Member.Image == nil || *shy.Member.Image != shyImageURL {
		t.Errorf("member.image = %v, mau %q", shy.Member.Image, shyImageURL)
	}
}

// TestRelaySlotMember_HiddenHolderHasNoMember mengunci bahwa identitas pemegang
// tanpa consent TIDAK bocor lewat object member saat dilihat anggota biasa.
func TestRelaySlotMember_HiddenHolderHasNoMember(t *testing.T) {
	svc, store, groupID := seedMemberObjectGroup(t)

	// Anggota biasa ketiga (tanpa consent) agar ada sudut pandang yang memandang
	// porsi u-shy sebagai porsi ORANG LAIN yang tersembunyi.
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-plain", Role: grouventity.MemberRoleMember, ProgressVisible: true,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "Anggota Biasa",
	})

	slots, _, err := svc.RelaySlots(context.Background(), groupID, "u-plain", pagParams(20, 1), "", nil)
	if err != nil {
		t.Fatalf("RelaySlots: %v", err)
	}

	shy := slotByID(slots, "slot-shy")
	if shy == nil {
		t.Fatal("porsi u-shy harus ada di papan")
	}
	if !shy.IsHidden {
		t.Fatalf("porsi u-shy tanpa consent harus isHidden bagi anggota biasa, dapat %+v", shy)
	}
	if shy.Member != nil {
		t.Errorf("pemegang tersembunyi: member harus null (identitas tak boleh bocor), dapat %+v", shy.Member)
	}
}

// TestRelaySlotMember_NoHolderHasNoMember: porsi belum dipegang → member null.
func TestRelaySlotMember_NoHolderHasNoMember(t *testing.T) {
	svc, _, groupID := seedMemberObjectGroup(t)
	ctx := context.Background()

	slots, _, err := svc.RelaySlots(ctx, groupID, "u-host", pagParams(20, 1), "", nil)
	if err != nil {
		t.Fatalf("RelaySlots: %v", err)
	}

	open := slotByID(slots, "slot-open")
	if open == nil {
		t.Fatal("porsi terbuka harus ada di papan")
	}
	if open.Member != nil {
		t.Errorf("porsi tanpa pemegang: member harus null, dapat %+v", open.Member)
	}
}

// TestRelaySlotMember_RecordIdentityWins memastikan identitas yang menempel di
// record (hasil JOIN users pada query papan) dipakai lebih dulu daripada roster
// di memori — inilah yang membuat jalur berpaginasi tetap benar tanpa menarik
// roster penuh per halaman.
func TestRelaySlotMember_RecordIdentityWins(t *testing.T) {
	svc, store, groupID := seedMemberObjectGroup(t)

	// Record porsi sendiri membawa identitas (seolah hasil JOIN). Roster justru
	// mengisi nilai berbeda; record harus menang.
	const joinedName = "Nama Dari JOIN"
	joinedImage := "https://cdn.example/joined.png"
	slotsList := store.slots[groupID]
	for i := range slotsList {
		if slotsList[i].ID == "slot-shy" {
			slotsList[i].AssigneeName = strPtr(joinedName)
			slotsList[i].AssigneeImage = &joinedImage
		}
	}
	store.slots[groupID] = slotsList

	slots, _, err := svc.RelaySlots(context.Background(), groupID, "u-host", pagParams(20, 1), "", nil)
	if err != nil {
		t.Fatalf("RelaySlots: %v", err)
	}

	shy := slotByID(slots, "slot-shy")
	if shy == nil || shy.Member == nil {
		t.Fatalf("member harus terisi, dapat %+v", shy)
	}
	if shy.Member.Name != joinedName {
		t.Errorf("member.name = %q, mau %q (record harus menang atas roster)", shy.Member.Name, joinedName)
	}
	if shy.Member.Image == nil || *shy.Member.Image != joinedImage {
		t.Errorf("member.image = %v, mau %q", shy.Member.Image, joinedImage)
	}
}

// slotByID mencari porsi berdasarkan id di irisan hasil.
func slotByID(slots []grouventity.RelaySlot, id string) *grouventity.RelaySlot {
	for i := range slots {
		if slots[i].ID == id {
			return &slots[i]
		}
	}
	return nil
}

// TestRelaySlotMember_JSONShape mengunci bentuk wire object `member` agar klien
// bisa mem-parse tanpa kejutan: kunci "member" selalu ada, berisi id/name/image,
// dan bernilai null saat tak ada identitas.
func TestRelaySlotMember_JSONShape(t *testing.T) {
	svc, _, groupID := seedMemberObjectGroup(t)

	slots, _, err := svc.RelaySlots(context.Background(), groupID, "u-host", pagParams(20, 1), "", nil)
	if err != nil {
		t.Fatalf("RelaySlots: %v", err)
	}

	shy := slotByID(slots, "slot-shy")
	if shy == nil {
		t.Fatal("porsi u-shy harus ada")
	}
	raw, err := json.Marshal(shy)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	body := string(raw)
	if !strings.Contains(body, `"member":{`) {
		t.Fatalf("JSON porsi ber-pemegang harus memuat object member: %s", body)
	}
	if !strings.Contains(body, `"image":"`+shyImageURL+`"`) {
		t.Fatalf("member harus membawa image: %s", body)
	}
	if !strings.Contains(body, `"name":"`+shyDisplayName+`"`) {
		t.Fatalf("member harus membawa name: %s", body)
	}
	// holderName sudah dihapus dari kontrak: identitas hanya lewat member.
	if strings.Contains(body, `"holderName"`) {
		t.Fatalf("JSON porsi tak boleh lagi memuat holderName: %s", body)
	}

	open := slotByID(slots, "slot-open")
	if open == nil {
		t.Fatal("porsi terbuka harus ada")
	}
	rawOpen, err := json.Marshal(open)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(rawOpen), `"member":null`) {
		t.Fatalf("porsi tanpa pemegang: member harus null di JSON, dapat %s", string(rawOpen))
	}
}

func strPtr(s string) *string { return &s }
