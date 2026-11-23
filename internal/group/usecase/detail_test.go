package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/pagination"
)

// pagParams membuat parameter paginasi untuk pengujian.
func pagParams(limit, page int) pagination.Params {
	return pagination.Params{Limit: limit, Page: page}
}

// TestDetail_LobbyHasNoSlots memastikan ruang tunggu (belum start) tidak punya
// porsi. Grup dijadwalkan mulai di masa depan → terkunci, bukan auto-start.
func TestDetail_LobbyHasNoSlots(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	lobby := store.groups[groupID]
	lobby.StartDate = day(2026, 9, 20) // masih di depan (clock 09-12)
	lobby.IsScheduled = true
	store.groups[groupID] = lobby

	detail, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if len(detail.RelaySlots) != 0 || detail.OpenRelayCount != 0 {
		t.Fatalf("lobby harus tanpa porsi: %+v", detail)
	}
	if detail.Group.IsStarted {
		t.Fatalf("lobby isStarted harus false")
	}
	if !detail.Group.IsStartLocked {
		t.Fatalf("grup berjadwal depan harus terkunci")
	}
}

// TestDetail_RelaySlotsTanpaPorsiSendiri memastikan porsi pemanggil hari ini
// TIDAK ikut di potongan relaySlots — hanya giliran orang lain yang muncul di
// sana. Porsi sendiri disajikan lewat mySlots.
func TestDetail_RelaySlotsTanpaPorsiSendiri(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	// Porsi: hari ini milik u-host, besok milik u-other.
	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 12), 1, 1, 1, 100, grouventity.RelaySlotTaken, "u-host"),
		slot(groupID, 2, day(2026, 9, 13), 1, 101, 1, 200, grouventity.RelaySlotScheduled, "u-other"),
	}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-other", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, Name: "u-other",
		ProgressVisible: true,
	})

	detail, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	// Potongan berisi giliran u-other (besok), bukan porsi pemanggil hari ini.
	if len(detail.RelaySlots) != 1 {
		t.Fatalf("relaySlots harus berisi 1 giliran orang lain, dapat %d: %+v", len(detail.RelaySlots), detail.RelaySlots)
	}
	if detail.RelaySlots[0].IsMe {
		t.Fatal("relaySlots tak boleh memuat porsi pemanggil, itu di mySlots")
	}
	// Porsi pemanggil hari ini tetap ada di mySlots.
	if len(detail.MySlots) != 1 || detail.MySlots[0].DayNumber != 1 {
		t.Fatalf("mySlots harus memuat porsi pemanggil hari ini, dapat %+v", detail.MySlots)
	}
}

// resumeFrom hanya terisi untuk porsi MILIK pemanggil. Ini yang membuat mobile
// bisa melanjutkan sesi; porsi anggota lain tetap null karena klien melanjutkan
// bacaan untuk gilirannya sendiri, bukan orang lain.
func TestDetail_ResumeFromOnlyForOwnSlot(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 12), 2, 1, 2, 20, grouventity.RelaySlotTaken, "u-host"),
		slot(groupID, 2, day(2026, 9, 13), 2, 21, 2, 40, grouventity.RelaySlotTaken, "u-other"),
	}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-other", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, Name: "u-other",
		ProgressVisible: true,
	})

	// Kedua porsi punya riwayat; hanya porsi pemanggil yang boleh memakainya.
	ownSlotID := store.slots[groupID][0].ID
	otherSlotID := store.slots[groupID][1].ID
	store.sessions[groupID] = []repository.SessionRecord{
		{ID: "sess-own", GroupID: groupID, SlotID: ownSlotID, Start: ptrVerse(verse(2, 1)), End: ptrVerse(verse(2, 10))},
		{ID: "sess-other", GroupID: groupID, SlotID: otherSlotID, Start: ptrVerse(verse(2, 21)), End: ptrVerse(verse(2, 30))},
	}

	detail, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}

	if len(detail.MySlots) == 0 {
		t.Fatal("MySlots harus terisi: pemanggil punya giliran")
	}
	if detail.MySlots[0].ResumeFrom == nil || detail.MySlots[0].ResumeFrom.Verse != 11 {
		t.Fatalf("mySlots[0].resumeFrom = %+v, mau Al-Baqarah 11", detail.MySlots[0].ResumeFrom)
	}

	for _, s := range detail.RelaySlots {
		if s.IsMe {
			continue
		}
		if s.ResumeFrom != nil {
			t.Fatalf("porsi orang lain (id=%s) punya resumeFrom = %+v, mau null", s.ID, s.ResumeFrom)
		}
	}
}

// TestDetail_PotonganMenampilkanGiliranGrup mengunci perbaikan bug: porsi
// pemanggil yang PADAT tidak boleh menghabiskan kuota potongan sampai giliran
// anggota lain tak pernah tampil. Potongan harus memuat giliran grup.
func TestDetail_PotonganMenampilkanGiliranGrup(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	// Pemanggil punya giliran padat: 8 hari berturut-turut milik u-host.
	// Plus satu giliran milik u-other di hari ke-9.
	var slots []repository.RelaySlotRecord
	for i := 1; i <= 8; i++ {
		slots = append(slots, slot(groupID, i, day(2026, 9, 11+i), 1, i, 1, i+10,
			grouventity.RelaySlotScheduled, "u-host"))
	}
	other := slot(groupID, 9, day(2026, 9, 20), 1, 900, 1, 950,
		grouventity.RelaySlotScheduled, "u-other")
	slots = append(slots, other)
	store.slots[groupID] = slots

	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g
	// u-other harus terdaftar sebagai anggota agar nama pemegangnya terpetakan.
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-other", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, Name: "u-other",
		ProgressVisible: true,
	})

	detail, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}

	if len(detail.RelaySlots) == 0 {
		t.Fatal("potongan relaySlots harus terisi")
	}

	// INTI PERBAIKAN: giliran u-other harus muncul, bukan tenggelam oleh porsi
	// pemanggil yang lain.
	seenOther := false
	for _, s := range detail.RelaySlots {
		if s.Member != nil && s.Member.Name == "u-other" {
			seenOther = true
		}
	}
	if !seenOther {
		t.Fatalf("giliran anggota lain harus tampil di potongan grup, dapat %d porsi: %+v",
			len(detail.RelaySlots), detail.RelaySlots)
	}

	// Potongan harus kronologis (hari menaik).
	for i := 1; i < len(detail.RelaySlots); i++ {
		if detail.RelaySlots[i-1].DayNumber > detail.RelaySlots[i].DayNumber {
			t.Fatalf("potongan harus urut hari menaik: %d lalu %d",
				detail.RelaySlots[i-1].DayNumber, detail.RelaySlots[i].DayNumber)
		}
	}

	// Kuota tetap dihormati.
	if len(detail.RelaySlots) > detailSlotCount+1 {
		t.Fatalf("potongan maksimal %d, dapat %d", detailSlotCount+1, len(detail.RelaySlots))
	}
}

