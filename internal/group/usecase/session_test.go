package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
)

// seedStartedGroup menyiapkan grup yang sudah berjalan dengan satu porsi milik
// `holder`. Porsi memakai rentang ayat nyata: Al-Baqarah 1..20.
func seedStartedGroup(t *testing.T, holder string) (svc *Service, store *memStore, groupID, slotID string) {
	t.Helper()
	svc, store = newTestService(entitlement.TierFree)
	groupID, _ = seedJoinable(t, store, "u-host")

	if holder != "u-host" {
		store.members[groupID] = append(store.members[groupID], repository.MemberRow{
			UserID: holder, Role: grouventity.MemberRoleMember,
			MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: holder,
		})
	}

	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	rec := slot(groupID, 1, day(2026, 9, 12), 2, 1, 2, 20, grouventity.RelaySlotTaken, holder)
	store.slots[groupID] = []repository.RelaySlotRecord{rec}

	return svc, store, groupID, rec.ID
}

// verse membangun VersePosition minimal untuk input sesi.
func verse(surah, ayah int) grouventity.VersePosition {
	return grouventity.VersePosition{Surah: surah, Verse: ayah}
}

func startedAtFixed() time.Time {
	return time.Date(2026, 9, 12, 8, 0, 0, 0, time.UTC)
}

// BR-GROUP-11: sesi yang menutup SELURUH ayat porsi menandai porsi 'done'.
func TestCreateGroupSession_ClosingSlotMarksDone(t *testing.T) {
	svc, store, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	res, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 20)),
		StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	})
	if err != nil {
		t.Fatalf("CreateGroupSession: %v", err)
	}

	if res.Slot.Status != grouventity.RelaySlotDone {
		t.Fatalf("porsi = %q, mau done", res.Slot.Status)
	}

	// Status tersimpan di store juga harus done.
	rec, ok, _ := store.findRelaySlot(ctx, groupID, slotID)
	if !ok || rec.Status != grouventity.RelaySlotDone {
		t.Fatalf("porsi di store = %q (ok=%v), mau done", rec.Status, ok)
	}

	if res.CollectiveProgress != 100 {
		t.Fatalf("progres kolektif = %d, mau 100", res.CollectiveProgress)
	}
}

// Sesi yang berhenti sebelum ayat terakhir porsi TIDAK menuntaskan porsi.
func TestCreateGroupSession_PartialKeepsRunning(t *testing.T) {
	svc, _, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	res, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 10)),
		StartedAt: startedAtFixed(), DurationSeconds: ptrInt(300),
	})
	if err != nil {
		t.Fatalf("CreateGroupSession: %v", err)
	}

	if res.Slot.Status != grouventity.RelaySlotTaken {
		t.Fatalf("porsi = %q, mau taken", res.Slot.Status)
	}
	if res.CollectiveProgress != 0 {
		t.Fatalf("progres kolektif = %d, mau 0", res.CollectiveProgress)
	}

	// Sesi berhenti di Al-Baqarah 10 → lanjutannya Al-Baqarah 11.
	rf := res.Slot.ResumeFrom
	if rf == nil || rf.Surah != 2 || rf.Verse != 11 {
		t.Fatalf("resumeFrom = %+v, mau Al-Baqarah 11", rf)
	}
	if rf.SurahNameID == "" {
		t.Fatalf("resumeFrom tanpa surahNameId: %+v", rf)
	}
	if rf.Juz == 0 || rf.Page == 0 {
		t.Fatalf("resumeFrom tanpa juz/page: %+v", rf)
	}
}

// Memulai sesi pertama kali (belum ada riwayat) → resumeFrom null: belum ada
// yang bisa dilanjutkan.
func TestCreateGroupSession_FirstSessionHasNoResume(t *testing.T) {
	t.Parallel()

	// Tak ada sesi sama sekali.
	if got := resumeFromFor(grouventity.RelaySlotTaken, nil); got != nil {
		t.Fatalf("resumeFrom tanpa sesi = %+v, mau nil", got)
	}

	// Sesi masih berjalan (End nil) → belum ada ujung, belum ada lanjutan.
	open := []repository.SessionRecord{{Start: ptrVerse(verse(2, 1))}}
	if got := resumeFromFor(grouventity.RelaySlotTaken, open); got != nil {
		t.Fatalf("resumeFrom sesi belum berakhir = %+v, mau nil", got)
	}
}

// resumeFromFor memakai ujung TERJAUH, bukan sesi terakhir — supaya definisinya
// identik dengan aturan kelanjutan di CreateGroupSession.
func TestResumeFromFor_UsesFarthestEnd(t *testing.T) {
	t.Parallel()

	// Sesi KEDUA ujungnya lebih pendek: kalau kode keliru memakai sesi terakhir,
	// hasilnya 16, bukan 19.
	sessions := []repository.SessionRecord{
		{Start: ptrVerse(verse(2, 1)), End: ptrVerse(verse(2, 18))},  // terjauh
		{Start: ptrVerse(verse(2, 10)), End: ptrVerse(verse(2, 15))}, // terakhir, ujung lebih pendek
	}

	got := resumeFromFor(grouventity.RelaySlotTaken, sessions)
	if got == nil || got.Surah != 2 || got.Verse != 19 {
		t.Fatalf("resumeFrom = %+v, mau Al-Baqarah 19 (ujung terjauh + 1)", got)
	}
}

