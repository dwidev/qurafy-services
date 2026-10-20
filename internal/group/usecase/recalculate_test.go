package usecase

import (
	"context"
	"testing"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/entitlement"
	quranpkg "qurafy-services/pkg/quran"
)

// slot membuat porsi belum-selesai untuk pengujian rekalkulasi.
func slot(groupID string, dayNum int, date time.Time, startS, startA, endS, endA int, status grouventity.RelaySlotStatus, assignee string) repository.RelaySlotRecord {
	rec := repository.RelaySlotRecord{
		ID:            groupID + "-slot-" + itoa(dayNum),
		GroupID:       groupID,
		DayNumber:     dayNum,
		ScheduledDate: date,
		StartSurah:    startS, StartAyah: startA,
		EndSurah: endS, EndAyah: endA,
		Status: status,
	}
	if assignee != "" {
		id := assignee
		rec.AssigneeID = &id
	}

	return rec
}

// TestRecalculatePortions_KeepsDoneAndRedistributesRest mengunci BR-GROUP-10:
// porsi tuntas tidak disentuh; ayat belum tersentuh dibagi ulang ke porsi sisa.
// Sejak aturan "mulai dari porsi besok", porsi HARI INI dan sebelumnya juga
// tidak disentuh — di sini hari ini = 2026-09-12 (lihat newTestService).
func TestRecalculatePortions_KeepsDoneAndRedistributesRest(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	store.members[groupID] = append(store.members[groupID],
		repository.MemberRow{UserID: "u-new", Role: grouventity.MemberRoleMember, MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-new"})

	// Empat porsi (hari ini = 2026-09-12):
	//   slot 1: kemarin, tuntas  → tak disentuh
	//   slot 2: HARI INI, belum  → tak disentuh (lindungi pembaca hari ini)
	//   slot 3 & 4: BESOK+, belum → dibagi ulang mulai ayat awal slot 3.
	startGlobal, _ := quranpkg.GlobalVerseIndex(3, 1)
	todayStart, _ := quranpkg.GlobalVerseIndex(2, 101)
	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 11), 1, 1, 2, 100, grouventity.RelaySlotDone, "u-host"),
		slot(groupID, 2, day(2026, 9, 12), 2, 101, 2, 300, grouventity.RelaySlotScheduled, "u-host"),
		slot(groupID, 3, day(2026, 9, 13), 3, 1, 5, 50, grouventity.RelaySlotScheduled, "u-host"),
		slot(groupID, 4, day(2026, 9, 14), 5, 51, 114, 6, grouventity.RelaySlotScheduled, "u-host"),
	}

	record := store.groups[groupID]
	if err := svc.recalculatePortions(ctx, record); err != nil {
		t.Fatalf("recalculatePortions: %v", err)
	}

	slots, _ := store.ListByGroup(ctx, groupID)
	byID := map[string]repository.RelaySlotRecord{}
	for _, s := range slots {
		byID[s.ID] = s
	}

	// Porsi tuntas tidak berubah sama sekali.
	done := byID[groupID+"-slot-1"]
	if done.Status != grouventity.RelaySlotDone || done.StartSurah != 1 || done.EndAyah != 100 {
		t.Fatalf("porsi tuntas berubah: %+v", done)
	}

	// Porsi HARI INI tidak berubah: pemegang & ayat tetap.
	todaySlot := byID[groupID+"-slot-2"]
	if todaySlot.StartAyah != 101 || todaySlot.EndAyah != 300 {
		t.Fatalf("porsi hari ini berubah ayatnya: %+v", todaySlot)
	}
	if todaySlot.AssigneeID == nil || *todaySlot.AssigneeID != "u-host" {
		t.Fatalf("porsi hari ini berubah pemegangnya: %+v", todaySlot)
	}
	if ts, _ := quranpkg.GlobalVerseIndex(todaySlot.StartSurah, todaySlot.StartAyah); ts != todayStart {
		t.Fatalf("porsi hari ini mulai di %d, mau %d", ts, todayStart)
	}

	// Porsi besok+ harus menutupi ayat startGlobal..6236 tanpa celah. Grid dibangun
	// ulang mengikuti komposisi anggota (host + u-new), jadi ID slot lama diganti;
	// periksa per-tanggal lewat rangesByTime.
	rest := rangesByTime(t, store, groupID, day(2026, 9, 13), false)
	if len(rest) == 0 {
		t.Fatal("harus ada porsi besok+ setelah recalc")
	}

	firstStart := rest[0].Start
	if firstStart != startGlobal {
		t.Fatalf("porsi sisa mulai di %d, mau %d", firstStart, startGlobal)
	}
	prevEnd := startGlobal - 1
	for i, s := range rest {
		if s.Start != prevEnd+1 {
			t.Fatalf("porsi sisa %d mulai %d, mau %d (celah/tumpang)", i, s.Start, prevEnd+1)
		}
		prevEnd = s.End
	}
	if prevEnd != quranpkg.TotalVerses {
		t.Fatalf("porsi sisa berakhir %d, mau %d", prevEnd, quranpkg.TotalVerses)
	}
}

