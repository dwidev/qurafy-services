package job

import (
	"context"
	"sync"
	"testing"
	"time"

	"qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/internal/group/usecase"
)

// ---------------------------------------------------------------------------
// Fakes
// ---------------------------------------------------------------------------

type fakeGroups struct {
	mu     sync.Mutex
	groups []repository.GroupRecord
}

func (f *fakeGroups) ListActiveStartedGroups(_ context.Context, limit int) ([]repository.GroupRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if limit > 0 && len(f.groups) > limit {
		return f.groups[:limit], nil
	}
	return f.groups, nil
}

type fakeMembers struct {
	ids []string
}

func (f *fakeMembers) ListActiveUserIDs(_ context.Context, groupID string) ([]string, error) {
	return f.ids, nil
}

type fakeSlots struct {
	byDate  map[string][]repository.RelaySlotRecord // keyed by groupID
	byGroup map[string][]repository.RelaySlotRecord
}

func (f *fakeSlots) ListSlotsScheduledOnDate(_ context.Context, groupID string, onDate time.Time) ([]repository.RelaySlotRecord, error) {
	day := onDate.Format("2006-01-02")
	var out []repository.RelaySlotRecord
	for _, rec := range f.byGroup[groupID] {
		if rec.ScheduledDate.Format("2006-01-02") == day &&
			(rec.Status == entity.RelaySlotScheduled || rec.Status == entity.RelaySlotTaken) &&
			rec.AssigneeID != nil {
			out = append(out, rec)
		}
	}
	return out, nil
}

func (f *fakeSlots) ListOverdueSlotsBefore(_ context.Context, groupID string, before time.Time) ([]repository.RelaySlotRecord, error) {
	day := before.Format("2006-01-02")
	var out []repository.RelaySlotRecord
	for _, rec := range f.byGroup[groupID] {
		if rec.ScheduledDate.Format("2006-01-02") < day && rec.Status != entity.RelaySlotDone {
			out = append(out, rec)
		}
	}
	return out, nil
}

type turnCall struct {
	userID, groupID, groupName string
}

type relayCall struct {
	groupID, groupName string
	openedCount        int
	memberIDs          []string
}

type fakeNotifier struct {
	mu         sync.Mutex
	turns      []turnCall
	relays     []relayCall
	turnsCalls int
}

func (f *fakeNotifier) RecordGroupTurn(_ context.Context, userID, groupID, groupName string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.turns = append(f.turns, turnCall{userID, groupID, groupName})
	return nil
}

func (f *fakeNotifier) RecordGroupTurns(_ context.Context, groupID, groupName string, userIDs []string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.turnsCalls++
	for _, userID := range userIDs {
		f.turns = append(f.turns, turnCall{userID, groupID, groupName})
	}
	return len(userIDs), nil
}

func (f *fakeNotifier) RecordRelayOpened(_ context.Context, groupID, groupName string, openedCount int, memberIDs []string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.relays = append(f.relays, relayCall{groupID, groupName, openedCount, memberIDs})
	return len(memberIDs), nil
}

func (f *fakeNotifier) RecordMemberJoined(_ context.Context, groupID, groupName, newMemberID string, notifyUserIDs []string) (int, error) {
	return len(notifyUserIDs), nil
}

func (f *fakeNotifier) RecordInviteAccepted(_ context.Context, groupID, groupName, newMemberID, hostUserID string) (int, error) {
	return 1, nil
}

func (f *fakeNotifier) RecordGroupCompleted(_ context.Context, groupID, groupName string, memberIDs []string) (int, error) {
	return len(memberIDs), nil
}

// fakeCache mimics redis.Store's Incr for lock testing: first caller wins.
type fakeCache struct {
	mu     sync.Mutex
	counts map[string]int64
}

func (f *fakeCache) Incr(_ context.Context, key string, _ time.Duration) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.counts == nil {
		f.counts = map[string]int64{}
	}
	f.counts[key]++
	return f.counts[key], nil
}

func newTestJob(now time.Time, groups *fakeGroups, members *fakeMembers, slots *fakeSlots, notifier *fakeNotifier, cache *fakeCache) *Job {
	var locker Locker
	if cache != nil {
		locker = cache
	}
	var notifierIface usecase.GroupNotifier
	if notifier != nil {
		notifierIface = notifier
	}
	return New(notifierIface, groups, members, slots, locker, nil, DefaultOptions()).
		WithClock(func() time.Time { return now })
}