// Porsi tuntas tak punya lanjutan; porsi 'missed' MASIH punya lanjutan karena
// pemilik aslinya masih boleh menuntaskannya lewat POST sesi.
func TestResumeFromFor_TerminalStatusesAreNil(t *testing.T) {
	t.Parallel()

	sessions := []repository.SessionRecord{{Start: ptrVerse(verse(2, 1)), End: ptrVerse(verse(2, 10))}}

	// 'done' benar-benar selesai → nil.
	if got := resumeFromFor(grouventity.RelaySlotDone, sessions); got != nil {
		t.Fatalf("resumeFrom status done = %+v, mau nil", got)
	}

	// 'missed' masih bisa dituntaskan → harus mengembalikan lanjutan (2:11).
	if got := resumeFromFor(grouventity.RelaySlotMissed, sessions); got == nil || got.Surah != 2 || got.Verse != 11 {
		t.Fatalf("resumeFrom status missed = %+v, mau Al-Baqarah 11", got)
	}
}

// Lanjutan melewati ayat terakhir Al-Qur'an → null, bukan posisi ngawur.
func TestResumeFromFor_EndOfQuranIsNil(t *testing.T) {
	t.Parallel()

	// An-Nas 6 (ayat terakhir, indeks global 6236).
	sessions := []repository.SessionRecord{{Start: ptrVerse(verse(114, 1)), End: ptrVerse(verse(114, 6))}}

	if got := resumeFromFor(grouventity.RelaySlotTaken, sessions); got != nil {
		t.Fatalf("resumeFrom di akhir Al-Qur'an = %+v, mau nil", got)
	}
}

// Porsi yang baru dituntaskan tak punya lanjutan, walau ada sesi.
func TestCreateGroupSession_DoneHasNoResume(t *testing.T) {
	svc, _, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	res, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 20)),
		StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	})
	if err != nil {
		t.Fatalf("CreateGroupSession: %v", err)
	}

	if res.Slot.Status != grouventity.RelaySlotDone {
		t.Fatalf("porsi = %q, mau done", res.Slot.Status)
	}
	if res.Slot.ResumeFrom != nil {
		t.Fatalf("resumeFrom = %+v, mau nil untuk porsi done", res.Slot.ResumeFrom)
	}
}

// Menandai porsi milik anggota lain ditolak 403 NOT_YOUR_SLOT.
func TestCreateGroupSession_NotYourSlot(t *testing.T) {
	svc, store, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-other", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-other",
	})

	_, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-other", SlotID: slotID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 20)), StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	})
	if !errors.Is(err, apperror.ErrNotYourSlot) {
		t.Fatalf("err = %v, mau NOT_YOUR_SLOT", err)
	}
}

// Posisi akhir di luar boundary ayat porsi ditolak 422.
func TestCreateGroupSession_OutOfBounds(t *testing.T) {
	svc, _, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	_, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 21)), StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	})
	if !hasCode(err, apperror.ErrInvalidRequest) {
		t.Fatalf("err = %v, mau INVALID_REQUEST", err)
	}
}

// Porsi yang sudah 'done' tak bisa ditulis lagi.
func TestCreateGroupSession_AlreadyDone(t *testing.T) {
	svc, store, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	if _, ok, err := store.MarkDone(ctx, groupID, slotID); err != nil || !ok {
		t.Fatalf("MarkDone: ok=%v err=%v", ok, err)
	}

	_, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 20)), StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	})
	if !errors.Is(err, apperror.ErrRelaySlotAlreadyDone) {
		t.Fatalf("err = %v, mau RELAY_SLOT_ALREADY_DONE", err)
	}
}

// Porsi lewat tenggat ('missed') yang masih dipegang pemilik aslinya TETAP bisa
// dituntaskan menjadi 'done'. Sebelumnya MarkRelaySlotDone mengecualikan 'missed',
// sehingga porsi lewat tenggat yang dibaca sampai akhir tak pernah berubah status
// — mobile terus menyajikannya "bisa dibaca" dan menyimpan ulang memicu validasi
// kelanjutan posisi.
func TestCreateGroupSession_MissedSlotCanBeCompleted(t *testing.T) {
	svc, store, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	// Porsi sudah settle jadi 'missed' (lewat tenggat), masih milik u-host.
	store.slots[groupID][0].Status = grouventity.RelaySlotMissed
	store.slots[groupID][0].OpenForRelay = true

	res, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 20)),
		StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	})
	if err != nil {
		t.Fatalf("CreateGroupSession: %v", err)
	}

	if res.Slot.Status != grouventity.RelaySlotDone {
		t.Fatalf("porsi = %q, mau done", res.Slot.Status)
	}

	rec, ok, _ := store.findRelaySlot(ctx, groupID, slotID)
	if !ok || rec.Status != grouventity.RelaySlotDone {
		t.Fatalf("porsi di store = %q (ok=%v), mau done", rec.Status, ok)
	}
	if rec.OpenForRelay {
		t.Fatalf("porsi done harus open_for_relay=false, dapat %v", rec.OpenForRelay)
	}
}