// TestDetail_TanpaGiliranTetapIsiGrup memastikan pemanggil TANPA giliran
// mendatang tetap menerima potongan giliran grup (layar tak kosong).
func TestDetail_TanpaGiliranTetapIsiGrup(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	// Semua porsi milik u-other; pemanggil u-host tak punya giliran.
	var slots []repository.RelaySlotRecord
	for i := 1; i <= 5; i++ {
		slots = append(slots, slot(groupID, i, day(2026, 9, 11+i), 1, i, 1, i+10,
			grouventity.RelaySlotScheduled, "u-other"))
	}
	store.slots[groupID] = slots

	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g
	// u-other bukan anggota seed; tambahkan agar nama terpetakan.
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-other", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, Name: "u-other",
	})

	detail, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if len(detail.RelaySlots) == 0 {
		t.Fatal("potongan harus berisi giliran grup meski pemanggil tak punya giliran")
	}
	for _, s := range detail.RelaySlots {
		if s.IsMe {
			t.Fatalf("pemanggil tak punya giliran, tak boleh ada isMe:true: %+v", s)
		}
	}
	// MySlots harus kosong — tak ada giliran pemanggil untuk kartu "Giliranku".
	if len(detail.MySlots) != 0 {
		t.Fatalf("mySlots harus kosong bila pemanggil tak punya giliran, dapat %+v", detail.MySlots)
	}
}

// TestDetail_MySlotsGiliranPemanggil mengunci kontrak kartu "Giliranku":
// GroupDetail.mySlots berisi SEMUA giliran pemanggil belum tuntas dengan tanggal
// <= hari ini, urut tanggal menaik, siap dipakai mobile tanpa menyaring relaySlots.
func TestDetail_MySlotsGiliranPemanggil(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	// Giliran pemanggil hari ini + besok (besok TIDAK masuk mySlots); plus
	// giliran orang lain lebih dekat.
	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 12), 1, 1, 1, 100, grouventity.RelaySlotTaken, "u-host"),
		slot(groupID, 2, day(2026, 9, 13), 1, 101, 1, 200, grouventity.RelaySlotScheduled, "u-host"),
		slot(groupID, 3, day(2026, 9, 12), 2, 201, 2, 300, grouventity.RelaySlotScheduled, "u-other"),
	}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	detail, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	// Hanya porsi HARI INI yang masuk; porsi besok tidak.
	if len(detail.MySlots) != 1 {
		t.Fatalf("mySlots harus berisi 1 giliran (hari ini saja), dapat %d: %+v", len(detail.MySlots), detail.MySlots)
	}
	slot0 := detail.MySlots[0]
	if slot0.DayNumber != 1 {
		t.Fatalf("mySlots[0] harus giliran hari ini (hari 1), dapat hari %d", slot0.DayNumber)
	}
	if !slot0.IsMe {
		t.Fatal("mySlots[0] wajib isMe:true")
	}
	if slot0.Status != grouventity.RelaySlotTaken {
		t.Fatalf("mySlots[0] harus porsi hari ini, dapat status %s", slot0.Status)
	}
	// Porsi milik pemanggil hari ini TIDAK ikut relaySlots (itu urusan mySlots);
	// relaySlots hanya memuat giliran orang lain + giliran pemanggil mendatang.
	for _, s := range detail.RelaySlots {
		if s.ID == slot0.ID {
			t.Fatal("porsi pemanggil hari ini tak boleh muncul di relaySlots")
		}
	}
}

// TestDetail_MySlotsMemuatPorsiLewatTenggat mengunci kebutuhan user: porsi
// pinjaman yang lewat tenggat (scheduled_date < hari ini, diambil via relay)
// harus muncul di mySlots, DIURUTKAN LEBIH DULU dari porsi hari ini, supaya
// pemanggil menyelamatkannya sebelum lewat.
func TestDetail_MySlotsMemuatPorsiLewatTenggat(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	// Porsi "hari ini" (9-12) milik pemanggil, plus porsi lewat tenggat
	// (9-10, kemarin) yang ia ambil untuk diselamatkan. Kemarin lebih dulu.
	overdue := slot(groupID, 1, day(2026, 9, 10), 1, 1, 1, 50, grouventity.RelaySlotTaken, "u-host")
	today := slot(groupID, 2, day(2026, 9, 12), 1, 51, 1, 100, grouventity.RelaySlotTaken, "u-host")
	store.slots[groupID] = []repository.RelaySlotRecord{today, overdue}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	detail, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if len(detail.MySlots) != 2 {
		t.Fatalf("mySlots harus berisi 2 porsi (overdue + hari ini), dapat %d", len(detail.MySlots))
	}
	// Urut tanggal menaik: porsi lewat tenggat (9-10) lebih dulu.
	if detail.MySlots[0].Date != "2026-09-10" {
		t.Fatalf("mySlots[0] harus porsi lewat tenggat (2026-09-10), dapat %s", detail.MySlots[0].Date)
	}
	if detail.MySlots[1].Date != "2026-09-12" {
		t.Fatalf("mySlots[1] harus porsi hari ini (2026-09-12), dapat %s", detail.MySlots[1].Date)
	}
}

// TestDetail_MySlotsMengecualikanDoneHariIni memastikan porsi pemanggil yang
// sudah 'done' HARI INI TIDAK ikut mySlots — mySlots hanya berisi yang masih
// harus dibaca, bukan riwayat.
func TestDetail_MySlotsMengecualikanDoneHariIni(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 12), 1, 1, 1, 50, grouventity.RelaySlotDone, "u-host"),
		slot(groupID, 2, day(2026, 9, 12), 2, 51, 2, 100, grouventity.RelaySlotTaken, "u-host"),
	}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	detail, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if len(detail.MySlots) != 1 {
		t.Fatalf("mySlots hanya boleh memuat porsi belum tuntas, dapat %d: %+v", len(detail.MySlots), detail.MySlots)
	}
	for _, s := range detail.MySlots {
		if s.Status == grouventity.RelaySlotDone {
			t.Fatal("porsi 'done' tak boleh ada di mySlots")
		}
	}
}

// TestDetail_MySlotsMengecualikanDoneLampau memastikan porsi pemanggil yang
// 'done' dari hari-hari sebelumnya TIDAK ikut mySlots (tak menumpuk riwayat).
func TestDetail_MySlotsMengecualikanDoneLampau(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	store.slots[groupID] = []repository.RelaySlotRecord{
		// Done kemarin (lampau) → tidak ikut.
		slot(groupID, 1, day(2026, 9, 10), 1, 1, 1, 40, grouventity.RelaySlotDone, "u-host"),
		// Belum tuntas kemarin (lewat tenggat, diselamatkan) → ikut.
		slot(groupID, 2, day(2026, 9, 11), 1, 41, 1, 80, grouventity.RelaySlotTaken, "u-host"),
	}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	detail, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if len(detail.MySlots) != 1 {
		t.Fatalf("mySlots harus mengecualikan 'done' lampau, dapat %d: %+v", len(detail.MySlots), detail.MySlots)
	}
	if detail.MySlots[0].Date != "2026-09-11" {
		t.Fatalf("mySlots[0] harus porsi lewat tenggat 2026-09-11, dapat %s", detail.MySlots[0].Date)
	}
}

