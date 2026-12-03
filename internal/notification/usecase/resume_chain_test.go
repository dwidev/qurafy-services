package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/notification/entity"
	reminderentity "qurafy-services/internal/reminder/entity"
	reminderjob "qurafy-services/internal/reminder/job"
	reminderusecase "qurafy-services/internal/reminder/usecase"
	"qurafy-services/pkg/i18n"
)

// The reader-facing chain, checked in one run rather than one link at a time: a
// pause ends, the comeback message is composed, and the row the reader opens is
// stored with that exact text.
//
// Each step has been able to pass on its own while the reader still saw nothing,
// so what these tests pin is the join — the copy the job renders is the copy the
// list ends up holding.

const chainUserID = "11111111-1111-1111-1111-111111111111"

func chainService(items *fakeItemRepo) *Service {
	return newTestService(
		items, newFakeDailyVerseRepo(), newFakePreferencesRepo(), poolOf(3),
		&fakeDevices{}, &fakeProgress{}, &fakeSchedule{schedule: defaultScheduleFor()},
	)
}

// The pause ran from the 1st to the 5th, so the reader is back on the 6th. The
// job composes the comeback through the real catalog, and the row it produces
// must reach the list carrying exactly that text.
func TestComebackRowReachesTheListWithTheCopyTheJobRenders(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("load Asia/Jakarta: %v", err)
	}

	// The real copy the job would push.
	message := reminderjob.Render(i18n.LocaleID, reminderentity.ReminderKindResume, reminderusecase.ReminderFacts{
		LocalDate: time.Date(2026, 10, 6, 0, 0, 0, 0, loc),
	})

	items := &fakeItemRepo{}
	service := chainService(items)

	projection := ReminderProjection{
		UserID:        chainUserID,
		ReminderLogID: "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa",
		Kind:          string(reminderentity.ReminderKindResume),
		Title:         message.Title,
		Body:          message.Body,
		LocalDate:     time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC),
	}

	if err := service.ProjectReminder(context.Background(), projection); err != nil {
		t.Fatalf("ProjectReminder() error = %v", err)
	}

	if len(items.items) != 1 {
		t.Fatalf("stored %d rows, want 1", len(items.items))
	}

	stored := items.items[0]

	if stored.Kind != entity.KindResume {
		t.Errorf("stored kind = %q, want %q", stored.Kind, entity.KindResume)
	}

	if stored.Category != entity.CategoryReminder {
		t.Errorf("stored category = %q, want %q", stored.Category, entity.CategoryReminder)
	}

	// The list must say what the push said. A row that paraphrases is its own bug.
	if stored.Title != message.Title {
		t.Errorf("stored title = %q, but the job renders %q", stored.Title, message.Title)
	}

	if stored.Body != message.Body {
		t.Errorf("stored body = %q, but the job renders %q", stored.Body, message.Body)
	}

	if stored.PushStatus != entity.PushNotApplicable {
		t.Errorf("push status = %q, want %q", stored.PushStatus, entity.PushNotApplicable)
	}

	if stored.IsRead() {
		t.Error("the comeback row must arrive unread")
	}

	// And it is actually returned by the list the app opens.
	category := string(entity.CategoryReminder)

	result, listErr := service.List(context.Background(), ListQuery{
		UserID:   chainUserID,
		Category: &category,
	})
	if listErr != nil {
		t.Fatalf("List() error = %v", listErr)
	}

	if len(result.Items) != 1 {
		t.Fatalf("list returned %d items, want 1", len(result.Items))
	}

	if result.Items[0].Title != message.Title {
		t.Errorf("listed title = %q, want %q", result.Items[0].Title, message.Title)
	}

	if result.Meta.TotalItems != 1 {
		t.Errorf("meta total = %d, want 1", result.Meta.TotalItems)
	}

	// The bell badge counts it, so the reader is told something arrived.
	summary, countErr := service.UnreadCount(context.Background(), chainUserID)
	if countErr != nil {
		t.Fatalf("UnreadCount() error = %v", countErr)
	}

	if summary.Total != 1 {
		t.Errorf("unread total = %d, want 1", summary.Total)
	}

	if got := summary.ByCategory[entity.CategoryReminder]; got != 1 {
		t.Errorf("unread reminder count = %d, want 1", got)
	}
}

// One delivered reminder yields one row however many ticks replay it, so a
// retried job never duplicates the reader's notifications.
func TestComebackRowIsWrittenOncePerReminderLog(t *testing.T) {
	items := &fakeItemRepo{}
	service := chainService(items)

	projection := ReminderProjection{
		UserID:        chainUserID,
		ReminderLogID: "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb",
		Kind:          string(entity.KindResume),
		Title:         "Selamat kembali",
		Body:          "Jeda sudah selesai.",
		LocalDate:     time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC),
	}

	for attempt := 0; attempt < 3; attempt++ {
		if err := service.ProjectReminder(context.Background(), projection); err != nil {
			t.Fatalf("attempt %d: %v", attempt, err)
		}
	}

	if len(items.items) != 1 {
		t.Fatalf("stored %d rows after three attempts, want 1", len(items.items))
	}
}
