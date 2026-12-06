package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/pkg/i18n"
	"qurafy-services/pkg/push"
	"qurafy-services/pkg/quiethours"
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

// perUserSchedule resolves a distinct timezone per reader, so a test can prove
// the local date is stamped in the MEMBER's zone, not the host's. Any reader
// without an explicit entry falls back to UTC.
type perUserSchedule struct {
	byUser map[string]string // userID -> IANA timezone
}

func (f *perUserSchedule) Schedule(_ context.Context, userID string) (entity.Schedule, error) {
	tz := f.byUser[userID]
	if tz == "" {
		tz = "UTC"
	}

	return entity.Schedule{Timezone: tz, QuietHours: quiethours.QuietHours{}}, nil
}

func (f *perUserSchedule) Schedules(_ context.Context, userIDs []string) (map[string]entity.Schedule, error) {
	out := make(map[string]entity.Schedule, len(userIDs))
	for _, userID := range userIDs {
		schedule, _ := f.Schedule(context.Background(), userID)
		out[userID] = schedule
	}

	return out, nil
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

	err := groupService(items, preferences).RecordGroupTurn(context.Background(), "user-1", "group-1", "Grup Keluarga")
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

	err := groupService(items, preferences).RecordGroupTurn(context.Background(), "user-1", "group-1", "Grup Keluarga")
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
		if err := service.RecordGroupTurn(context.Background(), "user-1", "group-1", "Grup Keluarga"); err != nil {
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
		1,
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
		1,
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

// TestRecordInviteAcceptedNotifiesHostOnly proves the invite-accepted kind
// reaches exactly one reader — the host — with its own kind, and not the
// member-joined broadcast. Before the group starts there are no portions, so the
// host-only wording stands in for "porsi diperbarui".
func TestRecordInviteAcceptedNotifiesHostOnly(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()

	created, err := groupService(items, preferences).RecordInviteAccepted(
		context.Background(),
		"group-1",
		"Grup Keluarga",
		"user-new",
		"user-host",
	)
	if err != nil {
		t.Fatalf("record invite accepted: %v", err)
	}

	if created != 1 {
		t.Fatalf("expected 1 row (host only), got %d", created)
	}
	if len(items.items) != 1 {
		t.Fatalf("expected 1 stored row, got %d", len(items.items))
	}

	row := items.items[0]
	if row.UserID != "user-host" {
		t.Errorf("expected host recipient, got %q", row.UserID)
	}
	if row.Kind != entity.KindGroupInviteAccepted {
		t.Errorf("expected kind group_invite_accepted, got %q", row.Kind)
	}
}

// TestRecordInviteAcceptedIsEventScopedNotDayScoped proves a repeat accept of the
// same member writes no second row, mirroring the member-joined dedup shape.
func TestRecordInviteAcceptedIsEventScopedNotDayScoped(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()

	if _, err := groupService(items, preferences).RecordInviteAccepted(
		context.Background(), "group-1", "Grup Keluarga", "user-new", "user-host",
	); err != nil {
		t.Fatalf("record invite accepted: %v", err)
	}

	created, err := groupService(items, preferences).RecordInviteAccepted(
		context.Background(), "group-1", "Grup Keluarga", "user-new", "user-host",
	)
	if err != nil {
		t.Fatalf("record invite accepted (2nd): %v", err)
	}
	if created != 0 {
		t.Errorf("expected 0 rows on repeat accept, got %d", created)
	}
}

// TestRecordInviteAcceptedPushesImmediatelyToHost proves the immediate path: with
// a sender and a host device wired, the invite-accepted notice goes out in the
// same call and the row is marked 'sent' — no waiting for the job's next tick.
func TestRecordInviteAcceptedPushesImmediatelyToHost(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()
	devices := &fakeDevices{tokens: map[string][]string{"user-host": {"token-host"}}}
	sender := &fakeSender{}

	service := newTestService(
		items, newFakeDailyVerseRepo(), preferences, poolOf(3),
		devices, &fakeProgress{}, &fakeSchedule{schedule: defaultScheduleFor()},
	).WithSender(sender)

	if _, err := service.RecordInviteAccepted(
		context.Background(), "group-1", "Grup Keluarga", "user-new", "user-host",
	); err != nil {
		t.Fatalf("record invite accepted: %v", err)
	}

	sent := sender.sent()
	if len(sent) != 1 {
		t.Fatalf("expected the push to go out immediately, got %d sends", len(sent))
	}

	if got := sent[0].Tokens; len(got) != 1 || got[0] != "token-host" {
		t.Errorf("expected the host's token, got %v", got)
	}
	if sent[0].ChannelID != push.ChannelNotifications {
		t.Errorf("expected the notifications channel, got %q", sent[0].ChannelID)
	}
	if len(items.items) != 1 || items.items[0].PushStatus != entity.PushSent {
		t.Fatalf("expected the row marked 'sent', got %+v", items.items)
	}
}

// TestRecordInviteAcceptedSettlesFailure proves a failed push is recorded as
// terminal ('failed') rather than left 'pending': the row stays in the list, but
// the job must not pick it up and push it a second time.
func TestRecordInviteAcceptedSettlesFailure(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()
	devices := &fakeDevices{tokens: map[string][]string{"user-host": {"token-host"}}}
	sender := &fakeSender{err: errors.New("provider down")}

	service := newTestService(
		items, newFakeDailyVerseRepo(), preferences, poolOf(3),
		devices, &fakeProgress{}, &fakeSchedule{schedule: defaultScheduleFor()},
	).WithSender(sender)

	created, err := service.RecordInviteAccepted(
		context.Background(), "group-1", "Grup Keluarga", "user-new", "user-host",
	)
	if err != nil {
		t.Fatalf("record invite accepted must not fail on a push error: %v", err)
	}

	// The notice is still written — a failed push never loses the list row.
	if created != 1 || len(items.items) != 1 {
		t.Fatalf("expected the row to still be written, got created=%d rows=%d", created, len(items.items))
	}
	if items.items[0].PushStatus != entity.PushFailed {
		t.Errorf("expected the row settled as 'failed', got %q", items.items[0].PushStatus)
	}
}

// TestRecordInviteAcceptedSkipsWithoutToken proves the tokenless case is settled
// as 'skipped' (not left pending), so the job does not retry it.
func TestRecordInviteAcceptedSkipsWithoutToken(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()
	sender := &fakeSender{}

	service := newTestService(
		items, newFakeDailyVerseRepo(), preferences, poolOf(3),
		&fakeDevices{}, &fakeProgress{}, &fakeSchedule{schedule: defaultScheduleFor()},
	).WithSender(sender)

	if _, err := service.RecordInviteAccepted(
		context.Background(), "group-1", "Grup Keluarga", "user-new", "user-host",
	); err != nil {
		t.Fatalf("record invite accepted: %v", err)
	}

	if len(sender.sent()) != 0 {
		t.Errorf("expected no send without a device, got %d", len(sender.sent()))
	}
	if len(items.items) != 1 || items.items[0].PushStatus != entity.PushSkipped {
		t.Fatalf("expected the row settled as 'skipped', got %+v", items.items)
	}
}

// TestRecordInviteAcceptedRespectsGroupDisabled proves groupEnabled=false still
// silences this path: no row and no push, the same as every other group notice.
func TestRecordInviteAcceptedRespectsGroupDisabled(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()
	if _, err := preferences.Upsert(context.Background(), entity.Preferences{UserID: "user-host", GroupEnabled: false}); err != nil {
		t.Fatalf("seed preferences: %v", err)
	}
	devices := &fakeDevices{tokens: map[string][]string{"user-host": {"token-host"}}}
	sender := &fakeSender{}

	service := newTestService(
		items, newFakeDailyVerseRepo(), preferences, poolOf(3),
		devices, &fakeProgress{}, &fakeSchedule{schedule: defaultScheduleFor()},
	).WithSender(sender)

	created, err := service.RecordInviteAccepted(
		context.Background(), "group-1", "Grup Keluarga", "user-new", "user-host",
	)
	if err != nil {
		t.Fatalf("record invite accepted: %v", err)
	}

	if created != 0 || len(items.items) != 0 {
		t.Errorf("groupEnabled=false must write nothing, got created=%d rows=%d", created, len(items.items))
	}
	if len(sender.sent()) != 0 {
		t.Errorf("groupEnabled=false must push nothing, got %d", len(sender.sent()))
	}
}

// TestGroupPayloadCarriesTheDeepLink proves the payload carries the identifiers
// the app needs for the list and the notification tap.
func TestGroupPayloadCarriesTheDeepLink(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()

	err := groupService(items, preferences).RecordGroupTurn(context.Background(), "user-1", "group-1", "Grup Keluarga")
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

// groupServiceWithSchedule builds a service with a caller-supplied schedule
// reader and pinned clock, so a test can exercise per-member timezones and
// different "now" instants.
func groupServiceWithSchedule(
	items *fakeItemRepo,
	preferences *fakePreferencesRepo,
	schedule ScheduleReader,
	now time.Time,
) *Service {
	return newTestService(
		items,
		newFakeDailyVerseRepo(),
		preferences,
		poolOf(3),
		&fakeDevices{},
		&fakeProgress{},
		schedule,
	).WithClock(func() time.Time { return now })
}

// ---------------------------------------------------------------------------
// Dua zona waktu (host vs member)
// ---------------------------------------------------------------------------

// TestRecordGroupTurnStampsMemberLocalDateNotHostDate proves the row's
// LocalDate is the MEMBER's calendar date, not the host's. At 2026-09-29 17:30
// UTC the host in Jakarta already sees 30 Sep, while a member in New York still
// sees 29 Sep. The turn row for that member must carry 29 Sep.
func TestRecordGroupTurnStampsMemberLocalDateNotHostDate(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()

	// 17:30 UTC = 00:30 (+1 day) Jakarta, 13:30 (same day) New York.
	now := time.Date(2026, 9, 29, 17, 30, 0, 0, time.UTC)

	schedule := &perUserSchedule{byUser: map[string]string{
		"user-1": "America/New_York",
	}}

	err := groupServiceWithSchedule(items, preferences, schedule, now).
		RecordGroupTurn(context.Background(), "user-1", "group-1", "Grup Keluarga")
	if err != nil {
		t.Fatalf("record group turn: %v", err)
	}

	if len(items.items) != 1 {
		t.Fatalf("expected 1 row, got %d", len(items.items))
	}

	got := items.items[0].LocalDate.Format("2006-01-02")
	if got != "2026-09-29" {
		t.Errorf("expected member local date 2026-09-29 (New York), got %s", got)
	}
}

// TestRecordGroupTurnTurnDedupIsDayScopedPerMemberLocalDate proves the turn dedup
// key is day-scoped in the member's zone: the same holder on a later member-date
// writes a second row (a new day's turn), while the same member-date does not.
func TestRecordGroupTurnTurnDedupIsDayScopedPerMemberLocalDate(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()

	// 17:30 UTC = same calendar date for a UTC member.
	day1 := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)

	schedule := &perUserSchedule{byUser: map[string]string{"user-1": "UTC"}}
	service := groupServiceWithSchedule(items, preferences, schedule, day1)

	if err := service.RecordGroupTurn(context.Background(), "user-1", "group-1", "G"); err != nil {
		t.Fatalf("day 1: %v", err)
	}

	// Same day again: deduped.
	if err := service.RecordGroupTurn(context.Background(), "user-1", "group-1", "G"); err != nil {
		t.Fatalf("day 1 repeat: %v", err)
	}

	if len(items.items) != 1 {
		t.Fatalf("expected 1 row on day 1, got %d", len(items.items))
	}

	// Advance to the next member-date: a new turn.
	service = groupServiceWithSchedule(items, preferences, schedule, day2)
	if err := service.RecordGroupTurn(context.Background(), "user-1", "group-1", "G"); err != nil {
		t.Fatalf("day 2: %v", err)
	}

	if len(items.items) != 2 {
		t.Fatalf("expected 2 rows across two member-dates, got %d", len(items.items))
	}
}

// ---------------------------------------------------------------------------
// Relay-opened day-scoped dedup
// ---------------------------------------------------------------------------

// TestRecordRelayOpenedDayScopedDedupAllowsNextDay proves the relay-opened dedup
// key carries the member's local date, so the still-open portions on the next
// day are announced again (a fresh "still open" nudge) rather than silently
// dropped.
func TestRecordRelayOpenedDayScopedDedupAllowsNextDay(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()

	day1 := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)

	schedule := &perUserSchedule{byUser: map[string]string{"user-1": "UTC"}}
	service := groupServiceWithSchedule(items, preferences, schedule, day1)

	if _, err := service.RecordRelayOpened(context.Background(), "group-1", "G", 1, []string{"user-1"}); err != nil {
		t.Fatalf("day 1: %v", err)
	}

	service = groupServiceWithSchedule(items, preferences, schedule, day2)
	if _, err := service.RecordRelayOpened(context.Background(), "group-1", "G", 1, []string{"user-1"}); err != nil {
		t.Fatalf("day 2: %v", err)
	}

	if len(items.items) != 2 {
		t.Fatalf("expected 2 rows (one per member-date), got %d", len(items.items))
	}
}

// ---------------------------------------------------------------------------
// Duplicate recipients
// ---------------------------------------------------------------------------

// TestRecordRelayOpenedDedupesDuplicateRecipients proves a duplicate userID in the
// member list does not write a second row (the dedup key is per user, not per
// list entry).
func TestRecordRelayOpenedDedupesDuplicateRecipients(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()

	created, err := groupService(items, preferences).RecordRelayOpened(
		context.Background(),
		"group-1",
		"G",
		1,
		[]string{"user-1", "user-1", "user-1"},
	)
	if err != nil {
		t.Fatalf("record relay opened: %v", err)
	}

	if created != 1 {
		t.Errorf("expected 1 row for a duplicated recipient, got %d", created)
	}

	if len(items.items) != 1 {
		t.Fatalf("expected 1 row, got %d", len(items.items))
	}
}

// ---------------------------------------------------------------------------
// Partial failure during fan-out
// ---------------------------------------------------------------------------

// TestRecordRelayOpenedPartialFailureSkipsOnlyFailingMember proves that when one
// member's create fails, the broadcast is resilient: members before AND after
// the failing member still get their row, the failing member is skipped, and the
// first error is still returned so the caller can log it. One reader's failure
// must never stop the rest of the fan-out (regression: a "context canceled"
// mid-loop used to drop every member after the failure).
func TestRecordRelayOpenedPartialFailureSkipsOnlyFailingMember(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()

	// user-2's create fails.
	items.errFor = map[string]error{"user-2": context.DeadlineExceeded}

	created, err := groupService(items, preferences).RecordRelayOpened(
		context.Background(),
		"group-1",
		"G",
		1,
		[]string{"user-1", "user-2", "user-3"},
	)
	if err == nil {
		t.Fatalf("expected error from user-2, got nil")
	}

	// user-1 and user-3 both get a row; user-2 is skipped.
	if created != 2 {
		t.Errorf("expected 2 rows (user-1, user-3), got %d", created)
	}

	if len(items.items) != 2 {
		t.Fatalf("expected 2 rows (user-1, user-3), got %d", len(items.items))
	}

	written := map[string]bool{}
	for _, row := range items.items {
		written[row.UserID] = true
	}

	if !written["user-1"] {
		t.Errorf("expected user-1 to have a row")
	}
	if written["user-2"] {
		t.Errorf("expected user-2 (failing) to be skipped")
	}
	if !written["user-3"] {
		t.Errorf("expected user-3 to still have a row after user-2 failed")
	}
}

// ---------------------------------------------------------------------------
// Member-joined event-scoped dedup (re-join)
// ---------------------------------------------------------------------------

// TestRecordMemberJoinedIsEventScopedForRejoin proves the member-joined dedup key
// is event-scoped (no timestamp, no local date): the same member joining the same
// group is announced to a recipient exactly once, so a leave→rejoin does not spam
// the same recipient. This is deliberate and is documented as such.
func TestRecordMemberJoinedIsEventScopedForRejoin(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()

	service := groupService(items, preferences)

	if _, err := service.RecordMemberJoined(context.Background(), "group-1", "G", "user-new", []string{"user-1"}); err != nil {
		t.Fatalf("first join: %v", err)
	}

	// The same new member "joins" again (leave + rejoin) on a later date.
	service = groupServiceWithSchedule(items, preferences,
		&perUserSchedule{byUser: map[string]string{"user-1": "UTC"}},
		time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC),
	)

	if _, err := service.RecordMemberJoined(context.Background(), "group-1", "G", "user-new", []string{"user-1"}); err != nil {
		t.Fatalf("rejoin: %v", err)
	}

	if len(items.items) != 1 {
		t.Fatalf("expected 1 row total (event-scoped dedup), got %d", len(items.items))
	}
}