// Grup lobby (belum start) ditolak 409 GROUP_NOT_STARTED.
func TestCreateGroupSession_GroupNotStarted(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, _ := seedJoinable(t, store, "u-host")

	rec := slot(groupID, 1, day(2026, 9, 12), 2, 1, 2, 20, grouventity.RelaySlotScheduled, "u-host")
	store.slots[groupID] = []repository.RelaySlotRecord{rec}

	_, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: rec.ID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 20)), StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	})
	if !errors.Is(err, apperror.ErrGroupNotStarted) {
		t.Fatalf("err = %v, mau GROUP_NOT_STARTED", err)
	}
}

// Start sesi baru harus lanjut setelah akhir sesi sebelumnya pada porsi sama.
func TestCreateGroupSession_ContinuationEnforced(t *testing.T) {
	svc, _, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	// Sesi pertama 2:1..2:10.
	if _, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 10)), StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	}); err != nil {
		t.Fatalf("sesi pertama: %v", err)
	}

	// Mundur ke 2:5 → ditolak.
	_, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 5), End: ptrVerse(verse(2, 12)), StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	})
	if !hasCode(err, apperror.ErrInvalidRequest) {
		t.Fatalf("err = %v, mau INVALID_REQUEST (mundur)", err)
	}

	// Lanjut di 2:11 → diterima.
	if _, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 11), End: ptrVerse(verse(2, 20)), StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	}); err != nil {
		t.Fatalf("sesi lanjutan: %v", err)
	}
}

// Sesi grup menulis rollup scope='group' (segmen bar analitik).
func TestCreateGroupSession_RecordsScopeGroupRollup(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, _ := seedJoinable(t, store, "u-host")

	rollup := &recordingRollup{}
	svc.WithSessionRollup(rollup)

	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g
	rec := slot(groupID, 1, day(2026, 9, 12), 2, 1, 2, 20, grouventity.RelaySlotTaken, "u-host")
	store.slots[groupID] = []repository.RelaySlotRecord{rec}

	if _, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: rec.ID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 20)),
		StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	}); err != nil {
		t.Fatalf("CreateGroupSession: %v", err)
	}

	if rollup.calls != 1 {
		t.Fatalf("rollup dipanggil %d kali, mau 1", rollup.calls)
	}
	if rollup.lastUserID != "u-host" || rollup.lastDuration != 600 {
		t.Fatalf("rollup = %+v", rollup)
	}
}

// TestSlotSessionHistory_MirrorsPersonalShape mengunci bahwa riwayat sesi satu
// porsi mengembalikan bentuk yang sama dengan GET /tracker/khatam/schedules/:id/sessions.
func TestSlotSessionHistory_MirrorsPersonalShape(t *testing.T) {
	svc, _, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	if _, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 5)), StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	}); err != nil {
		t.Fatalf("sesi 1: %v", err)
	}
	if _, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 6), End: ptrVerse(verse(2, 10)), StartedAt: startedAtFixed(), DurationSeconds: ptrInt(300),
	}); err != nil {
		t.Fatalf("sesi 2: %v", err)
	}

	history, err := svc.SlotSessionHistory(ctx, groupID, slotID, "u-host")
	if err != nil {
		t.Fatalf("SlotSessionHistory: %v", err)
	}

	if history.SlotID != slotID {
		t.Errorf("slotId = %q, mau %q", history.SlotID, slotID)
	}
	if history.TotalSessions != 2 {
		t.Errorf("totalSessions = %d, mau 2", history.TotalSessions)
	}
	if history.TotalDuration.Seconds != 900 {
		t.Errorf("totalDuration.seconds = %d, mau 900", history.TotalDuration.Seconds)
	}
	if len(history.Sessions) != 2 {
		t.Fatalf("sessions = %d, mau 2", len(history.Sessions))
	}
	if history.Sessions[0].SessionNumber != 1 || history.Sessions[1].SessionNumber != 2 {
		t.Errorf("sessionNumber = %d,%d, mau 1,2", history.Sessions[0].SessionNumber, history.Sessions[1].SessionNumber)
	}
	if history.SessionSummary == nil || history.SessionSummary.SessionCount != 2 {
		t.Fatalf("sessionSummary = %+v, mau sessionCount 2", history.SessionSummary)
	}
	if history.SessionSummary.ResumePosition == nil {
		t.Fatal("pemilik harus melihat resumePosition")
	}
	if history.SessionSummary.ResumePosition.Surah != 2 || history.SessionSummary.ResumePosition.Verse != 11 {
		t.Errorf("resumePosition = %+v, mau 2:11", history.SessionSummary.ResumePosition)
	}
}

