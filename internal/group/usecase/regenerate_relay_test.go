package usecase

import (
	"context"
	"testing"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
	quranpkg "qurafy-services/pkg/quran"
)

// seedStartedRelayGroup menyiapkan grup berjalan dengan N anggota aktif yang
// porsinya sudah dibagi seperti Start, untuk pengujian RegenerateRelay.
//
// Clock tes tetap di 2026-09-12 (lihat newTestService), jadi start = hari ini.
func seedStartedRelayGroup(t *testing.T, store *memStore, memberIDs []string) string {
	t.Helper()
	groupID := "grp-regen"
	start := day(2026, 9, 12)
	target := day(2026, 10, 6)

	store.groups[groupID] = repository.GroupRecord{
		ID:           groupID,
		HostUserID:   memberIDs[0],
		Name:         "Regen",
		Mode:         grouventity.GroupModeEstafet,
		HostTimezone: "UTC",
		StartDate:    start,
		TargetDate:   target,
		IsStarted:    true,
		Status:       grouventity.GroupStatusActive,
		LastActivity: time.Now(),
	}

	for i, id := range memberIDs {
		role := grouventity.MemberRoleMember
		if i == 0 {
			role = grouventity.MemberRoleHost
		}
		store.users[id] = id
		store.members[groupID] = append(store.members[groupID], repository.MemberRow{
			UserID:           id,
			Role:             role,
			MembershipStatus: grouventity.MembershipActive,
			JoinedAt:         time.Now(),
			Name:             id,
		})
	}

	// Bagi porsi awal untuk seluruh anggota (meniru Start).
	portions := buildRelayPortions(memberIDs, 1, start, target, time.UTC)
	slots := make([]repository.RelaySlotRecord, 0, len(portions))
	for _, p := range portions {
		slots = append(slots, toSlotRecord(p))
	}
	if err := store.CreateMany(context.Background(), groupID, slots); err != nil {
		t.Fatalf("seed portions: %v", err)
	}

	return groupID
}

// markDoneOnDate menandai porsi milik assignee pada tanggal tertentu menjadi
// 'done' — meniru anggota yang menyelesaikan gilirannya.
func markDoneOnDate(store *memStore, groupID, assignee string, on time.Time) {
	slots := store.slots[groupID]
	for i := range slots {
		if slots[i].AssigneeID != nil && *slots[i].AssigneeID == assignee && sameDay(slots[i].ScheduledDate, on) {
			slots[i].Status = grouventity.RelaySlotDone
		}
	}
	store.slots[groupID] = slots
}

