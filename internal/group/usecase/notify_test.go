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
	accepted  []inviteAcceptedCall
	completed []completionCall
}

type turnCall struct {
	userID, groupID, groupName string
}

type relayCall struct {
	groupID, groupName string
	openedCount        int
	memberIDs          []string
}

type joinCall struct {
	groupID, groupName, newMemberID string
	notifyUserIDs                   []string
}

type inviteAcceptedCall struct {
	groupID, groupName, newMemberID, hostUserID string
}

type completionCall struct {
	groupID, groupName string
	memberIDs          []string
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
	f.mu.Lock()
	defer f.mu.Unlock()
	f.joined = append(f.joined, joinCall{groupID, groupName, newMemberID, notifyUserIDs})
	return len(notifyUserIDs), nil
}

func (f *fakeNotifier) RecordInviteAccepted(_ context.Context, groupID, groupName, newMemberID, hostUserID string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.accepted = append(f.accepted, inviteAcceptedCall{groupID, groupName, newMemberID, hostUserID})
	return 1, nil
}

func (f *fakeNotifier) RecordGroupCompleted(_ context.Context, groupID, groupName string, memberIDs []string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.completed = append(f.completed, completionCall{groupID, groupName, memberIDs})
	return len(memberIDs), nil
}

// waitNotifier gives the fire-and-forget goroutine a moment to land.
func waitNotifier() { time.Sleep(10 * time.Millisecond) }

