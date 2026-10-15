package usecase

import (
	"context"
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

// notifyInviteAccepted fires the "undangan diterima" notification to the HOST
// only, used when someone accepts an invitation BEFORE the group has started.
//
// Kenapa terpisah dari notifyMemberJoined: saat grup belum mulai belum ada porsi,
// jadi body "porsi bacaan kelompokmu sudah diperbarui" tidak masuk akal — dan
// seluruh anggota lain tak perlu tahu roster sebelum hari pertama. Host sendirian
// yang menunggu konfirmasi bahwa undangannya diambil. Best-effort di goroutine.
func (s *Service) notifyInviteAccepted(ctx context.Context, record repository.GroupRecord, newMemberID string) {
	if s.notifier == nil {
		return
	}

	groupID := record.ID
	groupName := record.Name
	hostUserID := record.HostUserID
	if hostUserID == "" {
		return
	}

	// Jangan menotifikasi host tentang kehadirannya sendiri: bila host re-join
	// (mis. pernah keluar lalu memakai kode lagi), newMemberID == hostUserID dan
	// baris "seseorang bergabung" ke dirinya akan menyesatkan.
	if hostUserID == newMemberID {
		return
	}

	go func() {
		// Context independen: request context di-cancel begitu handler selesai.
		bgCtx, cancel := notifyContext()
		defer cancel()

		if _, err := s.notifier.RecordInviteAccepted(bgCtx, groupID, groupName, newMemberID, hostUserID); err != nil {
			s.logger.WarnContext(bgCtx, "invite accepted notification failed",
				"groupID", groupID, "error", err)
		}
	}()
}

// notifyRelayOpened fires the "porsi dibuka untuk relay" broadcast to every
// active member when portions JUST became open. Called inline after Leave, so
// members learn a portion is up for grabs without waiting for the group job's
// overdue scan — which only ever sees portions that fell past their deadline,
// never ones opened because their holder left.
//
// openedCount is how many portions transitioned to open in this operation; a
// batch of N is announced as ONE notification ("N porsi terbuka"), not N, so a
// member is never spammed with one row per portion. Zero (or less) is a no-op.
// The caller computes the count (Leave diffs the open count before/after, which
// is monotonic because OpenSlotsByAssignee only opens). Delivery is best-effort
// in a goroutine; a notification failure never blocks the membership change that
// already committed.
func (s *Service) notifyRelayOpened(ctx context.Context, record repository.GroupRecord, openedCount int) {
	if s.notifier == nil || openedCount < 1 {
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
	memberIDs := append([]string(nil), members...)
	groupID := record.ID
	groupName := record.Name

	go func() {
		// Gunakan context independen: request context akan di-cancel begitu
		// handler selesai, yang membunuh fan-out di tengah jalan.
		bgCtx, cancel := notifyContext()
		defer cancel()

		// Satu notif per anggota ("N porsi terbuka"), bukan satu notif per slot:
		// bila 31 porsi terbuka sekaligus, cukup satu notif dengan count 31.
		if _, err := s.notifier.RecordRelayOpened(bgCtx, groupID, groupName, openedCount, memberIDs); err != nil {
			s.logger.WarnContext(bgCtx, "relay-opened notification failed",
				"groupID", groupID, "openedCount", openedCount, "error", err)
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
