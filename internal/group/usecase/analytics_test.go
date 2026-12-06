package usecase

import (
	"context"
	"testing"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/entitlement"
)

// slotDone membuat porsi tuntas pada tanggal tertentu.
func slotDone(groupID string, d time.Time, assignee string) repository.RelaySlotRecord {
	rec := repository.RelaySlotRecord{
		GroupID:       groupID,
		DayNumber:     d.Day(),
		ScheduledDate: d,
		StartSurah:    1,
		StartAyah:     1,
		EndSurah:      1,
		EndAyah:       1,
		Status:        grouventity.RelaySlotDone,
	}
	if assignee != "" {
		id := assignee
		rec.AssigneeID = &id
	}

	return rec
}

// TestStreak_CountsConsecutiveDaysWithDuplicateDates mengunci cacat: sebuah hari
// boleh punya banyak porsi tuntas; tanggal kembar tidak boleh memutus rentetan.
func TestStreak_CountsConsecutiveDaysWithDuplicateDates(t *testing.T) {
	base := day(2026, 9, 1)
	doneDates := []time.Time{
		base,
		base.AddDate(0, 0, 1),
		base.AddDate(0, 0, 2),
	}

	_, longest := streak(doneDates, base.AddDate(0, 0, 2))
	if longest != 3 {
		t.Fatalf("longest streak = %d, mau 3 (tanggal kembar memutus rentetan?)", longest)
	}
}

// TestStreak_CurrentRunFromTodayOrYesterday menguji rentetan berjalan: hari ini
// bersambung ke belakang; bila hari ini kosong, dihitung dari kemarin.
func TestStreak_CurrentRunFromTodayOrYesterday(t *testing.T) {
	base := day(2026, 9, 1)

	t.Run("berakhir hari ini", func(t *testing.T) {
		doneDates := []time.Time{
			base,
			base.AddDate(0, 0, 1),
			base.AddDate(0, 0, 2),
		}
		current, longest := streak(doneDates, base.AddDate(0, 0, 2))
		if current != 3 || longest != 3 {
			t.Fatalf("current=%d longest=%d, mau 3/3", current, longest)
		}
	})

	t.Run("hari ini kosong, dihitung dari kemarin", func(t *testing.T) {
		doneDates := []time.Time{
			base,
			base.AddDate(0, 0, 1),
		}
		current, _ := streak(doneDates, base.AddDate(0, 0, 2)) // hari ini belum ada
		if current != 2 {
			t.Fatalf("current=%d, mau 2 (toleransi kemarin)", current)
		}
	})

	t.Run("putus dua hari lalu tidak dihitung berjalan", func(t *testing.T) {
		doneDates := []time.Time{base}
		current, longest := streak(doneDates, base.AddDate(0, 0, 5))
		if current != 0 {
			t.Fatalf("current=%d, mau 0 (sudah putus)", current)
		}
		if longest != 1 {
			t.Fatalf("longest=%d, mau 1", longest)
		}
	})

	t.Run("tanpa porsi tuntas", func(t *testing.T) {
		current, longest := streak(nil, base)
		if current != 0 || longest != 0 {
			t.Fatalf("current=%d longest=%d, mau 0/0", current, longest)
		}
	})
}

// TestAveragePerDay menghitung rata-rata porsi tuntas per hari berjalan, dibulatkan
// satu desimal, dari hari tuntas paling awal sampai hari ini.
func TestAveragePerDay(t *testing.T) {
	base := day(2026, 9, 1)

	t.Run("tiga porsi dalam tiga hari = 1.0", func(t *testing.T) {
		got := averagePerDay(3, base, base.AddDate(0, 0, 2))
		if got != 1.0 {
			t.Fatalf("avg = %v, mau 1.0", got)
		}
	})

	t.Run("dua porsi dalam tiga hari = 0.7", func(t *testing.T) {
		got := averagePerDay(2, base, base.AddDate(0, 0, 2)) // 2/3 = 0.666 → 0.7
		if got != 0.7 {
			t.Fatalf("avg = %v, mau 0.7", got)
		}
	})

	t.Run("tanpa porsi tuntas = 0", func(t *testing.T) {
		if got := averagePerDay(0, time.Time{}, base); got != 0 {
			t.Fatalf("avg = %v, mau 0", got)
		}
	})
}

