package repository

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"qurafy-services/db/generated"
	grouventity "qurafy-services/internal/group/entity"
)

// uuidFrom membuat pgtype.UUID valid dari string, agar baris hasil query batch
// bisa disusun langsung di tes tanpa database.
func uuidFrom(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var u pgtype.UUID
	if err := u.Scan(s); err != nil {
		t.Fatalf("uuid %q: %v", s, err)
	}
	return u
}

// TestGroupActiveMemberRows_BucketsByGroupID adalah penjaga inti perbaikan N+1:
// satu query batch mengembalikan baris BANYAK grup, dan pengelompokannya harus
// menaruh tiap baris di grupnya sendiri. Kesalahan di sini tidak terlihat pada
// tes usecase (yang memakai store in-memory), tetapi langsung merusak kartu
// riwayat di produksi — kartu grup A akan menampilkan anggota grup B.
func TestGroupActiveMemberRows_BucketsByGroupID(t *testing.T) {
	groupA := "11111111-1111-1111-1111-111111111111"
	groupB := "22222222-2222-2222-2222-222222222222"
	userA1 := "aaaaaaaa-0000-0000-0000-000000000001"
	userA2 := "aaaaaaaa-0000-0000-0000-000000000002"
	userB1 := "bbbbbbbb-0000-0000-0000-000000000001"

	rows := []generated.ListActiveMemberRowsByGroupIDsRow{
		{GroupID: uuidFrom(t, groupA), UserID: uuidFrom(t, userA1), Role: "host", MembershipStatus: "active"},
		{GroupID: uuidFrom(t, groupB), UserID: uuidFrom(t, userB1), Role: "host", MembershipStatus: "active"},
		{GroupID: uuidFrom(t, groupA), UserID: uuidFrom(t, userA2), Role: "member", MembershipStatus: "pending"},
	}

	got := groupActiveMemberRows(rows)

	if len(got) != 2 {
		t.Fatalf("grup terkumpul = %d, mau 2", len(got))
	}
	if len(got[groupA]) != 2 {
		t.Fatalf("grup A anggota = %d, mau 2", len(got[groupA]))
	}
	if len(got[groupB]) != 1 {
		t.Fatalf("grup B anggota = %d, mau 1", len(got[groupB]))
	}

	// Urutan dalam grup dipertahankan apa adanya (query sudah mengurutkannya).
	if got[groupA][0].UserID != userA1 || got[groupA][1].UserID != userA2 {
		t.Errorf("urutan anggota grup A = %v, mau [%s %s]", userIDsOf(got[groupA]), userA1, userA2)
	}
	if got[groupB][0].UserID != userB1 {
		t.Errorf("anggota grup B = %s, mau %s — baris tertukar antar grup?", got[groupB][0].UserID, userB1)
	}

	// Status keanggotaan tidak boleh hilang saat dipetakan.
	if got[groupA][1].MembershipStatus != grouventity.MembershipPending {
		t.Errorf("status anggota A2 = %q, mau pending", got[groupA][1].MembershipStatus)
	}
}

// TestGroupActiveMemberRows_NoCrossGroupLeak memastikan tidak ada baris yang
// bocor ke grup yang tidak memilikinya.
func TestGroupActiveMemberRows_NoCrossGroupLeak(t *testing.T) {
	groupA := "11111111-1111-1111-1111-111111111111"
	groupB := "22222222-2222-2222-2222-222222222222"
	userB := "bbbbbbbb-0000-0000-0000-000000000001"

	rows := []generated.ListActiveMemberRowsByGroupIDsRow{
		{GroupID: uuidFrom(t, groupB), UserID: uuidFrom(t, userB), Role: "host", MembershipStatus: "active"},
	}

	got := groupActiveMemberRows(rows)

	if _, ok := got[groupA]; ok {
		t.Fatal("grup A muncul padahal tak punya baris — ada kebocoran antar grup")
	}
	if len(got[groupB]) != 1 {
		t.Fatalf("grup B anggota = %d, mau 1", len(got[groupB]))
	}
}

