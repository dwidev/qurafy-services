package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"qurafy-services/internal/notification/entity"
)

// A delivered reminder is saved as a notification list row. These tests cover
// the write itself and, just as importantly, that the row is what the list
// returns: a row the reader cannot see would be the same as no row at all.

const reminderLogA = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"

func reminderProjectionService(items *fakeItemRepo) *Service {
	return newTestService(
		items, newFakeDailyVerseRepo(), newFakePreferencesRepo(), poolOf(3),
		&fakeDevices{}, &fakeProgress{}, &fakeSchedule{schedule: defaultScheduleFor()},
	)
}

func newReminderProjection(kind string) ReminderProjection {
	return ReminderProjection{
		UserID:        "user-1",
		ReminderLogID: reminderLogA,
		Kind:          kind,
		Title:         "Waktunya kembali membaca",
		Body:          "Jeda sudah selesai. Yuk lanjutkan dari posisi terakhir.",
		LocalDate:     time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC),
	}
}

// The comeback message is the one this whole flow exists for: a delivered resume
// must leave a row, and that row must be readable back from the list.
func TestProjectReminderSavesResumeIntoTheList(t *testing.T) {
	items := &fakeItemRepo{}
	service := reminderProjectionService(items)

	projection := newReminderProjection(string(entity.KindResume))

	if err := service.ProjectReminder(context.Background(), projection); err != nil {
		t.Fatalf("ProjectReminder() error = %v", err)
	}

	if len(items.items) != 1 {
		t.Fatalf("stored %d items, want 1", len(items.items))
	}

	item := items.items[0]

	if item.Category != entity.CategoryReminder {
		t.Errorf("category = %q, want %q", item.Category, entity.CategoryReminder)
	}

	if item.Kind != entity.KindResume {
		t.Errorf("kind = %q, want %q", item.Kind, entity.KindResume)
	}

	if item.Title != projection.Title {
		t.Errorf("title = %q, want %q", item.Title, projection.Title)
	}

	if item.Body != projection.Body {
		t.Errorf("body = %q, want %q", item.Body, projection.Body)
	}

	if !item.LocalDate.Equal(projection.LocalDate) {
		t.Errorf("local date = %v, want %v", item.LocalDate, projection.LocalDate)
	}

	// The reminder's own push state lives in reminder_logs, so the list row is
	// deliberately not pushed. It still has to be visible: BR-NOTIF-2 says every
	// status except not_applicable leaves a row, and this one leaves a row too.
	if item.PushStatus != entity.PushNotApplicable {
		t.Errorf("push status = %q, want %q", item.PushStatus, entity.PushNotApplicable)
	}

	// Unread when it lands, or the bell badge would never count it.
	if item.IsRead() {
		t.Error("a freshly projected reminder must be unread")
	}
}

// The list is what the reader actually opens, so the row has to come back from
// it with the same text and the reminder category.
func TestProjectReminderIsReturnedByTheList(t *testing.T) {
	items := &fakeItemRepo{}
	service := reminderProjectionService(items)

	projection := newReminderProjection(string(entity.KindResume))

	if err := service.ProjectReminder(context.Background(), projection); err != nil {
		t.Fatalf("ProjectReminder() error = %v", err)
	}

	category := string(entity.CategoryReminder)

	result, err := service.List(context.Background(), ListQuery{
		UserID:   "user-1",
		Category: &category,
	})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if len(result.Items) != 1 {
		t.Fatalf("list returned %d items, want 1", len(result.Items))
	}

	listed := result.Items[0]

	if listed.Kind != entity.KindResume {
		t.Errorf("listed kind = %q, want %q", listed.Kind, entity.KindResume)
	}

	if listed.Title != projection.Title {
		t.Errorf("listed title = %q, want %q", listed.Title, projection.Title)
	}

	if listed.Body != projection.Body {
		t.Errorf("listed body = %q, want %q", listed.Body, projection.Body)
	}

	if result.Meta.TotalItems != 1 {
		t.Errorf("meta total = %d, want 1", result.Meta.TotalItems)
	}
}

// The bell badge counts unread rows, so a projected reminder must land in the
// reminder tab's count and not only in the list body.
func TestProjectReminderCountsTowardTheUnreadBadge(t *testing.T) {
	items := &fakeItemRepo{}
	service := reminderProjectionService(items)

	if err := service.ProjectReminder(context.Background(), newReminderProjection(string(entity.KindResume))); err != nil {
		t.Fatalf("ProjectReminder() error = %v", err)
	}

	summary, err := service.UnreadCount(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("UnreadCount() error = %v", err)
	}

	if summary.Total != 1 {
		t.Errorf("unread total = %d, want 1", summary.Total)
	}

	if got := summary.ByCategory[entity.CategoryReminder]; got != 1 {
		t.Errorf("unread reminder count = %d, want 1", got)
	}
}

// One reminder log can only produce one list row. The dedup key is what makes a
// retried tick safe rather than duplicating the reader's notifications.
func TestProjectReminderIsIdempotentPerReminderLog(t *testing.T) {
	items := &fakeItemRepo{}
	service := reminderProjectionService(items)

	projection := newReminderProjection(string(entity.KindResume))

	for attempt := 0; attempt < 3; attempt++ {
		if err := service.ProjectReminder(context.Background(), projection); err != nil {
			t.Fatalf("attempt %d: ProjectReminder() error = %v", attempt, err)
		}
	}

	if len(items.items) != 1 {
		t.Fatalf("stored %d items after three attempts, want 1", len(items.items))
	}
}