// TestNotifyMemberJoinedFiresToHostAndOthers proves a join to a STARTED group
// fires `group_member_joined` to every active member except the new one,
// best-effort.
func TestNotifyMemberJoinedFiresToHostAndOthers(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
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

	// Grup SUDAH mulai: inilah cabang member-joined (bukan invite-accepted).
	// Sebelum mulai, join justru memakai jalur host-only — lihat
	// TestNotifyJoinByCodeBeforeStartFiresInviteAcceptedToHostOnly.
	g := store.groups[group.ID]
	g.IsStarted = true
	store.groups[group.ID] = g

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

// TestNotifyJoinByCodeBeforeStartFiresInviteAcceptedToHostOnly proves that
// joining via the invite code while the group has NOT started takes the same
// host-only path as accepting an invitation: no portions exist yet, so
// "porsi bacaan sudah diperbarui" would be false, and only the host needs to
// know the roster grew. The member-joined broadcast must NOT fire.
func TestNotifyJoinByCodeBeforeStartFiresInviteAcceptedToHostOnly(t *testing.T) {
	svc, store := newTestService(entitlement.TierFree)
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

	// Grup belum mulai (IsStarted=false, seperti hasil CreateGroup).
	if store.groups[group.ID].IsStarted {
		t.Fatal("prasyarat: grup harus belum mulai")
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

	if len(notifier.joined) != 0 {
		t.Fatalf("join sebelum grup mulai tak boleh pakai group_member_joined, got %d", len(notifier.joined))
	}
	if len(notifier.accepted) != 1 {
		t.Fatalf("join sebelum grup mulai harus kirim 1 group_invite_accepted, got %d", len(notifier.accepted))
	}

	got := notifier.accepted[0]
	if got.groupID != group.ID || got.newMemberID != "u-anggota" || got.hostUserID != "u-host" {
		t.Fatalf("accepted = %+v, mau groupID=%s newMember=u-anggota host=u-host", got, group.ID)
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
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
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

// TestNotifyRelayOpenedOnLeave proves that when a member leaves, the portions
// that just opened for relay are broadcast to the remaining active members —
// the case the group job's overdue scan never sees (slot was scheduled for a
// future date, opened by the leave, not by a missed deadline).
func TestNotifyRelayOpenedOnLeave(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	notifier := &fakeNotifier{}
	svc.WithGroupNotifier(notifier)

	ctx := context.Background()
	groupID := seedStartedRelayGroup(t, store, []string{"u-1", "u-2", "u-3"})

	// u-3 keluar: porsi-nya (sebagian BESOK+) terbuka.
	if err := svc.Leave(ctx, groupID, "u-3"); err != nil {
		t.Fatalf("Leave: %v", err)
	}

	waitNotifier()

	notifier.mu.Lock()
	defer notifier.mu.Unlock()

	if len(notifier.relays) == 0 {
		t.Fatal("keluar harus memicu broadcast relay-opened untuk porsi yang terbuka")
	}

	// Satu notif per anggota (bukan per slot): semua porsi terbuka milik u-3
	// dirangkum menjadi satu call dengan openedCount = jumlah porsi terbuka.
	if len(notifier.relays) != 1 {
		t.Fatalf("expected 1 relay-opened call, got %d", len(notifier.relays))
	}

	openCount := 0
	for _, rec := range store.slots[groupID] {
		if rec.OpenForRelay {
			openCount++
		}
	}

	call := notifier.relays[0]
	if call.groupID != groupID {
		t.Errorf("groupID = %q, mau %q", call.groupID, groupID)
	}
	if call.openedCount != openCount {
		t.Errorf("openedCount = %d, mau %d", call.openedCount, openCount)
	}
	// Penerima = anggota aktif yang tersisa; yang keluar tidak boleh ikut.
	for _, id := range call.memberIDs {
		if id == "u-3" {
			t.Errorf("anggota keluar tak boleh jadi penerima, got %v", call.memberIDs)
		}
	}
}

// TestNotifyRelayOpenedNoopWhenNothingOpens proves leave stays silent when the
// departing member had no unfinished portions (so nothing newly opened).
func TestNotifyRelayOpenedNoopWhenNothingOpens(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	notifier := &fakeNotifier{}
	svc.WithGroupNotifier(notifier)

	ctx := context.Background()
	groupID := seedStartedRelayGroup(t, store, []string{"u-1", "u-2"})

	// Tandai SEMUA porsi u-2 'done' → tak ada yang terbuka saat ia keluar.
	for i := range store.slots[groupID] {
		rec := &store.slots[groupID][i]
		if rec.AssigneeID != nil && *rec.AssigneeID == "u-2" {
			rec.Status = grouventity.RelaySlotDone
		}
	}

	if err := svc.Leave(ctx, groupID, "u-2"); err != nil {
		t.Fatalf("Leave: %v", err)
	}

	waitNotifier()

	notifier.mu.Lock()
	defer notifier.mu.Unlock()

	if len(notifier.relays) != 0 {
		t.Fatalf("tak ada porsi baru terbuka → harus senyap, got %d calls", len(notifier.relays))
	}
}

// TestNotifyRelayOpenedOnRegenerate proves regenerate stays silent: it rebuilds
// future slots with open_for_relay=false (assignFutureVerses), so it never opens
// a portion and must never fire a "porsi terbuka" notification. A regression
// here would mean regenerate started opening portions without wiring the notice.
func TestNotifyRelayOpenedOnRegenerate(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()

	members := []string{"u-1", "u-2", "u-3", "u-4", "u-5"}
	groupID := seedStartedRelayGroup(t, store, members)
	if err := svc.Leave(ctx, groupID, "u-4"); err != nil {
		t.Fatalf("Leave u-4: %v", err)
	}

	// Wire notifier SETELAH leave, agar hanya regenerate yang teramati.
	notifier := &fakeNotifier{}
	svc.WithGroupNotifier(notifier)

	if _, err := svc.RegenerateRelay(ctx, groupID, "u-1"); err != nil {
		t.Fatalf("RegenerateRelay: %v", err)
	}

	waitNotifier()

	notifier.mu.Lock()
	defer notifier.mu.Unlock()

	// Regenerate mengganti porsi terbuka dengan grid baru yang tertutup → senyap.
	if len(notifier.relays) != 0 {
		t.Fatalf("regenerate tak pernah membuka porsi → harus senyap, got %d calls", len(notifier.relays))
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

// TestNotifyInviteAcceptedFiresToHostOnlyBeforeStart proves that accepting an
// invitation while the group has NOT started fires the host-only
// `group_invite_accepted` kind — not the member-joined broadcast. Before the
// first day there are no portions, so "porsi bacaan sudah diperbarui" would be
// false, and the rest of the roster does not need to know yet.
func TestNotifyInviteAcceptedFiresToHostOnlyBeforeStart(t *testing.T) {
	svc, _, groupID := createWithInvites(t, "u-a")

	notifier := &fakeNotifier{}
	svc.WithGroupNotifier(notifier)

	if _, err := svc.AcceptInvitation(context.Background(), groupID, "u-a"); err != nil {
		t.Fatalf("AcceptInvitation: %v", err)
	}

	waitNotifier()

	notifier.mu.Lock()
	defer notifier.mu.Unlock()

	if len(notifier.joined) != 0 {
		t.Fatalf("accept sebelum grup mulai tak boleh pakai group_member_joined, got %d", len(notifier.joined))
	}
	if len(notifier.accepted) != 1 {
		t.Fatalf("accept sebelum grup mulai harus kirim 1 group_invite_accepted, got %d", len(notifier.accepted))
	}
	got := notifier.accepted[0]
	if got.groupID != groupID || got.newMemberID != "u-a" || got.hostUserID != "u-host" {
		t.Fatalf("accepted = %+v, mau groupID=%s newMember=u-a host=u-host", got, groupID)
	}
}

// TestNotifyInviteAcceptedFallsBackToMemberJoinedAfterStart proves the other
// branch: once the group has started, accepting an invitation behaves like any
// other join — a `group_member_joined` broadcast to host + members, because the
// roster change really does re-slice portions. The host-only kind must not fire.
func TestNotifyInviteAcceptedFallsBackToMemberJoinedAfterStart(t *testing.T) {
	svc, store, groupID := createWithInvites(t, "u-a")

	g := store.groups[groupID]
	g.IsStarted = true
	store.groups[groupID] = g

	notifier := &fakeNotifier{}
	svc.WithGroupNotifier(notifier)

	if _, err := svc.AcceptInvitation(context.Background(), groupID, "u-a"); err != nil {
		t.Fatalf("AcceptInvitation: %v", err)
	}

	waitNotifier()

	notifier.mu.Lock()
	defer notifier.mu.Unlock()

	if len(notifier.accepted) != 0 {
		t.Fatalf("accept setelah grup mulai tak boleh pakai group_invite_accepted, got %d", len(notifier.accepted))
	}
	if len(notifier.joined) != 1 {
		t.Fatalf("accept setelah grup mulai harus pakai group_member_joined, got %d", len(notifier.joined))
	}
	if got := notifier.joined[0]; got.newMemberID != "u-a" {
		t.Fatalf("joined = %+v, mau newMember=u-a", got)
	}
}