// TestGroupHistoryMemberRows_BucketsByGroupID menguji hal yang sama untuk roster
// riwayat (aktif + keluar). Mapper-nya berbeda dari roster aktif, jadi perlu
// dikunci sendiri — terutama kolom Name yang di query ini bernama `name`, bukan
// `display_name`.
func TestGroupHistoryMemberRows_BucketsByGroupID(t *testing.T) {
	groupA := "11111111-1111-1111-1111-111111111111"
	groupB := "22222222-2222-2222-2222-222222222222"
	userA := "aaaaaaaa-0000-0000-0000-000000000001"
	userB := "bbbbbbbb-0000-0000-0000-000000000001"

	rows := []generated.ListGroupMembersAllByGroupIDsRow{
		{GroupID: uuidFrom(t, groupA), UserID: uuidFrom(t, userA), Name: "Anggota A", Role: "host", MembershipStatus: "active"},
		{GroupID: uuidFrom(t, groupB), UserID: uuidFrom(t, userB), Name: "Anggota B", Role: "member", MembershipStatus: "left"},
	}

	got := groupHistoryMemberRows(rows)

	if len(got) != 2 {
		t.Fatalf("grup terkumpul = %d, mau 2", len(got))
	}
	if got[groupA][0].Name != "Anggota A" {
		t.Errorf("nama grup A = %q, mau %q — record tertukar", got[groupA][0].Name, "Anggota A")
	}
	if got[groupB][0].Name != "Anggota B" {
		t.Errorf("nama grup B = %q, mau %q — record tertukar", got[groupB][0].Name, "Anggota B")
	}
	if got[groupB][0].MembershipStatus != grouventity.MembershipLeft {
		t.Errorf("status grup B = %q, mau left", got[groupB][0].MembershipStatus)
	}
}

// TestMapRelaySlotPagedRow_CarriesHolderIdentity mengunci pemetaan baris papan
// berpaginasi: kolom identitas hasil LEFT JOIN users (assignee_name,
// assignee_image) harus ikut ke record, sebab usecase merakit object `member`
// dari sini — tanpa memetakannya, avatar pemegang hilang walau querynya benar.
func TestMapRelaySlotPagedRow_CarriesHolderIdentity(t *testing.T) {
	slotID := "cccccccc-0000-0000-0000-000000000001"
	groupID := "11111111-1111-1111-1111-111111111111"
	userID := "aaaaaaaa-0000-0000-0000-000000000001"

	row := generated.ListRelaySlotsPagedRow{
		ID:            uuidFrom(t, slotID),
		GroupID:       uuidFrom(t, groupID),
		AssigneeID:    uuidFrom(t, userID),
		Status:        "scheduled",
		AssigneeName:  pgtype.Text{String: "Fajar", Valid: true},
		AssigneeImage: pgtype.Text{String: "https://cdn.example/fajar.png", Valid: true},
	}

	rec := mapRelaySlotPagedRow(row)

	if rec.AssigneeID == nil || *rec.AssigneeID != userID {
		t.Fatalf("assigneeID = %v, mau %q", rec.AssigneeID, userID)
	}
	if rec.AssigneeName == nil || *rec.AssigneeName != "Fajar" {
		t.Errorf("assigneeName = %v, mau Fajar", rec.AssigneeName)
	}
	if rec.AssigneeImage == nil || *rec.AssigneeImage != "https://cdn.example/fajar.png" {
		t.Errorf("assigneeImage = %v, mau URL", rec.AssigneeImage)
	}
}

// TestMapRelaySlotPagedRow_NullableIdentity mengunci porsi tanpa pemegang
// (LEFT JOIN menghasilkan NULL) dan pemegang tanpa foto: keduanya harus menjadi
// nil, bukan string kosong — klien membedakan "tak ada identitas" dari nilai
// kosong.
func TestMapRelaySlotPagedRow_NullableIdentity(t *testing.T) {
	groupID := "11111111-1111-1111-1111-111111111111"

	// Porsi belum dipegang: seluruh kolom identitas NULL.
	open := mapRelaySlotPagedRow(generated.ListRelaySlotsPagedRow{
		ID:      uuidFrom(t, "cccccccc-0000-0000-0000-000000000002"),
		GroupID: uuidFrom(t, groupID),
		Status:  "scheduled",
	})
	if open.AssigneeID != nil {
		t.Errorf("porsi tanpa pemegang: assigneeID harus nil, dapat %v", open.AssigneeID)
	}
	if open.AssigneeName != nil || open.AssigneeImage != nil {
		t.Errorf("porsi tanpa pemegang: identitas harus nil, dapat name=%v image=%v", open.AssigneeName, open.AssigneeImage)
	}

	// Pemegang ada tapi tanpa foto (mis. akun Google tanpa gambar).
	noPhoto := mapRelaySlotPagedRow(generated.ListRelaySlotsPagedRow{
		ID:           uuidFrom(t, "cccccccc-0000-0000-0000-000000000003"),
		GroupID:      uuidFrom(t, groupID),
		AssigneeID:   uuidFrom(t, "aaaaaaaa-0000-0000-0000-000000000002"),
		Status:       "running",
		AssigneeName: pgtype.Text{String: "Siti", Valid: true},
	})
	if noPhoto.AssigneeImage != nil {
		t.Errorf("pemegang tanpa foto: assigneeImage harus nil, dapat %v", noPhoto.AssigneeImage)
	}
	if noPhoto.AssigneeName == nil || *noPhoto.AssigneeName != "Siti" {
		t.Errorf("pemegang tanpa foto: assigneeName harus terisi, dapat %v", noPhoto.AssigneeName)
	}
}