// TestSlotSessionHistory_NonOwnerGetsNoResume mengunci BR-GROUP-1: posisi lanjut
// hanya untuk pemilik porsi.
func TestSlotSessionHistory_NonOwnerGetsNoResume(t *testing.T) {
	svc, store, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-other", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-other",
	})

	if _, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 5)), StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	}); err != nil {
		t.Fatalf("sesi: %v", err)
	}

	history, err := svc.SlotSessionHistory(ctx, groupID, slotID, "u-other")
	if err != nil {
		t.Fatalf("SlotSessionHistory: %v", err)
	}
	if history.SessionSummary == nil {
		t.Fatal("sessionSummary harus ada untuk anggota lain")
	}
	if history.SessionSummary.ResumePosition != nil {
		t.Errorf("anggota lain tak boleh melihat resumePosition, dapat %+v", history.SessionSummary.ResumePosition)
	}
}

// TestSlotSessionHistory_RejectsNonMemberAndUnknownSlot mengunci akses.
func TestSlotSessionHistory_RejectsNonMemberAndUnknownSlot(t *testing.T) {
	svc, _, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	if _, err := svc.SlotSessionHistory(ctx, groupID, slotID, "u-stranger"); !hasCode(err, apperror.ErrGroupNotMember) {
		t.Fatalf("non-anggota: mau GROUP_NOT_MEMBER, dapat %v", err)
	}
	if _, err := svc.SlotSessionHistory(ctx, groupID, "slot-hantu", "u-host"); !hasCode(err, apperror.ErrRelaySlotNotFound) {
		t.Fatalf("slot tak dikenal: mau RELAY_SLOT_NOT_FOUND, dapat %v", err)
	}
}

// TestResolveRequestID_HashesNonUUID menutup kontrak idempotensi grup: kunci
// non-UUID dari klien (mis. timestamp epoch milidetik) harus dipetakan ke UUID
// valid yang deterministik. Sebelumnya nilai seperti itu diteruskan mentah lalu
// dibuang diam-diam oleh penyimpanan, sehingga retry kehilangan idempotensinya
// tanpa error apa pun.
func TestResolveRequestID_HashesNonUUID(t *testing.T) {
	raw := "1789119030579" // 13-digit Unix millisecond, seperti yang dikirim mobile

	first := resolveRequestID(&raw)
	second := resolveRequestID(&raw)

	if first != second {
		t.Fatalf("kunci non-UUID harus deterministik: %s != %s", first, second)
	}
	if _, err := uuid.Parse(first); err != nil {
		t.Fatalf("hasil harus UUID valid, dapat %s: %v", first, err)
	}
}

// TestResolveRequestID_KeepsValidUUID: kunci yang sudah UUID diteruskan apa
// adanya, sehingga id pilihan klien adalah id yang tersimpan.
func TestResolveRequestID_KeepsValidUUID(t *testing.T) {
	original := uuid.NewString()

	if got := resolveRequestID(&original); got != original {
		t.Fatalf("UUID valid harus dipertahankan: mau %s, dapat %s", original, got)
	}
}

// TestResolveRequestID_BlankYieldsFreshUUID: tanpa kunci, tiap panggilan
// menghasilkan id baru (klien tidak meminta idempotensi).
func TestResolveRequestID_BlankYieldsFreshUUID(t *testing.T) {
	blank := ""

	// Simpan tiap hasil lebih dulu: resolveRequestID TIDAK murni (tiap panggilan
	// membuat UUID baru), jadi dua pemanggilan memang harus berbeda. Ditulis
	// begini agar maksudnya jelas — bukan sebagai ungkapan statis.
	first, second := resolveRequestID(&blank), resolveRequestID(&blank)
	if first == second {
		t.Fatal("nilai kosong harus menghasilkan id baru tiap panggilan")
	}

	nilFirst, nilSecond := resolveRequestID(nil), resolveRequestID(nil)
	if nilFirst == nilSecond {
		t.Fatal("nil harus menghasilkan id baru tiap panggilan")
	}
}

// --- helpers ---

func ptrVerse(v grouventity.VersePosition) *grouventity.VersePosition { return &v }
func ptrInt(v int) *int                                               { return &v }

// hasCode membandingkan kode error apperror (WithMessage menyalin kode, jadi
// errors.Is tak berlaku untuk sentinel yang dibungkus pesan kustom).
func hasCode(err error, target *apperror.Error) bool {
	return apperror.As(err).Code == target.Code
}

// recordingRollup merekam pemanggilan rollup untuk verifikasi.
type recordingRollup struct {
	calls        int
	lastUserID   string
	lastDuration int
	lastPages    int
	lastVerses   int
}

func (r *recordingRollup) RecordGroupSessionRollup(ctx context.Context, userID string, activityDate time.Time, durationSeconds, pagesRead, versesRead int, windowKey string) error {
	r.calls++
	r.lastUserID = userID
	r.lastDuration = durationSeconds
	r.lastPages = pagesRead
	r.lastVerses = versesRead
	return nil
}

// recordingInvalidator merekam invalidasi cache analytics untuk verifikasi.
type recordingInvalidator struct {
	calls      int
	lastUserID string
	err        error
}

func (r *recordingInvalidator) InvalidateAnalytics(_ context.Context, userID string) error {
	r.calls++
	r.lastUserID = userID
	return r.err
}

