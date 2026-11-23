package usecase

import (
	"testing"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/entitlement"
)

// TestBuildGroup_Status memastikan wire Group membawa status siklus hidup dan
// tidak pernah mengirim string kosong (record lama tanpa status = active).
func TestBuildGroup_Status(t *testing.T) {
	rec := repository.GroupRecord{ID: "g", Status: grouventity.GroupStatusCompleted}

	if got := buildGroup(rec, viewer{ID: "u"}, nil, 0, nil, 0).Status; got != grouventity.GroupStatusCompleted {
		t.Fatalf("status = %q, mau completed", got)
	}

	rec.Status = ""
	if got := buildGroup(rec, viewer{ID: "u"}, nil, 0, nil, 0).Status; got != grouventity.GroupStatusActive {
		t.Fatalf("status kosong harus jadi active, dapat %q", got)
	}
}

// TestBuildMemberWithProgress_ConsentGatesPercent memastikan persentase hanya
// dihitung bila consent ada; tanpa consent nil — kecuali pemanggil host, yang
// melihat semua (BR-GROUP-1 dikalahkan khusus host).
func TestBuildMemberWithProgress_ConsentGatesPercent(t *testing.T) {
	held := []repository.RelaySlotRecord{
		{Status: grouventity.RelaySlotDone},
		{Status: grouventity.RelaySlotScheduled},
	}
	member := viewer{ID: "viewer"}

	t.Run("dengan consent", func(t *testing.T) {
		m := repository.MemberRow{UserID: "u", Name: "U", ProgressVisible: true}
		got := buildMemberWithProgress(m, member, held)
		if got.ProgressPercent == nil || *got.ProgressPercent != 50 {
			t.Fatalf("persen = %v, mau 50", got.ProgressPercent)
		}
	})

	t.Run("tanpa consent", func(t *testing.T) {
		m := repository.MemberRow{UserID: "u", Name: "U", ProgressVisible: false}
		got := buildMemberWithProgress(m, member, held)
		if got.ProgressPercent != nil {
			t.Fatalf("tanpa consent persen harus nil, dapat %v", *got.ProgressPercent)
		}
	})

	t.Run("host melihat walau tanpa consent", func(t *testing.T) {
		m := repository.MemberRow{UserID: "u", Name: "U", ProgressVisible: false}
		host := viewer{ID: "u-host", IsHost: true}
		got := buildMemberWithProgress(m, host, held)
		if got.ProgressPercent == nil || *got.ProgressPercent != 50 {
			t.Fatalf("host harus lihat persen 50, dapat %v", got.ProgressPercent)
		}
		// hasConsent tetap nilai asli (bukan dipaksa true).
		if got.HasConsent {
			t.Fatalf("host tetap menerima hasConsent asli = false")
		}
	})

	t.Run("consent tanpa porsi", func(t *testing.T) {
		m := repository.MemberRow{UserID: "u", Name: "U", ProgressVisible: true}
		got := buildMemberWithProgress(m, member, nil)
		if got.ProgressPercent == nil || *got.ProgressPercent != 0 {
			t.Fatalf("tanpa porsi persen = 0, dapat %v", got.ProgressPercent)
		}
	})
}