// TestDetail_MySlotsHilangSetelahDiselamatkan mengunci skenario nyata: pemanggil
// MEN-TAKE porsi lewat tenggat milik orang lain, lalu MENUNTASKANNYA hari ini.
// Karena porsi itu kini 'done', ia hilang dari mySlots — mySlots hanya "yang
// masih harus kubaca", bukan riwayat. (Tanggal porsi tetap kemarin; take tidak
// mengubah scheduled_date.)
func TestDetail_MySlotsHilangSetelahDiselamatkan(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	// Porsi lewat tenggat (kemarin, 9-11) kini dipegang pemanggil & sudah tuntas.
	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 11), 1, 1, 1, 50, grouventity.RelaySlotDone, "u-host"),
	}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	detail, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if len(detail.MySlots) != 0 {
		t.Fatalf("porsi 'done' (sekali pun baru diselamatkan) tak boleh ada di mySlots, dapat %d: %+v", len(detail.MySlots), detail.MySlots)
	}
}

// TestDetail_MySlotsKosongDiLobby memastikan mySlots array kosong saat grup
// belum berjalan (bukan nil).
func TestDetail_MySlotsKosongDiLobby(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	detail, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if detail.MySlots == nil {
		t.Fatal("mySlots harus array kosong di lobby, bukan nil")
	}
	if len(detail.MySlots) != 0 {
		t.Fatalf("mySlots harus kosong di lobby, dapat %+v", detail.MySlots)
	}
}

// TestDetail_TodayScheduledSlotMarkedIsMe mengunci bug: porsi HARI INI milik
// pemanggil statusnya masih "scheduled" (belum diambil), dan mobile dulu salah
// menganggap hanya "taken" = giliranku sehingga porsi ini tak tampil.
// Kontrak: isMe=true harus dikirim untuk porsi hari ini, terlepas dari status —
// dan kini disajikan lewat mySlots (bukan relaySlots).
func TestDetail_TodayScheduledSlotMarkedIsMe(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	// Porsi hari ini (2026-09-12) milik u-host dengan status scheduled —
	// persis keadaan nyata sebelum user menekan "mulai baca".
	todaySlot := slot(groupID, 1, day(2026, 9, 12), 1, 1, 1, 100, grouventity.RelaySlotScheduled, "u-host")
	start := day(2026, 9, 12).Add(5 * time.Hour)
	end := day(2026, 9, 12).Add(23 * time.Hour)
	todaySlot.SlotStart = &start
	todaySlot.SlotEnd = &end
	store.slots[groupID] = []repository.RelaySlotRecord{todaySlot}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	detail, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if len(detail.MySlots) == 0 {
		t.Fatal("porsi hari ini (scheduled) harus tampil di mySlots, bukan hilang")
	}

	first := detail.MySlots[0]
	if !first.IsMe {
		t.Fatalf("porsi hari ini milik pemanggil harus isMe:true, dapat %+v", first)
	}
	if first.Status != grouventity.RelaySlotScheduled {
		t.Fatalf("status porsi hari ini harus scheduled, dapat %s", first.Status)
	}
	if first.TimeRange == "" {
		t.Fatal("timeRange harus terisi (perkiraan jam), bukan string kosong")
	}
}

// TestDetail_OpenSlotCountOnly memastikan Detail hanya mengirim openRelayCount
// (angka badge) dan TIDAK lagi mengirim daftar bagian terbuka — klien memuat
// daftarnya dari endpoint relay-slots berpaginasi (?status=open).
func TestDetail_OpenSlotCountOnly(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	slots := make([]repository.RelaySlotRecord, 0, 8)
	for i := 1; i <= 8; i++ {
		s := slot(groupID, i, day(2026, 9, 12).AddDate(0, 0, i), 1, i, 1, i+10, grouventity.RelaySlotMissed, "")
		s.OpenForRelay = true
		slots = append(slots, s)
	}
	store.slots[groupID] = slots
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	detail, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if detail.OpenRelayCount != 8 {
		t.Fatalf("openRelayCount = %d, mau 8", detail.OpenRelayCount)
	}
}

// TestDetail_JSONHasNoOpenRelaySlots mengunci kontrak: response Detail TIDAK
// memuat field `openRelaySlots` (daftar bagian terbuka pindah ke endpoint
// relay-slots berpaginasi). Mobile memuat daftarnya dari sana.
func TestDetail_JSONHasNoOpenRelaySlots(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	s := slot(groupID, 1, day(2026, 9, 13), 1, 1, 1, 100, grouventity.RelaySlotMissed, "")
	s.OpenForRelay = true
	store.slots[groupID] = []repository.RelaySlotRecord{s}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	detail, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}

	raw, err := json.Marshal(detail)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	body := string(raw)
	if strings.Contains(body, "openRelaySlots") {
		t.Fatalf("Detail JSON tidak boleh memuat openRelaySlots: %s", body)
	}
	if !strings.Contains(body, "openRelayCount") {
		t.Fatalf("Detail JSON harus memuat openRelayCount: %s", body)
	}
}

// TestDetail_JSONCarriesLobbyStartFlags mengunci kontrak untuk mobile: saat grup
// belum berjalan dan berjadwal, JSON Detail memuat `startDate` + `isStartLocked`
// sehingga klien bisa membedakan lobby biasa dari lobby terkunci tanpa panggilan
// tambahan.
func TestDetail_JSONCarriesLobbyStartFlags(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	lobby := store.groups[groupID]
	lobby.StartDate = day(2026, 9, 20) // di depan clock 09-12
	lobby.IsScheduled = true
	store.groups[groupID] = lobby

	detail, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}

	raw, err := json.Marshal(detail)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	body := string(raw)

	// Flag lobby ada di payload & bernilai benar.
	if !strings.Contains(body, `"startDate":"2026-09-20"`) {
		t.Fatalf("Detail JSON harus memuat startDate: %s", body)
	}
	if !strings.Contains(body, `"isStartLocked":true`) {
		t.Fatalf("Detail JSON harus memuat isStartLocked:true: %s", body)
	}
	if !strings.Contains(body, `"isStarted":false`) {
		t.Fatalf("Detail JSON harus memuat isStarted:false: %s", body)
	}

	// Grup yang sudah jalan tidak boleh terkunci.
	running := store.groups[groupID]
	running.IsStarted = true
	store.groups[groupID] = running

	detail2, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail(2): %v", err)
	}
	raw2, _ := json.Marshal(detail2)
	if strings.Contains(string(raw2), `"isStartLocked":true`) {
		t.Fatalf("grup berjalan tidak boleh isStartLocked:true: %s", string(raw2))
	}
}

// TestMe_JSONCarriesStartFlags memastikan /groups/me ikut membawa startDate &
// isStartLocked (pemanggil bisa memuat state lobby dari kartu /me).
func TestMe_JSONCarriesStartFlags(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	lobby := store.groups[groupID]
	lobby.StartDate = day(2026, 9, 20) // di depan clock 09-12
	lobby.IsScheduled = true
	store.groups[groupID] = lobby

	view, err := svc.Me(ctx, "u-host")
	if err != nil {
		t.Fatalf("Me: %v", err)
	}
	if view.Group == nil {
		t.Fatal("Me harus mengembalikan grup")
	}

	raw, err := json.Marshal(view)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	body := string(raw)
	if !strings.Contains(body, `"startDate":"2026-09-20"`) {
		t.Fatalf("Me JSON harus memuat startDate: %s", body)
	}
	if !strings.Contains(body, `"isStartLocked":true`) {
		t.Fatalf("Me JSON harus memuat isStartLocked:true: %s", body)
	}
}

