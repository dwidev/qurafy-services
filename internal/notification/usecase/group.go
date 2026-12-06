package usecase

import (
	"context"
	"strings"
	"time"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/internal/notification/repository"
	"qurafy-services/pkg/i18n"
	"qurafy-services/pkg/push"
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
func (s *Service) RecordGroupTurn(ctx context.Context, userID, groupID, groupName string) error {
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

	message := RenderGroup(s.localeFor(ctx, userID), entity.KindGroupTurnToday, groupName)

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

// RecordGroupTurns records "giliran hari ini" for many members of one group in
// a single batch. It is the fan-out sibling of RecordGroupTurn: instead of one
// preferences read + one schedule read + one insert per member, the whole group
// resolves its switches and schedules in two reads and writes one statement.
//
// Each member is still stamped with their own local date and gated by their own
// groupEnabled switch (BR-NOTIF-14), exactly as the single-member path does —
// only the storage round-trips collapse. It returns how many rows were newly
// created; a member whose switch is off is skipped without counting.
func (s *Service) RecordGroupTurns(ctx context.Context, groupID, groupName string, userIDs []string) (int, error) {
	if strings.TrimSpace(groupID) == "" || len(userIDs) == 0 {
		return 0, nil
	}

	// Dedup holders while preserving order, so two slots held by the same member
	// still produce exactly one row (the dedup key would collapse them anyway,
	// but this skips the duplicate build).
	seen := make(map[string]struct{}, len(userIDs))
	distinct := make([]string, 0, len(userIDs))

	for _, userID := range userIDs {
		if strings.TrimSpace(userID) == "" {
			continue
		}
		if _, ok := seen[userID]; ok {
			continue
		}

		seen[userID] = struct{}{}
		distinct = append(distinct, userID)
	}

	if len(distinct) == 0 {
		return 0, nil
	}

	preferences, err := s.preferencesOrDefaultsBatch(ctx, distinct)
	if err != nil {
		return 0, err
	}

	schedules, err := s.scheduleForUsers(ctx, distinct)
	if err != nil {
		return 0, err
	}

	payload := groupPayload(entity.KindGroupTurnToday, groupID, groupName)

	// The batch carries one title/body, so readers are grouped by their stored
	// language first: at most two inserts, each in the recipients' language.
	rowsByLocale := make(map[i18n.Locale][]repository.GroupTurnRow, 2)
	locales := s.localesFor(ctx, distinct)

	for _, userID := range distinct {
		if !preferences[userID].GroupEnabled {
			continue
		}

		localDate := localDateOf(s.now(), locationFor(schedules[userID].Timezone))
		locale := localeForUser(locales, userID)

		rowsByLocale[locale] = append(rowsByLocale[locale], repository.GroupTurnRow{
			UserID:    userID,
			LocalDate: localDate,
			DedupKey:  groupTurnDedupKey(groupID, userID, localDate),
		})
	}

	created := 0
	for locale, rows := range rowsByLocale {
		message := RenderGroup(locale, entity.KindGroupTurnToday, groupName)

		count, err := s.items.CreateGroupTurnRows(ctx, repository.CreateGroupTurnRowsParams{
			Rows:     rows,
			Category: entity.CategoryKelompok,
			Kind:     entity.KindGroupTurnToday,
			Title:    message.Title,
			Body:     message.Body,
			Payload:  payload,
			SourceID: groupID,
		})
		if err != nil {
			return created, err
		}

		created += count
	}

	return created, nil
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

	// discriminator kosong: dedup per member per hari, bukan per slot.
	return s.recordGroupBroadcast(ctx, entity.KindGroupRelayOpened, groupID, groupName, "", func(locale i18n.Locale) Message {
		return RenderRelayOpened(locale, groupName, openedCount)
	}, memberIDs)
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

	return s.recordGroupBroadcast(ctx, entity.KindGroupMemberJoined, groupID, groupName, newMemberID, func(locale i18n.Locale) Message {
		return RenderGroup(locale, entity.KindGroupMemberJoined, groupName)
	}, notifyUserIDs)
}

// RecordInviteAccepted records "undangan diterima" to the HOST only, used when
// someone accepts an invitation while the group has NOT yet started. It is the
// host-only sibling of member-joined: before the group starts there are no
// portions yet, so the member-joined body ("porsi bacaan sudah diperbarui") would
// be false; this kind carries wording about the group filling up instead. The
// host does not need the member-joined broadcast here — only one person is meant
// to know, and only the host is waiting on the roster.
//
// Unlike the other group broadcasts, this one delivers its push IMMEDIATELY when
// a sender is wired (see deliverImmediate): the host is actively waiting for the
// first person to take their invitation, so a 60-second flush delay reads as a
// broken invite. The row is written exactly as the job would write it, then its
// push status is settled here — 'sent', 'skipped', or 'failed' — so the job never
// picks it up and pushes a second time. A failed push does not lose the notice:
// the row stays in the list, only the push is settled. This path is deliberately
// exempt from quiet hours and the daily group ceiling: it is a one-to-one
// operational notice to the host, not a broadcast, and missing it while the host
// is watching is worse than a push during a quiet window.
//
// It returns how many rows were newly created (0 or 1).
func (s *Service) RecordInviteAccepted(ctx context.Context, groupID, groupName, newMemberID, hostUserID string) (int, error) {
	if strings.TrimSpace(groupID) == "" || strings.TrimSpace(newMemberID) == "" || strings.TrimSpace(hostUserID) == "" {
		return 0, nil
	}

	enabled, err := s.groupEnabled(ctx, hostUserID)
	if err != nil {
		return 0, err
	}

	// groupEnabled=false silences the whole category, this notice included: the
	// host asked for no group notifications at all (BR-NOTIF-14).
	if !enabled {
		return 0, nil
	}

	localDate, err := s.localDateFor(ctx, hostUserID, s.now())
	if err != nil {
		return 0, err
	}

	message := RenderGroup(s.localeFor(ctx, hostUserID), entity.KindGroupInviteAccepted, groupName)

	item, created, err := s.items.Create(ctx, entity.Item{
		UserID:     hostUserID,
		Category:   entity.CategoryKelompok,
		Kind:       entity.KindGroupInviteAccepted,
		LocalDate:  localDate,
		Title:      message.Title,
		Body:       message.Body,
		Payload:    groupPayload(entity.KindGroupInviteAccepted, groupID, groupName),
		SourceID:   &groupID,
		DedupKey:   groupBroadcastDedupKey(entity.KindGroupInviteAccepted, groupID, newMemberID, hostUserID, localDate),
		PushStatus: entity.PushPending,
	})
	if err != nil {
		return 0, err
	}

	if !created {
		// Dedup: this exact notice already exists. Nothing new to push.
		return 0, nil
	}

	// Deliver right away. The row is written first and always kept, so a failed
	// push still leaves the notice in the list; only its push status is settled.
	s.deliverImmediate(ctx, item)

	return 1, nil
}

// deliverImmediate pushes one just-created row without waiting for the job. It is
// used only by the invite-accepted notice (see RecordInviteAccepted) — the one
// place where the row is written and delivered in the same request because the
// recipient is actively waiting.
//
// It reuses the same transport and token registry as the job, so a token the
// provider reports as gone is still retired. It does NOT consult quiet hours or
// the daily ceiling: those are the job's rules for the ordinary queue, and this
// path is the deliberate exception while the host is watching for the first
// taker.
//
// Unlike the job, this path never leaves the row for a later tick: the row is
// always settled here — 'sent' on success, 'skipped' with no device, 'failed' on
// a transport error or a total rejection. That keeps the job from picking the
// row up again and pushing a second time, so a failure simply stays a failure
// (the notice is still in the list, which is the product).
func (s *Service) deliverImmediate(ctx context.Context, item entity.Item) {
	if s.sender == nil || s.devices == nil {
		// No transport wired: settle the row as failed rather than leaving it
		// pending, so the job does not deliver it on a later tick.
		_ = s.items.MarkPushTerminal(ctx, item.ID, entity.PushFailed)
		return
	}

	tokensByUser, err := s.devices.ActiveTokensForUsers(ctx, []string{item.UserID})
	if err != nil {
		_ = s.items.MarkPushTerminal(ctx, item.ID, entity.PushFailed)
		return
	}

	tokens := tokensByUser[item.UserID]
	if len(tokens) == 0 {
		_ = s.items.MarkPushTerminal(ctx, item.ID, entity.PushSkipped)
		return
	}

	result, err := s.sender.Send(ctx, push.Message{
		Title:     item.Title,
		Body:      item.Body,
		Data:      item.Payload,
		Tokens:    tokens,
		ChannelID: push.ChannelNotifications,
	})
	if err != nil {
		_ = s.items.MarkPushTerminal(ctx, item.ID, entity.PushFailed)
		return
	}

	if len(result.StaleTokens) > 0 {
		_ = s.devices.InvalidateTokens(ctx, result.StaleTokens)
	}

	if result.SuccessCount == 0 {
		_ = s.items.MarkPushTerminal(ctx, item.ID, entity.PushFailed)
		return
	}

	_ = s.items.MarkPushed(ctx, item.ID, result.MessageID, result.SuccessCount, s.now())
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

	return s.recordGroupBroadcast(ctx, entity.KindGroupCompleted, groupID, groupName, "", func(locale i18n.Locale) Message {
		return RenderGroup(locale, entity.KindGroupCompleted, groupName)
	}, memberIDs)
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
	render func(i18n.Locale) Message,
	recipientIDs []string,
) (int, error) {
	created := 0
	var firstErr error

	locales := s.localesFor(ctx, recipientIDs)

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

		message := render(localeForUser(locales, userID))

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
