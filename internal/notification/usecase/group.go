package usecase

import (
	"context"
	"strings"
	"time"

	"qurafy-services/internal/notification/entity"
)

// RecordGroupTurn records "giliran hari ini" (group_turn_today) for one member.
// It is called by the group job once per member per day, after it has resolved
// which slot falls on today's date in the host's timezone.
//
// The localDate is the member's own local date (TZ member, not host), resolved
// here via localDateFor so the push cap and quiet hours — both evaluated in the
// member's zone — count the row on the day the member actually experienced it.
//
// When groupEnabled is false, nothing is written and nothing is pushed: the
// whole 'kelompok' category is silent for that reader (BR-NOTIF-14).
func (s *Service) RecordGroupTurn(ctx context.Context, userID, groupID, groupName string, dayNumber int) error {
	if strings.TrimSpace(userID) == "" || strings.TrimSpace(groupID) == "" {
		return nil
	}

	enabled, err := s.groupEnabled(ctx, userID)
	if err != nil {
		return err
	}

	if !enabled {
		return nil
	}

	localDate, err := s.localDateFor(ctx, userID, s.now())
	if err != nil {
		return err
	}

	message := RenderGroup(entity.KindGroupTurnToday, groupName)

	_, _, err = s.items.Create(ctx, entity.Item{
		UserID:     userID,
		Category:   entity.CategoryKelompok,
		Kind:       entity.KindGroupTurnToday,
		LocalDate:  localDate,
		Title:      message.Title,
		Body:       message.Body,
		Payload:    groupPayload(entity.KindGroupTurnToday, groupID, groupName),
		SourceID:   &groupID,
		DedupKey:   groupTurnDedupKey(groupID, userID, localDate),
		PushStatus: entity.PushPending,
	})

	return err
}

// RecordRelayOpened records the "porsi dibuka untuk relay" broadcast to every
// member. openedCount is how many portions just opened at once; a batch of N
// openings is announced as ONE notification per member ("N porsi terbuka"),
// not N identical notifications (§10.2). The fan-out is per member so each
// recipient is stamped with their own local date and can be independently
// suppressed by their own groupEnabled switch.
//
// It returns how many rows were newly created. A member whose groupEnabled is
// off is skipped without counting.
func (s *Service) RecordRelayOpened(ctx context.Context, groupID, groupName string, openedCount int, memberIDs []string) (int, error) {
	if strings.TrimSpace(groupID) == "" || openedCount < 1 || len(memberIDs) == 0 {
		return 0, nil
	}

	message := RenderRelayOpened(groupName, openedCount)

	// discriminator kosong: dedup per member per hari, bukan per slot.
	return s.recordGroupBroadcast(ctx, entity.KindGroupRelayOpened, groupID, groupName, "", message, memberIDs)
}

// RecordMemberJoined records "anggota baru bergabung" to the host and the other
// members. The new member is deliberately excluded: no one notifies themselves
// of their own join. The host does not get a separate invite-accepted
// notification — joining is one event (spec §2 decision 1).
//
// It returns how many rows were newly created.
func (s *Service) RecordMemberJoined(ctx context.Context, groupID, groupName, newMemberID string, notifyUserIDs []string) (int, error) {
	if strings.TrimSpace(groupID) == "" || strings.TrimSpace(newMemberID) == "" || len(notifyUserIDs) == 0 {
		return 0, nil
	}

	message := RenderGroup(entity.KindGroupMemberJoined, groupName)

	return s.recordGroupBroadcast(ctx, entity.KindGroupMemberJoined, groupID, groupName, newMemberID, message, notifyUserIDs)
}

// RecordInviteAccepted records "undangan diterima" to the HOST only, used when
// someone accepts an invitation while the group has NOT yet started. It is the
// host-only sibling of member-joined: before the group starts there are no
// portions yet, so the member-joined body ("porsi bacaan sudah diperbarui") would
// be false; this kind carries wording about the group filling up instead. The
// host does not need the member-joined broadcast here — only one person is meant
// to know, and only the host is waiting on the roster.
//
// It returns how many rows were newly created (0 or 1).
func (s *Service) RecordInviteAccepted(ctx context.Context, groupID, groupName, newMemberID, hostUserID string) (int, error) {
	if strings.TrimSpace(groupID) == "" || strings.TrimSpace(newMemberID) == "" || strings.TrimSpace(hostUserID) == "" {
		return 0, nil
	}

	message := RenderGroup(entity.KindGroupInviteAccepted, groupName)

	return s.recordGroupBroadcast(ctx, entity.KindGroupInviteAccepted, groupID, groupName, newMemberID, message, []string{hostUserID})
}