// Sesi grup menginvalidasi cache analytics pribadi, agar `GET /analytics`
// tidak menyajikan response basi yang menyembunyikan kontribusi grup.
func TestCreateGroupSession_InvalidatesAnalyticsCache(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, _ := seedJoinable(t, store, "u-host")

	rollup := &recordingRollup{}
	invalidator := &recordingInvalidator{}
	svc.WithSessionRollup(rollup).WithAnalyticsCache(invalidator)

	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g
	rec := slot(groupID, 1, day(2026, 9, 12), 2, 1, 2, 20, grouventity.RelaySlotTaken, "u-host")
	store.slots[groupID] = []repository.RelaySlotRecord{rec}

	if _, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: rec.ID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 20)),
		StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	}); err != nil {
		t.Fatalf("CreateGroupSession: %v", err)
	}

	if rollup.calls != 1 {
		t.Fatalf("rollup dipanggil %d kali, mau 1", rollup.calls)
	}
	if invalidator.calls != 1 {
		t.Fatalf("invalidasi cache dipanggil %d kali, mau 1", invalidator.calls)
	}
	if invalidator.lastUserID != "u-host" {
		t.Fatalf("invalidasi untuk %q, mau u-host", invalidator.lastUserID)
	}
}

// Tanpa rollup (tak ada yang menulis ke sumber analytics), cache TIDAK dibuang:
// tak ada data baru, jadi membuang cache hanya memperbanyak query DB.
func TestCreateGroupSession_SkipsInvalidationWithoutRollup(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, _ := seedJoinable(t, store, "u-host")

	invalidator := &recordingInvalidator{}
	svc.WithAnalyticsCache(invalidator) // tanpa WithSessionRollup

	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g
	rec := slot(groupID, 1, day(2026, 9, 12), 2, 1, 2, 20, grouventity.RelaySlotTaken, "u-host")
	store.slots[groupID] = []repository.RelaySlotRecord{rec}

	if _, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: rec.ID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 20)),
		StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	}); err != nil {
		t.Fatalf("CreateGroupSession: %v", err)
	}

	if invalidator.calls != 0 {
		t.Fatalf("invalidasi tak boleh jalan tanpa rollup, dipanggil %d kali", invalidator.calls)
	}
}

// Kegagalan invalidasi cache TIDAK menggagalkan sesi yang sudah tersimpan.
func TestCreateGroupSession_InvalidationFailureIsNotFatal(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, _ := seedJoinable(t, store, "u-host")

	rollup := &recordingRollup{}
	invalidator := &recordingInvalidator{err: errors.New("redis down")}
	svc.WithSessionRollup(rollup).WithAnalyticsCache(invalidator)

	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g
	rec := slot(groupID, 1, day(2026, 9, 12), 2, 1, 2, 20, grouventity.RelaySlotTaken, "u-host")
	store.slots[groupID] = []repository.RelaySlotRecord{rec}

	res, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: rec.ID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 20)),
		StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	})
	if err != nil {
		t.Fatalf("sesi harus tetap sukses meski invalidasi gagal, dapat %v", err)
	}
	if res.Session.ID == "" {
		t.Fatal("sesi harus tersimpan")
	}
}

// POST sesi membawa ringkasan porsi yang mencerminkan sesi yang baru disimpan.
func TestCreateGroupSession_IncludesSlotSummary(t *testing.T) {
	svc, _, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	res, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 10)),
		StartedAt: startedAtFixed(), DurationSeconds: ptrInt(300),
	})
	if err != nil {
		t.Fatalf("CreateGroupSession: %v", err)
	}

	sum := res.Slot.SessionSummary
	if sum == nil {
		t.Fatal("sessionSummary harus terisi setelah sesi disimpan")
	}
	if sum.SessionCount != 1 || sum.TotalDuration.Seconds != 300 {
		t.Fatalf("ringkasan = %+v, mau 1 sesi / 300 detik", sum)
	}
	if sum.LastReadPosition == nil || sum.LastReadPosition.Verse != 10 {
		t.Fatalf("posisi terakhir = %+v, mau Al-Baqarah 10", sum.LastReadPosition)
	}
	// Porsi ini milik pemanggil dan belum tuntas → posisi lanjutnya terisi, dan
	// harus sama persis dengan resumeFrom di level porsi.
	if sum.ResumePosition == nil || sum.ResumePosition.Surah != 2 || sum.ResumePosition.Verse != 11 {
		t.Fatalf("resumePosition = %+v, mau Al-Baqarah 11", sum.ResumePosition)
	}
	if res.Slot.ResumeFrom == nil || res.Slot.ResumeFrom.Verse != sum.ResumePosition.Verse {
		t.Fatalf("resumePosition (%+v) harus sama dengan resumeFrom (%+v)", sum.ResumePosition, res.Slot.ResumeFrom)
	}
}