// TestDetail_MemberSeesHolderWithoutConsent memastikan ANGGOTA BIASA juga melihat
// identitas pemegang porsi meski anggota itu belum memberi consent: papan giliran
// tidak menegakkan consent privasi progres.
func TestDetail_MemberSeesHolderWithoutConsent(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	// Pemanggil adalah anggota biasa (bukan host).
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-viewer", Role: grouventity.MemberRoleMember, ProgressVisible: true,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-viewer",
	})
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-shy", Role: grouventity.MemberRoleMember, ProgressVisible: false,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "Ustadz Shy",
	})
	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 12), 1, 1, 1, 100, grouventity.RelaySlotTaken, "u-shy"),
	}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	detail, err := svc.Detail(ctx, groupID, "u-viewer")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if len(detail.RelaySlots) == 0 {
		t.Fatal("harus ada porsi")
	}
	s := detail.RelaySlots[0]
	if s.Member == nil || s.Member.ID != "u-shy" {
		t.Fatalf("anggota biasa harus tetap melihat identitas pemegang di papan, dapat %+v", s.Member)
	}
}

// TestDetail_HostSeesEveryHolder memastikan HOST melihat identitas pemegang
// porsi meski anggota itu belum memberi consent.
func TestDetail_HostSeesEveryHolder(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-shy", Role: grouventity.MemberRoleMember, ProgressVisible: false,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "Ustadz Shy",
	})
	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 12), 1, 1, 1, 100, grouventity.RelaySlotTaken, "u-shy"),
	}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	detail, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if len(detail.RelaySlots) == 0 {
		t.Fatal("harus ada porsi")
	}
	s := detail.RelaySlots[0]
	if s.Member == nil || s.Member.Name != "Ustadz Shy" {
		t.Fatalf("host harus lihat identitas pemegang, dapat %+v", s.Member)
	}
}

// TestRelaySlots_FilterOpenOnly memastikan filter status=open hanya meloloskan
// porsi terbuka.
func TestRelaySlots_FilterOpenOnly(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	open := slot(groupID, 1, day(2026, 9, 12), 1, 1, 1, 100, grouventity.RelaySlotMissed, "")
	open.OpenForRelay = true
	notOpen := slot(groupID, 2, day(2026, 9, 13), 1, 101, 1, 200, grouventity.RelaySlotScheduled, "u-host")
	store.slots[groupID] = []repository.RelaySlotRecord{open, notOpen}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	slots, meta, _, err := svc.RelaySlots(ctx, groupID, "u-host", pagParams(20, 1), RelaySlotsOptions{Status: "open"})
	if err != nil {
		t.Fatalf("RelaySlots: %v", err)
	}
	if len(slots) != 1 || !slots[0].IsOpenForRelay {
		t.Fatalf("filter open = %+v, mau hanya porsi terbuka", slots)
	}
	_ = meta
}

// TestRelaySlots_RejectsInvalidStatus memastikan status tak dikenal ditolak.
func TestRelaySlots_RejectsInvalidStatus(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	_, _, _, err := svc.RelaySlots(context.Background(), groupID, "u-host", pagParams(20, 1), RelaySlotsOptions{Status: "bogus"})
	if err == nil {
		t.Fatal("status tak dikenal harus ditolak")
	}
}

// TestRelaySlots_MineFilter memastikan Mine hanya meloloskan porsi yang MASIH
// dipegang pemanggil.
func TestRelaySlots_MineFilter(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 12), 1, 1, 1, 100, grouventity.RelaySlotTaken, "u-host"),
		slot(groupID, 2, day(2026, 9, 13), 1, 101, 1, 200, grouventity.RelaySlotTaken, "u-other"),
	}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	slots, meta, _, err := svc.RelaySlots(ctx, groupID, "u-host", pagParams(20, 1), RelaySlotsOptions{Mine: true})
	if err != nil {
		t.Fatalf("RelaySlots: %v", err)
	}
	if len(slots) != 1 || !slots[0].IsMe {
		t.Fatalf("filter mine = %+v, mau hanya porsi milik pemanggil", slots)
	}
	if meta.TotalItems != 1 {
		t.Fatalf("totalItems = %d, mau 1 (total harus ikut terfilter)", meta.TotalItems)
	}
}

// TestRelaySlots_SummaryWholeGroup memastikan summary = agregat SELURUH grup
// (total/done/open), dan TIDAK berubah saat filter halaman aktif.
func TestRelaySlots_SummaryWholeGroup(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	done := slot(groupID, 1, day(2026, 9, 11), 1, 1, 1, 100, grouventity.RelaySlotDone, "u-host")
	open := slot(groupID, 2, day(2026, 9, 12), 1, 101, 1, 200, grouventity.RelaySlotMissed, "")
	open.OpenForRelay = true
	mineToday := slot(groupID, 3, day(2026, 9, 12), 1, 201, 1, 300, grouventity.RelaySlotScheduled, "u-host")
	other := slot(groupID, 4, day(2026, 9, 13), 1, 301, 1, 400, grouventity.RelaySlotScheduled, "u-other")
	store.slots[groupID] = []repository.RelaySlotRecord{done, open, mineToday, other}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	// Tanpa filter: seluruh grup.
	_, _, summary, err := svc.RelaySlots(ctx, groupID, "u-host", pagParams(20, 1), RelaySlotsOptions{})
	if err != nil {
		t.Fatalf("RelaySlots: %v", err)
	}
	want := grouventity.RelaySlotsSummary{TotalSlots: 4, DoneSlots: 1, OpenSlots: 1}
	if summary != want {
		t.Fatalf("summary = %+v, mau %+v", summary, want)
	}

	// Dengan filter halaman (mine+today): daftarnya menyusut, summary TETAP.
	slots, _, filtered, err := svc.RelaySlots(ctx, groupID, "u-host", pagParams(20, 1), RelaySlotsOptions{Mine: true, Today: true})
	if err != nil {
		t.Fatalf("RelaySlots (filter): %v", err)
	}
	if len(slots) != 1 {
		t.Fatalf("filtered slots = %d, mau 1 (hanya giliran pemanggil hari ini)", len(slots))
	}
	if filtered != want {
		t.Fatalf("summary terfilter = %+v, mau tetap %+v (seluruh grup)", filtered, want)
	}
}