// TestGroupRelaySlotCounts_BucketsByGroupID memastikan sebaran status porsi
// terpisah per grup. Kalau tertukar, total/done pada kartu riwayat akan salah
// (mis. grup yang belum mulai tampak 100%).
func TestGroupRelaySlotCounts_BucketsByGroupID(t *testing.T) {
	groupA := "11111111-1111-1111-1111-111111111111"
	groupB := "22222222-2222-2222-2222-222222222222"

	rows := []generated.CountRelaySlotsByStatusForGroupIDsRow{
		{GroupID: uuidFrom(t, groupA), Status: "done", Total: 3},
		{GroupID: uuidFrom(t, groupA), Status: "scheduled", Total: 1},
		{GroupID: uuidFrom(t, groupB), Status: "missed", Total: 5},
	}

	got := groupRelaySlotCounts(rows)

	if got[groupA][grouventity.RelaySlotDone] != 3 {
		t.Errorf("grup A done = %d, mau 3", got[groupA][grouventity.RelaySlotDone])
	}
	if got[groupA][grouventity.RelaySlotScheduled] != 1 {
		t.Errorf("grup A scheduled = %d, mau 1", got[groupA][grouventity.RelaySlotScheduled])
	}
	if got[groupB][grouventity.RelaySlotMissed] != 5 {
		t.Errorf("grup B missed = %d, mau 5 — hitungan tertukar?", got[groupB][grouventity.RelaySlotMissed])
	}
	// Grup B tidak boleh mewarisi status milik grup A.
	for _, st := range []grouventity.RelaySlotStatus{grouventity.RelaySlotDone, grouventity.RelaySlotScheduled} {
		if _, ok := got[groupB][st]; ok {
			t.Errorf("grup B punya status %q milik grup A — kebocoran antar grup", st)
		}
	}
}

// TestGroupRelaySlots_BucketsByGroupID memastikan porsi terkelompok per grup —
// ini yang menentukan progres per-anggota tiap kartu.
func TestGroupRelaySlots_BucketsByGroupID(t *testing.T) {
	groupA := "11111111-1111-1111-1111-111111111111"
	groupB := "22222222-2222-2222-2222-222222222222"
	slotA := "cccccccc-0000-0000-0000-000000000001"
	slotB := "cccccccc-0000-0000-0000-000000000002"

	rows := []generated.GroupRelaySlot{
		{ID: uuidFrom(t, slotA), GroupID: uuidFrom(t, groupA), Status: "done", StartAyah: 1, EndAyah: 1},
		{ID: uuidFrom(t, slotB), GroupID: uuidFrom(t, groupB), Status: "scheduled", StartAyah: 2, EndAyah: 2},
	}

	got := groupRelaySlots(rows)

	if len(got[groupA]) != 1 || got[groupA][0].Status != grouventity.RelaySlotDone {
		t.Errorf("grup A porsi = %+v, mau 1 porsi done", got[groupA])
	}
	if len(got[groupB]) != 1 || got[groupB][0].Status != grouventity.RelaySlotScheduled {
		t.Errorf("grup B porsi = %+v, mau 1 porsi scheduled — porsi tertukar?", got[groupB])
	}
	// GroupID pada record hasil petakan harus milik grup yang benar.
	if got[groupA][0].GroupID != groupA {
		t.Errorf("GroupID porsi grup A = %q, mau %q", got[groupA][0].GroupID, groupA)
	}
}

// userIDsOf mengekstrak daftar userID untuk pesan kegagalan.
func userIDsOf(rows []memberRow) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.UserID)
	}
	return out
}
