package usecase

import (
	"context"
	"testing"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
)

// TestCreateGroup_RangeStartFromJuz memastikan juz awal diterjemahkan ke posisi
// surah/ayah pertama juz itu dan ikut tersimpan di record.
func TestCreateGroup_RangeStartFromJuz(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)

	group, err := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host", Name: "G", TargetDate: day(2026, 10, 6), StartJuz: 29,
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	rec := store.groups[group.ID]
	if rec.RangeStartSurah != 67 || rec.RangeStartAyah != 1 {
		t.Fatalf("range start = %d:%d, mau 67:1", rec.RangeStartSurah, rec.RangeStartAyah)
	}
	if group.ReadingRangeStart == nil || group.ReadingRangeStart.Surah != 67 || group.ReadingRangeStart.Verse != 1 {
		t.Fatalf("readingRangeStart wire = %+v, mau Al-Mulk 1", group.ReadingRangeStart)
	}
}

// TestCreateGroup_RangeStartFromSurah memastikan surah awal diterjemahkan ke
// ayat 1 surah itu.
func TestCreateGroup_RangeStartFromSurah(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)

	group, err := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host", Name: "G", TargetDate: day(2026, 10, 6), StartSurah: 78,
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	rec := store.groups[group.ID]
	if rec.RangeStartSurah != 78 || rec.RangeStartAyah != 1 {
		t.Fatalf("range start = %d:%d, mau 78:1", rec.RangeStartSurah, rec.RangeStartAyah)
	}
}

// TestCreateGroup_RejectsInvalidRange memastikan batas juz 29 dan surah 78
// (An-Naba), serta larangan mengisi keduanya, ditegakkan.
func TestCreateGroup_RejectsInvalidRange(t *testing.T) {
	cases := []struct {
		name       string
		juz, surah int
	}{
		{"juz too high", 30, 0},
		{"surah too high", 0, 79},
		{"both set", 1, 1},
		{"negative juz", -1, 0},
		{"negative surah", 0, -1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, store := newTestService(entitlement.TierFree)

			_, err := svc.CreateGroup(context.Background(), CreateGroupInput{
				HostUserID: "u-host", Name: "G", TargetDate: day(2026, 10, 6),
				StartJuz: tc.juz, StartSurah: tc.surah,
			})
			if err == nil {
				t.Fatal("range tak valid diterima")
			}
			if got := apperror.As(err).Code; got != "GROUP_RANGE_INVALID" {
				t.Fatalf("code = %q, mau GROUP_RANGE_INVALID", got)
			}
			if len(store.groups) != 0 {
				t.Fatalf("grup terbuat meski range tak valid: %d", len(store.groups))
			}
		})
	}
}

// TestCreateGroup_DefaultsToWholeMushaf memastikan tanpa startJuz/startSurah
// grup tetap membaca seluruh mushaf (1:1).
func TestCreateGroup_DefaultsToWholeMushaf(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)

	group, err := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host", Name: "G", TargetDate: day(2026, 10, 6),
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	rec := store.groups[group.ID]
	if rec.RangeStartSurah != 1 || rec.RangeStartAyah != 1 {
		t.Fatalf("range start = %d:%d, mau 1:1", rec.RangeStartSurah, rec.RangeStartAyah)
	}
}

// TestCreateGroup_DefaultsModeAndTimezone memastikan mode kosong → estafet dan
// timezone kosong → Asia/Jakarta (default lokasi app, timeutil.DefaultLocation).
func TestCreateGroup_DefaultsModeAndTimezone(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)

	group, err := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host", Name: "G", TargetDate: day(2026, 10, 6),
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	if group.Mode != grouventity.GroupModeEstafet {
		t.Fatalf("mode = %q, mau estafet", group.Mode)
	}
	record := store.groups[group.ID]
	if record.HostTimezone != "Asia/Jakarta" {
		t.Fatalf("timezone = %q, mau Asia/Jakarta", record.HostTimezone)
	}
}