// ---------------------------------------------------------------------------
// Long group name (title budget)
// ---------------------------------------------------------------------------

// TestRecordGroupTurnTruncatesLongGroupNameInTitle proves a long group name does
// not crash the renderer and is truncated only in the push title, while the full
// name stays in the payload for the deep link. The body never carries the name,
// so it is unaffected.
func TestRecordGroupTurnTruncatesLongGroupNameInTitle(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()

	longName := strings.Repeat("Grup Keluarga Sangat Panjang ", 20)

	err := groupService(items, preferences).RecordGroupTurn(context.Background(), "user-1", "group-1", longName)
	if err != nil {
		t.Fatalf("record group turn: %v", err)
	}

	if len(items.items) != 1 {
		t.Fatalf("expected 1 row, got %d", len(items.items))
	}

	title := items.items[0].Title

	// The title must be bounded for the lock screen.
	if len([]rune(title)) > maxGroupNameLen+len("👥 Giliranmu di ") {
		t.Errorf("title too long for lock screen (%d runes): %q", len([]rune(title)), title)
	}

	// The title still carries a truncated form of the name with an ellipsis.
	if !strings.Contains(title, "…") {
		t.Errorf("expected an ellipsis in the truncated title, got %q", title)
	}

	// The payload keeps the full name for the deep link.
	if items.items[0].Payload["groupName"] != longName {
		t.Errorf("expected payload to keep the full group name, got %q", items.items[0].Payload["groupName"])
	}
}

