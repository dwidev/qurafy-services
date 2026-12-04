package usecase

import (
	"context"
	"testing"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/timeutil"
)

// sessionAt membuat sesi baca grup pada waktu tertentu dengan durasi tertentu.
func sessionAt(groupID string, startedAt time.Time, durationSeconds int) repository.SessionRecord {
	return repository.SessionRecord{
		GroupID:         groupID,
		StartedAt:       startedAt,
		DurationSeconds: durationSeconds,
	}
}

// TestAnalyticsActivity_PrayerDistributionAndWeeklyBar membuktikan prayer
// distribution & bar mingguan dirakit dari sesi baca grup: durasi dijumlahkan
// per interval sholat (kolektif) dan per tanggal zona host.
func TestAnalyticsActivity_PrayerDistributionAndWeeklyBar(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	// 2026-09-07 adalah Senin pekan lalu (hari ini 15 Sep). Dua sesi di pekan
	// itu: subuh 600 dtk, maghrib 300 dtk; satu sesi 900 dtk (subuh juga) di
	// luar pekan — tetap dihitung di distribution (masih dalam jendela 90
	// hari), tidak di bar mingguan.
	store.sessions[group.ID] = []repository.SessionRecord{
		sessionAt(group.ID, time.Date(2026, 9, 7, 5, 30, 0, 0, time.UTC), 600),
		sessionAt(group.ID, time.Date(2026, 9, 7, 18, 30, 0, 0, time.UTC), 300),
		sessionAt(group.ID, time.Date(2026, 9, 5, 5, 30, 0, 0, time.UTC), 900),
	}

	today := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC) // Selasa
	dist, weekly, err := svc.analyticsActivity(ctx, group.ID, time.UTC, today, day(2026, 9, 1), day(2026, 10, 6), time.Time{})
	if err != nil {
		t.Fatalf("analyticsActivity: %v", err)
	}

	if dist.Subuh != 1500 || dist.Maghrib != 300 || dist.Total.Seconds != 1800 {
		t.Fatalf("distribution salah: %+v", dist)
	}
	if dist.Total.Minutes != 30 {
		t.Fatalf("total menit = %d, mau 30", dist.Total.Minutes)
	}
	if dist.PrimeTimeWindow != timeutil.PrayerWindowLabel("subuh") {
		t.Fatalf("primeTimeWindow = %q, mau label subuh", dist.PrimeTimeWindow)
	}

	if weekly.TotalDuration.Minutes != 15 {
		t.Fatalf("total menit pekan = %d, mau 15 (600+300 dtk)", weekly.TotalDuration.Minutes)
	}
	monday := weekly.Bars[0]
	if monday.Date != "2026-09-07" || monday.Day != "Sen" || monday.Duration.Minutes != 15 {
		t.Fatalf("bar Senin salah: %+v", monday)
	}
	if weekly.Bars[6].Duration.Minutes != 0 || weekly.Bars[6].Day != "Min" {
		t.Fatalf("bar Minggu harus 0 menit, dapat %+v", weekly.Bars[6])
	}
	for _, bar := range weekly.Bars {
		if bar.IsToday {
			t.Fatalf("bar pekan lalu tidak boleh ditandai hari ini: %+v", bar)
		}
	}
}