// TestCreateGroup_RejectsNonIANATimezone memastikan singkatan/offset yang bukan
// nama IANA ditolak, bukannya diam-diam jatuh ke UTC. Kasus nyata: mobile
// mengirim "WIB" — dulu diterima sebagai UTC sehingga jadwal grup bergeser 7 jam.
func TestCreateGroup_RejectsNonIANATimezone(t *testing.T) {
	for _, bad := range []string{"WIB", "WIT", "WITA", "GMT+7", "Jakarta"} {
		t.Run(bad, func(t *testing.T) {
			svc, store := newTestService(entitlement.TierFree)

			_, err := svc.CreateGroup(context.Background(), CreateGroupInput{
				HostUserID: "u-host", Name: "G", TargetDate: day(2026, 10, 6), Timezone: bad,
			})
			if err == nil {
				t.Fatalf("timezone %q diterima; mau ditolak", bad)
			}
			if got := apperror.As(err).Code; got != "GROUP_TIMEZONE_INVALID" {
				t.Fatalf("code = %q, mau GROUP_TIMEZONE_INVALID", got)
			}
			if len(store.groups) != 0 {
				t.Fatalf("grup terbuat meski timezone tak valid: %d", len(store.groups))
			}
		})
	}
}

// TestCreateGroup_AcceptsIANATimezone memastikan nama IANA sah tersimpan apa adanya.
func TestCreateGroup_AcceptsIANATimezone(t *testing.T) {
	for _, good := range []string{"Asia/Jakarta", "Asia/Makassar", "Asia/Jayapura", "UTC"} {
		t.Run(good, func(t *testing.T) {
			svc, store := newTestService(entitlement.TierFree)

			group, err := svc.CreateGroup(context.Background(), CreateGroupInput{
				HostUserID: "u-host", Name: "G", TargetDate: day(2026, 10, 6), Timezone: good,
			})
			if err != nil {
				t.Fatalf("CreateGroup(%q): %v", good, err)
			}
			if got := store.groups[group.ID].HostTimezone; got != good {
				t.Fatalf("HostTimezone = %q, mau %q", got, good)
			}
		})
	}
}

// TestCreateGroup_RejectsEmptyHost memastikan tanpa host ditolak.
func TestCreateGroup_RejectsEmptyHost(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)
	if _, err := svc.CreateGroup(context.Background(), CreateGroupInput{Name: "G", TargetDate: day(2026, 10, 6)}); err != apperror.ErrUnauthorized {
		t.Fatalf("err = %v, mau UNAUTHORIZED", err)
	}
}

// TestCreateGroup_TargetMustBeStrictlyFuture memastikan target = hari ini ditolak
// (harus hari ini ke depan, bukan hari ini).
func TestCreateGroup_TargetMustBeStrictlyFuture(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)

	_, err := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host", Name: "G", TargetDate: day(2026, 9, 12), Timezone: "UTC",
	})
	if err != apperror.ErrGroupTargetDateInvalid {
		t.Fatalf("err = %v, mau GROUP_TARGET_DATE_INVALID", err)
	}
}

// TestCreateGroup_InvitesInitialMembersAsPending memastikan undangan awal saat
// buat grup masuk sebagai PENDING (bukan anggota aktif), membuang duplikat &
// host. Yang diundang menunggu ACC sendiri (§6.17).
func TestCreateGroup_InvitesInitialMembersAsPending(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)

	group, err := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-host", Name: "G", TargetDate: day(2026, 10, 6), Timezone: "UTC",
		InviteUserIDs: []string{"u-a", "u-a", "u-b", "u-host", "  ", "u-c"},
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	// Hanya host yang aktif. Undangan awal tidak dihitung sebagai anggota aktif.
	count, _ := store.CountActive(context.Background(), group.ID)
	if count != 1 {
		t.Fatalf("anggota aktif = %d, mau 1 (hanya host)", count)
	}

	// Tiga undangan pending: a, b, c (duplikat, kosong, dan host dibuang).
	pending := 0
	for _, row := range store.members[group.ID] {
		if row.MembershipStatus == grouventity.MembershipPending {
			pending++
		}
	}
	if pending != 3 {
		t.Fatalf("undangan pending = %d, mau 3 (a, b, c)", pending)
	}
}

// TestCreateGroup_ProHostUnmetered memastikan host Pro tidak dibatasi jumlah grup.
func TestCreateGroup_ProHostUnmetered(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	// Seed dua grup yang dihost Pro (tanpa keanggotaan aktif milik host agar
	// tidak kena aturan satu-grup-aktif; kita uji jalur penuh dengan user lain).
	store.groups["grp-x"] = repository.GroupRecord{ID: "grp-x", HostUserID: "u-other", Status: grouventity.GroupStatusActive}
	store.groups["grp-y"] = repository.GroupRecord{ID: "grp-y", HostUserID: "u-other", Status: grouventity.GroupStatusActive}

	if _, err := svc.CreateGroup(context.Background(), CreateGroupInput{
		HostUserID: "u-pro", Name: "G", TargetDate: day(2026, 10, 6), Timezone: "UTC",
	}); err != nil {
		t.Fatalf("host Pro harus boleh membuat grup: %v", err)
	}
}