// Ringkasan tetap terisi walau sesi ini menuntaskan porsi: riwayatnya nyata.
// Yang menjadi null pada porsi tuntas hanyalah resumeFrom — dan
// sessionSummary.resumePosition yang memakai aturan yang sama.
func TestCreateGroupSession_DoneKeepsSummary(t *testing.T) {
	svc, _, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	res, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 20)),
		StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	})
	if err != nil {
		t.Fatalf("CreateGroupSession: %v", err)
	}

	if res.Slot.Status != grouventity.RelaySlotDone {
		t.Fatalf("porsi = %q, mau done", res.Slot.Status)
	}
	if res.Slot.SessionSummary == nil || res.Slot.SessionSummary.SessionCount != 1 {
		t.Fatalf("ringkasan porsi tuntas harus tetap terisi: %+v", res.Slot.SessionSummary)
	}
	if res.Slot.ResumeFrom != nil {
		t.Fatalf("resumeFrom porsi tuntas harus null: %+v", res.Slot.ResumeFrom)
	}
	// Porsi tuntas tak punya lanjutan — sama seperti resumeFrom di atas, supaya
	// klien yang membaca posisi lanjut dari sessionSummary tak disesatkan.
	if res.Slot.SessionSummary.ResumePosition != nil {
		t.Fatalf("resumePosition porsi tuntas harus null: %+v", res.Slot.SessionSummary.ResumePosition)
	}
}

// Sesi grup hanya membaca Surah & Verse dari payload; nama surah yang dikirim
// klien (termasuk kosong) diabaikan dan diisi dari metadata. Record yang
// tersimpan harus punya nama lengkap di start maupun end.
func TestCreateGroupSession_EnrichesClientPositionNames(t *testing.T) {
	svc, store, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	// Nama sengaja dikosongkan, meniru klien yang tak mengirimkannya.
	start := grouventity.VersePosition{Surah: 2, Verse: 1}
	end := grouventity.VersePosition{Surah: 2, Verse: 10}

	if _, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: start, End: &end,
		StartedAt: startedAtFixed(), DurationSeconds: ptrInt(300),
	}); err != nil {
		t.Fatalf("CreateGroupSession: %v", err)
	}

	records := store.sessions[groupID]
	if len(records) != 1 {
		t.Fatalf("sesi tersimpan = %d, mau 1", len(records))
	}
	rec := records[0]

	if rec.Start == nil || rec.Start.SurahNameID != "Al-Baqarah" {
		t.Errorf("start surahNameId = %+v, mau Al-Baqarah", rec.Start)
	}
	if rec.Start == nil || rec.Start.SurahNameArabic != "البقرة" {
		t.Errorf("start surahNameArabic = %+v, mau البقرة", rec.Start)
	}
	if rec.End == nil || rec.End.SurahNameID != "Al-Baqarah" {
		t.Errorf("end surahNameId = %+v, mau Al-Baqarah", rec.End)
	}
	if rec.End == nil || rec.End.SurahNameArabic != "البقرة" {
		t.Errorf("end surahNameArabic = %+v, mau البقرة", rec.End)
	}
	// juz/page juga diisi dari metadata, bukan dari klien (yang mengirim 0).
	if rec.Start == nil || rec.Start.Juz == 0 || rec.Start.Page == 0 {
		t.Errorf("start juz/page tidak terisi: %+v", rec.Start)
	}
}

// ---------------------------------------------------------------------------
// E0 (khatam-group.md §10.4): transisi grup active → completed.
// ---------------------------------------------------------------------------

// Porsi TERAKHIR yang tuntas menandai grup 'completed'. Inilah titik "selesai"
// yang sebelumnya tak pernah ada — status grup dulu membeku di 'active' walau
// 100% porsi sudah tuntas, sehingga riwayat tak menampilkan "selesai".
func TestCreateGroupSession_LastPortionCompletesGroup(t *testing.T) {
	svc, store, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	// Prasyarat: grup masih active sebelum porsi terakhir tuntas.
	if got := store.groups[groupID].Status; got != grouventity.GroupStatusActive {
		t.Fatalf("status awal = %q, mau active", got)
	}

	if _, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 20)),
		StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	}); err != nil {
		t.Fatalf("CreateGroupSession: %v", err)
	}

	if got := store.groups[groupID].Status; got != grouventity.GroupStatusCompleted {
		t.Fatalf("status setelah porsi terakhir tuntas = %q, mau completed", got)
	}
}

// Selama MASIH ada porsi lain yang belum 'done', grup TIDAK ditandai selesai —
// memastikan status baru berubah di porsi terakhir, bukan porsi pertama.
func TestCreateGroupSession_GroupStaysActiveWhileSlotsRemain(t *testing.T) {
	svc, store, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	// Tambah satu porsi lagi yang masih 'scheduled' — grup belum selesai.
	extra := slot(groupID, 2, day(2026, 9, 13), 1, 21, 40, 20, grouventity.RelaySlotScheduled, "u-host")
	store.slots[groupID] = append(store.slots[groupID], extra)

	if _, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 20)),
		StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	}); err != nil {
		t.Fatalf("CreateGroupSession: %v", err)
	}

	if got := store.groups[groupID].Status; got != grouventity.GroupStatusActive {
		t.Fatalf("status dengan porsi sisa = %q, mau active", got)
	}
}