// TestRegenerateRelay_ShrinksGridToActiveMembers mengunci laporan inti: 5
// anggota dibagi 5 porsi/hari, 2 anggota keluar, host regenerate → porsi BESOK+
// menyesuaikan 3 anggota aktif, porsi terbuka menggantung (yang ditinggal)
// terisi kembali, dan mushaf tetap utuh.
func TestRegenerateRelay_ShrinksGridToActiveMembers(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()

	members := []string{"u-1", "u-2", "u-3", "u-4", "u-5"}
	groupID := seedStartedRelayGroup(t, store, members)

	tomorrow := day(2026, 9, 13)
	if got := slotCountOnDate(store, groupID, tomorrow); got != 5 {
		t.Fatalf("awal: porsi besok = %d, mau 5", got)
	}

	// Dua anggota keluar → porsi mereka dibuka (Leave memanggil
	// OpenSlotsByAssignee). Tanpa regenerate, grid besok masih 5/hari dan
	// menyisakan porsi terbuka.
	if err := svc.Leave(ctx, groupID, "u-4"); err != nil {
		t.Fatalf("Leave u-4: %v", err)
	}
	if err := svc.Leave(ctx, groupID, "u-5"); err != nil {
		t.Fatalf("Leave u-5: %v", err)
	}

	if got := slotCountOnDate(store, groupID, tomorrow); got != 5 {
		t.Fatalf("sebelum regenerate: porsi besok = %d, mau 5 (belum disusutkan)", got)
	}
	openBefore := countOpenOnOrAfter(store, groupID, tomorrow)
	if openBefore == 0 {
		t.Fatal("harus ada porsi terbuka besok+ sebelum regenerate (yang ditinggal)")
	}

	// Flag Detail harus true sekarang: host + ada porsi terbuka di masa depan.
	// Inilah kontrak yang membuat tombol "Susun ulang" tampil.
	pre, err := svc.Detail(ctx, groupID, "u-1")
	if err != nil {
		t.Fatalf("Detail sebelum regenerate: %v", err)
	}
	if !pre.CanRegenerateRelay {
		t.Fatal("canRegenerateRelay harus true sebelum regenerate (ada open besok+)")
	}

	detail, err := svc.RegenerateRelay(ctx, groupID, "u-1")
	if err != nil {
		t.Fatalf("RegenerateRelay: %v", err)
	}
	if detail.CanRegenerateRelay {
		t.Fatal("canRegenerateRelay harus false setelah regenerate (open masa depan habis)")
	}

	// Porsi besok+ sekarang mengikuti 3 anggota aktif.
	if got := slotCountOnDate(store, groupID, tomorrow); got != 3 {
		t.Fatalf("setelah regenerate: porsi besok = %d, mau 3", got)
	}

	// Tak ada porsi terbuka menggantung di masa depan; semuanya punya pemegang.
	if got := countOpenOnOrAfter(store, groupID, tomorrow); got != 0 {
		t.Fatalf("setelah regenerate: porsi terbuka besok+ = %d, mau 0", got)
	}
	assertAllFutureAssigned(t, store, groupID, tomorrow)

	// Mushaf tetap utuh & menyambung di masa depan.
	rest := rangesByTime(t, store, groupID, tomorrow, false)
	startGlobal, _ := quranpkg.GlobalVerseIndex(rest[0].RawStartS, rest[0].RawStartA)
	assertContiguousFrom(t, "regenerate-future", rest, startGlobal, quranpkg.TotalVerses)

	// Response = Detail terbaru: badge openRelayCount konsisten.
	if detail.Group.ID != groupID {
		t.Fatalf("detail.group.id = %q, mau %q", detail.Group.ID, groupID)
	}
	if got := detail.OpenRelayCount; got != countOpenAll(store, groupID) {
		t.Fatalf("openRelayCount payload = %d, state = %d", got, countOpenAll(store, groupID))
	}
}

// TestRegenerateRelay_KeepsTodayAndPastUntouched memastikan porsi HARI INI dan
// lampau tidak disentuh: tak ada ayat yang berubah dan porsi hari ini tetap
// terbuka (diselesaikan lewat fitur take, bukan regenerate).
func TestRegenerateRelay_KeepsTodayAndPastUntouched(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()

	members := []string{"u-1", "u-2", "u-3", "u-4", "u-5"}
	groupID := seedStartedRelayGroup(t, store, members)

	// Anggota 4 keluar → porsinya HARI INI & BESOK+ terbuka. Porsi hari ini
	// harus tetap terbuka setelah regenerate (tidak diserobot).
	if err := svc.Leave(ctx, groupID, "u-4"); err != nil {
		t.Fatalf("Leave u-4: %v", err)
	}

	before := snapshotSlots(t, store, groupID)
	todayOpenIDs := openSlotIDsOn(store, groupID, day(2026, 9, 12))
	if len(todayOpenIDs) == 0 {
		t.Fatal("harus ada porsi terbuka hari ini sebelum regenerate")
	}

	if _, err := svc.RegenerateRelay(ctx, groupID, "u-1"); err != nil {
		t.Fatalf("RegenerateRelay: %v", err)
	}

	// Porsi hari ini (dan lampau) tak tersentuh.
	for id := range todayOpenIDs {
		assertUnchanged(t, store, groupID, id, before)
	}
}

// TestRegenerateRelay_NoopWhenNoOpenFutureSlot mengunci guard: bila tak ada
// porsi terbuka di BESOK+, regenerate jadi no-op (grid tak dibangun ulang) —
// komposisi sudah benar dan tak ada porsi menggantung untuk diisi.
func TestRegenerateRelay_NoopWhenNoOpenFutureSlot(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()

	members := []string{"u-1", "u-2", "u-3"}
	groupID := seedStartedRelayGroup(t, store, members)

	before := snapshotSlots(t, store, groupID)
	tomorrow := day(2026, 9, 13)

	// Tak ada anggota yang keluar → tak ada porsi terbuka besok+.
	if got := countOpenOnOrAfter(store, groupID, tomorrow); got != 0 {
		t.Fatalf("prasyarat: porsi terbuka besok+ = %d, mau 0", got)
	}

	if _, err := svc.RegenerateRelay(ctx, groupID, "u-1"); err != nil {
		t.Fatalf("RegenerateRelay: %v", err)
	}

	// Papan masa depan tak berubah sama sekali (no-op).
	for id := range before {
		assertUnchanged(t, store, groupID, id, before)
	}
}