// TestRelaySlots_OpenHidesPastOwn memastikan papan "terbuka" (status=open)
// MENYEMBUNYIKAN porsi LAMPAU yang masih dipegang pemanggil sendiri — ia sudah
// tampil di Giliranku, jadi tak perlu "dibantu sendiri" — TETAPI tetap
// menampilkannya untuk anggota LAIN, dan tetap menampilkan porsi lampau tanpa
// pemegang. Clock test = 2026-09-12; "lampau" = 2026-09-11.
func TestRelaySlots_OpenHidesPastOwn(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	// u-other ikut jadi anggota supaya "membantu giliran orang lain" realistis.
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID:           "u-other",
		Role:             grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive,
		JoinedAt:         time.Now(),
		Name:             "u-other",
	})

	pastMine := slot(groupID, 1, day(2026, 9, 11), 1, 1, 1, 100, grouventity.RelaySlotMissed, "u-host")
	pastMine.OpenForRelay = true
	pastOther := slot(groupID, 2, day(2026, 9, 11), 1, 101, 1, 200, grouventity.RelaySlotMissed, "u-other")
	pastOther.OpenForRelay = true
	pastFree := slot(groupID, 3, day(2026, 9, 11), 1, 201, 1, 300, grouventity.RelaySlotMissed, "")
	pastFree.OpenForRelay = true
	todayMine := slot(groupID, 4, day(2026, 9, 12), 1, 301, 1, 400, grouventity.RelaySlotScheduled, "u-host")
	todayMine.OpenForRelay = true

	store.slots[groupID] = []repository.RelaySlotRecord{pastMine, pastOther, pastFree, todayMine}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	// (a) Sebagai u-host: porsi lampau miliknya SENDIRI hilang; lampau milik
	// orang lain & lampau tanpa pemegang tetap ada; porsi hari ini tetap ada.
	slots, meta, _, err := svc.RelaySlots(ctx, groupID, "u-host", pagParams(20, 1), RelaySlotsOptions{Status: "open"})
	if err != nil {
		t.Fatalf("RelaySlots open (u-host): %v", err)
	}
	if len(slots) != 3 {
		t.Fatalf("open u-host = %d porsi, mau 3 (lampau-u-host disembunyikan)", len(slots))
	}
	if meta.TotalItems != 3 {
		t.Fatalf("totalItems = %d, mau 3 (pengecualian ikut dihitung di query)", meta.TotalItems)
	}
	for _, s := range slots {
		if s.ID == pastMine.ID {
			t.Fatalf("porsi lampau milik pemanggil harusnya disembunyikan")
		}
	}

	// (b) Sebagai u-other: porsi lampau milik u-host TAMPIL — merekalah yang
	// bisa membantunya. Yang disembunyikan justru lampau milik u-other sendiri.
	otherSlots, otherMeta, _, err := svc.RelaySlots(ctx, groupID, "u-other", pagParams(20, 1), RelaySlotsOptions{Status: "open"})
	if err != nil {
		t.Fatalf("RelaySlots open (u-other): %v", err)
	}
	if len(otherSlots) != 3 || otherMeta.TotalItems != 3 {
		t.Fatalf("open u-other = %d/%d, mau 3/3", len(otherSlots), otherMeta.TotalItems)
	}
	var sawPastMine bool
	for _, s := range otherSlots {
		if s.ID == pastMine.ID {
			sawPastMine = true
		}
		if s.ID == pastOther.ID {
			t.Fatalf("lampau milik pemanggil (u-other) harusnya disembunyikan dari dirinya")
		}
	}
	if !sawPastMine {
		t.Fatalf("porsi lampau u-host harus TAMPIL untuk u-other (bisa dibantu)")
	}

	// (c) Tanpa filter (status=all): pengecualian TIDAK berlaku — semua tampil.
	all, allMeta, _, err := svc.RelaySlots(ctx, groupID, "u-host", pagParams(20, 1), RelaySlotsOptions{})
	if err != nil {
		t.Fatalf("RelaySlots all (u-host): %v", err)
	}
	if len(all) != 4 || allMeta.TotalItems != 4 {
		t.Fatalf("status=all = %d/%d, mau 4/4 (aturan hanya untuk open)", len(all), allMeta.TotalItems)
	}
}

// TestRelaySlots_OpenSlotsAndBadgeViewerAware mengunci arti "open" yang sama di
// TIGA tempat: summary.openSlots, openRelayCount (Detail), dan totalItems daftar
// ?status=open. Skenario (bug yang dilaporkan): 3 porsi terbuka LAMPAU — milik
// pemanggil, milik anggota lain, dan tanpa pemegang. Tiap pemanggil melihat 2
// (miliknya sendiri disembunyikan; milik orang lain & tanpa pemegang tetap tampil),
// sedangkan total grup tetap 3.
func TestRelaySlots_OpenSlotsAndBadgeViewerAware(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID:           "u-other",
		Role:             grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive,
		JoinedAt:         time.Now(),
		Name:             "u-other",
	})

	mine := slot(groupID, 1, day(2026, 9, 11), 1, 1, 1, 100, grouventity.RelaySlotMissed, "u-host")
	mine.OpenForRelay = true
	other := slot(groupID, 2, day(2026, 9, 11), 1, 101, 1, 200, grouventity.RelaySlotMissed, "u-other")
	other.OpenForRelay = true
	// Porsi lampau TANPA pemegang: tak bisa disembunyikan dari siapa pun, jadi
	// ia tetap tampil untuk SEMUA orang (2 open untuk tiap pemanggil).
	free := slot(groupID, 3, day(2026, 9, 11), 1, 201, 1, 300, grouventity.RelaySlotMissed, "")
	free.OpenForRelay = true
	store.slots[groupID] = []repository.RelaySlotRecord{mine, other, free}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	// (a) Pemanggil (u-host): miliknya sendiri disembunyikan → 2 dari 3
	// (porsi u-other + porsi tanpa pemegang).
	page, meta, summary, err := svc.RelaySlots(ctx, groupID, "u-host", pagParams(20, 1), RelaySlotsOptions{Status: "open"})
	if err != nil {
		t.Fatalf("RelaySlots open (u-host): %v", err)
	}
	if len(page) != 2 || meta.TotalItems != 2 {
		t.Fatalf("daftar open u-host = %d/%d, mau 2/2", len(page), meta.TotalItems)
	}
	if summary.OpenSlots != 2 {
		t.Fatalf("summary.openSlots = %d, mau 2 (viewer-aware, bukan total grup 3)", summary.OpenSlots)
	}
	if summary.TotalSlots != 3 {
		t.Fatalf("summary.totalSlots = %d, mau 3 (ini tetap angka grup)", summary.TotalSlots)
	}

	detail, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail (u-host): %v", err)
	}
	if detail.OpenRelayCount != 2 {
		t.Fatalf("openRelayCount (u-host) = %d, mau 2 (yang bisa kubantu)", detail.OpenRelayCount)
	}

	// (b) Anggota lain (u-other): miliknya sendiri disembunyikan → juga 2
	// (porsi u-host + porsi tanpa pemegang), dan tetap konsisten di tiga tempat.
	otherPage, otherMeta, otherSummary, err := svc.RelaySlots(ctx, groupID, "u-other", pagParams(20, 1), RelaySlotsOptions{Status: "open"})
	if err != nil {
		t.Fatalf("RelaySlots open (u-other): %v", err)
	}
	if len(otherPage) != 2 || otherMeta.TotalItems != 2 {
		t.Fatalf("daftar open u-other = %d/%d, mau 2/2", len(otherPage), otherMeta.TotalItems)
	}
	if otherSummary.OpenSlots != 2 {
		t.Fatalf("summary.openSlots (u-other) = %d, mau 2", otherSummary.OpenSlots)
	}
	// Porsi lampau milik u-host HARUS tampil untuk u-other (bisa ia bantu).
	var sawMine bool
	for _, s := range otherPage {
		if s.ID == mine.ID {
			sawMine = true
		}
		if s.ID == other.ID {
			t.Fatalf("porsi lampau milik u-other sendiri harusnya disembunyikan dari dirinya")
		}
	}
	if !sawMine {
		t.Fatalf("porsi lampau u-host harus tampil untuk u-other (bisa dibantu)")
	}

	otherDetail, err := svc.Detail(ctx, groupID, "u-other")
	if err != nil {
		t.Fatalf("Detail (u-other): %v", err)
	}
	if otherDetail.OpenRelayCount != 2 {
		t.Fatalf("openRelayCount (u-other) = %d, mau 2", otherDetail.OpenRelayCount)
	}
}