func dayStr(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

// TestTurnTodayScanRecordsHolder proves the turn-today scan hands each holder a
// "giliran hari ini" fact for slots scheduled on the host's current date.
func TestTurnTodayScanRecordsHolder(t *testing.T) {
	groupID := "grp-1"
	holder := "u-holder"
	now := dayStr(2026, 9, 12)

	groups := &fakeGroups{groups: []repository.GroupRecord{{
		ID: groupID, Name: "Grup Keluarga", HostTimezone: "UTC",
		Status: entity.GroupStatusActive, IsStarted: true,
	}}}

	slots := &fakeSlots{byGroup: map[string][]repository.RelaySlotRecord{
		groupID: {{
			ID: "slot-today", GroupID: groupID, AssigneeID: &holder, DayNumber: 3,
			ScheduledDate: dayStr(2026, 9, 12), Status: entity.RelaySlotScheduled,
		}, {
			ID: "slot-future", GroupID: groupID, AssigneeID: &holder, DayNumber: 4,
			ScheduledDate: dayStr(2026, 9, 13), Status: entity.RelaySlotScheduled,
		}},
	}}

	notifier := &fakeNotifier{}

	job := newTestJob(now, groups, &fakeMembers{}, slots, notifier, nil)
	if err := job.RunOnce(context.Background(), now); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}

	notifier.mu.Lock()
	defer notifier.mu.Unlock()

	if len(notifier.turns) != 1 {
		t.Fatalf("expected 1 turn, got %d", len(notifier.turns))
	}

	call := notifier.turns[0]
	if call.userID != holder {
		t.Errorf("userID = %q, mau %q", call.userID, holder)
	}
	if call.groupID != groupID {
		t.Errorf("groupID = %q, mau %q", call.groupID, groupID)
	}
}

// TestTurnTodayScanBatchesHolders proves the Prioritas 5 hoist: a group with
// several portions due the same day hands the notification domain one batch
// call, not one call per slot.
func TestTurnTodayScanBatchesHolders(t *testing.T) {
	groupID := "grp-1"
	now := dayStr(2026, 9, 12)

	holders := []string{"u-1", "u-2", "u-3"}

	groups := &fakeGroups{groups: []repository.GroupRecord{{
		ID: groupID, Name: "Grup Keluarga", HostTimezone: "UTC",
		Status: entity.GroupStatusActive, IsStarted: true,
	}}}

	slots := &fakeSlots{byGroup: map[string][]repository.RelaySlotRecord{groupID: {
		{ID: "slot-1", GroupID: groupID, AssigneeID: &holders[0], DayNumber: 1, ScheduledDate: dayStr(2026, 9, 12), Status: entity.RelaySlotScheduled},
		{ID: "slot-2", GroupID: groupID, AssigneeID: &holders[1], DayNumber: 2, ScheduledDate: dayStr(2026, 9, 12), Status: entity.RelaySlotScheduled},
		{ID: "slot-3", GroupID: groupID, AssigneeID: &holders[2], DayNumber: 3, ScheduledDate: dayStr(2026, 9, 12), Status: entity.RelaySlotScheduled},
	}}}

	notifier := &fakeNotifier{}

	job := newTestJob(now, groups, &fakeMembers{}, slots, notifier, nil)
	if err := job.RunOnce(context.Background(), now); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}

	notifier.mu.Lock()
	defer notifier.mu.Unlock()

	if notifier.turnsCalls != 1 {
		t.Errorf("expected one batch RecordGroupTurns call, got %d", notifier.turnsCalls)
	}

	if len(notifier.turns) != 3 {
		t.Errorf("expected 3 turns, got %d", len(notifier.turns))
	}
}

// TestRelayOpenedScanBroadcastsToMembers proves the relay-opened scan broadcasts
// one overdue slot to every member.
func TestRelayOpenedScanBroadcastsToMembers(t *testing.T) {
	groupID := "grp-1"
	now := dayStr(2026, 9, 12)
	memberIDs := []string{"u-1", "u-2", "u-3"}

	groups := &fakeGroups{groups: []repository.GroupRecord{{
		ID: groupID, Name: "Grup Keluarga", HostTimezone: "UTC",
		Status: entity.GroupStatusActive, IsStarted: true,
	}}}

	slots := &fakeSlots{byGroup: map[string][]repository.RelaySlotRecord{
		groupID: {{
			ID: "slot-overdue", GroupID: groupID, DayNumber: 1,
			ScheduledDate: dayStr(2026, 9, 10), Status: entity.RelaySlotScheduled,
		}, {
			ID: "slot-done", GroupID: groupID, DayNumber: 2,
			ScheduledDate: dayStr(2026, 9, 11), Status: entity.RelaySlotDone,
		}},
	}}

	notifier := &fakeNotifier{}

	job := newTestJob(now, groups, &fakeMembers{ids: memberIDs}, slots, notifier, nil)
	if err := job.RunOnce(context.Background(), now); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}

	notifier.mu.Lock()
	defer notifier.mu.Unlock()

	if len(notifier.relays) != 1 {
		t.Fatalf("expected 1 relay call (done slot excluded), got %d", len(notifier.relays))
	}

	call := notifier.relays[0]
	if call.openedCount != 1 {
		t.Errorf("openedCount = %d, mau 1 (satu slot overdue, done excluded)", call.openedCount)
	}
	if len(call.memberIDs) != 3 {
		t.Errorf("memberIDs = %v, mau 3", call.memberIDs)
	}
}

