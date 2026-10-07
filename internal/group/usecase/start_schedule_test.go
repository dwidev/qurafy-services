package usecase

import (
	"context"
	"testing"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
)

// TestCreateGroup_ScheduledStartLocksGroup memastikan startDate ke depan
// tersimpan apa adanya dan grup tampil terkunci (isStartLocked true).
func TestCreateGroup_ScheduledStartLocksGroup(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host",
		Name:       "Khatam",
		Mode:       "estafet",
		StartDate:  day(2026, 9, 20),
		TargetDate: day(2026, 10, 6),
		Timezone:   "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	if group.StartDate != "2026-09-20" {
		t.Fatalf("startDate = %q, mau 2026-09-20", group.StartDate)
	}
	if !group.IsStartLocked {
		t.Fatal("grup berjadwal depan harus terkunci")
	}
	if group.IsStarted {
		t.Fatal("grup berjadwal depan belum berjalan")
	}
}

// TestCreateGroup_StartTodayNotLocked memastikan startDate = hari ini (atau
// kosong) tetap bisa dimulai kapan saja — perilaku lama tak berubah.
func TestCreateGroup_StartTodayNotLocked(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host",
		Name:       "Khatam",
		Mode:       "estafet",
		TargetDate: day(2026, 10, 6),
		Timezone:   "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	if group.StartDate != "2026-09-12" {
		t.Fatalf("startDate default = %q, mau hari ini 2026-09-12", group.StartDate)
	}
	if group.IsStartLocked {
		t.Fatal("grup yang mulai hari ini tidak boleh terkunci")
	}
}

// TestCreateGroup_RejectsPastStartDate memastikan startDate lampau ditolak.
func TestCreateGroup_RejectsPastStartDate(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)
	ctx := context.Background()

	_, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host",
		Name:       "Khatam",
		Mode:       "estafet",
		StartDate:  day(2026, 9, 10), // sebelum clock 09-12
		TargetDate: day(2026, 10, 6),
		Timezone:   "UTC",
	})
	if code := apperror.As(err).Code; code != "GROUP_START_DATE_INVALID" {
		t.Fatalf("err = %v (code %s), mau GROUP_START_DATE_INVALID", err, code)
	}
}

// TestCreateGroup_RejectsStartAfterTarget memastikan startDate harus lebih awal
// dari targetDate.
func TestCreateGroup_RejectsStartAfterTarget(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)
	ctx := context.Background()

	_, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host",
		Name:       "Khatam",
		Mode:       "estafet",
		StartDate:  day(2026, 10, 6), // == target → tak ada hari
		TargetDate: day(2026, 10, 6),
		Timezone:   "UTC",
	})
	if code := apperror.As(err).Code; code != "GROUP_TARGET_DATE_INVALID" {
		t.Fatalf("err = %v (code %s), mau GROUP_TARGET_DATE_INVALID", err, code)
	}
}

// TestStart_ManualBeforeScheduleLocked memastikan host tak boleh memulai lebih
// awal saat grup berjadwal depan.
func TestStart_ManualBeforeScheduleLocked(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	rec := store.groups[groupID]
	rec.StartDate = day(2026, 9, 20) // di depan clock 09-12
	store.groups[groupID] = rec

	_, err := svc.Start(ctx, groupID, "u-host", StartOptions{})
	if code := apperror.As(err).Code; code != "GROUP_START_LOCKED" {
		t.Fatalf("err = %v (code %s), mau GROUP_START_LOCKED", err, code)
	}
	if store.groups[groupID].IsStarted {
		t.Fatal("grup terkunci tidak boleh berjalan")
	}
}