// TestBuildMember_SelfProgressAlwaysVisible mengunci aturan: consent mengatur
// apa yang orang LAIN lihat, bukan apa yang kita lihat tentang diri sendiri.
// Jadi pemanggil yang memilih menyembunyikan progresnya (ProgressVisible:false)
// TETAP melihat progressPercent-nya sendiri; yang tertahan hanyalah anggota lain.
//
// Regresi: sebelum perbaikan, canSeeProgress tak menerima identitas anggota, jadi
// pemanggil ikut tertahan oleh consent-nya sendiri → angkanya null (bug).
func TestBuildMember_SelfProgressAlwaysVisible(t *testing.T) {
	self := viewer{ID: "u-self"}
	member := repository.MemberRow{UserID: "u-self", Role: grouventity.MemberRoleMember, ProgressVisible: false}
	progress := 42

	// Diri sendiri, meski tanpa consent → angka tetap terlihat.
	own := buildMemberFull(member, self, map[string]int{"u-self": progress})
	if own.ProgressPercent == nil || *own.ProgressPercent != progress {
		t.Fatalf("pemanggil harus lihat progresnya sendiri walau disembunyikan, dapat %v", own.ProgressPercent)
	}
	// hasConsent tetap nilai asli (flag tak ikut dibuka).
	if own.HasConsent {
		t.Fatalf("hasConsent tetap false untuk anggota ini, tak dipaksa true")
	}

	// Orang lain tanpa consent → tetap tersembunyi.
	other := repository.MemberRow{UserID: "u-other", Role: grouventity.MemberRoleMember, ProgressVisible: false}
	seen := buildMemberFull(other, self, map[string]int{"u-other": progress})
	if seen.ProgressPercent != nil {
		t.Fatalf("anggota lain tanpa consent harus null, dapat %v", *seen.ProgressPercent)
	}

	// buildMemberDetail (analytics) membuka ANGKA untuk diri sendiri; rincian
	// bacaan pindah ke MemberRelayAnalytics (endpoint relay per user).
	detail := buildMemberDetail(member, self, map[string]int{"u-self": progress}, 3, 2, 7)
	if detail.PortionsDone != 2 || detail.VersesRead != 7 || detail.PortionsTaken != 3 {
		t.Fatalf("analytics diri sendiri harus terlihat, dapat %+v", detail)
	}
	// Orang lain tanpa consent: angka 0.
	hidden := buildMemberDetail(other, self, map[string]int{"u-other": progress}, 3, 2, 7)
	if hidden.PortionsDone != 0 || hidden.VersesRead != 0 || hidden.PortionsTaken != 0 {
		t.Fatalf("analytics anggota lain tanpa consent harus 0, dapat %+v", hidden)
	}
}

// TestBuildMemberFull_AddsProgressWhenProvided memastikan progres dipasang bila
// tersedia di map & consent ada; host mendapat progres walau anggota tanpa consent.
func TestBuildMemberFull_AddsProgressWhenProvided(t *testing.T) {
	member := viewer{ID: "viewer"}
	m := repository.MemberRow{UserID: "u", Name: "U", ProgressVisible: true}
	got := buildMemberFull(m, member, map[string]int{"u": 42})
	if got.ProgressPercent == nil || *got.ProgressPercent != 42 {
		t.Fatalf("persen = %v, mau 42", got.ProgressPercent)
	}

	// Tanpa consent meski map ada → nil (anggota biasa).
	shy := repository.MemberRow{UserID: "u", Name: "U", ProgressVisible: false}
	gotShy := buildMemberFull(shy, member, map[string]int{"u": 42})
	if gotShy.ProgressPercent != nil {
		t.Fatalf("tanpa consent harus nil")
	}

	// Host → progres tetap dipasang.
	gotHost := buildMemberFull(shy, viewer{ID: "u-host", IsHost: true}, map[string]int{"u": 42})
	if gotHost.ProgressPercent == nil || *gotHost.ProgressPercent != 42 {
		t.Fatalf("host harus lihat persen 42, dapat %v", gotHost.ProgressPercent)
	}
}

// TestBuildMemberDetail_HostSeesAll memastikan host melihat angka anggota tanpa
// consent; anggota biasa tidak. (Rincian bacaan kini di MemberRelayAnalytics.)
func TestBuildMemberDetail_HostSeesAll(t *testing.T) {
	shy := repository.MemberRow{UserID: "u-shy", Name: "Shy", ProgressVisible: false}

	memberDetail := buildMemberDetail(shy, viewer{ID: "v"}, nil, 3, 2, 120)
	if memberDetail.PortionsDone != 0 || memberDetail.VersesRead != 0 || memberDetail.PortionsTaken != 0 {
		t.Fatalf("anggota biasa tidak boleh lihat rincian tanpa consent: %+v", memberDetail)
	}

	hostDetail := buildMemberDetail(shy, viewer{ID: "u-host", IsHost: true}, nil, 3, 2, 120)
	if hostDetail.PortionsTaken != 3 || hostDetail.PortionsDone != 2 || hostDetail.VersesRead != 120 {
		t.Fatalf("host harus lihat semua angka: %+v", hostDetail)
	}
}