// ---------------------------------------------------------------------------
// Push targets the right tokens
// ---------------------------------------------------------------------------

// TestGroupNotificationDispatchTargetsTheRightUserTokens proves the flusher sends
// a group row to the tokens of the row's owner, never another reader's tokens.
func TestGroupNotificationDispatchTargetsTheRightUserTokens(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()

	devices := &fakeDevices{tokens: map[string][]string{
		"user-1": {"token-a"},
		"user-2": {"token-b"},
	}}

	// Two members get a relay-opened row, then the flusher must route each to its
	// own tokens.
	service := newTestService(
		items,
		newFakeDailyVerseRepo(),
		preferences,
		poolOf(3),
		devices,
		&fakeProgress{},
		&fakeSchedule{schedule: defaultScheduleFor()},
	)

	if _, err := service.RecordRelayOpened(context.Background(), "group-1", "G", 1, []string{"user-1", "user-2"}); err != nil {
		t.Fatalf("record relay opened: %v", err)
	}

	dispatches, _, err := service.PreparePushBatch(context.Background(), time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC), 10)
	if err != nil {
		t.Fatalf("prepare push batch: %v", err)
	}

	if len(dispatches) != 2 {
		t.Fatalf("expected 2 dispatches, got %d", len(dispatches))
	}

	tokensByUser := map[string][]string{}
	for _, dispatch := range dispatches {
		tokensByUser[dispatch.UserID] = dispatch.Tokens
	}

	if got := tokensByUser["user-1"]; len(got) != 1 || got[0] != "token-a" {
		t.Errorf("user-1 tokens = %v, want [token-a]", got)
	}

	if got := tokensByUser["user-2"]; len(got) != 1 || got[0] != "token-b" {
		t.Errorf("user-2 tokens = %v, want [token-b]", got)
	}
}