// Sesi ulang pada grup yang SUDAH selesai tidak memicu transisi kedua: status
// tetap 'completed' dan CompleteIfFinished mengembalikan false (bukan transisi).
// Ini lapis pertama "sekali jalan" (dedup notifikasi adalah lapis kedua).
func TestCreateGroupSession_CompletionIsOnceOff(t *testing.T) {
	_, store, groupID, _ := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	// Semua porsi sudah 'done' dan grup sudah 'completed'.
	store.slots[groupID][0].Status = grouventity.RelaySlotDone
	g := store.groups[groupID]
	g.Status = grouventity.GroupStatusCompleted
	store.groups[groupID] = g

	// Panggilan langsung ke seam: bukan transisi karena status bukan 'active'.
	transitioned, err := store.CompleteIfFinished(ctx, groupID)
	if err != nil {
		t.Fatalf("CompleteIfFinished: %v", err)
	}
	if transitioned {
		t.Fatalf("CompleteIfFinished pada grup yang sudah completed = true, mau false")
	}
	if got := store.groups[groupID].Status; got != grouventity.GroupStatusCompleted {
		t.Fatalf("status = %q, mau tetap completed", got)
	}

	// Grup tanpa porsi sama sekali juga bukan transisi (tak ada yang tuntas).
	empty := "grp-empty-slots"
	store.groups[empty] = repository.GroupRecord{ID: empty, HostUserID: "u-host", Status: grouventity.GroupStatusActive}
	if transitioned, _ := store.CompleteIfFinished(ctx, empty); transitioned {
		t.Fatalf("grup tanpa porsi = true, mau false (belum ada yang tuntas)")
	}
}

// Rantai penuh E0 → riwayat: menutup porsi terakhir menandai grup 'completed',
// sehingga kartu riwayat anggota berubah dari "Aktif" menjadi "Tuntas". Dulu ini
// mustahil karena status grup tak pernah ditulis (selalu 'active').
func TestCreateGroupSession_CompletionShowsInHistory(t *testing.T) {
	svc, store, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	// Daftarkan grup ke riwayat host supaya muncul di History.
	store.history["u-host"] = []string{groupID}

	before, err := svc.History(ctx, "u-host")
	if err != nil {
		t.Fatalf("History sebelum: %v", err)
	}
	if before[0].Status != grouventity.ArchiveStatusActive {
		t.Fatalf("status riwayat sebelum = %q, mau active", before[0].Status)
	}

	if _, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 20)),
		StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	}); err != nil {
		t.Fatalf("CreateGroupSession: %v", err)
	}

	after, err := svc.History(ctx, "u-host")
	if err != nil {
		t.Fatalf("History sesudah: %v", err)
	}
	if after[0].Status != grouventity.ArchiveStatusCompleted {
		t.Fatalf("status riwayat sesudah = %q, mau completed (tuntas)", after[0].Status)
	}
}

// ---------------------------------------------------------------------------
// myProgressPercent: progres PRIBADI pemanggil di response POST sesi.
// ---------------------------------------------------------------------------

// Menutup seluruh ayat porsi → porsi 'done' → progres pribadi 100. Angka ini
// yang dipakai mobile untuk memperbarui progres dirinya secara reaktif.
func TestCreateGroupSession_MyProgressReflectsOwnCompletion(t *testing.T) {
	svc, _, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	res, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 20)),
		StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	})
	if err != nil {
		t.Fatalf("CreateGroupSession: %v", err)
	}

	if res.MyProgressPercent == nil {
		t.Fatal("myProgressPercent harus terisi (pemanggil memegang porsi)")
	}
	if *res.MyProgressPercent != 100 {
		t.Fatalf("myProgressPercent = %d, mau 100", *res.MyProgressPercent)
	}
}

// Sesi parsial (porsi belum 'done') → progres pribadi 0, bukan null: pemanggil
// sudah memegang porsi, jadi angka 0 bermakna.
func TestCreateGroupSession_MyProgressZeroBeforeDone(t *testing.T) {
	svc, _, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	res, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 10)),
		StartedAt: startedAtFixed(), DurationSeconds: ptrInt(300),
	})
	if err != nil {
		t.Fatalf("CreateGroupSession: %v", err)
	}

	if res.MyProgressPercent == nil {
		t.Fatal("myProgressPercent harus terisi angka 0, bukan null")
	}
	if *res.MyProgressPercent != 0 {
		t.Fatalf("myProgressPercent = %d, mau 0", *res.MyProgressPercent)
	}
}