// RecordGroupCompleted records "kelompok selesai" to every member. It is called
// exactly once, on the active→completed transition, not every time the progress
// percent reads 100.
//
// It returns how many rows were newly created.
func (s *Service) RecordGroupCompleted(ctx context.Context, groupID, groupName string, memberIDs []string) (int, error) {
	if strings.TrimSpace(groupID) == "" || len(memberIDs) == 0 {
		return 0, nil
	}

	message := RenderGroup(entity.KindGroupCompleted, groupName)

	return s.recordGroupBroadcast(ctx, entity.KindGroupCompleted, groupID, groupName, "", message, memberIDs)
}

// recordGroupBroadcast writes one row per recipient, each stamped with the
// recipient's own local date and gated by the recipient's own groupEnabled
// switch. It is the shared fan-out behind relay-opened, member-joined, and
// completed.
//
// message is rendered by the caller (so relay-opened can include the count);
// discriminator is the part of the dedup key that makes one event distinct from
// another of the same kind: the new member for member-joined, and empty for
// relay-opened (per member per day) and completed (a group completes at most
// once).
//
// Fan-out is resilient per recipient: one reader whose preferences/timezone
// fail to load must not stop the broadcast for the readers after it. The first
// error is retained and returned so the caller (which owns a logger) can report
// it, while every other recipient still gets their row.
func (s *Service) recordGroupBroadcast(
	ctx context.Context,
	kind entity.Kind,
	groupID, groupName, discriminator string,
	message Message,
	recipientIDs []string,
) (int, error) {
	created := 0
	var firstErr error

	for _, userID := range recipientIDs {
		if strings.TrimSpace(userID) == "" {
			continue
		}

		enabled, err := s.groupEnabled(ctx, userID)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}

		if !enabled {
			continue
		}

		localDate, err := s.localDateFor(ctx, userID, s.now())
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}

		_, new, err := s.items.Create(ctx, entity.Item{
			UserID:     userID,
			Category:   entity.CategoryKelompok,
			Kind:       kind,
			LocalDate:  localDate,
			Title:      message.Title,
			Body:       message.Body,
			Payload:    groupPayload(kind, groupID, groupName),
			SourceID:   &groupID,
			DedupKey:   groupBroadcastDedupKey(kind, groupID, discriminator, userID, localDate),
			PushStatus: entity.PushPending,
		})
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}

		if new {
			created++
		}
	}

	return created, firstErr
}

// groupEnabled reports whether the reader still wants group notifications. The
// switch exists so the whole 'kelompok' category can be silenced without
// silencing personal reading reminders (BR-NOTIF-14).
func (s *Service) groupEnabled(ctx context.Context, userID string) (bool, error) {
	preferences, err := s.preferencesOrDefaults(ctx, userID)
	if err != nil {
		return false, err
	}

	return preferences.GroupEnabled, nil
}

// groupPayload builds the deep-link payload the app uses for both the list and
// the notification tap. It carries identifiers only (BR-NOTIF-4).
func groupPayload(kind entity.Kind, groupID, groupName string) map[string]string {
	return map[string]string{
		"category":  string(entity.CategoryKelompok),
		"kind":      string(kind),
		"groupId":   groupID,
		"groupName": groupName,
	}
}

// groupTurnDedupKey is the idempotency key for one member's turn on one day.
func groupTurnDedupKey(groupID, userID string, localDate time.Time) string {
	return "group_turn:" + groupID + ":" + userID + ":" + localDate.Format("2006-01-02")
}

// groupBroadcastDedupKey is the idempotency key for one recipient of one
// broadcast event. The shape follows spec §9.4:
//
//   - relay-opened: per member per day (localDate included, no discriminator),
//     so a batch of N portions opened at once is ONE notification per member;
//     a later batch on a different day is announced again.
//   - member-joined: per recipient per join event (no localDate), so a given
//     member joining a given group is announced to a recipient exactly once.
//   - completed: per member once (no localDate, no discriminator), because a
//     group completes at most once.
func groupBroadcastDedupKey(kind entity.Kind, groupID, discriminator, userID string, localDate time.Time) string {
	base := string(kind) + ":" + groupID

	if discriminator != "" {
		base += ":" + discriminator
	}

	switch kind {
	case entity.KindGroupRelayOpened:
		return base + ":" + userID + ":" + localDate.Format("2006-01-02")
	default:
		// member-joined and completed are event-scoped, not day-scoped.
		return base + ":" + userID
	}
}