// TestStart_StartNowUnlocksScheduled memastikan host boleh membatalkan jadwal
// lewat StartNow: grup mulai sekarang, porsi dibuat, start_date digeser ke hari
// ini, dan kunci dilepas.
func TestStart_StartNowUnlocksScheduled(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	rec := store.groups[groupID]
	rec.StartDate = day(2026, 9, 20) // di depan clock 09-12
	store.groups[groupID] = rec

	group, err := svc.Start(ctx, groupID, "u-host", StartOptions{StartNow: true})
	if err != nil {
		t.Fatalf("Start(startNow): %v", err)
	}
	if !group.IsStarted {
		t.Fatal("grup harus berjalan setelah startNow")
	}
	if group.IsStartLocked {
		t.Fatal("kunci harus lepas setelah startNow")
	}
	if len(store.slots[groupID]) == 0 {
		t.Fatal("startNow harus membagi porsi")
	}
	// start_date digeser ke hari ini (clock 2026-09-12), bukan tetap 09-20.
	if got := store.groups[groupID].StartDate; !got.Equal(day(2026, 9, 12)) {
		t.Fatalf("start_date = %v, mau hari ini 2026-09-12", got)
	}
}

// TestStart_StartNowStillRejectsPending memastikan startNow TIDAK sekaligus
// mengabaikan pending: host tetap harus memutuskan lewat force.
func TestStart_StartNowStillRejectsPending(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	rec := store.groups[groupID]
	rec.StartDate = day(2026, 9, 20) // terkunci
	store.groups[groupID] = rec
	addPending(t, store, groupID, "u-b", "Budi")

	_, err := svc.Start(ctx, groupID, "u-host", StartOptions{StartNow: true})
	if code := apperror.As(err).Code; code != "GROUP_MEMBERS_PENDING" {
		t.Fatalf("err = %v (code %s), mau GROUP_MEMBERS_PENDING", err, code)
	}
	if store.groups[groupID].IsStarted {
		t.Fatal("grup tidak boleh jalan saat masih ada pending")
	}
}

// TestStart_StartNowForceUnlocksAndDrops memastikan StartNow + Force membuka
// kunci DAN menjatuhkan pending dalam satu panggilan.
func TestStart_StartNowForceUnlocksAndDrops(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	rec := store.groups[groupID]
	rec.StartDate = day(2026, 9, 20) // terkunci
	store.groups[groupID] = rec
	addPending(t, store, groupID, "u-b", "Budi")

	group, err := svc.Start(ctx, groupID, "u-host", StartOptions{StartNow: true, Force: true})
	if err != nil {
		t.Fatalf("Start(startNow+force): %v", err)
	}
	if !group.IsStarted {
		t.Fatal("grup harus berjalan")
	}
	for _, row := range store.members[groupID] {
		if row.UserID == "u-b" {
			t.Fatalf("pending u-b harus dihapus, masih ada: %+v", row)
		}
	}
}

// TestStart_StartNowWithoutLockIsNormalStart memastikan startNow pada grup TIDAK
// terkunci setara start biasa (diabaikan, bukan error).
func TestStart_StartNowWithoutLockIsNormalStart(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	// StartDate = hari ini (clock 09-12) → tidak terkunci.
	group, err := svc.Start(ctx, groupID, "u-host", StartOptions{StartNow: true})
	if err != nil {
		t.Fatalf("Start(startNow) tanpa kunci: %v", err)
	}
	if !group.IsStarted {
		t.Fatal("grup harus berjalan seperti start biasa")
	}
}

// TestStart_StartNowAfterScheduleIsIdempotent memastikan startNow pada grup yang
// sudah berjalan ditolak sebagai sudah mulai (bukan membuat porsi ganda).
func TestStart_StartNowAfterScheduleIsIdempotent(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	rec := store.groups[groupID]
	rec.StartDate = day(2026, 9, 20) // terkunci
	store.groups[groupID] = rec

	if _, err := svc.Start(ctx, groupID, "u-host", StartOptions{StartNow: true}); err != nil {
		t.Fatalf("Start pertama: %v", err)
	}
	slotCount := len(store.slots[groupID])

	_, err := svc.Start(ctx, groupID, "u-host", StartOptions{StartNow: true})
	if code := apperror.As(err).Code; code != "GROUP_ALREADY_STARTED" {
		t.Fatalf("err = %v (code %s), mau GROUP_ALREADY_STARTED", err, code)
	}
	if len(store.slots[groupID]) != slotCount {
		t.Fatal("porsi tidak boleh dibuat ulang")
	}
}