// TestSearchUsers_EmptyQueryReturnsEmpty memastikan kueri kosong → array kosong,
// bukan error.
func TestSearchUsers_EmptyQueryReturnsEmpty(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)

	got, err := svc.SearchUsers(context.Background(), "u-host", "   ", nil)
	if err != nil {
		t.Fatalf("SearchUsers: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("kueri kosong harus array kosong, dapat %d", len(got))
	}
}

// TestSearchUsers_ExcludesSelfAndExplicitIDs memastikan pemanggil & ID yang
// dikecualikan tidak muncul.
func TestSearchUsers_ExcludesSelfAndExplicitIDs(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	store.users["u-host"] = "Host"
	store.users["u-a"] = "A"
	store.users["u-b"] = "B"

	got, err := svc.SearchUsers(context.Background(), "u-host", "u", []string{"u-b"})
	if err != nil {
		t.Fatalf("SearchUsers: %v", err)
	}
	for _, r := range got {
		if r.ID == "u-host" {
			t.Fatalf("pemanggil harus dikecualikan")
		}
		if r.ID == "u-b" {
			t.Fatalf("ID yang dikecualikan tidak boleh muncul")
		}
	}
}

// TestSearchUsers_RejectsEmptyUser memastikan pemanggil tanpa identitas ditolak.
func TestSearchUsers_RejectsEmptyUser(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)
	if _, err := svc.SearchUsers(context.Background(), "", "x", nil); err != apperror.ErrUnauthorized {
		t.Fatalf("err = %v, mau UNAUTHORIZED", err)
	}
}

// TestJoinWindowExpired_Boundaries mengunci batas window: hari ke-7 penuh masih
// boleh, hari ke-8 ditolak.
func TestJoinWindowExpired_Boundaries(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree) // clock 2026-09-12

	atDay7 := repository.GroupRecord{StartDate: day(2026, 9, 5), HostTimezone: "UTC"} // 12-05 = 7 hari
	atDay8 := repository.GroupRecord{StartDate: day(2026, 9, 4), HostTimezone: "UTC"} // 8 hari

	if svc.joinWindowExpired(atDay7) {
		t.Fatalf("hari ke-7 masih di window")
	}
	if !svc.joinWindowExpired(atDay8) {
		t.Fatalf("hari ke-8 harus lewat window")
	}
}

// TestInviteWindowEnd_MatchesJoinExpiry mengunci invarian yang pernah bocor:
// validUntil (expires_at) dan joinWindowExpired HARUS menyatakan batas yang sama.
//
// Bug lama: expires_at = start_date + 7 hari "apa adanya" dan dipakai sebagai
// jam, sementara validUntil ditampilkan seolah batasnya jam itu — padahal join
// masih menerima sepanjang hari ke-7. Akibatnya validUntil bilang "sudah lewat"
// lebih awal daripada kenyataan. Tes ini memastikan keduanya sejalan.
//
// Invarian yang diuji bersifat properti terhadap joinWindowExpired (sumber
// kebenaran perilaku), bukan angka yang di-hard-code: validUntil harus jatuh di
// AKHIR hari terakhir yang masih diterima join — sesaat sebelum validUntil masih
// diterima, sesaat sesudahnya sudah ditolak.
func TestInviteWindowEnd_MatchesJoinExpiry(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)

	// Start di tengah hari (17:00) — justru kasus yang dulu menipu, karena
	// validUntil mewarisi jam 17:00 dari start_date.
	starts := []time.Time{
		time.Date(2026, 10, 4, 17, 0, 0, 0, time.UTC),
		day(2026, 9, 5),
		time.Date(2026, 1, 31, 9, 30, 0, 0, time.UTC), // lintas bulan
	}

	for _, tz := range []string{"UTC", "Asia/Jakarta", "America/New_York"} {
		for _, start := range starts {
			record := repository.GroupRecord{StartDate: start, HostTimezone: tz}
			end := svc.inviteWindowEnd(record)

			// (1) Sesaat SEBELUM validUntil: masih dalam window.
			svc.clock = func() time.Time { return end.Add(-1 * time.Second) }
			if svc.joinWindowExpired(record) {
				t.Errorf("[%s start=%s] sesaat sebelum validUntil (%v) harus masih dalam window",
					tz, start, end)
			}

			// (2) Sesaat SETELAH validUntil: sudah lewat window.
			svc.clock = func() time.Time { return end.Add(1 * time.Second) }
			if !svc.joinWindowExpired(record) {
				t.Errorf("[%s start=%s] sesaat setelah validUntil (%v) harus lewat window",
					tz, start, end)
			}

			// (3) validUntil adalah AKHIR HARI di TZ host: bila dipetakan kembali
			//     ke TZ host, jamnya harus 23:59:59 (bukan jam start_date).
			loc := loadTimezone(tz)
			local := end.In(loc)
			if local.Hour() != 23 || local.Minute() != 59 || local.Second() != 59 {
				t.Errorf("[%s start=%s] validUntil %v = %v lokal, bukan akhir hari (23:59:59)",
					tz, start, end, local)
			}
		}
	}

	// (4) Kontrol konkret UTC: 2026-10-04 + 7 hari = 2026-10-11, akhir hari itu.
	svc.clock = func() time.Time { return day(2026, 10, 11) }
	got := svc.inviteWindowEnd(repository.GroupRecord{
		StartDate: time.Date(2026, 10, 4, 17, 0, 0, 0, time.UTC), HostTimezone: "UTC",
	})
	want := time.Date(2026, 10, 11, 23, 59, 59, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("inviteWindowEnd(UTC) = %v, mau %v", got, want)
	}
}

