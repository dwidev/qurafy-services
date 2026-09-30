package usecase

import (
	"context"
	"strings"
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
// Quiet hours bind every category, but the two system kinds are held
// differently. A verse is scheduled, so its send instant was already placed
// outside the window; if it is still here when the window opens, it lost its day
// and is suppressed rather than deferred, because delivering it tomorrow would
// show yesterday's verse as today's. An achievement is deferred instead: it has
// no "today" identity, it is equally true tomorrow, and its list row is already
// waiting, so holding the push costs the reader nothing.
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
		minuteOfDay := now.In(loc).Hour()*60 + now.In(loc).Minute()

		if quiethours.IsQuietAt(minuteOfDay, schedule.QuietHours) {
			if item.Category == entity.CategoryHikmah && localDateOf(now, loc).After(item.LocalDate) {
				// The verse lost its day while the window was closed.
				if err := s.suppress(ctx, item.ID); err != nil {
					summary.Failed++
					continue
				}

				summary.Suppressed++
			}

			// Otherwise it waits: an achievement until the window ends, a verse
			// until a flusher tick lands outside the window on the same day.
			continue
		}

		localDate := localDateOf(now, loc)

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

// overSystemCeiling reports whether the reader has already spent the day's
// system push allowance.
func (s *Service) overSystemCeiling(ctx context.Context, userID string, localDate time.Time) (bool, error) {
	sent, err := s.systemPushesSent(ctx, userID, localDate)
	if err != nil {
		return false, err
	}

	return sent >= entity.MaxSystemPushesPerDay, nil
}

func (s *Service) activeTokens(ctx context.Context, userID string) ([]string, error) {
	if s.devices == nil {
		return nil, nil
	}

	return s.devices.ActiveTokens(ctx, userID)
}

// dispatchPushDirect attempts an immediate push send for interactive events.
// A failure leaves the item in PushPending state so the background scheduler
// can pick it up and retry.
func (s *Service) dispatchPushDirect(ctx context.Context, item entity.Item) {
	if s.sender == nil || strings.TrimSpace(item.ID) == "" {
		return
	}

	now := s.now()
	schedule, err := s.scheduleFor(ctx, item.UserID)
	if err != nil {
		return
	}

	loc := locationFor(schedule.Timezone)
	minuteOfDay := now.In(loc).Hour()*60 + now.In(loc).Minute()

	if quiethours.IsQuietAt(minuteOfDay, schedule.QuietHours) {
		return
	}

	over, err := s.overSystemCeiling(ctx, item.UserID, localDateOf(now, loc))
	if err != nil || over {
		return
	}

	tokens, err := s.activeTokens(ctx, item.UserID)
	if err != nil || len(tokens) == 0 {
		return
	}

	go func() {
		sendCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		data := entity.ImmediateData{
			ItemID:  item.ID,
			UserID:  item.UserID,
			Kind:    item.Kind,
			Title:   item.Title,
			Body:    item.Body,
			Payload: item.Payload,
			Tokens:  tokens,
		}
		_ = s.sender.Send(sendCtx, data)
	}()
}
