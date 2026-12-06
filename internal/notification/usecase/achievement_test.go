package usecase

import (
	"context"
	"strings"
	"testing"
	"time"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/pkg/i18n"
)

// TestKhatamCelebrationHappensOnce is BR-NOTIF-7: a repeated call, whether from a
// retry or a second job run, must not celebrate twice.
func TestKhatamCelebrationHappensOnce(t *testing.T) {
	service, items, _, _, _ := testService(t)
	ctx := context.Background()

	if err := service.RecordKhatamCompleted(ctx, "user-1", "plan-a", khatamFullStart()); err != nil {
		t.Fatalf("record: %v", err)
	}

	if err := service.RecordKhatamCompleted(ctx, "user-1", "plan-a", khatamFullStart()); err != nil {
		t.Fatalf("record again: %v", err)
	}

	all := items.all()
	if len(all) != 1 {
		t.Fatalf("expected exactly one row, got %d", len(all))
	}

	if all[0].Kind != entity.KindKhatamCompleted {
		t.Errorf("expected kind %s, got %s", entity.KindKhatamCompleted, all[0].Kind)
	}

	if all[0].PushStatus != entity.PushPending {
		t.Errorf("expected the push to be queued, got %s", all[0].PushStatus)
	}
}

// TestSecondPlanIsNotAFirstPlan covers the evergreen key: only the very first
// plan is welcomed.
func TestSecondPlanIsNotAFirstPlan(t *testing.T) {
	service, items, _, _, _ := testService(t)
	ctx := context.Background()

	_, created, err := service.RecordFirstPlan(ctx, "user-1")
	if err != nil {
		t.Fatalf("record: %v", err)
	}

	if !created {
		t.Error("expected the first call to create the celebration")
	}

	_, created, err = service.RecordFirstPlan(ctx, "user-1")
	if err != nil {
		t.Fatalf("record again: %v", err)
	}

	if created {
		t.Error("expected the second call to be a no-op")
	}

	if got := len(items.all()); got != 1 {
		t.Errorf("expected one row, got %d", got)
	}
}

// TestKhatamCelebrationIsPerPlan is the other side: a second finished khatam is
// its own moment.
func TestKhatamCelebrationIsPerPlan(t *testing.T) {
	service, items, _, _, _ := testService(t)
	ctx := context.Background()

	_ = service.RecordKhatamCompleted(ctx, "user-1", "plan-a", khatamFullStart())
	_ = service.RecordKhatamCompleted(ctx, "user-1", "plan-b", khatamFullStart())

	if got := len(items.all()); got != 2 {
		t.Errorf("expected two rows, got %d", got)
	}
}

func TestReconcileAchievementsRecordsAStreakMilestone(t *testing.T) {
	service, items, _, _, _ := testService(t)
	ctx := context.Background()

	lastActive := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)

	service.progress = &fakeProgress{candidates: []entity.Progress{{
		UserID:         "user-1",
		CurrentStreak:  7,
		LastActiveDate: &lastActive,
	}}}

	recorded, err := service.ReconcileAchievements(ctx, time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC), 10)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	if recorded != 1 {
		t.Fatalf("expected one milestone recorded, got %d", recorded)
	}

	all := items.all()
	if all[0].Kind != entity.KindStreak7 {
		t.Errorf("expected kind %s, got %s", entity.KindStreak7, all[0].Kind)
	}
}

// TestStreakMilestoneDoesNotRepeatTheNextDay is the reason the dedup key carries
// the run's start rather than the current date.
func TestStreakMilestoneDoesNotRepeatTheNextDay(t *testing.T) {
	service, items, _, _, _ := testService(t)
	ctx := context.Background()

	firstActive := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)
	service.progress = &fakeProgress{candidates: []entity.Progress{{
		UserID:         "user-1",
		CurrentStreak:  7,
		LastActiveDate: &firstActive,
	}}}

	if _, err := service.ReconcileAchievements(ctx, time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC), 10); err != nil {
		t.Fatalf("first reconcile: %v", err)
	}

	// The next morning the streak is eight; the run is the same one.
	nextActive := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	service.progress = &fakeProgress{candidates: []entity.Progress{{
		UserID:         "user-1",
		CurrentStreak:  8,
		LastActiveDate: &nextActive,
	}}}

	if _, err := service.ReconcileAchievements(ctx, time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC), 10); err != nil {
		t.Fatalf("second reconcile: %v", err)
	}

	if got := len(items.all()); got != 1 {
		t.Errorf("expected the milestone to stay recorded once, got %d rows", got)
	}
}