// TestDetail_CanRegenerateRelay mengunci flag tombol "Susun ulang": true HANYA
// saat pemanggil host, grup berjalan, dan ada porsi terbuka di hari-hari
// mendatang (cermin hasOpenFutureSlot → RegenerateRelay benar-benar bekerja).
func TestDetail_CanRegenerateRelay(t *testing.T) {
	ctx := context.Background()

	// Porsi terbuka BESOK (masa depan) → syarat terpenuhi.
	t.Run("host dengan open besok -> true", func(t *testing.T) {
		svc, store := newTestService(entitlement.TierFree)
		groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
		rec := slot(groupID, 2, day(2026, 9, 13), 1, 1, 1, 100, grouventity.RelaySlotMissed, "")
		rec.OpenForRelay = true
		store.slots[groupID] = []repository.RelaySlotRecord{rec}
		g := store.groups[groupID]
		g.IsStarted = true
		store.groups[groupID] = g

		detail, err := svc.Detail(ctx, groupID, "u-host")
		if err != nil {
			t.Fatalf("Detail: %v", err)
		}
		if !detail.CanRegenerateRelay {
			t.Fatal("canRegenerateRelay harus true (host + open besok)")
		}
	})

	// Porsi terbuka hanya HARI INI → bukan masa depan → false.
	t.Run("open hanya hari ini -> false", func(t *testing.T) {
		svc, store := newTestService(entitlement.TierFree)
		groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
		rec := slot(groupID, 1, day(2026, 9, 12), 1, 1, 1, 100, grouventity.RelaySlotMissed, "")
		rec.OpenForRelay = true
		store.slots[groupID] = []repository.RelaySlotRecord{rec}
		g := store.groups[groupID]
		g.IsStarted = true
		store.groups[groupID] = g

		detail, err := svc.Detail(ctx, groupID, "u-host")
		if err != nil {
			t.Fatalf("Detail: %v", err)
		}
		if detail.CanRegenerateRelay {
			t.Fatal("canRegenerateRelay harus false: open hari ini bukan 'masa depan'")
		}
	})

	// Tanpa porsi terbuka sama sekali → false.
	t.Run("tanpa open -> false", func(t *testing.T) {
		svc, store := newTestService(entitlement.TierFree)
		groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
		store.slots[groupID] = []repository.RelaySlotRecord{
			slot(groupID, 2, day(2026, 9, 13), 1, 1, 1, 100, grouventity.RelaySlotScheduled, "u-host"),
		}
		g := store.groups[groupID]
		g.IsStarted = true
		store.groups[groupID] = g

		detail, err := svc.Detail(ctx, groupID, "u-host")
		if err != nil {
			t.Fatalf("Detail: %v", err)
		}
		if detail.CanRegenerateRelay {
			t.Fatal("canRegenerateRelay harus false tanpa porsi terbuka")
		}
	})

	// Anggota biasa dengan kondisi sama → selalu false (bukan host).
	t.Run("anggota biasa -> false", func(t *testing.T) {
		svc, store := newTestService(entitlement.TierFree)
		groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
		store.members[groupID] = append(store.members[groupID], repository.MemberRow{
			UserID:           "u-plain",
			Role:             grouventity.MemberRoleMember,
			MembershipStatus: grouventity.MembershipActive,
			JoinedAt:         time.Now(),
			Name:             "u-plain",
		})
		rec := slot(groupID, 2, day(2026, 9, 13), 1, 1, 1, 100, grouventity.RelaySlotMissed, "")
		rec.OpenForRelay = true
		store.slots[groupID] = []repository.RelaySlotRecord{rec}
		g := store.groups[groupID]
		g.IsStarted = true
		store.groups[groupID] = g

		detail, err := svc.Detail(ctx, groupID, "u-plain")
		if err != nil {
			t.Fatalf("Detail: %v", err)
		}
		if detail.CanRegenerateRelay {
			t.Fatal("canRegenerateRelay harus false untuk non-host")
		}
	})

	// Lobby (belum berjalan) → false, walau host.
	t.Run("lobby -> false", func(t *testing.T) {
		svc, store := newTestService(entitlement.TierFree)
		groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

		detail, err := svc.Detail(ctx, groupID, "u-host")
		if err != nil {
			t.Fatalf("Detail: %v", err)
		}
		if detail.CanRegenerateRelay {
			t.Fatal("canRegenerateRelay harus false saat lobby (belum berjalan)")
		}
	})
}
func TestRelaySlots_SortNewest(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 12), 1, 1, 1, 100, grouventity.RelaySlotScheduled, "u-host"),
		slot(groupID, 2, day(2026, 9, 13), 1, 101, 1, 200, grouventity.RelaySlotScheduled, "u-host"),
		slot(groupID, 3, day(2026, 9, 14), 1, 201, 1, 300, grouventity.RelaySlotScheduled, "u-host"),
	}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	// Default: terlama → terbaru.
	oldest, _, _, err := svc.RelaySlots(ctx, groupID, "u-host", pagParams(20, 1), RelaySlotsOptions{})
	if err != nil {
		t.Fatalf("RelaySlots (oldest): %v", err)
	}
	if len(oldest) != 3 || oldest[0].DayNumber != 1 || oldest[2].DayNumber != 3 {
		t.Fatalf("default harus terlama → terbaru, dapat %+v", oldest)
	}

	// newest: terbaru → terlama.
	newest, _, _, err := svc.RelaySlots(ctx, groupID, "u-host", pagParams(20, 1), RelaySlotsOptions{NewestFirst: true})
	if err != nil {
		t.Fatalf("RelaySlots (newest): %v", err)
	}
	if len(newest) != 3 || newest[0].DayNumber != 3 || newest[2].DayNumber != 1 {
		t.Fatalf("newest harus terbaru → terlama, dapat %+v", newest)
	}
}

// TestRelaySlots_TodayFilter memastikan Today menyaring tepat tanggal hari ini
// dalam zona host (clock test = 2026-09-12, TZ grup UTC).
func TestRelaySlots_TodayFilter(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 11), 1, 1, 1, 100, grouventity.RelaySlotDone, "u-host"),
		slot(groupID, 2, day(2026, 9, 12), 1, 101, 1, 200, grouventity.RelaySlotScheduled, "u-host"),
		slot(groupID, 3, day(2026, 9, 13), 1, 201, 1, 300, grouventity.RelaySlotScheduled, "u-host"),
	}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	slots, _, _, err := svc.RelaySlots(ctx, groupID, "u-host", pagParams(20, 1), RelaySlotsOptions{Today: true})
	if err != nil {
		t.Fatalf("RelaySlots: %v", err)
	}
	if len(slots) != 1 || slots[0].Date != "2026-09-12" {
		t.Fatalf("filter today = %+v, mau hanya porsi 2026-09-12", slots)
	}
}