// TestSlotBreakdown_CountsOpenSeparately memastikan "open" dihitung dari
// agregat CountOpen, terpisah dari sebaran status kolom. Porsi lewat tenggat
// yang MASIH memegang pemilik aslinya tetap terhitung open (boleh diambil).
func TestSlotBreakdown_CountsOpenSeparately(t *testing.T) {
	counts := map[grouventity.RelaySlotStatus]int{
		grouventity.RelaySlotDone:      1,
		grouventity.RelaySlotScheduled: 1,
		grouventity.RelaySlotMissed:    1,
	}

	got := slotBreakdown(counts, 2)
	if got.Open != 2 {
		t.Fatalf("open = %d, mau 2", got.Open)
	}
	if got.Done != 1 || got.Scheduled != 1 || got.Missed != 1 {
		t.Fatalf("sebaran status salah: %+v", got)
	}
}

// TestAnalytics_ConsentGatesMemberReadings membuktikan bagi ANGGOTA BIASA,
// anggota tanpa consent tampil dengan ANGKA 0 di kartu analitik; pemegang dengan
// consent membawa data. Rincian bacaan sendiri ada di MemberRelayAnalytics
// (endpoint relay per user). Pemanggil adalah anggota biasa, bukan host.
func TestAnalytics_ConsentGatesMemberReadings(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	// u-viewer: consent ON (pemanggil, anggota biasa).
	if err := svc.UpdatePrivacy(ctx, group.ID, "u-host", true); err != nil {
		t.Fatalf("UpdatePrivacy: %v", err)
	}
	store.members[group.ID] = append(store.members[group.ID], repository.MemberRow{
		UserID: "u-viewer", Role: grouventity.MemberRoleMember, ProgressVisible: true,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-viewer",
	})
	// u-shy: consent OFF, punya 1 porsi tuntas.
	store.members[group.ID] = append(store.members[group.ID], repository.MemberRow{
		UserID: "u-shy", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-shy",
	})
	store.slots[group.ID] = []repository.RelaySlotRecord{
		slotDone(group.ID, day(2026, 9, 5), "u-viewer"),
		slotDone(group.ID, day(2026, 9, 5), "u-shy"),
	}

	analytic, err := svc.Analytics(ctx, group.ID, "u-viewer", AnalyticsParams{})
	if err != nil {
		t.Fatalf("Analytics: %v", err)
	}

	byID := map[string]grouventity.MemberDetail{}
	for _, d := range analytic.MemberDetails {
		byID[d.Member.ID] = d
	}

	viewerDetail := byID["u-viewer"]
	if viewerDetail.PortionsDone != 1 || viewerDetail.VersesRead != 1 {
		t.Fatalf("anggota dengan consent harus membawa angka: %+v", viewerDetail)
	}

	shyDetail := byID["u-shy"]
	if shyDetail.PortionsDone != 0 || shyDetail.VersesRead != 0 || shyDetail.PortionsTaken != 0 {
		t.Fatalf("anggota tanpa consent harus kosong: %+v", shyDetail)
	}

	// Kontribusi juga menahan progress untuk yang tanpa consent.
	for _, c := range analytic.Contributions {
		if c.Member.ID == "u-shy" && c.Member.ProgressPercent != nil {
			t.Fatalf("progressPercent tanpa consent harus nil, dapat %v", *c.Member.ProgressPercent)
		}
	}
}

// TestAnalytics_HostSeesAllMembers membuktikan HOST melihat angka seluruh
// anggota (rincian bacaan pindah ke MemberRelayAnalytics), termasuk yang belum
// memberi consent — tidak ada yang disembunyikan bagi host.
func TestAnalytics_HostSeesAllMembers(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	// u-shy: consent OFF, punya 1 porsi tuntas.
	store.members[group.ID] = append(store.members[group.ID], repository.MemberRow{
		UserID: "u-shy", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-shy",
	})
	store.slots[group.ID] = []repository.RelaySlotRecord{
		slotDone(group.ID, day(2026, 9, 5), "u-host"),
		slotDone(group.ID, day(2026, 9, 5), "u-shy"),
	}

	analytic, err := svc.Analytics(ctx, group.ID, "u-host", AnalyticsParams{})
	if err != nil {
		t.Fatalf("Analytics: %v", err)
	}

	byID := map[string]grouventity.MemberDetail{}
	for _, d := range analytic.MemberDetails {
		byID[d.Member.ID] = d
	}

	shyDetail := byID["u-shy"]
	if shyDetail.PortionsDone != 1 || shyDetail.VersesRead != 1 {
		t.Fatalf("host harus lihat angka anggota tanpa consent: %+v", shyDetail)
	}
	// hasConsent tetap nilai asli (false), walau angka terlihat host.
	if shyDetail.Member.HasConsent {
		t.Fatalf("hasConsent anggota tanpa consent tetap false untuk host")
	}

	// Kontribusi host membawa progress walau anggota tanpa consent.
	for _, c := range analytic.Contributions {
		if c.Member.ID == "u-shy" && c.Member.ProgressPercent == nil {
			t.Fatalf("host harus melihat progress anggota tanpa consent, dapat nil")
		}
	}
}