// TestRecalculatePortions_AllDoneIsNoop memastikan tak ada perubahan bila semua
// porsi sudah tuntas.
func TestRecalculatePortions_AllDoneIsNoop(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	groupID := seedGroupWithHost(t, store, "u-host", day(2026, 10, 6))
	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 1), 1, 1, 114, 6, grouventity.RelaySlotDone, "u-host"),
	}

	before, _ := store.ListByGroup(ctx, groupID)
	if err := svc.recalculatePortions(ctx, store.groups[groupID]); err != nil {
		t.Fatalf("recalculatePortions: %v", err)
	}
	after, _ := store.ListByGroup(ctx, groupID)

	if len(before) != len(after) || before[0].AssigneeID == nil || after[0].AssigneeID == nil || *before[0].AssigneeID != *after[0].AssigneeID {
		t.Fatalf("semua tuntas: tidak boleh ada perubahan")
	}
}

// TestRecalculatePortions_EmptyGroupIsNoop memastikan grup tanpa anggota tidak
// membagi ulang.
func TestRecalculatePortions_EmptyGroupIsNoop(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	groupID := "grp-empty"
	store.groups[groupID] = repository.GroupRecord{ID: groupID, HostUserID: "u-host", Status: grouventity.GroupStatusActive}
	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 1), 1, 1, 1, 7, grouventity.RelaySlotScheduled, ""),
	}

	if err := svc.recalculatePortions(ctx, store.groups[groupID]); err != nil {
		t.Fatalf("recalculatePortions: %v", err)
	}
	// Tidak panik, tidak mengubah apa pun.
	slots, _ := store.ListByGroup(ctx, groupID)
	if slots[0].AssigneeID != nil {
		t.Fatalf("tanpa anggota, porsi tidak boleh diberi pemegang")
	}
}

// TestAllocateRemaining_RoundRobinAndOrder memastikan pembagian round-robin atas
// urutan anggota tetap dan tiap porsi mendapat pemegang. UpdatedAt ikut diuji:
// fungsi ini murni, jadi waktunya harus persis nilai yang diteruskan pemanggil,
// bukan jam saat test berjalan.
func TestAllocateRemaining_RoundRobinAndOrder(t *testing.T) {
	remaining := []repository.RelaySlotRecord{
		{ID: "s1", ScheduledDate: day(2026, 9, 1)},
		{ID: "s2", ScheduledDate: day(2026, 9, 2)},
		{ID: "s3", ScheduledDate: day(2026, 9, 3)},
	}
	members := []string{"a", "b"}
	fixedNow := time.Date(2026, 9, 12, 8, 0, 0, 0, time.UTC)

	updates := allocateRemaining(remaining, 1, members, fixedNow)
	if len(updates) != 3 {
		t.Fatalf("updates = %d, mau 3", len(updates))
	}
	want := []string{"a", "b", "a"} // round-robin
	for i, u := range updates {
		if u.AssigneeID == nil || *u.AssigneeID != want[i] {
			t.Fatalf("update %d pemegang = %v, mau %q", i, u.AssigneeID, want[i])
		}
		if !u.UpdatedAt.Equal(fixedNow) {
			t.Fatalf("update %d UpdatedAt = %s, mau %s (nilai dari pemanggil)",
				i, u.UpdatedAt, fixedNow)
		}
	}
}

// TestAllocateRemaining_EmptyInputsReturnNil memastikan input kosong aman.
func TestAllocateRemaining_EmptyInputsReturnNil(t *testing.T) {
	now := time.Date(2026, 9, 12, 8, 0, 0, 0, time.UTC)

	if got := allocateRemaining(nil, 1, []string{"a"}, now); got != nil {
		t.Fatalf("remaining kosong harus nil, dapat %d", len(got))
	}
	if got := allocateRemaining([]repository.RelaySlotRecord{{ID: "s"}}, 1, nil, now); got != nil {
		t.Fatalf("member kosong harus nil, dapat %d", len(got))
	}
}
