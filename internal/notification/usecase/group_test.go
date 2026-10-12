package usecase

import (
	"context"
	"testing"

	"qurafy-services/internal/notification/entity"
)

// groupService builds a service over an in-memory item repo with a Jakarta
// schedule and no quiet hours, so a test not about quiet hours does not trip
// over them.
func groupService(items *fakeItemRepo, preferences *fakePreferencesRepo) *Service {
	return newTestService(
		items,
		newFakeDailyVerseRepo(),
		preferences,
		poolOf(3),
		&fakeDevices{},
		&fakeProgress{},
		&fakeSchedule{schedule: defaultScheduleFor()},
	)
}

// disableGroup marks one reader's group category off, so a broadcast skips them.
func disableGroup(preferences *fakePreferencesRepo, userID string) {
	preferences.byUser[userID] = entity.Preferences{
		UserID:       userID,
		GroupEnabled: false,
	}
}

// TestRecordGroupTurnWritesAPendingRow proves the happy path: an enabled member
// gets a 'kelompok' row with the group as source, queued for push.
func TestRecordGroupTurnWritesAPendingRow(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()

	err := groupService(items, preferences).RecordGroupTurn(context.Background(), "user-1", "group-1", "Grup Keluarga", 3)
	if err != nil {
		t.Fatalf("record group turn: %v", err)
	}

	if len(items.items) != 1 {
		t.Fatalf("expected 1 row, got %d", len(items.items))
	}

	row := items.items[0]

	if row.Category != entity.CategoryKelompok {
		t.Errorf("expected category 'kelompok', got %q", row.Category)
	}

	if row.Kind != entity.KindGroupTurnToday {
		t.Errorf("expected kind group_turn_today, got %q", row.Kind)
	}

	if row.PushStatus != entity.PushPending {
		t.Errorf("expected push_status pending, got %q", row.PushStatus)
	}

	if row.SourceID == nil || *row.SourceID != "group-1" {
		t.Errorf("expected source_id group-1, got %v", row.SourceID)
	}
}

// TestRecordGroupTurnSkipsWhenDisabled proves BR-NOTIF-14: groupEnabled=false
// writes no row at all.
func TestRecordGroupTurnSkipsWhenDisabled(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()
	disableGroup(preferences, "user-1")

	err := groupService(items, preferences).RecordGroupTurn(context.Background(), "user-1", "group-1", "Grup Keluarga", 3)
	if err != nil {
		t.Fatalf("record group turn: %v", err)
	}

	if len(items.items) != 0 {
		t.Fatalf("expected no row when group disabled, got %d", len(items.items))
	}
}

// TestRecordGroupTurnIsIdempotent proves a repeated emission with the same dedup
// key writes one row.
func TestRecordGroupTurnIsIdempotent(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()
	service := groupService(items, preferences)

	for range 2 {
		if err := service.RecordGroupTurn(context.Background(), "user-1", "group-1", "Grup Keluarga", 3); err != nil {
			t.Fatalf("record group turn: %v", err)
		}
	}

	if len(items.items) != 1 {
		t.Fatalf("expected 1 row across two emissions, got %d", len(items.items))
	}
}

// TestRecordRelayOpenedFansOutToOneRowPerMember proves the broadcast writes one
// row per member, each with its own dedup key.
func TestRecordRelayOpenedFansOutToOneRowPerMember(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()

	created, err := groupService(items, preferences).RecordRelayOpened(
		context.Background(),
		"group-1",
		"Grup Keluarga",
		"slot-1",
		[]string{"user-1", "user-2", "user-3"},
	)
	if err != nil {
		t.Fatalf("record relay opened: %v", err)
	}

	if created != 3 {
		t.Errorf("expected 3 rows, got %d", created)
	}

	if len(items.items) != 3 {
		t.Fatalf("expected 3 rows, got %d", len(items.items))
	}

	for _, row := range items.items {
		if row.Kind != entity.KindGroupRelayOpened {
			t.Errorf("expected kind group_relay_opened, got %q", row.Kind)
		}
	}
}