// TestMe_ReturnsNilWhenMembershipPointsToMissingGroup memastikan Me aman bila
// keanggotaan menunjuk grup yang tak ada.
func TestMe_ReturnsNilWhenMembershipPointsToMissingGroup(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	store.members["grp-ghost"] = []repository.MemberRow{{
		UserID: "u-x", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-x",
	}}

	view, err := svc.Me(context.Background(), "u-x")
	if err != nil {
		t.Fatalf("Me: %v", err)
	}
	if view.Group != nil {
		t.Fatalf("grup fantom harus jadi nil, dapat %+v", view.Group)
	}
}

// TestStart_LobbyStartDateClampedToTarget memastikan bila lobby melewati target,
// startDate dijepit ke target (bukan setelahnya).
func TestStart_LobbyStartDateClampedToTarget(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()

	// Target tepat hari ini; start awal lampau.
	groupID := "grp-late"
	store.groups[groupID] = repository.GroupRecord{
		ID: groupID, HostUserID: "u-host", Name: "Late", Mode: grouventity.GroupModeEstafet,
		HostTimezone: "UTC", StartDate: day(2026, 9, 1), TargetDate: day(2026, 9, 12),
		Status: grouventity.GroupStatusActive,
	}
	store.members[groupID] = []repository.MemberRow{{
		UserID: "u-host", Role: grouventity.MemberRoleHost,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-host",
	}}

	started, err := svc.Start(ctx, groupID, "u-host", StartOptions{})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !started.IsStarted {
		t.Fatalf("grup harus mulai")
	}
	// startDate records = min(today, target) = hari ini (12).
	if store.groups[groupID].StartDate.After(day(2026, 9, 12)) {
		t.Fatalf("startDate tidak boleh melewati target: %v", store.groups[groupID].StartDate)
	}
}

// TestStart_RejectsWhenHostNotActive memastikan host yang keanggotaannya sudah
// tidak aktif tidak bisa memulai grup.
func TestStart_RejectsWhenHostNotActive(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	groupID := "grp-empty"
	store.groups[groupID] = repository.GroupRecord{
		ID: groupID, HostUserID: "u-host", Mode: grouventity.GroupModeEstafet,
		HostTimezone: "UTC", StartDate: day(2026, 9, 12), TargetDate: day(2026, 10, 6),
		Status: grouventity.GroupStatusActive,
	}
	store.members[groupID] = []repository.MemberRow{{
		UserID: "u-host", Role: grouventity.MemberRoleHost,
		MembershipStatus: grouventity.MembershipLeft, JoinedAt: time.Now(), Name: "u-host",
	}}

	if _, err := svc.Start(context.Background(), groupID, "u-host", StartOptions{}); err == nil {
		t.Fatal("host tanpa keanggotaan aktif harus ditolak")
	}
}