// TestNoNotifierIsNoOp proves the job runs without a notifier and records nothing.
func TestNoNotifierIsNoOp(t *testing.T) {
	groupID := "grp-1"
	holder := "u-holder"
	now := dayStr(2026, 9, 12)

	groups := &fakeGroups{groups: []repository.GroupRecord{{
		ID: groupID, Name: "G", HostTimezone: "UTC",
		Status: entity.GroupStatusActive, IsStarted: true,
	}}}
	slots := &fakeSlots{byGroup: map[string][]repository.RelaySlotRecord{
		groupID: {{
			ID: "slot", GroupID: groupID, AssigneeID: &holder, DayNumber: 1,
			ScheduledDate: dayStr(2026, 9, 12), Status: entity.RelaySlotScheduled,
		}},
	}}

	job := newTestJob(now, groups, &fakeMembers{}, slots, nil, nil)
	if err := job.RunOnce(context.Background(), now); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	// No panic, no error — job runs silently.
}

// TestLockPreventsDoubleTick proves the Redis lock lets only one replica run a
// bucket. The second RunOnce in the same window is a no-op.
func TestLockPreventsDoubleTick(t *testing.T) {
	groupID := "grp-1"
	holder := "u-holder"
	now := dayStr(2026, 9, 12)

	groups := &fakeGroups{groups: []repository.GroupRecord{{
		ID: groupID, Name: "G", HostTimezone: "UTC",
		Status: entity.GroupStatusActive, IsStarted: true,
	}}}
	slots := &fakeSlots{byGroup: map[string][]repository.RelaySlotRecord{
		groupID: {{
			ID: "slot", GroupID: groupID, AssigneeID: &holder, DayNumber: 1,
			ScheduledDate: dayStr(2026, 9, 12), Status: entity.RelaySlotScheduled,
		}},
	}}
	notifier := &fakeNotifier{}
	cache := &fakeCache{}

	job := newTestJob(now, groups, &fakeMembers{}, slots, notifier, cache)

	if err := job.RunOnce(context.Background(), now); err != nil {
		t.Fatalf("RunOnce 1: %v", err)
	}
	if err := job.RunOnce(context.Background(), now); err != nil {
		t.Fatalf("RunOnce 2: %v", err)
	}

	notifier.mu.Lock()
	defer notifier.mu.Unlock()

	if len(notifier.turns) != 1 {
		t.Fatalf("expected 1 turn across two ticks (lock held), got %d", len(notifier.turns))
	}
}

// TestTurnTodayRespectsHostTimezone proves the slot date is chosen by the host's
// timezone, not UTC: a slot scheduled "today" in Jakarta is announced even when
// UTC has already rolled to the next day.
func TestTurnTodayRespectsHostTimezone(t *testing.T) {
	groupID := "grp-1"
	holder := "u-holder"
	// 2026-09-12 23:30 UTC = 2026-09-13 06:30 in Jakarta.
	now := time.Date(2026, 9, 12, 23, 30, 0, 0, time.UTC)

	groups := &fakeGroups{groups: []repository.GroupRecord{{
		ID: groupID, Name: "Grup Keluarga", HostTimezone: "Asia/Jakarta",
		Status: entity.GroupStatusActive, IsStarted: true,
	}}}

	// The slot is scheduled for 2026-09-13 (Jakarta's "today"), which is 09-12 in UTC.
	slots := &fakeSlots{byGroup: map[string][]repository.RelaySlotRecord{
		groupID: {{
			ID: "slot", GroupID: groupID, AssigneeID: &holder, DayNumber: 1,
			ScheduledDate: dayStr(2026, 9, 13), Status: entity.RelaySlotScheduled,
		}},
	}}

	notifier := &fakeNotifier{}

	job := newTestJob(now, groups, &fakeMembers{}, slots, notifier, nil)
	if err := job.RunOnce(context.Background(), now); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}

	notifier.mu.Lock()
	defer notifier.mu.Unlock()

	if len(notifier.turns) != 1 {
		t.Fatalf("expected 1 turn (host TZ = Jakarta sees 09-13), got %d", len(notifier.turns))
	}
}
