package usecase

import (
	"context"
	"sort"
	"time"

	"qurafy-services/internal/group/repository"
)

// notifyTimeout membatasi berapa lama fan-out notifikasi grup (goroutine
// best-effort) boleh berjalan. Request context TIDAK dipakai karena ia di-cancel
// begitu handler selesai — yang akan membunuh goroutine di tengah fan-out dan
// membuat sebagian anggota tidak kebagian notif (context canceled).
const notifyTimeout = 10 * time.Second

// notifyContext builds a context independent of the request, so the fire-and-
// forget goroutine survives the handler returning. It carries a deadline so a
// hung fan-out cannot leak a goroutine forever.
func notifyContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), notifyTimeout)
}

// openSlotIDs mengembalikan himpunan ID porsi yang sedang terbuka untuk relay
// (open_for_relay) pada sebuah grup. Dipakai untuk membandingkan keadaan
// sebelum/sesudah sebuah operasi agar hanya porsi yang BARU terbuka yang
// dinotifikasikan (§10.2).
//
// Filter open_for_relay dilakukan di database (ListOpenSlotIDs), bukan dengan
// menarik seluruh porsi lalu memfilter di memori — jumlah porsi satu grup bisa
// besar dan di sini hanya ID porsi terbuka yang dibutuhkan.
func (s *Service) openSlotIDs(ctx context.Context, groupID string) map[string]struct{} {
	ids, err := s.relaySlots.ListOpenSlotIDs(ctx, groupID)
	if err != nil {
		s.logger.WarnContext(ctx, "list open relay slot IDs for open-set snapshot failed",
			"groupID", groupID, "error", err)
		return nil
	}

	out := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		out[id] = struct{}{}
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

	// Exclude anggota baru dilakukan di database (ListActiveUserIDsExcept),
	// bukan dengan menarik semua ID aktif lalu memfilter di memori.
	notify, err := s.members.ListActiveUserIDsExcept(ctx, record.ID, newMemberID)
	if err != nil {
		s.logger.WarnContext(ctx, "list active members for join notification failed",
			"groupID", record.ID, "error", err)
		return
	}

	if len(notify) == 0 {
		return
	}

	// Defensive copy: the goroutine outlives this frame, so it must not share a
	// slice the caller may still mutate.
	notify = append([]string(nil), notify...)
	groupID := record.ID
	groupName := record.Name

	go func() {
		// Gunakan context independen: request context akan di-cancel begitu
		// handler selesai, yang membunuh fan-out di tengah jalan.
		bgCtx, cancel := notifyContext()
		defer cancel()

		if _, err := s.notifier.RecordMemberJoined(bgCtx, groupID, groupName, newMemberID, notify); err != nil {
			s.logger.WarnContext(bgCtx, "member joined notification failed",
				"groupID", groupID, "error", err)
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
		// Gunakan context independen: request context akan di-cancel begitu
		// handler selesai, yang membunuh fan-out di tengah jalan.
		bgCtx, cancel := notifyContext()
		defer cancel()

		for _, slotID := range slotIDs {
			if _, err := s.notifier.RecordRelayOpened(bgCtx, groupID, groupName, slotID, memberIDs); err != nil {
				s.logger.WarnContext(bgCtx, "relay-opened notification failed",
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

	// Defensive copy: the goroutine outlives this frame, so it must not share a
	// slice the caller may still mutate.
	memberIDs := append([]string(nil), members...)
	groupID := record.ID
	groupName := record.Name

	go func() {
		// Gunakan context independen: request context akan di-cancel begitu
		// handler selesai, yang membunuh fan-out di tengah jalan.
		bgCtx, cancel := notifyContext()
		defer cancel()

		if _, err := s.notifier.RecordGroupCompleted(bgCtx, groupID, groupName, memberIDs); err != nil {
			s.logger.WarnContext(bgCtx, "group completed notification failed",
				"groupID", groupID, "error", err)
		}
	}()
}