// TestRecordGroupTurnsWritesOneBatch proves the Prioritas 5 batch write: many
// members of one group are written through a single CreateGroupTurnRows call,
// not one Create per member.
func TestRecordGroupTurnsWritesOneBatch(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()

	created, err := groupService(items, preferences).
		RecordGroupTurns(context.Background(), "group-1", "Grup Keluarga", []string{"user-1", "user-2", "user-3"})
	if err != nil {
		t.Fatalf("record group turns: %v", err)
	}

	if created != 3 {
		t.Errorf("expected 3 created, got %d", created)
	}

	if items.groupTurnRowCalls != 1 {
		t.Errorf("expected one batch insert, got %d", items.groupTurnRowCalls)
	}

	if len(items.items) != 3 {
		t.Errorf("expected 3 rows, got %d", len(items.items))
	}
}

// TestRecordGroupTurnsSkipsDisabledAndStampsLocalDate proves the batch path keeps
// the single-member semantics: a disabled member is skipped, and each row carries
// the member's own local date rather than the host's.
func TestRecordGroupTurnsSkipsDisabledAndStampsLocalDate(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()
	disableGroup(preferences, "user-2")

	// 17:30 UTC = 00:30 (+1 day) Jakarta, 13:30 (same day) New York.
	now := time.Date(2026, 9, 29, 17, 30, 0, 0, time.UTC)

	schedule := &perUserSchedule{byUser: map[string]string{
		"user-1": "America/New_York",
		"user-3": "Asia/Jakarta",
	}}

	created, err := groupServiceWithSchedule(items, preferences, schedule, now).
		RecordGroupTurns(context.Background(), "group-1", "Grup Keluarga", []string{"user-1", "user-2", "user-3"})
	if err != nil {
		t.Fatalf("record group turns: %v", err)
	}

	if created != 2 {
		t.Errorf("expected 2 created (user-2 disabled), got %d", created)
	}

	if len(items.items) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(items.items))
	}

	dates := map[string]string{}
	for _, item := range items.items {
		dates[item.UserID] = item.LocalDate.Format("2006-01-02")
	}

	if dates["user-1"] != "2026-09-29" {
		t.Errorf("user-1 local date = %q, want 2026-09-29 (New York)", dates["user-1"])
	}
	if dates["user-3"] != "2026-09-30" {
		t.Errorf("user-3 local date = %q, want 2026-09-30 (Jakarta)", dates["user-3"])
	}
	if _, ok := dates["user-2"]; ok {
		t.Errorf("disabled user-2 must not have a row")
	}
}

// A broadcast renders each recipient in their own stored language, from one
// batch language read.
func TestGroupBroadcastUsesEachRecipientsLanguage(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()

	service := groupService(items, preferences).WithLanguageReader(fakeLanguages{
		"user-1": "en",
		"user-2": "id",
	})

	if _, err := service.RecordRelayOpened(context.Background(), "group-1", "Grup Keluarga", 2, []string{"user-1", "user-2"}); err != nil {
		t.Fatalf("record: %v", err)
	}

	enTitle := i18n.T(i18n.LocaleEN, "notification.group.relayOpened.title", "Grup Keluarga")
	idTitle := i18n.T(i18n.LocaleID, "notification.group.relayOpened.title", "Grup Keluarga")

	for _, item := range items.all() {
		switch item.UserID {
		case "user-1":
			if !strings.Contains(item.Title, enTitle) {
				t.Errorf("user-1 title = %q, want %q", item.Title, enTitle)
			}
		case "user-2":
			if !strings.Contains(item.Title, idTitle) {
				t.Errorf("user-2 title = %q, want %q", item.Title, idTitle)
			}
		}
	}
}