// TestVerseRangeLabel memastikan label rentang sama surah dan lintas surah benar.
func TestVerseRangeLabel(t *testing.T) {
	same := verseRangeLabel(2, 21, 2, 141)
	if same != "Al-Baqarah 21 – 141" {
		t.Fatalf("label sama surah = %q", same)
	}

	cross := verseRangeLabel(114, 1, 114, 6) // An-Nas hanya satu surah; uji nama
	if cross == "" {
		t.Fatalf("label lintas tidak boleh kosong")
	}
}

// TestFormatTimeRange memastikan format jam, dan kosong bila jam tidak ada.
func TestFormatTimeRange(t *testing.T) {
	start := time.Date(2026, 9, 12, 5, 0, 0, 0, time.UTC)
	end := time.Date(2026, 9, 12, 14, 30, 0, 0, time.UTC)

	if got := formatTimeRange(&start, &end); got != "05:00 – 14:30" {
		t.Fatalf("time range = %q", got)
	}
	if got := formatTimeRange(nil, &end); got != "" {
		t.Fatalf("tanpa start harus kosong, dapat %q", got)
	}
	if got := formatTimeRange(&start, nil); got != "" {
		t.Fatalf("tanpa end harus kosong, dapat %q", got)
	}
}

// TestPortionsPerDay memastikan aturan minimal 1 porsi/hari & pembatasan saat
// hari sedikit.
func TestPortionsPerDay(t *testing.T) {
	cases := []struct {
		members, days, want int
	}{
		{3, 30, 3}, // normal: satu porsi per anggota
		{1, 30, 1},
		{10, 3, 6}, // 10 anggota, 3 hari → dibatasi 3*2 = 6
		{5, 0, 1},  // tak ada hari → 1
		{0, 10, 1}, // tak ada anggota → dibatasi minimal 1
	}
	for _, c := range cases {
		if got := portionsPerDay(c.members, c.days); got != c.want {
			t.Errorf("portionsPerDay(%d,%d) = %d, mau %d", c.members, c.days, got, c.want)
		}
	}
}

// TestResolveVerse_ClampsOutOfRange memastikan indeks di luar 1..6236 dijepit
// dan tidak panik.
func TestResolveVerse_ClampsOutOfRange(t *testing.T) {
	s, a := resolveVerse(0)
	if s != 1 || a != 1 {
		t.Fatalf("index 0 → (1,1), dapat (%d,%d)", s, a)
	}
	s2, a2 := resolveVerse(999999)
	if s2 != 114 || a2 < 1 {
		t.Fatalf("index besar → surah terakhir, dapat (%d,%d)", s2, a2)
	}
}

// TestVerseCount_RejectsInvalidRange memastikan rentang tak valid mengembalikan
// nil (bukan angka salah).
func TestVerseCount_RejectsInvalidRange(t *testing.T) {
	invalid := repository.RelaySlotRecord{StartSurah: 1, StartAyah: 5, EndSurah: 1, EndAyah: 2} // end < start
	if got := verseCount(invalid); got != nil {
		t.Fatalf("rentang terbalik harus nil, dapat %d", *got)
	}

	zero := repository.RelaySlotRecord{StartSurah: 0, StartAyah: 0, EndSurah: 0, EndAyah: 0}
	if got := verseCount(zero); got != nil {
		t.Fatalf("surah 0 harus nil")
	}
}

// TestVersePosition_NilForInvalid memastikan posisi tak valid → nil, dan valid →
// metadat terisi.
func TestVersePosition_NilForInvalid(t *testing.T) {
	if got := versePosition(0, 1); got != nil {
		t.Fatalf("surah 0 harus nil")
	}
	got := versePosition(2, 255)
	if got == nil || got.Surah != 2 || got.Verse != 255 {
		t.Fatalf("posisi valid salah: %+v", got)
	}
	if got.SurahNameArabic == "" {
		t.Fatalf("nama Arab harus terisi")
	}
}

