package usecase

import (
	"context"
	"sync"
	"testing"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/entitlement"
)

// fakeNotifier records every GroupNotifier call. The goroutine in the trigger
// points means tests must wait briefly for the call to land.
type fakeNotifier struct {
	mu        sync.Mutex
	turns     []turnCall
	relays    []relayCall
	joined    []joinCall
	completed []completionCall
}

type turnCall struct {
	userID, groupID, groupName string
	dayNumber                  int
}

type relayCall struct {
	groupID, groupName, slotID string
	memberIDs                  []string
}

type joinCall struct {
	groupID, groupName, newMemberID string
	notifyUserIDs                   []string
}

type completionCall struct {
	groupID, groupName string
	memberIDs          []string
}

func (f *fakeNotifier) RecordGroupTurn(_ context.Context, userID, groupID, groupName string, dayNumber int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.turns = append(f.turns, turnCall{userID, groupID, groupName, dayNumber})
	return nil
}

func (f *fakeNotifier) RecordRelayOpened(_ context.Context, groupID, groupName, slotID string, memberIDs []string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.relays = append(f.relays, relayCall{groupID, groupName, slotID, memberIDs})
	return len(memberIDs), nil
}

func (f *fakeNotifier) RecordMemberJoined(_ context.Context, groupID, groupName, newMemberID string, notifyUserIDs []string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.joined = append(f.joined, joinCall{groupID, groupName, newMemberID, notifyUserIDs})
	return len(notifyUserIDs), nil
}

func (f *fakeNotifier) RecordGroupCompleted(_ context.Context, groupID, groupName string, memberIDs []string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.completed = append(f.completed, completionCall{groupID, groupName, memberIDs})
	return len(memberIDs), nil
}

// waitNotifier gives the fire-and-forget goroutine a moment to land.
func waitNotifier() { time.Sleep(10 * time.Millisecond) }

// TestNotifyMemberJoinedFiresToHostAndOthers proves a join fires
// `group_member_joined` to every active member except the new one, best-effort.
func TestNotifyMemberJoinedFiresToHostAndOthers(t *testing.T) {
	svc, _ := newTestService(entitlement.TierFree)
	notifier := &fakeNotifier{}
	svc.WithGroupNotifier(notifier)

	ctx := context.Background()
	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "Grup Keluarga", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	invite, err := svc.InviteInfo(ctx, group.ID, "u-host")
	if err != nil {
		t.Fatalf("InviteInfo: %v", err)
	}

	if _, err := svc.Join(ctx, JoinInput{UserID: "u-anggota", Code: invite.Code}); err != nil {
		t.Fatalf("Join: %v", err)
	}

	waitNotifier()

	notifier.mu.Lock()
	defer notifier.mu.Unlock()

	if len(notifier.joined) != 1 {
		t.Fatalf("expected 1 member_joined call, got %d", len(notifier.joined))
	}

	call := notifier.joined[0]
	if call.groupID != group.ID {
		t.Errorf("groupID = %q, mau %q", call.groupID, group.ID)
	}
	if call.newMemberID != "u-anggota" {
		t.Errorf("newMemberID = %q, mau u-anggota", call.newMemberID)
	}

	// notifyUserIDs = host + others, NOT the new member.
	for _, id := range call.notifyUserIDs {
		if id == "u-anggota" {
			t.Errorf("notifyUserIDs must not include the new member, got %v", call.notifyUserIDs)
		}
	}

	// Host must be included.
	hostIncluded := false
	for _, id := range call.notifyUserIDs {
		if id == "u-host" {
			hostIncluded = true
		}
	}
	if !hostIncluded {
		t.Errorf("notifyUserIDs must include the host, got %v", call.notifyUserIDs)
	}
}

// TestNotifyGroupCompletedFiresOnCompletion proves the active→completed
// transition fires `group_completed` to all active members, once.
func TestNotifyGroupCompletedFiresOnCompletion(t *testing.T) {
	svc, store, groupID, slotID := seedStartedGroup(t, "u-host")
	notifier := &fakeNotifier{}
	svc.WithGroupNotifier(notifier)

	// Anggota kedua, agar broadcast menjangkau 2 orang.
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-2", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-2",
	})

	ctx := context.Background()

	// Selesaikan satu-satunya porsi → transisi active → completed.
	if _, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		GroupID: groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 20)),
		StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	}); err != nil {
		t.Fatalf("CreateGroupSession: %v", err)
	}

	waitNotifier()

	notifier.mu.Lock()
	defer notifier.mu.Unlock()

	if len(notifier.completed) != 1 {
		t.Fatalf("expected 1 group_completed call, got %d", len(notifier.completed))
	}

	call := notifier.completed[0]
	if call.groupID != groupID {
		t.Errorf("groupID = %q, mau %q", call.groupID, groupID)
	}
	if len(call.memberIDs) != 2 {
		t.Errorf("expected 2 member IDs, got %d (%v)", len(call.memberIDs), call.memberIDs)
	}
}

// TestNotifyNoOpWithoutNotifier proves the triggers are no-ops when the notifier
// is unwired — group events still happen silently.
func TestNotifyNoOpWithoutNotifier(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)

	ctx := context.Background()
	group, err := svc.CreateGroup(ctx, CreateGroupInput{
		HostUserID: "u-host", Name: "Grup Keluarga", Mode: "estafet",
		TargetDate: day(2026, 10, 6), Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	invite, err := svc.InviteInfo(ctx, group.ID, "u-host")
	if err != nil {
		t.Fatalf("InviteInfo: %v", err)
	}

	if _, err := svc.Join(ctx, JoinInput{UserID: "u-anggota", Code: invite.Code}); err != nil {
		t.Fatalf("Join: %v", err)
	}

	// No panic, no notifier calls — the join still succeeds.
	_ = store
}