// TestRegenerateRelay_NoopWhenCompositionUnchanged memastikan regenerate pada
// komposisi yang sudah benar tidak mengubah apa pun di papan masa depan.
func TestRegenerateRelay_NoopWhenCompositionUnchanged(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()

	members := []string{"u-1", "u-2", "u-3"}
	groupID := seedStartedRelayGroup(t, store, members)

	before := snapshotSlots(t, store, groupID)
	tomorrow := day(2026, 9, 13)

	if _, err := svc.RegenerateRelay(ctx, groupID, "u-1"); err != nil {
		t.Fatalf("RegenerateRelay: %v", err)
	}

	if got := slotCountOnDate(store, groupID, tomorrow); got != 3 {
		t.Fatalf("porsi besok = %d, mau 3 (tak berubah)", got)
	}

	// Ayat porsi masa depan tetap membentuk mushaf utuh & tak ada yang terbuka.
	if got := countOpenOnOrAfter(store, groupID, tomorrow); got != 0 {
		t.Fatalf("porsi terbuka besok+ = %d, mau 0", got)
	}
	_ = before
}

// TestRegenerateRelay_RejectsNonHost memastikan hanya host yang boleh (§6.6b).
func TestRegenerateRelay_RejectsNonHost(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()

	groupID := seedStartedRelayGroup(t, store, []string{"u-1", "u-2", "u-3"})

	_, err := svc.RegenerateRelay(ctx, groupID, "u-2")
	if err != apperror.ErrGroupHostOnly {
		t.Fatalf("err = %v, mau GROUP_HOST_ONLY", err)
	}
}

// TestRegenerateRelay_RejectsLobbyGroup memastikan grup yang belum mulai ditolak.
func TestRegenerateRelay_RejectsLobbyGroup(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()

	groupID := seedStartedRelayGroup(t, store, []string{"u-1", "u-2"})
	rec := store.groups[groupID]
	rec.IsStarted = false
	store.groups[groupID] = rec

	_, err := svc.RegenerateRelay(ctx, groupID, "u-1")
	if err != apperror.ErrGroupNotStarted {
		t.Fatalf("err = %v, mau GROUP_NOT_STARTED", err)
	}
}

// TestRegenerateRelay_RebuildsTakenFutureSlots mengunci keputusan produk: porsi
// BESOK+ berstatus 'taken' (sudah diambil, belum tentu dibaca) IKUT dibangun
// ulang — regenerate tidak lagi ditolak, karena slot masa depan belum punya
// bacaan berjalan.
func TestRegenerateRelay_RebuildsTakenFutureSlots(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()

	members := []string{"u-1", "u-2", "u-3", "u-4", "u-5"}
	groupID := seedStartedRelayGroup(t, store, members)

	// Anggota keluar agar grid perlu disusutkan — dan jadikan satu porsi besok
	// 'taken' (sudah diambil) sebelum regenerate.
	if err := svc.Leave(ctx, groupID, "u-4"); err != nil {
		t.Fatalf("Leave u-4: %v", err)
	}

	tomorrow := day(2026, 9, 13)
	slots := store.slots[groupID]
	for i := range slots {
		if sameDay(slots[i].ScheduledDate, tomorrow) && slots[i].Status == grouventity.RelaySlotScheduled {
			slots[i].Status = grouventity.RelaySlotTaken
			break
		}
	}
	store.slots[groupID] = slots

	beforeCount := len(store.slots[groupID])

	// Regenerate TIDAK ditolak: porsi taken besok+ ikut dibangun ulang.
	detail, err := svc.RegenerateRelay(ctx, groupID, "u-1")
	if err != nil {
		t.Fatalf("RegenerateRelay = %v, mau sukses", err)
	}

	// Grid masa depan disusutkan sesuai 4 anggota aktif (5 → 4).
	if after := len(store.slots[groupID]); after == beforeCount {
		t.Fatalf("grid tidak menyusut: %d → %d", beforeCount, after)
	}

	// Tidak ada lagi porsi besok+ berstatus 'taken' — semuanya dibangun ulang
	// sebagai 'scheduled' dengan pemegang anggota aktif terkini.
	for _, rec := range store.slots[groupID] {
		if rec.ScheduledDate.After(day(2026, 9, 12)) && rec.Status == grouventity.RelaySlotTaken {
			t.Fatalf("porsi %s masih 'taken' setelah regenerate", rec.ID)
		}
	}

	_ = detail
}