// TestAnalytics_ProgressSeriesIsMonotonicCumulative memastikan seri progres
// kumulatif tidak pernah menurun dan berakhir ≤ 100.
func TestAnalytics_ProgressSeriesIsMonotonicCumulative(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, _ := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	// 4 porsi: 1 tuntas tgl 6, 1 tuntas tgl 7, 2 belum.
	store.slots[group.ID] = []repository.RelaySlotRecord{
		slotDone(group.ID, day(2026, 9, 6), "u-host"),
		slotDone(group.ID, day(2026, 9, 7), "u-host"),
		{GroupID: group.ID, ScheduledDate: day(2026, 9, 8), Status: grouventity.RelaySlotScheduled, StartSurah: 1, StartAyah: 1, EndSurah: 1, EndAyah: 1},
		{GroupID: group.ID, ScheduledDate: day(2026, 9, 9), Status: grouventity.RelaySlotScheduled, StartSurah: 1, StartAyah: 1, EndSurah: 1, EndAyah: 1},
	}

	analytic, err := svc.Analytics(ctx, group.ID, "u-host", AnalyticsParams{})
	if err != nil {
		t.Fatalf("Analytics: %v", err)
	}

	prev := -1
	for _, p := range analytic.Progress {
		if p.Percent < prev {
			t.Fatalf("progres menurun: %d setelah %d", p.Percent, prev)
		}
		if p.Percent > 100 {
			t.Fatalf("progres > 100: %d", p.Percent)
		}
		prev = p.Percent
	}
	if analytic.Slots.Done != 2 || analytic.Slots.Scheduled != 2 {
		t.Fatalf("slots salah: %+v", analytic.Slots)
	}
}

// TestAnalytics_CompletedGroupRevealsConsent memastikan grup yang sudah berakhir
// membuka progres seluruh anggota di analitik, walau anggota memilih
// menyembunyikan progresnya. Data historis read-only; consent tidak lagi
// relevan untuk dibaca.
func TestAnalytics_CompletedGroupRevealsConsent(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	store.members[group.ID] = append(store.members[group.ID], repository.MemberRow{
		UserID: "u-viewer", Role: grouventity.MemberRoleMember, ProgressVisible: true,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-viewer",
	})
	store.members[group.ID] = append(store.members[group.ID], repository.MemberRow{
		UserID: "u-shy", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-shy",
	})
	store.slots[group.ID] = []repository.RelaySlotRecord{
		slotDone(group.ID, day(2026, 9, 5), "u-viewer"),
		slotDone(group.ID, day(2026, 9, 5), "u-shy"),
	}

	rec := store.groups[group.ID]
	rec.Status = grouventity.GroupStatusCompleted
	store.groups[group.ID] = rec

	analytic, err := svc.Analytics(ctx, group.ID, "u-viewer", AnalyticsParams{})
	if err != nil {
		t.Fatalf("Analytics: %v", err)
	}

	var shy grouventity.MemberDetail
	for _, d := range analytic.MemberDetails {
		if d.Member.ID == "u-shy" {
			shy = d
		}
	}
	if shy.PortionsDone != 1 || shy.VersesRead != 1 {
		t.Fatalf("grup completed harus membuka progres tanpa consent: %+v", shy)
	}
	if shy.Member.ProgressPercent == nil || *shy.Member.ProgressPercent != 100 {
		t.Fatalf("progressPercent anggota harus 100, dapat %+v", shy.Member.ProgressPercent)
	}
}

// A finished group reports the journey it actually ran, not "today": its range
// ends on the target date and starts on the start date.
func TestAnalytics_CompletedGroupUsesItsOwnRange(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	rec := store.groups[group.ID]
	rec.Status = grouventity.GroupStatusCompleted
	rec.StartDate = day(2026, 9, 1)
	rec.TargetDate = day(2026, 9, 10)
	store.groups[group.ID] = rec

	analytic, err := svc.Analytics(ctx, group.ID, "u-host", AnalyticsParams{})
	if err != nil {
		t.Fatalf("Analytics: %v", err)
	}

	if analytic.RangeStart != "2026-09-01" || analytic.RangeEnd != "2026-09-10" {
		t.Fatalf("range = %s..%s, want 2026-09-01..2026-09-10", analytic.RangeStart, analytic.RangeEnd)
	}
}