// TestRebuiltStreakEarnsASecondCelebration is the counterpart: a reader who lost
// a streak and rebuilt it deserves the moment again.
func TestRebuiltStreakEarnsASecondCelebration(t *testing.T) {
	service, items, _, _, _ := testService(t)
	ctx := context.Background()

	firstActive := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)
	service.progress = &fakeProgress{candidates: []entity.Progress{{
		UserID: "user-1", CurrentStreak: 7, LastActiveDate: &firstActive,
	}}}

	if _, err := service.ReconcileAchievements(ctx, time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC), 10); err != nil {
		t.Fatalf("first reconcile: %v", err)
	}

	secondActive := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	service.progress = &fakeProgress{candidates: []entity.Progress{{
		UserID: "user-1", CurrentStreak: 7, LastActiveDate: &secondActive,
	}}}

	if _, err := service.ReconcileAchievements(ctx, time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC), 10); err != nil {
		t.Fatalf("second reconcile: %v", err)
	}

	if got := len(items.all()); got != 2 {
		t.Errorf("expected a second celebration, got %d rows", got)
	}
}

func TestReconcileAchievementsRecordsAJuzMilestone(t *testing.T) {
	service, items, _, _, _ := testService(t)
	ctx := context.Background()

	lastActive := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)

	service.progress = &fakeProgress{candidates: []entity.Progress{{
		UserID:         "user-1",
		TotalPagesRead: 105,
		PagesReadToday: 10,
		LastActiveDate: &lastActive,
	}}}
	service.activePlan = &fakeActivePlan{plans: map[string]entity.ActivePlanProgress{
		"user-1": {PlanID: "plan-1", LastPage: 105},
	}}

	if _, err := service.ReconcileAchievements(ctx, time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC), 10); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	all := items.all()
	if len(all) != 1 {
		t.Fatalf("expected one milestone, got %d", len(all))
	}

	if all[0].Kind != entity.KindJuz5 {
		t.Errorf("expected kind %s, got %s", entity.KindJuz5, all[0].Kind)
	}
}

// TestReconcileAchievementsHonoursTheSwitch keeps the achievement channel
// silenceable on its own.
func TestReconcileAchievementsHonoursTheSwitch(t *testing.T) {
	service, items, _, preferences, _ := testService(t)
	ctx := context.Background()

	preferences.byUser["user-1"] = entity.Preferences{
		UserID:            "user-1",
		PencapaianEnabled: false,
	}

	lastActive := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)
	service.progress = &fakeProgress{candidates: []entity.Progress{{
		UserID: "user-1", CurrentStreak: 7, LastActiveDate: &lastActive,
	}}}

	recorded, err := service.ReconcileAchievements(ctx, time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC), 10)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	if recorded != 0 || len(items.all()) != 0 {
		t.Errorf("expected nothing recorded for a silenced reader, got %d", recorded)
	}
}

// TestReconcileAchievementsUsesTheRowsOwnDate guards the timezone seam: the
// stored date is the reader's local one, so the milestone must be judged against
// the row rather than against the caller's UTC date.
func TestReconcileAchievementsUsesTheRowsOwnDate(t *testing.T) {
	service, _, _, _, _ := testService(t)
	ctx := context.Background()

	lastActive := time.Date(2026, 9, 28, 0, 0, 0, 0, time.UTC)
	progress := &fakeProgress{candidates: []entity.Progress{{
		UserID: "user-1", CurrentStreak: 7, LastActiveDate: &lastActive,
	}}}

	service.progress = progress

	if _, err := service.ReconcileAchievements(ctx, time.Date(2026, 9, 29, 4, 0, 0, 0, time.UTC), 10); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	if !progress.askedFor.Equal(time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("expected the caller's date to be passed through, got %s", progress.askedFor)
	}
}

// TestFirstPlanIsAListRowWithoutAPush pins the deliberate choice: the reader is
// already in the app that created the plan, so the celebration is recorded for
// the notification centre and no push is queued for it.
func TestFirstPlanIsAListRowWithoutAPush(t *testing.T) {
	service, items, _, _, _ := testService(t)

	_, created, err := service.RecordFirstPlan(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("record: %v", err)
	}

	if !created {
		t.Fatal("expected the row to be created")
	}

	all := items.all()
	if len(all) != 1 {
		t.Fatalf("expected 1 item stored, got %d", len(all))
	}

	if all[0].Kind != entity.KindFirstPlan {
		t.Errorf("expected kind %s, got %s", entity.KindFirstPlan, all[0].Kind)
	}

	if all[0].PushStatus != entity.PushNotApplicable {
		t.Errorf("expected a list-only row, got push status %s", all[0].PushStatus)
	}
}

// TestAchievementIsStampedInTheReadersTimezone guards the ceiling: the row and
// the ceiling that counts it must agree on the day, otherwise a reader east of
// UTC gets two system pushes in one local day. At 19:00 UTC it is already the
// next day in Jakarta.
func TestAchievementIsStampedInTheReadersTimezone(t *testing.T) {
	service, items, _, _, _ := testService(t)
	service.WithClock(func() time.Time {
		return time.Date(2026, 9, 29, 19, 0, 0, 0, time.UTC)
	})

	if err := service.RecordKhatamCompleted(context.Background(), "user-1", "plan-a", khatamFullStart()); err != nil {
		t.Fatalf("record: %v", err)
	}

	all := items.all()
	if len(all) != 1 {
		t.Fatalf("expected one row, got %d", len(all))
	}

	want := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	if !all[0].LocalDate.Equal(want) {
		t.Errorf("expected the row stamped %s, got %s", want, all[0].LocalDate)
	}
}