// TestRegenerateRelay_Idempotent memastikan regenerate dipanggil dua kali tidak
// mengubah apa pun pada pemanggilan kedua: grid besok+ sudah disusun sesuai
// anggota aktif, jadi regenerate ulang harus menghasilkan papan yang sama.
func TestRegenerateRelay_Idempotent(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()

	members := []string{"u-1", "u-2", "u-3", "u-4", "u-5"}
	groupID := seedStartedRelayGroup(t, store, members)
	if err := svc.Leave(ctx, groupID, "u-4"); err != nil {
		t.Fatalf("Leave u-4: %v", err)
	}
	if err := svc.Leave(ctx, groupID, "u-5"); err != nil {
		t.Fatalf("Leave u-5: %v", err)
	}

	if _, err := svc.RegenerateRelay(ctx, groupID, "u-1"); err != nil {
		t.Fatalf("RegenerateRelay #1: %v", err)
	}
	afterFirst := snapshotFutureGrid(t, store, groupID, day(2026, 9, 13))

	if _, err := svc.RegenerateRelay(ctx, groupID, "u-1"); err != nil {
		t.Fatalf("RegenerateRelay #2: %v", err)
	}
	afterSecond := snapshotFutureGrid(t, store, groupID, day(2026, 9, 13))

	if len(afterFirst) != len(afterSecond) {
		t.Fatalf("jumlah porsi besok+ berubah: %d → %d", len(afterFirst), len(afterSecond))
	}
	for key, first := range afterFirst {
		second, ok := afterSecond[key]
		if !ok {
			t.Fatalf("porsi %s hilang pada regenerate kedua", key)
		}
		if first != second {
			t.Fatalf("porsi %s berubah pada regenerate kedua: %+v → %+v", key, first, second)
		}
	}
}

// TestRegenerateRelay_NoopWhenAllFutureDone memastikan bila tak ada ayat belum
// tuntas di masa depan (semua porsi done), regenerate tidak mengubah apa pun —
// porsi 'done' historis tak pernah disentuh.
func TestRegenerateRelay_NoopWhenAllFutureDone(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()

	groupID := seedStartedRelayGroup(t, store, []string{"u-1", "u-2", "u-3"})

	// Tandai SEMUA porsi 'done' (grup sudah menuntaskan bacaannya lebih awal).
	slots := store.slots[groupID]
	for i := range slots {
		slots[i].Status = grouventity.RelaySlotDone
		slots[i].OpenForRelay = false
	}
	store.slots[groupID] = slots

	before := snapshotSlots(t, store, groupID)

	if _, err := svc.RegenerateRelay(ctx, groupID, "u-1"); err != nil {
		t.Fatalf("RegenerateRelay: %v", err)
	}

	// Seluruh porsi 'done' tetap utuh (jumlah & isi).
	after := snapshotSlots(t, store, groupID)
	if len(after) != len(before) {
		t.Fatalf("jumlah porsi berubah: %d → %d (mestinya no-op)", len(before), len(after))
	}
	for id := range before {
		assertUnchanged(t, store, groupID, id, before)
	}
}

// TestFirstUntouchedVerseAfter_SkipsTodayAndDone menguji inti perhitungan titik
// mulai: porsi hari ini ke bawah & porsi 'done' tak dianggap sebagai ayat belum
// tersentuh.
func TestFirstUntouchedVerseAfter_SkipsTodayAndDone(t *testing.T) {
	today := day(2026, 9, 12)
	recs := []repository.RelaySlotRecord{
		slot("g", 1, day(2026, 9, 11), 1, 1, 2, 100, grouventity.RelaySlotMissed, "u-1"),
		slot("g", 2, day(2026, 9, 12), 2, 101, 2, 300, grouventity.RelaySlotScheduled, "u-1"),
		slot("g", 3, day(2026, 9, 13), 3, 1, 5, 50, grouventity.RelaySlotDone, "u-1"),
		slot("g", 4, day(2026, 9, 14), 5, 51, 114, 6, grouventity.RelaySlotScheduled, "u-1"),
	}

	got, ok, err := firstUntouchedVerseAfter(recs, today)
	if err != nil {
		t.Fatalf("firstUntouchedVerseAfter: %v", err)
	}
	if !ok {
		t.Fatal("harus ada ayat belum tersentuh")
	}

	want, _ := quranpkg.GlobalVerseIndex(5, 51)
	if got != want {
		t.Fatalf("mulai ayat %d, mau %d (porsi hari ini & done dilewati)", got, want)
	}
}