// The dedup key is derived from the reminder log, and the payload carries the
// ids the app needs for its deep link.
func TestProjectReminderStoresDedupKeyAndPayload(t *testing.T) {
	items := &fakeItemRepo{}
	service := reminderProjectionService(items)

	if err := service.ProjectReminder(context.Background(), newReminderProjection(string(entity.KindResume))); err != nil {
		t.Fatalf("ProjectReminder() error = %v", err)
	}

	item := items.items[0]

	if want := entity.ReminderDedupKey(reminderLogA); item.DedupKey != want {
		t.Errorf("dedup key = %q, want %q", item.DedupKey, want)
	}

	if item.SourceID == nil || *item.SourceID != reminderLogA {
		t.Errorf("source id = %v, want %q", item.SourceID, reminderLogA)
	}

	if got := item.Payload["kind"]; got != string(entity.KindResume) {
		t.Errorf("payload kind = %q, want %q", got, entity.KindResume)
	}

	if got := item.Payload["reminderLogId"]; got != reminderLogA {
		t.Errorf("payload reminderLogId = %q, want %q", got, reminderLogA)
	}

	if got := item.Payload["category"]; got != string(entity.CategoryReminder) {
		t.Errorf("payload category = %q, want %q", got, entity.CategoryReminder)
	}
}

// Every reminder kind the job can dispatch has to be storable, or a reminder
// would be delivered and then silently missing from the list.
func TestProjectReminderAcceptsEveryReminderKind(t *testing.T) {
	for _, kind := range []entity.Kind{
		entity.KindDaily,
		entity.KindWeekend,
		entity.KindBehind,
		entity.KindResume,
	} {
		t.Run(string(kind), func(t *testing.T) {
			items := &fakeItemRepo{}
			service := reminderProjectionService(items)

			if err := service.ProjectReminder(context.Background(), newReminderProjection(string(kind))); err != nil {
				t.Fatalf("ProjectReminder(%s) error = %v", kind, err)
			}

			if len(items.items) != 1 {
				t.Fatalf("stored %d items for kind %s, want 1", len(items.items), kind)
			}

			if items.items[0].Kind != kind {
				t.Errorf("stored kind = %q, want %q", items.items[0].Kind, kind)
			}
		})
	}
}

// An unknown kind must not be written: the app cannot render it, so a row it
// cannot show is worse than no row (BR-NOTIF-7).
func TestProjectReminderIgnoresAnUnknownKind(t *testing.T) {
	items := &fakeItemRepo{}
	service := reminderProjectionService(items)

	if err := service.ProjectReminder(context.Background(), newReminderProjection("not_a_kind")); err != nil {
		t.Fatalf("ProjectReminder() error = %v", err)
	}

	if len(items.items) != 0 {
		t.Fatalf("stored %d items for an unknown kind, want 0", len(items.items))
	}
}

// A projection without the reminder log id has no stable identity, so it is
// dropped rather than written with an empty dedup key that would collide.
func TestProjectReminderIgnoresAMissingReminderLogID(t *testing.T) {
	items := &fakeItemRepo{}
	service := reminderProjectionService(items)

	projection := newReminderProjection(string(entity.KindResume))
	projection.ReminderLogID = ""

	if err := service.ProjectReminder(context.Background(), projection); err != nil {
		t.Fatalf("ProjectReminder() error = %v", err)
	}

	if len(items.items) != 0 {
		t.Fatalf("stored %d items without a reminder log id, want 0", len(items.items))
	}
}

// A storage failure is reported to the caller. The job chooses to swallow it,
// but the decision belongs to the job, not to this function pretending to have
// written a row it did not write.
func TestProjectReminderReportsAStorageFailure(t *testing.T) {
	items := &fakeItemRepo{err: errors.New("insert failed")}
	service := reminderProjectionService(items)

	err := service.ProjectReminder(context.Background(), newReminderProjection(string(entity.KindResume)))
	if err == nil {
		t.Fatal("ProjectReminder() error = nil, want the storage failure")
	}

	if len(items.items) != 0 {
		t.Fatalf("stored %d items on a failed write, want 0", len(items.items))
	}
}

// The text is frozen when the row is written, so a later copy change never
// rewrites what the reader was actually told.
func TestProjectReminderKeepsTheTextItWasGiven(t *testing.T) {
	items := &fakeItemRepo{}
	service := reminderProjectionService(items)

	projection := newReminderProjection(string(entity.KindResume))
	projection.Title = "Judul berbeda"
	projection.Body = "Badan berbeda"

	if err := service.ProjectReminder(context.Background(), projection); err != nil {
		t.Fatalf("ProjectReminder() error = %v", err)
	}

	item := items.items[0]

	if item.Title != "Judul berbeda" || item.Body != "Badan berbeda" {
		t.Errorf("stored title/body = %q/%q, want the projection's own text", item.Title, item.Body)
	}
}
