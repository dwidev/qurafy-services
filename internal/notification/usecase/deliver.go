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
	approved := make(map[string]int, len(pending))

	for _, item := range pending {
		// A single item's failure must not hold back the rest of the batch: the
		// row stays pending and is retried on a later tick, and the reader's
		// other notifications still go out.
		schedule, err := s.scheduleFor(ctx, item.UserID)
		if err != nil {
			summary.Failed++
			continue
		}

		loc := locationFor(schedule.Timezone)
		localDate := localDateOf(now, loc)

		if item.Category == entity.CategoryHikmah {
			// A verse is the one system kind that is scheduled. It may reach the
			// flusher before its hour, because opening the app writes the row
			// early, so it waits for its slot and is dropped once its day has
			// passed. That keeps every verse push at the verse hour no matter when
			// the row appeared, and whether the app was open at all.
			switch dispositionForVerse(item, schedule, now, loc, localDate) {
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

		sent, err := s.systemPushesSent(ctx, item.UserID, localDate)
		if err != nil {
			summary.Failed++
			continue
		}

		// Count the pushes this pass has already approved for the reader. They
		// are still pending in the database, so the stored count alone would let
		// two items of the same batch both pass the ceiling.
		if sent+approved[item.UserID] >= entity.MaxSystemPushesPerDay {
			if err := s.suppress(ctx, item.ID); err != nil {
				summary.Failed++
				continue
			}

			summary.Suppressed++

			continue
		}

		tokens, err := s.activeTokens(ctx, item.UserID)
		if err != nil {
			summary.Failed++
			continue
		}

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

		approved[item.UserID]++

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

// dispositionForVerse decides what to do with a pending daily verse. The verse is
// the one scheduled system kind, so it is held until its fixed hour and dropped
// once its day has gone. A row the app wrote early, by opening before the hour,
// therefore waits instead of jumping the queue.
func dispositionForVerse(item entity.Item, schedule entity.Schedule, now time.Time, loc *time.Location, localDate time.Time) verseDisposition {
	if localDate.After(item.LocalDate) {
		return verseSuppress
	}

	slot, ok := quiethours.ResolveSendSlot(item.LocalDate, entity.HikmahSendHour, schedule.QuietHours, loc)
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

// systemPushesSent counts the system pushes that reached the reader on a local
// date. Reminder projections never appear in this count: their push status is
// `not_applicable`, so the ceiling is a pure system-push ceiling with no
// category predicate.
func (s *Service) systemPushesSent(ctx context.Context, userID string, localDate time.Time) (int, error) {
	return s.items.CountSystemPushesOnDate(ctx, userID, localDate)
}

func (s *Service) activeTokens(ctx context.Context, userID string) ([]string, error) {
	if s.devices == nil {
		return nil, nil
	}

	return s.devices.ActiveTokens(ctx, userID)
}
