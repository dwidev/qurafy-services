package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/entitlement"
)

// seedSessionOnTomorrowSlot menaruh satu sesi baca pada porsi BESOK milik
// assignee, tanpa menuntaskan porsinya.
//
// Ini keadaan yang benar-benar terjadi: porsi hanya menjadi 'done' ketika sesi
// menutup SELURUH ayatnya, jadi pembacaan sebagian meninggalkan sesi sungguhan
// pada porsi yang masih 'scheduled' atau 'taken'.
func seedSessionOnTomorrowSlot(t *testing.T, store *memStore, groupID, assignee string) (slotID string) {
	t.Helper()

	tomorrow := day(2026, 9, 13)
	for _, rec := range store.slots[groupID] {
		if rec.AssigneeID == nil || *rec.AssigneeID != assignee {
			continue
		}
		if !sameDay(rec.ScheduledDate, tomorrow) {
			continue
		}

		store.sessions[groupID] = append(store.sessions[groupID], repository.SessionRecord{
			ID:              "session-partial-" + rec.ID,
			GroupID:         groupID,
			SlotID:          rec.ID,
			StartedAt:       tomorrow.Add(5 * time.Hour),
			DurationSeconds: 60,
		})

		return rec.ID
	}

	t.Fatalf("tidak ada porsi besok milik %s", assignee)

	return ""
}

// TestRegenerateRelay_KeepsSlotsWithReadingSessions guards a reported data loss:
// a 60-second group session vanished from the database while the daily rollup
// kept counting it, so the recap showed 62 seconds that only a 2-second session
// could account for.
//
// The cause was DeleteFutureRelaySlots. It removed future slots with
// "status <> 'done'", treating status as proof that nothing had been read. But a
// slot only becomes 'done' once a session covers ALL its verses: a partial read
// leaves a real session on a slot still marked 'scheduled'. Regenerating the
// board then deleted the slot, ON DELETE CASCADE took the session with it, and
// nothing corrected the rollup.
//
// A slot that already holds a session is somebody's recorded reading. It must
// survive the rebuild, whatever its status says.
func TestRegenerateRelay_KeepsSlotsWithReadingSessions(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()

	members := []string{"u-1", "u-2", "u-3"}
	groupID := seedStartedRelayGroup(t, store, members)

	// u-2 read part of tomorrow's share: the session is recorded, the slot is
	// not done because the verses were not finished.
	readSlotID := seedSessionOnTomorrowSlot(t, store, groupID, "u-2")

	// A member leaves, so the host rebuilds the board exactly as reported.
	if err := svc.Leave(ctx, groupID, "u-3"); err != nil {
		t.Fatalf("Leave u-3: %v", err)
	}
	if _, err := svc.RegenerateRelay(ctx, groupID, "u-1"); err != nil {
		t.Fatalf("RegenerateRelay: %v", err)
	}

	sessions := store.sessions[groupID]
	if len(sessions) != 1 {
		t.Fatalf("sessions = %d, want the recorded reading kept", len(sessions))
	}
	if sessions[0].SlotID != readSlotID {
		t.Errorf("session moved to slot %q, want %q", sessions[0].SlotID, readSlotID)
	}

	// The slot itself must still exist: the session is attached to it by FK.
	found := false
	for _, rec := range store.slots[groupID] {
		if rec.ID == readSlotID {
			found = true

			break
		}
	}
	if !found {
		t.Error("the slot holding a session was deleted; the session would cascade away")
	}
}

// TestRegenerateRelay_DropsFutureSlotsWithNoReading is the other half: a future
// slot nobody has read from must still be rebuilt, otherwise the grid would keep
// stale shares and the "N porsi/hari untuk N anggota" promise breaks.
func TestRegenerateRelay_DropsFutureSlotsWithNoReading(t *testing.T) {
	svc, store := newTestService(entitlement.TierPro)
	ctx := context.Background()

	members := []string{"u-1", "u-2", "u-3"}
	groupID := seedStartedRelayGroup(t, store, members)

	tomorrow := day(2026, 9, 13)
	if got := slotCountOnDate(store, groupID, tomorrow); got != 3 {
		t.Fatalf("awal: porsi besok = %d, mau 3", got)
	}

	if err := svc.Leave(ctx, groupID, "u-3"); err != nil {
		t.Fatalf("Leave u-3: %v", err)
	}
	if _, err := svc.RegenerateRelay(ctx, groupID, "u-1"); err != nil {
		t.Fatalf("RegenerateRelay: %v", err)
	}

	// No sessions anywhere, so the grid is free to shrink to the active members.
	if got := slotCountOnDate(store, groupID, tomorrow); got != 2 {
		t.Errorf("porsi besok = %d, mau 2 (dibangun ulang untuk anggota aktif)", got)
	}
	if len(store.sessions[groupID]) != 0 {
		t.Errorf("sessions = %d, want none", len(store.sessions[groupID]))
	}
}
