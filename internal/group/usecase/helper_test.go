package usecase

import (
	"testing"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
)

// TestBuildMemberWithProgress_ConsentGatesPercent memastikan persentase hanya
// dihitung bila consent ada; tanpa consent nil.
func TestBuildMemberWithProgress_ConsentGatesPercent(t *testing.T) {
	held := []repository.RelaySlotRecord{
		{Status: grouventity.RelaySlotDone},
		{Status: grouventity.RelaySlotScheduled},
	}

	t.Run("dengan consent", func(t *testing.T) {
		m := repository.MemberRow{UserID: "u", Name: "U", ProgressVisible: true}
		got := buildMemberWithProgress(m, "viewer", held)
		if got.ProgressPercent == nil || *got.ProgressPercent != 50 {
			t.Fatalf("persen = %v, mau 50", got.ProgressPercent)
		}
	})

	t.Run("tanpa consent", func(t *testing.T) {
		m := repository.MemberRow{UserID: "u", Name: "U", ProgressVisible: false}
		got := buildMemberWithProgress(m, "viewer", held)
		if got.ProgressPercent != nil {
			t.Fatalf("tanpa consent persen harus nil, dapat %v", *got.ProgressPercent)
		}
	})

	t.Run("consent tanpa porsi", func(t *testing.T) {
		m := repository.MemberRow{UserID: "u", Name: "U", ProgressVisible: true}
		got := buildMemberWithProgress(m, "viewer", nil)
		if got.ProgressPercent == nil || *got.ProgressPercent != 0 {
			t.Fatalf("tanpa porsi persen = 0, dapat %v", got.ProgressPercent)
		}
	})
}

// TestBuildMemberFull_AddsProgressWhenProvided memastikan progres dipasang bila
// tersedia di map & consent ada.
func TestBuildMemberFull_AddsProgressWhenProvided(t *testing.T) {
	m := repository.MemberRow{UserID: "u", Name: "U", ProgressVisible: true}
	got := buildMemberFull(m, "viewer", map[string]int{"u": 42})
	if got.ProgressPercent == nil || *got.ProgressPercent != 42 {
		t.Fatalf("persen = %v, mau 42", got.ProgressPercent)
	}

	// Tanpa consent meski map ada → nil.
	shy := repository.MemberRow{UserID: "u", Name: "U", ProgressVisible: false}
	gotShy := buildMemberFull(shy, "viewer", map[string]int{"u": 42})
	if gotShy.ProgressPercent != nil {
		t.Fatalf("tanpa consent harus nil")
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

// TestInviteView_ClosedAtRendered memastikan closedAt muncul sebagai RFC3339 saat
// undangan tertutup, dan nil saat terbuka.
func TestInviteView_ClosedAtRendered(t *testing.T) {
	closedAt := time.Date(2026, 9, 12, 10, 0, 0, 0, time.UTC)
	closed := inviteView(repository.InviteRecord{
		Code: "GRP-AAAA-BBBB", IsClosed: true, ClosedAt: &closedAt,
		ExpiresAt: closedAt.AddDate(0, 0, 7),
	})
	if closed.ClosedAt == nil || *closed.ClosedAt != closedAt.Format(time.RFC3339) {
		t.Fatalf("closedAt salah: %v", closed.ClosedAt)
	}
	if closed.InviteLink != inviteLinkBase+"GRP-AAAA-BBBB" {
		t.Fatalf("inviteLink salah: %q", closed.InviteLink)
	}

	open := inviteView(repository.InviteRecord{Code: "GRP-CCCC-DDDD"})
	if open.ClosedAt != nil {
		t.Fatalf("undangan terbuka closedAt harus nil")
	}
}