// TestAnalyticsActivity_TotalMinutesMatchesWeeklyBar mengunci insiden "3 vs 4
// menit": Durasi baca (prayerDistribution) dan Aktivitas mingguan harus memakai
// aturan pembulatan yang SAMA. 202 detik → 3 menit (nearest), bukan 4 (ceil).
func TestAnalyticsActivity_TotalMinutesMatchesWeeklyBar(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	// Satu sesi 202 detik pada Jumat pekan lalu (2026-10-09) — persis kasus di laporan.
	store.sessions[group.ID] = []repository.SessionRecord{
		sessionAt(group.ID, time.Date(2026, 10, 9, 15, 0, 0, 0, time.UTC), 202),
	}

	today := time.Date(2026, 10, 16, 0, 0, 0, 0, time.UTC)
	dist, weekly, err := svc.analyticsActivity(ctx, group.ID, time.UTC, today, day(2026, 9, 1), day(2026, 10, 6), time.Time{})
	if err != nil {
		t.Fatalf("analyticsActivity: %v", err)
	}

	if dist.Total.Seconds != 202 {
		t.Fatalf("totalSeconds = %d, mau 202", dist.Total.Seconds)
	}
	// Nearest-round: 202/60 = 3.37 → 3 (bukan 4).
	if dist.Total.Minutes != 3 {
		t.Fatalf("totalMinutes = %d, mau 3 (nearest-round, bukan ceil 4)", dist.Total.Minutes)
	}
	// Inti insiden: kedua angka HARUS sama.
	if dist.Total.Minutes != weekly.TotalDuration.Minutes {
		t.Fatalf("durasi baca (%d menit) != bar mingguan (%d menit) untuk detik yang sama",
			dist.Total.Minutes, weekly.TotalDuration.Minutes)
	}
}

// TestAnalyticsActivity_UsesHostLocalDate membuktikan bar mingguan menghitung
// tanggal di ZONA HOST, bukan UTC: sesi 00:30 WIB hari Selasa (= 17:30 UTC Senin)
// harus masuk batang Selasa, bukan Senin.
func TestAnalyticsActivity_UsesHostLocalDate(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "Asia/Jakarta",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}

	// 2026-10-06 00:30 WIB (Selasa pekan lalu) == 2026-10-05 17:30 UTC (Senin).
	store.sessions[group.ID] = []repository.SessionRecord{
		sessionAt(group.ID, time.Date(2026, 10, 5, 17, 30, 0, 0, time.UTC), 600),
	}

	today := time.Date(2026, 10, 13, 0, 0, 0, 0, loc) // Selasa lokal
	_, weekly, err := svc.analyticsActivity(ctx, group.ID, loc, today, day(2026, 9, 1), day(2026, 10, 6), time.Time{})
	if err != nil {
		t.Fatalf("analyticsActivity: %v", err)
	}

	if weekly.Bars[0].Day != "Sen" || weekly.Bars[1].Day != "Sel" {
		t.Fatalf("susunan bar tak terduga: %+v", weekly.Bars)
	}
	if weekly.Bars[0].Duration.Minutes != 0 {
		t.Fatalf("Senin harus 0 menit (sesi milik Selasa lokal), dapat %d", weekly.Bars[0].Duration.Minutes)
	}
	if weekly.Bars[1].Duration.Minutes != 10 {
		t.Fatalf("Selasa harus 10 menit (sesi dini hari lokal), dapat %d", weekly.Bars[1].Duration.Minutes)
	}
}

// TestCalendarActivity_UsesHostLocalDate membuktikan calendar menaruh sesi di
// tanggal lokal yang benar — termasuk sesi dini hari lokal pada hari terakhir
// bulan, yang UTC-nya jatuh di bulan sebelumnya.
func TestCalendarActivity_UsesHostLocalDate(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "Asia/Jakarta",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}

	// 1 Nov 2026 00:30 WIB == 31 Okt 2026 17:30 UTC (bulan sebelumnya!).
	store.sessions[group.ID] = []repository.SessionRecord{
		sessionAt(group.ID, time.Date(2026, 10, 31, 17, 30, 0, 0, time.UTC), 600),
	}

	today := time.Date(2026, 11, 1, 0, 0, 0, 0, loc)
	cal, err := svc.calendarActivity(ctx, group.ID, loc, today, 11, 2026)
	if err != nil {
		t.Fatalf("calendarActivity: %v", err)
	}

	if cal.TotalDuration.Minutes != 10 || cal.ActiveDays != 1 {
		t.Fatalf("November harus 10 menit / 1 hari aktif, dapat %d / %d",
			cal.TotalDuration.Minutes, cal.ActiveDays)
	}
	byDay := map[int]grouventity.GroupCalendarDay{}
	for _, d := range cal.Calendar {
		byDay[d.DayNumber] = d
	}
	if byDay[1].Duration.Minutes != 10 || byDay[1].Status != "completed" {
		t.Fatalf("1 Nov harus completed 10 menit: %+v", byDay[1])
	}
}