// TestVersePosition_AlwaysUsesMetadataNames memastikan nama surah selalu diambil
// dari metadata (surah, ayah) — bukan dari input klien. Sesi grup hanya membaca
// Surah & Verse dari payload; nama tak pernah dipercaya mentah-mentah.
func TestVersePosition_AlwaysUsesMetadataNames(t *testing.T) {
	got := versePosition(2, 255)
	if got == nil {
		t.Fatal("versePosition(2,255) nil")
	}
	if got.SurahNameID != "Al-Baqarah" {
		t.Errorf("surahNameId = %q, mau Al-Baqarah", got.SurahNameID)
	}
	if got.SurahNameArabic != "البقرة" {
		t.Errorf("surahNameArabic = %q, mau البقرة", got.SurahNameArabic)
	}
	if got.Juz == 0 || got.Page == 0 {
		t.Errorf("juz/page tidak terisi: %+v", got)
	}
}

// TestInviteView_ClosedAtRendered memastikan closedAt muncul sebagai RFC3339 saat
// undangan tertutup, dan nil saat terbuka.
func TestInviteView_ClosedAtRendered(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)

	rec := repository.GroupRecord{StartDate: day(2026, 9, 12), HostTimezone: "UTC"}
	closedAt := time.Date(2026, 9, 12, 10, 0, 0, 0, time.UTC)
	closed := svc.inviteView(rec, repository.InviteRecord{
		Code: "A2B3C4", IsClosed: true, ClosedAt: &closedAt,
	}, false)
	if closed.ClosedAt == nil || *closed.ClosedAt != closedAt.Format(time.RFC3339) {
		t.Fatalf("closedAt salah: %v", closed.ClosedAt)
	}
	if closed.InviteLink != inviteLinkBase+"A2B3C4" {
		t.Fatalf("inviteLink salah: %q", closed.InviteLink)
	}

	open := svc.inviteView(rec, repository.InviteRecord{Code: "D5E6F7"}, true)
	if open.ClosedAt != nil {
		t.Fatalf("undangan terbuka closedAt harus nil")
	}
	if !open.IsActive {
		t.Fatalf("isActive harus diteruskan apa adanya (true)")
	}
}

// TestInviteView_ValidUntilComputedLive mengunci sumber validUntil: dihitung dari
// start_date grup, BUKAN dari kolom expires_at yang tersimpan. Baris lama bisa
// memuat snapshot yang menyimpang (dulu start_date+7 hari apa adanya, mewarisi
// jam start_date); display tidak boleh lagi mempercayainya.
func TestInviteView_ValidUntilComputedLive(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)

	rec := repository.GroupRecord{StartDate: day(2026, 10, 4), HostTimezone: "UTC"}

	// expires_at sengaja diisi nilai "era lama" yang salah (jam start_date).
	stale := time.Date(2026, 10, 11, 17, 0, 0, 0, time.UTC)
	view := svc.inviteView(rec, repository.InviteRecord{Code: "ABCDEF", ExpiresAt: stale}, true)

	// Yang benar: akhir hari ke-7 = 11 Okt 23:59:59 UTC (bukan 17:00:00Z).
	want := svc.inviteWindowEnd(rec)
	if view.ValidUntil != want.Format(time.RFC3339) {
		t.Fatalf("validUntil = %q, mau %q (dihitung live, bukan dari expires_at)",
			view.ValidUntil, want.Format(time.RFC3339))
	}
	if view.ValidUntil == stale.Format(time.RFC3339) {
		t.Fatalf("validUntil masih memakai expires_at lama (%q)", stale.Format(time.RFC3339))
	}
}

