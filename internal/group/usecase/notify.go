package usecase

import (
	"context"

	"qurafy-services/internal/group/repository"
)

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