// TestAnalyticsActivity_ExcludesSessionsOutsideWindow membuktikan sesi yang
// lebih tua dari jendela distribusi (90 hari) TIDAK ikut dihitung — query
// range membatasi, bukan full scan.
func TestAnalyticsActivity_ExcludesSessionsOutsideWindow(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	today := time.Date(2026, 9, 8, 0, 0, 0, 0, time.UTC)
	// Sesi dalam jendela (hari ini) + sesi jauh di luar jendela (6 bulan lalu).
	store.sessions[group.ID] = []repository.SessionRecord{
		sessionAt(group.ID, time.Date(2026, 9, 8, 5, 0, 0, 0, time.UTC), 600),
		sessionAt(group.ID, time.Date(2026, 3, 1, 5, 0, 0, 0, time.UTC), 9999),
	}

	dist, _, err := svc.analyticsActivity(ctx, group.ID, time.UTC, today, day(2026, 9, 1), day(2026, 10, 6), time.Time{})
	if err != nil {
		t.Fatalf("analyticsActivity: %v", err)
	}

	if dist.Total.Seconds != 600 {
		t.Fatalf("totalSeconds = %d, mau 600 (sesi luar jendela diabaikan)", dist.Total.Seconds)
	}
}

// TestCalendarActivity_ExcludesSessionsOutsideMonth membuktikan calendar hanya
// menghitung sesi dalam bulan yang diminta — sesi bulan lain tak bocor.
func TestCalendarActivity_ExcludesSessionsOutsideMonth(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	store.sessions[group.ID] = []repository.SessionRecord{
		sessionAt(group.ID, time.Date(2026, 9, 10, 5, 0, 0, 0, time.UTC), 1200),
		sessionAt(group.ID, time.Date(2026, 8, 10, 5, 0, 0, 0, time.UTC), 5000),
	}

	today := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	cal, err := svc.calendarActivity(ctx, group.ID, time.UTC, today, 9, 2026)
	if err != nil {
		t.Fatalf("calendarActivity: %v", err)
	}

	if cal.TotalDuration.Minutes != 20 {
		t.Fatalf("total menit September = %d, mau 20 (sesi Agustus diabaikan)", cal.TotalDuration.Minutes)
	}
}

// TestCalendarActivity_MonthStatuses membuktikan status hari calendar: ada sesi
// → completed; lampau tanpa sesi → missed; depan → upcoming; hari ini → today.
func TestCalendarActivity_MonthStatuses(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	store.sessions[group.ID] = []repository.SessionRecord{
		sessionAt(group.ID, time.Date(2026, 9, 10, 5, 0, 0, 0, time.UTC), 1200),
	}

	today := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	cal, err := svc.calendarActivity(ctx, group.ID, time.UTC, today, 9, 2026)
	if err != nil {
		t.Fatalf("calendarActivity: %v", err)
	}

	if cal.Month != 9 || cal.Year != 2026 || cal.ActiveDays != 1 || cal.TotalDuration.Minutes != 20 {
		t.Fatalf("header calendar salah: %+v", cal)
	}

	byDay := map[int]grouventity.GroupCalendarDay{}
	for _, d := range cal.Calendar {
		byDay[d.DayNumber] = d
	}
	if byDay[10].Status != "completed" || byDay[10].Duration.Minutes != 20 {
		t.Fatalf("hari 10 harus completed 20 menit: %+v", byDay[10])
	}
	if byDay[9].Status != "missed" {
		t.Fatalf("hari 9 harus missed: %+v", byDay[9])
	}
	if byDay[15].Status != "today" {
		t.Fatalf("hari 15 harus today: %+v", byDay[15])
	}
	if byDay[16].Status != "upcoming" {
		t.Fatalf("hari 16 harus upcoming: %+v", byDay[16])
	}
}