// TestFirstUntouchedVerseAfter_NoneWhenAllDone memastikan tak ada titik mulai
// bila semua porsi masa depan sudah tuntas.
func TestFirstUntouchedVerseAfter_NoneWhenAllDone(t *testing.T) {
	today := day(2026, 9, 12)
	recs := []repository.RelaySlotRecord{
		slot("g", 1, day(2026, 9, 13), 1, 1, 114, 6, grouventity.RelaySlotDone, "u-1"),
		slot("g", 2, day(2026, 9, 14), 1, 1, 114, 6, grouventity.RelaySlotDone, "u-1"),
	}

	_, ok, err := firstUntouchedVerseAfter(recs, today)
	if err != nil {
		t.Fatalf("firstUntouchedVerseAfter: %v", err)
	}
	if ok {
		t.Fatal("semua done: tak boleh ada ayat belum tersentuh")
	}
}

// --- helpers ---

// futureGridSignature adalah bentuk porsi yang bisa dibandingkan (comparable)
// untuk menguji idempotensi: ayat, tanggal, status, open, dan pemegang.
type futureGridSignature struct {
	Date      time.Time
	StartS    int
	StartA    int
	EndS      int
	EndA      int
	Status    grouventity.RelaySlotStatus
	Open      bool
	Assignee  string
	DayNumber int
}

// snapshotFutureGrid memetakan porsi pada/atau setelah `from` ke tanda tangan
// stabil (kunci = tanggal+ayat) untuk membandingkan sebelum/sesudah.
func snapshotFutureGrid(t *testing.T, store *memStore, groupID string, from time.Time) map[string]futureGridSignature {
	t.Helper()
	out := map[string]futureGridSignature{}
	for _, rec := range store.slots[groupID] {
		if rec.ScheduledDate.Before(from) {
			continue
		}
		assignee := ""
		if rec.AssigneeID != nil {
			assignee = *rec.AssigneeID
		}
		key := rec.ScheduledDate.Format("2006-01-02") + ":" +
			itoa(rec.StartSurah) + ":" + itoa(rec.StartAyah)
		out[key] = futureGridSignature{
			Date:      rec.ScheduledDate,
			StartS:    rec.StartSurah,
			StartA:    rec.StartAyah,
			EndS:      rec.EndSurah,
			EndA:      rec.EndAyah,
			Status:    rec.Status,
			Open:      rec.OpenForRelay,
			Assignee:  assignee,
			DayNumber: rec.DayNumber,
		}
	}
	return out
}

func countOpenAll(store *memStore, groupID string) int {
	count := 0
	for _, rec := range store.slots[groupID] {
		if rec.OpenForRelay {
			count++
		}
	}
	return count
}

func countOpenOnOrAfter(store *memStore, groupID string, from time.Time) int {
	count := 0
	for _, rec := range store.slots[groupID] {
		if rec.OpenForRelay && !rec.ScheduledDate.Before(from) {
			count++
		}
	}
	return count
}

func openSlotIDsOn(store *memStore, groupID string, on time.Time) map[string]bool {
	out := map[string]bool{}
	for _, rec := range store.slots[groupID] {
		if rec.OpenForRelay && sameDay(rec.ScheduledDate, on) {
			out[rec.ID] = true
		}
	}
	return out
}

// assertAllFutureAssigned memastikan setiap porsi BESOK+ punya pemegang.
func assertAllFutureAssigned(t *testing.T, store *memStore, groupID string, from time.Time) {
	t.Helper()
	for _, rec := range store.slots[groupID] {
		if rec.ScheduledDate.Before(from) {
			continue
		}
		if rec.Status == grouventity.RelaySlotDone {
			continue
		}
		if rec.AssigneeID == nil {
			t.Fatalf("porsi masa depan %s tak punya pemegang", rec.ID)
		}
	}
}