// khatamFullStart is the start position of a plan that covers the whole Quran.
func khatamFullStart() entity.KhatamStart {
	return entity.KhatamStart{Surah: 1, Verse: 1, SurahName: "Al-Fatihah"}
}

// TestKhatamFromFirstPageClaimsTheWholeQuran pins the full form: a plan that
// began at Al-Fatihah 1:1 did carry the reader through the whole Quran, and the
// wording says so.
func TestKhatamFromFirstPageClaimsTheWholeQuran(t *testing.T) {
	service, items, _, _, _ := testService(t)

	if err := service.RecordKhatamCompleted(context.Background(), "user-1", "plan-a", khatamFullStart()); err != nil {
		t.Fatalf("record: %v", err)
	}

	all := items.all()
	if len(all) != 1 {
		t.Fatalf("expected one row, got %d", len(all))
	}

	if !strings.Contains(all[0].Body, "halaman pertama sampai halaman terakhir") {
		t.Errorf("expected the whole-Quran wording, got %q", all[0].Body)
	}
}

// TestKhatamFromLaterSurahNamesTheSurah is the honest other form: a plan that
// began at An-Nas finished its schedule, not the whole Quran, so the wording
// names the surah and never claims the first page.
func TestKhatamFromLaterSurahNamesTheSurah(t *testing.T) {
	service, items, _, _, _ := testService(t)

	start := entity.KhatamStart{Surah: 114, Verse: 1, SurahName: "An-Nas"}
	if err := service.RecordKhatamCompleted(context.Background(), "user-1", "plan-a", start); err != nil {
		t.Fatalf("record: %v", err)
	}

	all := items.all()
	if len(all) != 1 {
		t.Fatalf("expected one row, got %d", len(all))
	}

	if !strings.Contains(all[0].Body, "An-Nas") {
		t.Errorf("expected the starting surah to be named, got %q", all[0].Body)
	}

	if strings.Contains(all[0].Body, "halaman pertama") {
		t.Errorf("a mid-Quran plan must not claim the first page, got %q", all[0].Body)
	}
}

// TestKhatamFromLaterAyahOfFatihahIsPartway pins the boundary: beginning at
// Al-Fatihah ayah 3 is not the whole Quran, even though it is the same surah.
func TestKhatamFromLaterAyahOfFatihahIsPartway(t *testing.T) {
	service, items, _, _, _ := testService(t)

	start := entity.KhatamStart{Surah: 1, Verse: 3, SurahName: "Al-Fatihah"}
	if err := service.RecordKhatamCompleted(context.Background(), "user-1", "plan-a", start); err != nil {
		t.Fatalf("record: %v", err)
	}

	all := items.all()
	if len(all) != 1 {
		t.Fatalf("expected one row, got %d", len(all))
	}

	if strings.Contains(all[0].Body, "halaman pertama") {
		t.Errorf("a plan that began at ayah 3 must not claim the first page, got %q", all[0].Body)
	}
}

// The push text follows the recipient's stored language, not the language of a
// request and not the default.
func TestFirstPlanPushUsesTheRecipientsLanguage(t *testing.T) {
	service, items, _, _, _ := testService(t)
	service = service.WithLanguageReader(fakeLanguages{"user-1": "en"})

	if _, _, err := service.RecordFirstPlan(context.Background(), "user-1"); err != nil {
		t.Fatalf("record: %v", err)
	}

	all := items.all()
	if len(all) != 1 {
		t.Fatalf("expected one row, got %d", len(all))
	}

	want := iconSprout + " " + i18n.T(i18n.LocaleEN, "notification.firstPlan.title")
	if all[0].Title != want {
		t.Errorf("push title = %q, want %q", all[0].Title, want)
	}
}

// A value that is not id/en in the database falls back to the default instead of
// failing the notification.
func TestPushFallsBackOnAnInvalidStoredLanguage(t *testing.T) {
	service, items, _, _, _ := testService(t)
	service = service.WithLanguageReader(fakeLanguages{"user-1": "fr"})

	if _, _, err := service.RecordFirstPlan(context.Background(), "user-1"); err != nil {
		t.Fatalf("record: %v", err)
	}

	all := items.all()
	if len(all) != 1 {
		t.Fatalf("expected one row, got %d", len(all))
	}

	want := iconSprout + " " + i18n.T(i18n.Default, "notification.firstPlan.title")
	if all[0].Title != want {
		t.Errorf("push title = %q, want the default %q", all[0].Title, want)
	}
}