// TestRelaySlots_TodayCombinesWithMine memastikan filter hari ini & bagian saya
// bisa digabung (AND).
func TestRelaySlots_TodayCombinesWithMine(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 12), 1, 1, 1, 100, grouventity.RelaySlotScheduled, "u-other"),
		slot(groupID, 2, day(2026, 9, 12), 1, 101, 1, 200, grouventity.RelaySlotScheduled, "u-host"),
		slot(groupID, 3, day(2026, 9, 13), 1, 201, 1, 300, grouventity.RelaySlotScheduled, "u-host"),
	}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	slots, _, _, err := svc.RelaySlots(ctx, groupID, "u-host", pagParams(20, 1), RelaySlotsOptions{Today: true, Mine: true})
	if err != nil {
		t.Fatalf("RelaySlots: %v", err)
	}
	if len(slots) != 1 || !slots[0].IsMe || slots[0].Date != "2026-09-12" {
		t.Fatalf("today+mine = %+v, mau hanya porsi hari ini milik pemanggil", slots)
	}
}

// TestTakeSlot_SettlesDeadlinesBeforeClaim memastikan porsi lewat hari giliran
// dibuka saat Take dipanggil, lalu bisa diklaim pada panggilan yang sama.
func TestTakeSlot_SettlesDeadlinesBeforeClaim(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	// Porsi kemarin yang belum diambil & belum terbuka (scheduled, tanpa pemegang).
	past := slot(groupID, 1, day(2026, 9, 10), 1, 1, 1, 100, grouventity.RelaySlotScheduled, "")
	store.slots[groupID] = []repository.RelaySlotRecord{past}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	if _, err := svc.TakeSlot(ctx, groupID, past.ID, "u-host"); err != nil {
		t.Fatalf("TakeSlot harus membuka tenggat lalu mengklaim: %v", err)
	}
}

// TestTakeSlot_UnknownSlot memastikan porsi tak ada → GROUP_NOT_FOUND.
func TestTakeSlot_UnknownSlot(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	_, err := svc.TakeSlot(context.Background(), groupID, "slot-tidak-ada", "u-host")
	if err == nil {
		t.Fatal("porsi tak ada harus error")
	}
}

// sessionSummary mengisi SEMUA porsi (termasuk milik orang lain), berbeda dari
// resumeFrom yang hanya porsi pemanggil. Ringkasan menggambarkan porsi sebagai
// unit bacaan bersama, bukan aktivitas pribadi pemanggil.
func TestDetail_SessionSummaryForAllSlots(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 12), 2, 1, 2, 20, grouventity.RelaySlotTaken, "u-host"),
		slot(groupID, 2, day(2026, 9, 13), 2, 21, 2, 40, grouventity.RelaySlotTaken, "u-other"),
		slot(groupID, 3, day(2026, 9, 14), 2, 41, 2, 60, grouventity.RelaySlotScheduled, "u-host"),
	}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-other", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, Name: "u-other",
		ProgressVisible: true,
	})

	ownID := store.slots[groupID][0].ID
	otherID := store.slots[groupID][1].ID
	store.sessions[groupID] = []repository.SessionRecord{
		{ID: "s-own", GroupID: groupID, SlotID: ownID, Start: ptrVerse(verse(2, 1)), End: ptrVerse(verse(2, 10)), DurationSeconds: 300},
		// Porsi orang lain PUNYA riwayat → ringkasannya harus terisi.
		{ID: "s-other", GroupID: groupID, SlotID: otherID, Start: ptrVerse(verse(2, 21)), End: ptrVerse(verse(2, 30)), DurationSeconds: 200},
	}

	detail, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}

	byID := map[string]grouventity.RelaySlot{}
	for _, s := range detail.RelaySlots {
		byID[s.ID] = s
	}
	for _, s := range detail.MySlots {
		byID[s.ID] = s
	}

	// Porsi sendiri (hari ini) ada di mySlots: ringkasan terisi, dan
	// resumePosition ikut terisi karena porsi ini milik pemanggil.
	own := byID[ownID]
	if own.SessionSummary == nil || own.SessionSummary.SessionCount != 1 || own.SessionSummary.TotalDuration.Seconds != 300 {
		t.Fatalf("ringkasan porsi sendiri salah: %+v", own.SessionSummary)
	}
	if own.SessionSummary.ResumePosition == nil || own.SessionSummary.ResumePosition.Verse != 11 {
		t.Fatalf("resumePosition porsi sendiri = %+v, mau Al-Baqarah 11", own.SessionSummary.ResumePosition)
	}

	// Porsi ORANG LAIN: ringkasan harus tetap terisi (inilah bedanya dari resumeFrom),
	// tetapi resumePosition-nya null — posisi lanjut bacaan orang lain tak boleh bocor
	// (BR-GROUP-1), sepola dengan resumeFrom.
	other := byID[otherID]
	if other.SessionSummary == nil || other.SessionSummary.SessionCount != 1 {
		t.Fatalf("ringkasan porsi orang lain harus terisi: %+v", other.SessionSummary)
	}
	if other.SessionSummary.ResumePosition != nil {
		t.Fatalf("resumePosition porsi orang lain harus null, dapat %+v", other.SessionSummary.ResumePosition)
	}
	if other.ResumeFrom != nil {
		t.Fatalf("resumeFrom porsi orang lain harus tetap null: %+v", other.ResumeFrom)
	}

	// Porsi tanpa sesi: ringkasan null.
	if sched := byID[store.slots[groupID][2].ID]; sched.SessionSummary != nil {
		t.Fatalf("porsi tanpa sesi harus null, dapat %+v", sched.SessionSummary)
	}
}

// Porsi yang sudah di-relay: ringkasan menjumlahkan sesi SELURUH pemegang
// (A lalu B), sesuai sifat estafet — porsi = satu unit bacaan bersama.
func TestDetail_SessionSummaryAggregatesAcrossHolders(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	// Porsi kini dipegang B (u-other), tapi dulu dibaca A (u-host).
	rec := slot(groupID, 1, day(2026, 9, 12), 2, 1, 2, 20, grouventity.RelaySlotTaken, "u-other")
	store.slots[groupID] = []repository.RelaySlotRecord{rec}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-other", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, Name: "u-other",
		ProgressVisible: true,
	})

	// Dua sesi milik A, satu sesi milik B — semuanya pada porsi yang sama.
	store.sessions[groupID] = []repository.SessionRecord{
		{ID: "a-1", GroupID: groupID, SlotID: rec.ID, Start: ptrVerse(verse(2, 1)), End: ptrVerse(verse(2, 5)), DurationSeconds: 100},
		{ID: "a-2", GroupID: groupID, SlotID: rec.ID, Start: ptrVerse(verse(2, 6)), End: ptrVerse(verse(2, 10)), DurationSeconds: 150},
		{ID: "b-1", GroupID: groupID, SlotID: rec.ID, Start: ptrVerse(verse(2, 11)), End: ptrVerse(verse(2, 15)), DurationSeconds: 250},
	}

	detail, err := svc.Detail(ctx, groupID, "u-host")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}

	var target *grouventity.RelaySlot
	for i := range detail.RelaySlots {
		if detail.RelaySlots[i].ID == rec.ID {
			target = &detail.RelaySlots[i]
		}
	}
	if target == nil {
		t.Fatal("porsi tak ditemukan di payload")
	}
	if target.SessionSummary == nil {
		t.Fatal("ringkasan harus terisi")
	}
	if target.SessionSummary.SessionCount != 3 || target.SessionSummary.TotalDuration.Seconds != 500 {
		t.Fatalf("ringkasan = %+v, mau 3 sesi / 500 detik (A2 + B1)", target.SessionSummary)
	}
	if target.SessionSummary.LastReadPosition == nil || target.SessionSummary.LastReadPosition.Verse != 15 {
		t.Fatalf("posisi terakhir = %+v, mau Al-Baqarah 15", target.SessionSummary.LastReadPosition)
	}
}