// TestInviteUsable_HonoursAllGate mengunci isActive agar sama dengan apa yang
// benar-benar ditegakkan Join: grup harus masih menerima anggota, undangan tak
// ditutup, dan window belum lewat. Satu gerbang gagal → isActive false.
func TestInviteUsable_HonoursAllGate(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree) // clock 2026-09-12

	// Grup 'active', mulai 5 Sep → hari ke-7, window masih terbuka.
	open := repository.GroupRecord{
		StartDate: day(2026, 9, 5), HostTimezone: "UTC", Status: grouventity.GroupStatusActive,
	}
	invite := repository.InviteRecord{Code: "AAAAAA"}

	if !svc.inviteUsable(open, invite) {
		t.Fatalf("undangan terbuka di dalam window harus usable")
	}

	// Host menutup undangan → tidak usable, meski window terbuka.
	closedInvite := invite
	closedInvite.IsClosed = true
	if svc.inviteUsable(open, closedInvite) {
		t.Fatalf("undangan tertutup tidak boleh usable")
	}

	// Grup selesai/arsip menolak anggota baru walau undangan terbuka & window ada.
	for _, st := range []grouventity.GroupStatus{
		grouventity.GroupStatusCompleted, grouventity.GroupStatusArchived,
	} {
		rec := open
		rec.Status = st
		if svc.inviteUsable(rec, invite) {
			t.Errorf("grup %q tidak boleh usable (tak menerima anggota baru)", st)
		}
	}

	// Window lewat → tidak usable meski undangan terbuka & grup active.
	expired := repository.GroupRecord{
		StartDate: day(2026, 9, 4), HostTimezone: "UTC", Status: grouventity.GroupStatusActive,
	}
	if svc.inviteUsable(expired, invite) {
		t.Fatalf("window lewat tidak boleh usable")
	}
}