// Rasio pribadi memakai rumus yang sama dengan roster/analytics: porsi done ÷
// total porsi yang dipegang. 1 dari 4 tuntas → 25.
func TestCreateGroupSession_MyProgressMatchesRosterFormula(t *testing.T) {
	svc, store, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	// Pemanggil memegang 4 porsi; satu di antaranya sudah 'done'.
	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 2, day(2026, 9, 13), 2, 21, 2, 40, grouventity.RelaySlotDone, "u-host"),
		slot(groupID, 3, day(2026, 9, 14), 2, 41, 2, 60, grouventity.RelaySlotScheduled, "u-host"),
		slot(groupID, 4, day(2026, 9, 15), 2, 61, 2, 80, grouventity.RelaySlotScheduled, "u-host"),
	}
	// Porsi yang dituntaskan sesi ini masih 'taken' di store.
	store.slots[groupID] = append(store.slots[groupID], slot(groupID, 1, day(2026, 9, 12), 2, 1, 2, 20, grouventity.RelaySlotTaken, "u-host"))

	res, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 20)),
		StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	})
	if err != nil {
		t.Fatalf("CreateGroupSession: %v", err)
	}

	if res.MyProgressPercent == nil {
		t.Fatal("myProgressPercent harus terisi")
	}
	if *res.MyProgressPercent != 50 {
		t.Fatalf("myProgressPercent = %d, mau 50 (2 done dari 4 porsi)", *res.MyProgressPercent)
	}
}

// Progres pribadi mengikuti pemanggil, BUKAN pemegang porsi lain: anggota biasa
// yang menuntaskan porsinya sendiri tetap melihat angkanya sendiri.
func TestCreateGroupSession_MyProgressIsCallerScoped(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, _ := seedJoinable(t, store, "u-host")

	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-other", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-other",
	})

	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	// Host memegang 3 porsi (2 done) → 66. u-other memegang 1 porsi taken.
	otherSlot := slot(groupID, 2, day(2026, 9, 13), 2, 21, 2, 40, grouventity.RelaySlotTaken, "u-other")
	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 12), 2, 1, 2, 20, grouventity.RelaySlotTaken, "u-host"),
		slot(groupID, 3, day(2026, 9, 14), 2, 41, 2, 60, grouventity.RelaySlotDone, "u-host"),
		slot(groupID, 4, day(2026, 9, 15), 2, 61, 2, 80, grouventity.RelaySlotDone, "u-host"),
		otherSlot,
	}

	res, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-other", SlotID: otherSlot.ID,
		Start: verse(2, 21), End: ptrVerse(verse(2, 40)),
		StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	})
	if err != nil {
		t.Fatalf("CreateGroupSession: %v", err)
	}

	// u-other: 1 porsi, kini done → 100. Bukan angka host (2/3).
	if res.MyProgressPercent == nil || *res.MyProgressPercent != 100 {
		t.Fatalf("myProgressPercent = %v, mau 100 (milik pemanggil)", res.MyProgressPercent)
	}
}

// myProgressPercent mengembalikan nil (bukan 0) saat anggota belum pernah
// memegang porsi — aturan nullability yang sama dengan roster §6.0.2.
func TestMyProgressPercent_NilWhenNoPortionsHeld(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, _ := seedJoinable(t, store, "u-host")

	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g
	store.slots[groupID] = []repository.RelaySlotRecord{
		slot(groupID, 1, day(2026, 9, 12), 2, 1, 2, 20, grouventity.RelaySlotTaken, "u-elsewhere"),
	}

	if got := svc.myProgressPercent(ctx, groupID, "u-host"); got != nil {
		t.Fatalf("myProgressPercent tanpa porsi = %v, mau nil bukan 0", *got)
	}
}

// Agregat gagal dihitung → angka pribadi nil, bukan 0, dan tak ada panic:
// response sesi tetap sah (best-effort).
func TestMyProgressPercent_NilOnReadFailure(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, _ := seedJoinable(t, store, "u-host")

	store.countHeldErr = errors.New("db down")

	if got := svc.myProgressPercent(ctx, groupID, "u-host"); got != nil {
		t.Fatalf("myProgressPercent saat agregat gagal = %v, mau nil", *got)
	}
}

// myProgressPercent TIDAK menarik seluruh papan: ia memakai satu agregat
// (CountHeldByStatus). Tes ini mengunci sifat itu — kalau seseorang mengganti
// implementasinya kembali ke ListByGroup, ia akan gagal.
func TestMyProgressPercent_UsesAggregateNotFullBoard(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
	ctx := context.Background()
	groupID, _ := seedJoinable(t, store, "u-host")

	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	// Banyak porsi: 50 milik pemanggil (10 done). Yang penting, apa pun
	// jumlahnya, jalur ini tetap satu panggilan agregat.
	for i := 0; i < 50; i++ {
		status := grouventity.RelaySlotTaken
		if i < 10 {
			status = grouventity.RelaySlotDone
		}
		store.slots[groupID] = append(store.slots[groupID],
			slot(groupID, i+1, day(2026, 9, 12), 2, 1+(i%20), 2, 20, status, "u-host"))
	}

	store.resetReadCalls()

	got := svc.myProgressPercent(ctx, groupID, "u-host")
	if got == nil || *got != 20 {
		t.Fatalf("myProgressPercent = %v, mau 20 (10 dari 50 porsi)", got)
	}

	// Satu panggilan agregat, bukan daftar seluruh papan.
	if n := store.readCalls["CountHeldByStatus"]; n != 1 {
		t.Fatalf("CountHeldByStatus dipanggil %d kali, mau 1", n)
	}
	if n := store.readCalls["ListByGroup"]; n != 0 {
		t.Fatalf("ListByGroup dipanggil %d kali, mau 0 (jangan tarik seluruh papan)", n)
	}
}