// TestCalendarActivity_DefaultsToCurrentMonth: parameter 0 jatuh ke bulan
// berjalan di zona host.
func TestCalendarActivity_DefaultsToCurrentMonth(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, _ := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})

	today := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	cal, err := svc.calendarActivity(ctx, group.ID, time.UTC, today, 0, 0)
	if err != nil {
		t.Fatalf("calendarActivity: %v", err)
	}
	if cal.Month != 9 || cal.Year != 2026 {
		t.Fatalf("bulan default = %d/%d, mau 9/2026", cal.Month, cal.Year)
	}
}

// TestMemberRelayAnalytics_ConsentGate membuktikan endpoint relay per user
// menegakkan gerbang consent yang sama: anggota biasa melihat angka 0 + readings
// kosong untuk anggota tanpa consent; host dan diri sendiri melihat semuanya.
func TestMemberRelayAnalytics_ConsentGate(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	store.members[group.ID] = append(store.members[group.ID],
		repository.MemberRow{
			UserID: "u-viewer", Role: grouventity.MemberRoleMember,
			MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-viewer",
		},
		repository.MemberRow{
			UserID: "u-shy", Role: grouventity.MemberRoleMember,
			MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-shy",
		},
	)
	store.slots[group.ID] = []repository.RelaySlotRecord{
		slotDone(group.ID, day(2026, 9, 5), "u-shy"),
	}

	// Anggota biasa → kosong.
	shy, err := svc.MemberRelayAnalytics(ctx, group.ID, "u-viewer", "u-shy")
	if err != nil {
		t.Fatalf("MemberRelayAnalytics: %v", err)
	}
	if len(shy.Readings) != 0 || shy.PortionsDone != 0 || shy.PortionsTaken != 0 || shy.VersesRead != 0 {
		t.Fatalf("tanpa consent harus kosong: %+v", shy)
	}

	// Host → penuh.
	host, err := svc.MemberRelayAnalytics(ctx, group.ID, "u-host", "u-shy")
	if err != nil {
		t.Fatalf("MemberRelayAnalytics (host): %v", err)
	}
	if len(host.Readings) != 1 || host.PortionsDone != 1 || host.VersesRead != 1 {
		t.Fatalf("host harus melihat rincian penuh: %+v", host)
	}

	// Diri sendiri → penuh.
	self, err := svc.MemberRelayAnalytics(ctx, group.ID, "u-shy", "u-shy")
	if err != nil {
		t.Fatalf("MemberRelayAnalytics (self): %v", err)
	}
	if len(self.Readings) != 1 || self.PortionsDone != 1 {
		t.Fatalf("diri sendiri harus melihat rincian penuh: %+v", self)
	}
}

// A requested week older than the 90-day distribution window must still be
// readable: the session fetch widens to the requested Monday.
func TestAnalyticsActivity_RequestedOldWeekWidensTheWindow(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 12, 31), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	store.sessions[group.ID] = []repository.SessionRecord{
		sessionAt(group.ID, time.Date(2026, 6, 17, 5, 0, 0, 0, time.UTC), 600),
	}

	today := day(2026, 12, 20)
	_, weekly, err := svc.analyticsActivity(
		ctx, group.ID, time.UTC, today,
		day(2026, 1, 1), day(2026, 12, 31), day(2026, 6, 16),
	)
	if err != nil {
		t.Fatalf("analyticsActivity: %v", err)
	}

	if weekly.Bars[0].Date != "2026-06-15" {
		t.Fatalf("bars start = %s, want the requested week 2026-06-15", weekly.Bars[0].Date)
	}
	if weekly.Bars[2].Date != "2026-06-17" || weekly.Bars[2].Duration.Minutes != 10 {
		t.Fatalf("Wednesday bar = %+v, want 10 minutes on 2026-06-17", weekly.Bars[2])
	}
	if weekly.TotalDuration.Minutes != 10 {
		t.Fatalf("total = %d minutes, want 10", weekly.TotalDuration.Minutes)
	}
}