// TestSessionSummaryFor merangkum sesi sebuah porsi: jumlah, total durasi, dan
// posisi terakhir. Ini yang membedakannya dari resumeFrom — ringkasan
// menggambarkan PORSI (unit bacaan bersama), bukan aktivitas pribadi pemanggil.
func TestSessionSummaryFor(t *testing.T) {
	t.Parallel()

	t.Run("tanpa sesi -> nil", func(t *testing.T) {
		if got := sessionSummaryFor(grouventity.RelaySlotTaken, true, nil); got != nil {
			t.Fatalf("tanpa sesi harus nil, dapat %+v", got)
		}
	})

	t.Run("satu sesi", func(t *testing.T) {
		got := sessionSummaryFor(grouventity.RelaySlotTaken, true, []repository.SessionRecord{
			{Start: ptrVerse(verse(2, 1)), End: ptrVerse(verse(2, 10)), DurationSeconds: 300},
		})
		if got == nil || got.SessionCount != 1 || got.TotalDuration.Seconds != 300 {
			t.Fatalf("ringkasan salah: %+v", got)
		}
		if got.LastReadPosition == nil || got.LastReadPosition.Verse != 10 {
			t.Fatalf("posisi terakhir = %+v, mau Al-Baqarah 10", got.LastReadPosition)
		}
		if got.ResumePosition == nil || got.ResumePosition.Verse != 11 {
			t.Fatalf("posisi lanjut = %+v, mau Al-Baqarah 11", got.ResumePosition)
		}
	})

	t.Run("durasi dijumlahkan lintas sesi", func(t *testing.T) {
		got := sessionSummaryFor(grouventity.RelaySlotTaken, true, []repository.SessionRecord{
			{Start: ptrVerse(verse(2, 1)), End: ptrVerse(verse(2, 5)), DurationSeconds: 120},
			{Start: ptrVerse(verse(2, 6)), End: ptrVerse(verse(2, 1)), DurationSeconds: 0}, // durasi kosong
			{Start: ptrVerse(verse(2, 7)), End: ptrVerse(verse(2, 9)), DurationSeconds: 480},
		})
		if got.SessionCount != 3 || got.TotalDuration.Seconds != 600 {
			t.Fatalf("ringkasan = %+v, mau 3 sesi / 600 detik", got)
		}
	})

	// Posisi = End sesi TERAKHIR yang punya End, bukan yang terjauh. Mengunci
	// perbedaan penting dari resumeFrom (yang memakai ujung TERJAUH).
	t.Run("posisi terakhir dari sesi terakhir, bukan terjauh", func(t *testing.T) {
		got := sessionSummaryFor(grouventity.RelaySlotTaken, true, []repository.SessionRecord{
			{End: ptrVerse(verse(2, 20)), DurationSeconds: 10}, // terjauh
			{End: ptrVerse(verse(2, 8)), DurationSeconds: 10},  // terakhir, lebih pendek
		})
		if got.LastReadPosition == nil || got.LastReadPosition.Verse != 8 {
			t.Fatalf("posisi = %+v, mau Al-Baqarah 8 (sesi terakhir, bukan terjauh)", got.LastReadPosition)
		}
		// ResumePosition justru memakai ujung TERJAUH — kebalikan dari
		// LastReadPosition, dan sengaja: ia harus sama dengan ResumeFrom.
		if got.ResumePosition == nil || got.ResumePosition.Verse != 21 {
			t.Fatalf("posisi lanjut = %+v, mau Al-Baqarah 21 (ujung terjauh + 1)", got.ResumePosition)
		}
	})

	t.Run("sesi tanpa End tak menggeser posisi", func(t *testing.T) {
		got := sessionSummaryFor(grouventity.RelaySlotTaken, true, []repository.SessionRecord{
			{End: ptrVerse(verse(2, 12)), DurationSeconds: 60},
			{Start: ptrVerse(verse(2, 13))}, // belum ditutup
		})
		if got.LastReadPosition == nil || got.LastReadPosition.Verse != 12 {
			t.Fatalf("posisi = %+v, mau Al-Baqarah 12 (sesi terbuka dilewati)", got.LastReadPosition)
		}
		if got.SessionCount != 2 {
			t.Fatalf("sesi terbuka tetap dihitung: %+v", got)
		}
	})

	t.Run("semua sesi tanpa End -> posisi nil", func(t *testing.T) {
		got := sessionSummaryFor(grouventity.RelaySlotTaken, true, []repository.SessionRecord{{Start: ptrVerse(verse(2, 1))}})
		if got == nil || got.LastReadPosition != nil {
			t.Fatalf("posisi harus nil bila tak ada End: %+v", got)
		}
		if got.ResumePosition != nil {
			t.Fatalf("posisi lanjut harus nil bila tak ada End: %+v", got.ResumePosition)
		}
	})

	// ResumePosition menyatakan seberapa jauh PEMBACA berhenti. Untuk porsi
	// anggota lain angkanya tak boleh bocor (BR-GROUP-1) — sepola ResumeFrom —
	// walaupun angka agregat sesi porsi tetap dikirim.
	t.Run("porsi orang lain -> posisi lanjut nil, ringkasan tetap ada", func(t *testing.T) {
		got := sessionSummaryFor(grouventity.RelaySlotTaken, false, []repository.SessionRecord{
			{End: ptrVerse(verse(2, 10)), DurationSeconds: 300},
		})
		if got == nil || got.SessionCount != 1 || got.LastReadPosition == nil {
			t.Fatalf("ringkasan porsi orang lain harus terisi: %+v", got)
		}
		if got.ResumePosition != nil {
			t.Fatalf("posisi lanjut porsi orang lain harus nil, dapat %+v", got.ResumePosition)
		}
	})

	// Porsi tuntas tak punya lanjutan — aturan yang sama dengan ResumeFrom.
	t.Run("porsi done -> posisi lanjut nil", func(t *testing.T) {
		got := sessionSummaryFor(grouventity.RelaySlotDone, true, []repository.SessionRecord{
			{End: ptrVerse(verse(2, 10)), DurationSeconds: 300},
		})
		if got == nil || got.ResumePosition != nil {
			t.Fatalf("porsi done: posisi lanjut harus nil, dapat %+v", got)
		}
	})
}
