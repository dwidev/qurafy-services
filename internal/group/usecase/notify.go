package usecase

import (
	"context"
	"sort"

	"qurafy-services/internal/group/repository"
)

// openSlotIDs mengembalikan himpunan ID porsi yang sedang terbuka untuk relay
// (open_for_relay) pada sebuah grup. Dipakai untuk membandingkan keadaan
// sebelum/sesudah sebuah operasi agar hanya porsi yang BARU terbuka yang
// dinotifikasikan (§10.2).
func (s *Service) openSlotIDs(ctx context.Context, groupID string) map[string]struct{} {
	slots, err := s.relaySlots.ListByGroup(ctx, groupID)
	if err != nil {
		s.logger.WarnContext(ctx, "list relay slots for open-set snapshot failed",
			"groupID", groupID, "error", err)
		return nil
	}

	out := make(map[string]struct{}, len(slots))
	for _, rec := range slots {
		if rec.OpenForRelay {
			out[rec.ID] = struct{}{}
		}
	}
	return out
}

// openSetOf membangun himpunan ID porsi terbuka dari daftar porsi yang sudah
// dimuat — dipakai saat pemanggil sudah memiliki daftarnya (mis. RegenerateRelay
// memegang `existing`), sehingga tak perlu query ulang.
func openSetOf(slots []repository.RelaySlotRecord) map[string]struct{} {
	out := make(map[string]struct{})
	for _, rec := range slots {
		if rec.OpenForRelay {
			out[rec.ID] = struct{}{}
		}
	}
	return out
}

// newlyOpenSlotIDs mengembalikan ID porsi yang terbuka pada `after` tapi belum
// terbuka pada `before`. Hasilnya diurutkan agar stabil (memudahkan uji).
func newlyOpenSlotIDs(before, after map[string]struct{}) []string {
	out := make([]string, 0)
	for id := range after {
		if _, existed := before[id]; !existed {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// notifyMemberJoined fires the "anggota baru bergabung" notification to the host
// and every other active member, excluding the new member (spec §10.3). It runs
// best-effort in a goroutine so a join never blocks on notification wiring.
//
// notifyUserIDs = host + semua anggota aktif lain (bukan newMemberID).
func (s *Service) notifyMemberJoined(ctx context.Context, record repository.GroupRecord, newMemberID string) {
	if s.notifier == nil {
		return
	}

	members, err := s.members.ListActiveUserIDs(ctx, record.ID)
	if err != nil {
		s.logger.WarnContext(ctx, "list active members for join notification failed",
			"groupID", record.ID, "error", err)
		return
	}

	notify := make([]string, 0, len(members))
	for _, userID := range members {
		if userID == newMemberID {
			continue
		}
		notify = append(notify, userID)
	}

	if len(notify) == 0 {
		return
	}

	go func() {
		if _, err := s.notifier.RecordMemberJoined(ctx, record.ID, record.Name, newMemberID, notify); err != nil {
			s.logger.WarnContext(ctx, "member joined notification failed",
				"groupID", record.ID, "error", err)
		}
	}()
}

// notifyRelayOpened fires the "porsi dibuka untuk relay" broadcast to every
// active member for each slot that JUST became open. Called inline after a
// membership change (Leave) or a manual regenerate, so members learn a portion
// is up for grabs without waiting for the group job's overdue scan — which only
// ever sees portions that fell past their deadline, never ones opened because
// their holder left.
//
// slotIDs are the portions that transitioned to open in this operation; the
// caller computes them by diffing the open set before/after. Empty is a no-op.
// Delivery is best-effort in a goroutine; a notification failure never blocks
// the membership change that already committed.
func (s *Service) notifyRelayOpened(ctx context.Context, record repository.GroupRecord, slotIDs []string) {
	if s.notifier == nil || len(slotIDs) == 0 {
		return
	}

	members, err := s.members.ListActiveUserIDs(ctx, record.ID)
	if err != nil {
		s.logger.WarnContext(ctx, "list active members for relay-opened notification failed",
			"groupID", record.ID, "error", err)
		return
	}

	if len(members) == 0 {
		return
	}

	// Defensive copy: the goroutine outlives this frame, so it must not share a
	// slice the caller may still mutate.
	slotIDs = append([]string(nil), slotIDs...)
	memberIDs := append([]string(nil), members...)
	groupID := record.ID
	groupName := record.Name

	go func() {
		for _, slotID := range slotIDs {
			if _, err := s.notifier.RecordRelayOpened(ctx, groupID, groupName, slotID, memberIDs); err != nil {
				s.logger.WarnContext(ctx, "relay-opened notification failed",
					"groupID", groupID, "slotID", slotID, "error", err)
			}
		}
	}()
}

// notifyGroupCompleted fires the "kelompok selesai" notification to every active
// member on the active→completed transition (spec §10.4). Best-effort, never
// blocks the completion path.
func (s *Service) notifyGroupCompleted(ctx context.Context, record repository.GroupRecord) {
	if s.notifier == nil {
		return
	}

	members, err := s.members.ListActiveUserIDs(ctx, record.ID)
	if err != nil {
		s.logger.WarnContext(ctx, "list active members for completion notification failed",
			"groupID", record.ID, "error", err)
		return
	}

	if len(members) == 0 {
		return
	}

	go func() {
		if _, err := s.notifier.RecordGroupCompleted(ctx, record.ID, record.Name, members); err != nil {
			s.logger.WarnContext(ctx, "group completed notification failed",
				"groupID", record.ID, "error", err)
		}
	}()
}