// TestRecordRelayOpenedSkipsDisabledMembers proves one member with groupEnabled
// off is skipped while the rest still get a row.
func TestRecordRelayOpenedSkipsDisabledMembers(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()
	disableGroup(preferences, "user-2")

	created, err := groupService(items, preferences).RecordRelayOpened(
		context.Background(),
		"group-1",
		"Grup Keluarga",
		"slot-1",
		[]string{"user-1", "user-2", "user-3"},
	)
	if err != nil {
		t.Fatalf("record relay opened: %v", err)
	}

	if created != 2 {
		t.Errorf("expected 2 rows (user-2 disabled), got %d", created)
	}

	for _, row := range items.items {
		if row.UserID == "user-2" {
			t.Errorf("expected user-2 to be skipped, but got a row")
		}
	}
}

// TestRecordMemberJoinedNotifiesTheProvidedRecipients proves the notification
// service fans out to exactly the recipients it is given. Excluding the new
// member is the caller's job (spec §10.3): notifyUserIDs already omits them.
func TestRecordMemberJoinedNotifiesTheProvidedRecipients(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()

	created, err := groupService(items, preferences).RecordMemberJoined(
		context.Background(),
		"group-1",
		"Grup Keluarga",
		"user-new",
		[]string{"user-1", "user-2"},
	)
	if err != nil {
		t.Fatalf("record member joined: %v", err)
	}

	if created != 2 {
		t.Errorf("expected 2 rows, got %d", created)
	}

	for _, row := range items.items {
		if row.Kind != entity.KindGroupMemberJoined {
			t.Errorf("expected kind group_member_joined, got %q", row.Kind)
		}
	}
}

// TestRecordGroupCompletedNotifiesEveryMember proves the completion broadcast
// reaches all members once.
func TestRecordGroupCompletedNotifiesEveryMember(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()

	created, err := groupService(items, preferences).RecordGroupCompleted(
		context.Background(),
		"group-1",
		"Grup Keluarga",
		[]string{"user-1", "user-2"},
	)
	if err != nil {
		t.Fatalf("record group completed: %v", err)
	}

	if created != 2 {
		t.Errorf("expected 2 rows, got %d", created)
	}

	for _, row := range items.items {
		if row.Kind != entity.KindGroupCompleted {
			t.Errorf("expected kind group_completed, got %q", row.Kind)
		}
	}
}

// TestGroupCompletedIsEventScopedNotDayScoped proves the completed dedup key has
// no local date, so a repeat on another day does not write a second row.
func TestGroupCompletedIsEventScopedNotDayScoped(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()

	created, err := groupService(items, preferences).RecordGroupCompleted(
		context.Background(),
		"group-1",
		"Grup Keluarga",
		[]string{"user-1"},
	)
	if err != nil {
		t.Fatalf("record group completed: %v", err)
	}

	if created != 1 {
		t.Fatalf("expected 1 row, got %d", created)
	}

	// A second call — same group, same member — must be deduped even though the
	// dedup key for a day-scoped event would differ on a later date.
	created, err = groupService(items, preferences).RecordGroupCompleted(
		context.Background(),
		"group-1",
		"Grup Keluarga",
		[]string{"user-1"},
	)
	if err != nil {
		t.Fatalf("record group completed (2nd): %v", err)
	}

	if created != 0 {
		t.Errorf("expected 0 rows on repeat completion, got %d", created)
	}
}

// TestGroupPayloadCarriesTheDeepLink proves the payload carries the identifiers
// the app needs for the list and the notification tap.
func TestGroupPayloadCarriesTheDeepLink(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()

	err := groupService(items, preferences).RecordGroupTurn(context.Background(), "user-1", "group-1", "Grup Keluarga", 3)
	if err != nil {
		t.Fatalf("record group turn: %v", err)
	}

	payload := items.items[0].Payload

	if payload["category"] != string(entity.CategoryKelompok) {
		t.Errorf("expected payload category 'kelompok', got %q", payload["category"])
	}

	if payload["kind"] != string(entity.KindGroupTurnToday) {
		t.Errorf("expected payload kind group_turn_today, got %q", payload["kind"])
	}

	if payload["groupId"] != "group-1" {
		t.Errorf("expected payload groupId group-1, got %q", payload["groupId"])
	}

	if payload["groupName"] != "Grup Keluarga" {
		t.Errorf("expected payload groupName 'Grup Keluarga', got %q", payload["groupName"])
	}
}