// TestStart_AutoWhenScheduleArrivesMenjalankanAutoStart memastikan grup berjadwal
// mulai otomatis saat tanggalnya tiba, terpicu MALAS lewat jalur baca (Me).
func TestStart_AutoWhenScheduleArrives(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	rec := store.groups[groupID]
	rec.StartDate = day(2026, 9, 10) // sudah lewat clock 09-12 → due
	store.groups[groupID] = rec

	view, err := svc.Me(ctx, "u-host")
	if err != nil {
		t.Fatalf("Me: %v", err)
	}
	if view.Group == nil || !view.Group.IsStarted {
		t.Fatalf("grup harus berjalan otomatis: %+v", view.Group)
	}
	if view.Group.IsStartLocked {
		t.Fatal("setelah jalan, isStartLocked harus false")
	}
	if !store.groups[groupID].IsStarted {
		t.Fatal("store harus mencatat grup berjalan")
	}
	if len(store.slots[groupID]) == 0 {
		t.Fatal("auto-start harus membagi porsi")
	}
}

// TestStart_AutoDoesNotDropPending memastikan auto-start TIDAK menjatuhkan
// anggota pending — mereka tetap ada (tanpa porsi). Hanya host yang boleh
// force-drop manual.
func TestStart_AutoDoesNotDropPending(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	rec := store.groups[groupID]
	rec.StartDate = day(2026, 9, 10) // due
	store.groups[groupID] = rec
	addPending(t, store, groupID, "u-b", "Budi")

	if _, err := svc.Me(ctx, "u-host"); err != nil {
		t.Fatalf("Me: %v", err)
	}

	found := false
	for _, row := range store.members[groupID] {
		if row.UserID == "u-b" && row.MembershipStatus == grouventity.MembershipPending {
			found = true
		}
	}
	if !found {
		t.Fatal("anggota pending harus TETAP ada setelah auto-start")
	}
	// Dan tak dapat porsi.
	for _, s := range store.slots[groupID] {
		if s.AssigneeID != nil && *s.AssigneeID == "u-b" {
			t.Fatalf("pending u-b tidak boleh dapat porsi %s", s.ID)
		}
	}
}

// TestStart_AutoNotBeforeSchedule memastikan grup belum jalan sebelum tanggal.
func TestStart_AutoNotBeforeSchedule(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	rec := store.groups[groupID]
	rec.StartDate = day(2026, 9, 20) // masih di depan
	store.groups[groupID] = rec

	view, err := svc.Me(ctx, "u-host")
	if err != nil {
		t.Fatalf("Me: %v", err)
	}
	if view.Group.IsStarted {
		t.Fatal("grup belum boleh berjalan sebelum tanggal")
	}
	if len(store.slots[groupID]) != 0 {
		t.Fatal("belum ada porsi sebelum tanggal")
	}
}

// TestStart_AutoThenManualIsIdempotent memastikan Start manual setelah auto-start
// ditolak sebagai sudah berjalan (bukan membuat porsi ganda).
func TestStart_AutoThenManualIsIdempotent(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))

	rec := store.groups[groupID]
	rec.StartDate = day(2026, 9, 10) // due
	store.groups[groupID] = rec

	if _, err := svc.Me(ctx, "u-host"); err != nil {
		t.Fatalf("Me: %v", err)
	}
	slotCount := len(store.slots[groupID])

	_, err := svc.Start(ctx, groupID, "u-host", StartOptions{})
	if code := apperror.As(err).Code; code != "GROUP_ALREADY_STARTED" {
		t.Fatalf("err = %v (code %s), mau GROUP_ALREADY_STARTED", err, code)
	}
	if len(store.slots[groupID]) != slotCount {
		t.Fatal("porsi tidak boleh dibuat ulang")
	}
}