// A group can complete before its target because the last portion finished it.
// The range must end on the last done date, not on a target that is still ahead.
func TestAnalytics_CompletedEarlyEndsOnLastDoneDate(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	store.slots[group.ID] = []repository.RelaySlotRecord{
		slotDone(group.ID, day(2026, 9, 8), "u-host"),
		slotDone(group.ID, day(2026, 9, 10), "u-host"),
	}

	rec := store.groups[group.ID]
	rec.Status = grouventity.GroupStatusCompleted
	rec.StartDate = day(2026, 9, 1)
	rec.TargetDate = day(2026, 10, 6)
	store.groups[group.ID] = rec

	analytic, err := svc.Analytics(ctx, group.ID, "u-host", AnalyticsParams{})
	if err != nil {
		t.Fatalf("Analytics: %v", err)
	}

	if analytic.RangeEnd != "2026-09-10" {
		t.Fatalf("rangeEnd = %s, want the last done date 2026-09-10", analytic.RangeEnd)
	}
}

// Closed at the target with portions still missed: there is no earlier finish,
// so the target is the honest end.
func TestAnalytics_CompletedAtTargetWithMissedSlots(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	missed := slotDone(group.ID, day(2026, 9, 6), "u-host")
	missed.Status = grouventity.RelaySlotMissed
	store.slots[group.ID] = []repository.RelaySlotRecord{
		slotDone(group.ID, day(2026, 9, 5), "u-host"),
		missed,
	}

	rec := store.groups[group.ID]
	rec.Status = grouventity.GroupStatusCompleted
	rec.StartDate = day(2026, 9, 1)
	rec.TargetDate = day(2026, 9, 10)
	store.groups[group.ID] = rec

	analytic, err := svc.Analytics(ctx, group.ID, "u-host", AnalyticsParams{})
	if err != nil {
		t.Fatalf("Analytics: %v", err)
	}

	if analytic.RangeEnd != "2026-09-10" {
		t.Fatalf("rangeEnd = %s, want the target 2026-09-10", analytic.RangeEnd)
	}
}

// A target in the future with unfinished portions must not put the chart ahead
// of today: that is the "still running" impression this change removes.
func TestAnalytics_FinishedGroupNeverEndsInTheFuture(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	missed := slotDone(group.ID, day(2026, 9, 20), "u-host")
	missed.Status = grouventity.RelaySlotMissed
	store.slots[group.ID] = []repository.RelaySlotRecord{
		slotDone(group.ID, day(2026, 9, 1), "u-host"),
		missed,
	}

	rec := store.groups[group.ID]
	rec.Status = grouventity.GroupStatusArchived
	rec.StartDate = day(2026, 9, 1)
	rec.TargetDate = day(2026, 10, 6)
	store.groups[group.ID] = rec

	analytic, err := svc.Analytics(ctx, group.ID, "u-host", AnalyticsParams{})
	if err != nil {
		t.Fatalf("Analytics: %v", err)
	}

	if analytic.RangeEnd != "2026-09-12" {
		t.Fatalf("rangeEnd = %s, want today 2026-09-12", analytic.RangeEnd)
	}
}

func TestAnalytics_ArchivedGroupUsesItsOwnRange(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	rec := store.groups[group.ID]
	rec.Status = grouventity.GroupStatusArchived
	rec.StartDate = day(2026, 8, 1)
	rec.TargetDate = day(2026, 8, 31)
	store.groups[group.ID] = rec

	analytic, err := svc.Analytics(ctx, group.ID, "u-host", AnalyticsParams{})
	if err != nil {
		t.Fatalf("Analytics: %v", err)
	}

	if analytic.RangeStart != "2026-08-01" || analytic.RangeEnd != "2026-08-31" {
		t.Fatalf("range = %s..%s, want 2026-08-01..2026-08-31", analytic.RangeStart, analytic.RangeEnd)
	}
}

// An active group still ends today, and a malformed start after target must not
// produce a reversed range.
func TestAnalytics_ActiveGroupEndsTodayAndClampsReversedRange(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	analytic, err := svc.Analytics(ctx, group.ID, "u-host", AnalyticsParams{})
	if err != nil {
		t.Fatalf("Analytics: %v", err)
	}

	if analytic.RangeEnd != "2026-09-12" {
		t.Fatalf("active rangeEnd = %s, want today 2026-09-12", analytic.RangeEnd)
	}

	rec := store.groups[group.ID]
	rec.Status = grouventity.GroupStatusCompleted
	rec.StartDate = day(2026, 9, 20)
	rec.TargetDate = day(2026, 9, 1)
	store.groups[group.ID] = rec

	analytic, err = svc.Analytics(ctx, group.ID, "u-host", AnalyticsParams{})
	if err != nil {
		t.Fatalf("Analytics: %v", err)
	}

	if analytic.RangeStart != analytic.RangeEnd {
		t.Fatalf("reversed range was not clamped: %s..%s", analytic.RangeStart, analytic.RangeEnd)
	}
}
