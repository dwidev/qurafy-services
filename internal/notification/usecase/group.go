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
// member. It is called once per opened slot; the fan-out is per member so each
// recipient is stamped with their own local date and can be independently
// suppressed by their own groupEnabled switch.
//
// It returns how many rows were newly created. A member whose groupEnabled is
// off is skipped without counting.
func (s *Service) RecordRelayOpened(ctx context.Context, groupID, groupName, slotID string, memberIDs []string) (int, error) {
	if strings.TrimSpace(groupID) == "" || strings.TrimSpace(slotID) == "" || len(memberIDs) == 0 {
		return 0, nil
	}

	return s.recordGroupBroadcast(ctx, entity.KindGroupRelayOpened, groupID, groupName, slotID, memberIDs)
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

	return s.recordGroupBroadcast(ctx, entity.KindGroupMemberJoined, groupID, groupName, newMemberID, notifyUserIDs)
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

	return s.recordGroupBroadcast(ctx, entity.KindGroupCompleted, groupID, groupName, "", memberIDs)
}

// recordGroupBroadcast writes one row per recipient, each stamped with the
// recipient's own local date and gated by the recipient's own groupEnabled
// switch. It is the shared fan-out behind relay-opened, member-joined, and
// completed.
//
// discriminator is the part of the dedup key that makes one event distinct from
// another of the same kind: the slot for relay-opened, the new member for
// member-joined, and empty for completed (a group completes at most once).
//
// Fan-out is resilient per recipient: one reader whose preferences/timezone
// fail to load must not stop the broadcast for the readers after it. The first
// error is retained and returned so the caller (which owns a logger) can report
// it, while every other recipient still gets their row.
func (s *Service) recordGroupBroadcast(
	ctx context.Context,
	kind entity.Kind,
	groupID, groupName, discriminator string,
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

		message := RenderGroup(kind, groupName)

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
//   - relay-opened: per member per slot per day (localDate included), so the same
//     slot opened twice on different days is announced twice.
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
