package usecase

import (
	"context"
	"time"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/pkg/quiethours"
)

// Dispatch is one notification the job must deliver. It carries the row id so
// the outcome can be recorded, and the tokens to send to.
type Dispatch struct {
	ItemID   string
	UserID   string
	Category entity.Category
	Kind     entity.Kind
	Title    string
	Body     string
	Payload  map[string]string
	Tokens   []string
}

// PushSummary reports what one flush did, for logging.
type PushSummary struct {
	Pending    int
	Dispatched int
	Suppressed int
	Skipped    int
	// Failed counts items that could not be decided this pass. They stay pending
	// and are retried on a later tick, so one bad row does not hold back the rest.
	Failed int
}

// PreparePushBatch decides what may go out now.
//
// Quiet hours bind every category. An achievement is deferred rather than dropped
// while the window is open: it has no "today" identity, it is equally true
// tomorrow, and its list row is already waiting, so holding the push costs the
// reader nothing.
//
// The daily verse is the one scheduled kind, so it is held until its fixed hour
// and dropped once its day has passed, rather than dispatched whenever it happens
// to be queued. That keeps the verse push at the verse hour even when the app
// wrote the row early by being opened.
func (s *Service) PreparePushBatch(ctx context.Context, now time.Time, limit int) ([]Dispatch, PushSummary, error) {
	var summary PushSummary

	pending, err := s.items.ListPendingPush(ctx, limit)
	if err != nil {
		return nil, summary, err
	}

	summary.Pending = len(pending)

	dispatches := make([]Dispatch, 0, len(pending))

	if len(pending) == 0 {
		return dispatches, summary, nil
	}

	// Three set-based reads replace what used to be three queries per item, so one
	// pass costs a constant number of queries however large the batch is. They are
	// all-or-nothing: a failure fails the tick, which the job retries next minute.
	userIDs := distinctUserIDs(pending)

	schedules, err := s.scheduleForUsers(ctx, userIDs)
	if err != nil {
		return nil, summary, err
	}

	// Every zone's "today" is within a day of UTC today, so a one-day lookback
	// covers the whole batch.
	fromDate := localDateOf(now, time.UTC).AddDate(0, 0, -1)

	systemCounts, err := s.items.CountSystemPushesByUserAndDate(ctx, userIDs, fromDate)
	if err != nil {
		return nil, summary, err
	}

	groupCounts, err := s.items.CountGroupPushesByUserAndDate(ctx, userIDs, fromDate)
	if err != nil {
		return nil, summary, err
	}

	tokensByUser, err := s.tokensForUsers(ctx, userIDs)
	if err != nil {
		return nil, summary, err
	}

	approvedSystem := make(map[string]int, len(pending))
	approvedGroup := make(map[string]int, len(pending))

	for _, item := range pending {
		schedule := schedules[item.UserID]
		loc := locationFor(schedule.Timezone)
		localDate := localDateOf(now, loc)

		if isScheduledKind(item) {
			// The verse, the weekly recap, and the daily group turn are the
			// scheduled kinds. Their rows can reach the flusher before their hour,
			// because opening the app or a fan-out tick can write them early, so
			// each waits for its own slot and is dropped once its day has passed.
			// That keeps every verse at the verse hour, every recap at its Monday
			// hour, and every "giliran hari ini" at the group-turn hour, no matter
			// when the row appeared.
			switch dispositionForScheduled(item, schedule, now, loc, localDate) {
			case verseHold:
				continue
			case verseSuppress:
				if err := s.suppress(ctx, item.ID); err != nil {
					summary.Failed++
					continue
				}

				summary.Suppressed++
				continue
			}
		}

		minuteOfDay := now.In(loc).Hour()*60 + now.In(loc).Minute()

		// An achievement is deferred rather than dropped while the window is open:
		// it has no "today" identity and its list row is already waiting.
		if quiethours.IsQuietAt(minuteOfDay, schedule.QuietHours) {
			continue
		}

		// Count the pushes this pass has already approved for the reader. They
		// are still pending in the database, so the stored count alone would let
		// two items of the same batch both pass the ceiling.
		var dayKey string
		var stored, approved, ceiling int
		if item.Category == entity.CategoryKelompok {
			dayKey = localDate.Format("2006-01-02")
			stored = groupCounts[item.UserID][dayKey]
			approved = approvedGroup[item.UserID]
			ceiling = entity.MaxGroupPushesPerDay
		} else {
			dayKey = localDate.Format("2006-01-02")
			stored = systemCounts[item.UserID][dayKey]
			approved = approvedSystem[item.UserID]
			ceiling = entity.MaxSystemPushesPerDay
		}

		if stored+approved >= ceiling {
			if err := s.suppress(ctx, item.ID); err != nil {
				summary.Failed++
				continue
			}

			summary.Suppressed++

			continue
		}

		tokens := tokensByUser[item.UserID]

		if len(tokens) == 0 {
			// A reader with no device still keeps the list row; only the push is
			// skipped, because the list is the product.
			if err := s.items.MarkPushTerminal(ctx, item.ID, entity.PushSkipped); err != nil {
				summary.Failed++
				continue
			}

			summary.Skipped++

			continue
		}

		if item.Category == entity.CategoryKelompok {
			approvedGroup[item.UserID]++
		} else {
			approvedSystem[item.UserID]++
		}

		dispatches = append(dispatches, Dispatch{
			ItemID:   item.ID,
			UserID:   item.UserID,
			Category: item.Category,
			Kind:     item.Kind,
			Title:    item.Title,
			Body:     item.Body,
			Payload:  item.Payload,
			Tokens:   tokens,
		})
		summary.Dispatched++
	}

	return dispatches, summary, nil
}