// TestDetail_SessionSummaryNoNPlusOne mengunci pola batching sessionReader:
// ringkasan sesi dikumpulkan dengan SATU query per request (FindByGroup), lalu
// dibagi per porsi di memori — bukan satu query per porsi.
//
// Ini penting karena sessionSummary kini diisi untuk SEMUA porsi di papan. Kalau
// suatu saat ada yang "mengoptimalkan" dengan FindBySlot per porsi, biayanya
// tumbuh mengikuti jumlah baris per halaman dan test ini gagal.
func TestDetail_SessionSummaryNoNPlusOne(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	const slotCount = 20

	slots := make([]repository.RelaySlotRecord, 0, slotCount)
	sessions := make([]repository.SessionRecord, 0, slotCount*3)
	for i := 0; i < slotCount; i++ {
		// Ayat bergeser per porsi agar rentangnya sah & tak bertumpuk.
		startAyah := 1 + i*2
		rec := slot(groupID, i+1, day(2026, 10, 6).AddDate(0, 0, i), 2, startAyah, 2, startAyah+1,
			grouventity.RelaySlotTaken, "u-host")
		slots = append(slots, rec)

		// Tiga sesi per porsi: 60 baris total. Kalau ada N+1, count-nya meledak.
		for j := 0; j < 3; j++ {
			sessions = append(sessions, repository.SessionRecord{
				ID: fmt.Sprintf("s-%d-%d", i, j), GroupID: groupID, SlotID: rec.ID,
				Start: ptrVerse(verse(2, startAyah)), End: ptrVerse(verse(2, startAyah+1)),
				DurationSeconds: 60,
			})
		}
	}
	store.slots[groupID] = slots
	store.sessions[groupID] = sessions
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	store.resetReadCalls()

	if _, err := svc.Detail(ctx, groupID, "u-host"); err != nil {
		t.Fatalf("Detail: %v", err)
	}

	// TEPAT satu, berapa pun jumlah porsi & sesinya. Detail memanggil reader
	// dari beberapa jalur (relaySlots, mySlots, …), tetapi semuanya berbagi satu
	// sessionReader sehingga sesi grup hanya ditarik sekali.
	if got := store.readCall("FindByGroup"); got != 1 {
		t.Fatalf("FindByGroup dipanggil %d kali untuk %d porsi, mau tepat 1 — ada N+1", got, slotCount)
	}
}

// TestRelaySlotsPaged_SessionSummaryNoNPlusOne mengunci hal yang sama untuk
// papan giliran berpaginasi (§3.20.4): biaya ringkasan sesi tetap datar terhadap
// jumlah baris per halaman.
func TestRelaySlotsPaged_SessionSummaryNoNPlusOne(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	const slotCount = 20

	slots := make([]repository.RelaySlotRecord, 0, slotCount)
	sessions := make([]repository.SessionRecord, 0, slotCount)
	for i := 0; i < slotCount; i++ {
		startAyah := 1 + i*2
		rec := slot(groupID, i+1, day(2026, 10, 6), 2, startAyah, 2, startAyah+1,
			grouventity.RelaySlotTaken, "u-host")
		slots = append(slots, rec)
		sessions = append(sessions, repository.SessionRecord{
			ID: fmt.Sprintf("p-%d", i), GroupID: groupID, SlotID: rec.ID,
			Start: ptrVerse(verse(2, startAyah)), End: ptrVerse(verse(2, startAyah+1)),
			DurationSeconds: 120,
		})
	}
	store.slots[groupID] = slots
	store.sessions[groupID] = sessions
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	store.resetReadCalls()

	if _, _, _, err := svc.RelaySlots(ctx, groupID, "u-host", pagination.Params{Page: 1, Limit: slotCount}, RelaySlotsOptions{}); err != nil {
		t.Fatalf("RelaySlots: %v", err)
	}

	if got := store.readCall("FindByGroup"); got != 1 {
		t.Fatalf("FindByGroup dipanggil %d kali untuk halaman %d porsi, mau tepat 1 — ada N+1", got, slotCount)
	}
}

// TestDetail_RosterProgressFromHeldPortions mengunci cacat: progressPercent di
// roster Detail & /groups/me dulu SELALU null karena buildGroup memanggil
// buildMember(m, v, nil). Sekarang dihitung dari porsi yang dipegang anggota
// (done ÷ total), sama seperti analytics.
func TestDetail_RosterProgressFromHeldPortions(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	// u-host: 1 porsi tuntas → 100%. u-other: 4 porsi, 1 tuntas → 25%.
	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 12), 1, 1, 1, 20, grouventity.RelaySlotDone, "u-host"),
		slot(groupID, 2, day(2026, 9, 12), 1, 21, 1, 40, grouventity.RelaySlotDone, "u-other"),
		slot(groupID, 3, day(2026, 9, 13), 1, 41, 1, 60, grouventity.RelaySlotTaken, "u-other"),
		slot(groupID, 4, day(2026, 9, 14), 1, 61, 1, 80, grouventity.RelaySlotScheduled, "u-other"),
		slot(groupID, 5, day(2026, 9, 15), 1, 81, 1, 100, grouventity.RelaySlotScheduled, "u-other"),
	}
	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g
	store.users["u-other"] = "u-other"
	// Kedua anggota memberi consent agar angka terlihat antar-anggota biasa.
	hostRow := store.members[groupID][0]
	hostRow.ProgressVisible = true
	store.members[groupID][0] = hostRow
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-other", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, Name: "u-other",
		ProgressVisible: true,
	})

	detail, err := svc.Detail(ctx, groupID, "u-other")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	assertMemberProgress(t, detail.Group.Members, "u-host", 100)
	assertMemberProgress(t, detail.Group.Members, "u-other", 25)

	// /groups/me memakai jalur groupViewFor — harus membawa progres yang sama.
	me, err := svc.Me(ctx, "u-other")
	if err != nil {
		t.Fatalf("Me: %v", err)
	}
	if me.Group == nil {
		t.Fatal("Me harus mengembalikan grup")
	}
	assertMemberProgress(t, me.Group.Members, "u-other", 25)
}