// A request later than the group's life clamps to the week ending at the
// smaller of today's week and the target's week.
func TestAnalyticsActivity_FutureWeekClampsToTargetWeek(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 12, 31), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	today := day(2026, 10, 20)
	_, weekly, err := svc.analyticsActivity(
		ctx, group.ID, time.UTC, today,
		day(2026, 1, 1), day(2026, 10, 10), day(2026, 12, 1),
	)
	if err != nil {
		t.Fatalf("analyticsActivity: %v", err)
	}

	if weekly.Bars[0].Date != "2026-10-05" {
		t.Fatalf("bars start = %s, want the target week 2026-10-05", weekly.Bars[0].Date)
	}
}

// A request before the group started clamps to the group's first week.
func TestAnalyticsActivity_WeekBeforeStartClampsToStartWeek(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 12, 31), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	today := day(2026, 10, 20)
	_, weekly, err := svc.analyticsActivity(
		ctx, group.ID, time.UTC, today,
		day(2026, 9, 20), day(2026, 12, 31), day(2026, 1, 1),
	)
	if err != nil {
		t.Fatalf("analyticsActivity: %v", err)
	}

	if weekly.Bars[0].Date != "2026-09-14" {
		t.Fatalf("bars start = %s, want the start week 2026-09-14", weekly.Bars[0].Date)
	}
}

// Moving the weekly card to an old week must not move the 90-day prayer
// distribution: the widened session fetch feeds the bars only.
func TestAnalyticsActivity_OldWeekDoesNotChangePrayerDistribution(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "G", Mode: "estafet",
		TargetDate: day(2026, 12, 31), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	store.sessions[group.ID] = []repository.SessionRecord{
		sessionAt(group.ID, time.Date(2026, 12, 1, 5, 0, 0, 0, time.UTC), 600),
		sessionAt(group.ID, time.Date(2026, 6, 17, 18, 0, 0, 0, time.UTC), 300),
	}

	today := day(2026, 12, 20)
	startDate := day(2026, 1, 1)
	targetDate := day(2026, 12, 31)

	defaultDist, _, err := svc.analyticsActivity(ctx, group.ID, time.UTC, today, startDate, targetDate, time.Time{})
	if err != nil {
		t.Fatalf("analyticsActivity default: %v", err)
	}

	oldDist, oldWeekly, err := svc.analyticsActivity(ctx, group.ID, time.UTC, today, startDate, targetDate, day(2026, 6, 16))
	if err != nil {
		t.Fatalf("analyticsActivity old week: %v", err)
	}

	if oldWeekly.Bars[0].Date != "2026-06-15" || oldWeekly.TotalDuration.Minutes != 5 {
		t.Fatalf("old week weekly = %+v, want 5 minutes in the week of 2026-06-15", oldWeekly)
	}

	if oldDist.Total.Seconds != defaultDist.Total.Seconds ||
		oldDist.Subuh != defaultDist.Subuh ||
		oldDist.Maghrib != defaultDist.Maghrib {
		t.Fatalf("prayer distribution changed with the week: default=%+v old=%+v", defaultDist, oldDist)
	}

	if defaultDist.Total.Seconds != 600 || defaultDist.Maghrib != 0 {
		t.Fatalf("distribution must stay on the 90-day window: %+v", defaultDist)
	}
}

// A zero target date means "no target bound", not week one of year one.
func TestSelectedWeekMonday_ZeroDatesDoNotClampToYearOne(t *testing.T) {
	today := day(2026, 10, 20)

	got := selectedWeekMonday(today, time.Time{}, time.Time{}, day(2026, 1, 5))
	if got != day(2026, 1, 5) {
		t.Fatalf("zero target clamped an old week to %s, want 2026-01-05", got)
	}

	got = selectedWeekMonday(today, time.Time{}, time.Time{}, day(2026, 11, 30))
	if want := day(2026, 10, 19); got != want {
		t.Fatalf("future week = %s, want this week %s", got, want)
	}

	got = selectedWeekMonday(today, time.Time{}, time.Time{}, time.Time{})
	if want := day(2026, 10, 12); got != want {
		t.Fatalf("default week = %s, want last week %s", got, want)
	}
}