// distinctUserIDs returns the readers in a batch, each once, preserving order so
// the batched reads are deterministic.
func distinctUserIDs(items []entity.Item) []string {
	seen := make(map[string]struct{}, len(items))
	userIDs := make([]string, 0, len(items))

	for _, item := range items {
		if _, ok := seen[item.UserID]; ok {
			continue
		}

		seen[item.UserID] = struct{}{}
		userIDs = append(userIDs, item.UserID)
	}

	return userIDs
}

// scheduleForUsers resolves the batch's schedules in one read.
func (s *Service) scheduleForUsers(ctx context.Context, userIDs []string) (map[string]entity.Schedule, error) {
	if s.schedule == nil {
		schedules := make(map[string]entity.Schedule, len(userIDs))

		for _, userID := range userIDs {
			schedules[userID] = defaultSchedule()
		}

		return schedules, nil
	}

	return s.schedule.Schedules(ctx, userIDs)
}

// tokensForUsers resolves the batch's tokens in one read.
func (s *Service) tokensForUsers(ctx context.Context, userIDs []string) (map[string][]string, error) {
	if s.devices == nil {
		return map[string][]string{}, nil
	}

	return s.devices.ActiveTokensForUsers(ctx, userIDs)
}

// verseDisposition is what the flusher should do with a pending daily verse.
type verseDisposition int

const (
	// verseSend lets the verse through to the normal quiet-hours and ceiling checks.
	verseSend verseDisposition = iota
	// verseHold keeps it pending until the verse hour arrives.
	verseHold
	// verseSuppress drops it: the day it belonged to has passed, or has no slot.
	verseSuppress
)

// isScheduledKind reports whether an item is one of the scheduled kinds that
// wait for a fixed local hour: the daily verse, the weekly recap, and the daily
// group turn. Every other kind — achievements, and the event-driven group events
// (relay opened, member joined, completed) — is dispatched as soon as it is
// queued.
func isScheduledKind(item entity.Item) bool {
	return item.Category == entity.CategoryHikmah ||
		item.Category == entity.CategoryRecap ||
		item.Kind == entity.KindGroupTurnToday
}

// dispositionForScheduled decides what to do with a pending scheduled push — the
// daily verse, the weekly recap, or the daily group turn. Each is held until its
// own fixed hour and dropped once its day has gone, so a row written early waits
// instead of jumping the queue. The send hour is chosen by kind: the verse goes
// out daily, the recap only on its Monday, and the group turn every day.
func dispositionForScheduled(item entity.Item, schedule entity.Schedule, now time.Time, loc *time.Location, localDate time.Time) verseDisposition {
	if localDate.After(item.LocalDate) {
		return verseSuppress
	}

	sendHour := entity.HikmahSendHour
	switch {
	case item.Category == entity.CategoryRecap:
		sendHour = entity.WeeklyRecapSendHour
	case item.Kind == entity.KindGroupTurnToday:
		sendHour = entity.GroupTurnSendHour
	}

	slot, ok := quiethours.ResolveSendSlot(item.LocalDate, sendHour, schedule.QuietHours, loc)
	if !ok {
		return verseSuppress
	}

	if now.Before(slot) {
		return verseHold
	}

	return verseSend
}

// MarkPushed records a successful delivery.
func (s *Service) MarkPushed(ctx context.Context, itemID string, providerMessageID string, deviceCount int, at time.Time) error {
	return s.items.MarkPushed(ctx, itemID, providerMessageID, deviceCount, at)
}

// MarkPushFailed records a delivery that did not succeed and retires any token
// the provider reported as gone. Tokens are never logged.
func (s *Service) MarkPushFailed(ctx context.Context, itemID string, staleTokens []string) error {
	if err := s.InvalidateTokens(ctx, staleTokens); err != nil {
		return err
	}

	return s.items.MarkPushFailed(ctx, itemID)
}

// InvalidateTokens switches off tokens the provider reported as gone. It is
// separate from MarkPushFailed because a send can partly succeed: the delivery
// still counts, and only the dead tokens need retiring.
func (s *Service) InvalidateTokens(ctx context.Context, tokens []string) error {
	if len(tokens) == 0 || s.devices == nil {
		return nil
	}

	return s.devices.InvalidateTokens(ctx, tokens)
}

// Prune deletes notification rows past their retention window. It never touches
// reminder_logs, reading history, or reflections (BR-NOTIF-12).
func (s *Service) Prune(ctx context.Context, now time.Time, limit int) (int, error) {
	cutoff := now.AddDate(0, 0, -entity.RetentionDays)

	return s.items.DeleteOlderThan(ctx, cutoff, limit)
}

func (s *Service) suppress(ctx context.Context, itemID string) error {
	return s.items.MarkPushTerminal(ctx, itemID, entity.PushSuppressed)
}
