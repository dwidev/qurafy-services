package usecase

import (
	"context"
	"time"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/internal/notification/repository"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/i18n"
	"qurafy-services/pkg/quiethours"
)

// RecapFanOut reports what one weekly recap pass wrote.
type RecapFanOut struct {
	// Due is how many readers were candidates this pass.
	Due int
	// Sent is how many recap rows were newly created for Pro readers.
	Sent int
}

// FanOutWeeklyRecap publishes the weekly recap to every Pro reader whose Monday
// send time has arrived, then schedules their next one.
//
// Three gates stand between a due reader and a row:
//
//  1. The reader must be Pro. The recap is a Pro feature, so a Free reader who
//     shares the pencapaian switch is skipped — and still rescheduled, so the
//     cursor keeps moving if they upgrade later.
//  2. The preceding week must not be empty. A Monday message about a week with
//     no reading would be a scold, and BR-NOTIF-3 forbids that, so an empty week
//     writes no row at all.
//  3. The row must be new. The dedup key is the week start, so a pass that runs
//     twice writes one row and a reader never sees the same week announced twice.
//
// The writes are per reader, not set-based like the verse: each reader's recap
// carries their own numbers, so there is no shared row to fan out.
func (s *Service) FanOutWeeklyRecap(ctx context.Context, now time.Time, limit int) (RecapFanOut, error) {
	var summary RecapFanOut

	if s.recap == nil {
		return summary, nil
	}

	due, err := s.preferences.ListDueRecap(ctx, now, limit)
	if err != nil {
		return summary, err
	}

	summary.Due = len(due)

	if len(due) == 0 {
		return summary, nil
	}

	nextSends := make([]repository.NextSendAt, 0, len(due))

	// Resolve every reader's tier once for the whole batch, rather than one read
	// per reader inside the loop. A tier that cannot be resolved in bulk falls
	// back to Free, so an unreadable tier skips the reader rather than failing
	// the pass — the same best-effort the single-reader path had.
	tiers, tierErr := s.tiersFor(ctx, dueUserIDs(due))
	if tierErr != nil {
		tiers = map[string]entitlement.Tier{}
	}

	for _, preference := range due {
		userID := preference.Preferences.UserID
		loc := locationFor(preference.Schedule.Timezone)
		localDate := localDateOf(now, loc)

		// The next cursor is computed for every reader, Pro or not, so a skipped
		// Free reader is not revisited on every tick.
		var nextAt *time.Time

		if next, slotOK := nextWeeklySlot(now, preference.Schedule.QuietHours, loc); slotOK {
			value := next
			nextAt = &value
		}

		nextSends = append(nextSends, repository.NextSendAt{UserID: userID, NextSendAt: nextAt})

		if tiers[userID] != entitlement.TierPro {
			continue
		}

		created, sendErr := s.emitWeeklyRecap(ctx, userID, localDate)
		if sendErr != nil {
			// Stop this reader, not the pass: the cursor has been queued to move,
			// so the failing reader will not be retried in a hot loop.
			continue
		}

		if created {
			summary.Sent++
		}
	}

	if err := s.preferences.UpdateRecapNextSendAtBatch(ctx, nextSends); err != nil {
		return summary, err
	}

	return summary, nil
}

// dueUserIDs extracts the readers from a due batch, each once and in order, so
// the batched tier read is deterministic.
func dueUserIDs(due []entity.ScheduledPreference) []string {
	seen := make(map[string]struct{}, len(due))
	userIDs := make([]string, 0, len(due))

	for _, preference := range due {
		if _, ok := seen[preference.Preferences.UserID]; ok {
			continue
		}

		seen[preference.Preferences.UserID] = struct{}{}
		userIDs = append(userIDs, preference.Preferences.UserID)
	}

	return userIDs
}

// emitWeeklyRecap writes one reader's recap row if the preceding week has
// anything to report. It returns whether a row was newly created.
func (s *Service) emitWeeklyRecap(ctx context.Context, userID string, localDate time.Time) (bool, error) {
	// The recap covers the week that ended before this Monday. Anchoring on the
	// local date's own Monday rather than assuming the date is already Monday
	// keeps the covered week correct even if a quiet-hours shift nudged the send
	// within the same day.
	thisMonday := mondayOf(localDate)
	weekStart := thisMonday.AddDate(0, 0, -7)

	recap, found, err := s.recap.WeeklyRecapSummary(ctx, userID, weekStart)
	if err != nil || !found {
		return false, err
	}

	// An empty week is not announced. This is the difference between a recap and
	// a reminder: the recap reports what happened, and when nothing did there is
	// no report to make.
	if recap.IsEmpty() {
		return false, nil
	}

	message := RenderWeeklyRecap(i18n.Default, recap)

	_, created, err := s.items.Create(ctx, entity.Item{
		UserID:    userID,
		Category:  entity.CategoryRecap,
		Kind:      entity.KindWeeklyRecap,
		LocalDate: thisMonday,
		Title:     message.Title,
		Body:      message.Body,
		Payload: map[string]string{
			"category":  string(entity.CategoryRecap),
			"kind":      string(entity.KindWeeklyRecap),
			"weekStart": weekStart.Format("2006-01-02"),
		},
		DedupKey:   entity.WeeklyRecapDedupKey(weekStart),
		PushStatus: entity.PushPending,
	})
	if err != nil {
		return false, err
	}

	return created, nil
}

// ReconcileRecapDormant gives a send time back to rows that lost one, mirroring
// the verse's dormant pass. It runs on the reconcile bucket so a large dormant
// set does not starve.
func (s *Service) ReconcileRecapDormant(ctx context.Context, now time.Time, limit int) (int, error) {
	dormant, err := s.preferences.ListDormantRecap(ctx, limit)
	if err != nil {
		return 0, err
	}

	if len(dormant) == 0 {
		return 0, nil
	}

	revived := 0
	touched := make([]string, 0, len(dormant))

	for _, preference := range dormant {
		userID := preference.Preferences.UserID
		touched = append(touched, userID)

		loc := locationFor(preference.Schedule.Timezone)

		next, ok := nextWeeklySlot(now, preference.Schedule.QuietHours, loc)
		if !ok {
			continue
		}

		value := next
		if err := s.preferences.UpdateRecapNextSendAt(ctx, userID, &value); err != nil {
			return revived, err
		}

		revived++
	}

	if err := s.preferences.TouchReconciled(ctx, touched, now); err != nil {
		return revived, err
	}

	return revived, nil
}

// nextWeeklySlot returns the first Monday-06:00 send instant strictly after the
// given moment, with quiet hours applied to that Monday so a reader whose window
// covers the morning is not pushed inside it.
//
// The search looks at most eight days ahead: today if it is a Monday whose slot
// is still ahead, otherwise the following Monday. The bool is false only when
// that Monday has no allowed slot, which is a state the caller records as
// dormant rather than retries.
func nextWeeklySlot(from time.Time, quiet quiethours.QuietHours, loc *time.Location) (time.Time, bool) {
	// The next Monday strictly after the given moment. If today is Monday but its
	// slot has already passed, the "next" Monday is a week away.
	start := from.In(loc)
	daysAhead := (int(entity.WeeklyRecapSendWeekday) - int(start.Weekday()) + 7) % 7

	candidate := start.AddDate(0, 0, daysAhead)

	// Try today-Monday (if the slot is still ahead) and, when that is not usable,
	// next Monday. Two candidates cover both "slot later today" and "slot next
	// week".
	for attempt := range 2 {
		day := candidate
		if attempt == 1 {
			day = candidate.AddDate(0, 0, 7)
		}

		slot, ok := quiethours.ResolveSendSlot(day, entity.WeeklyRecapSendHour, quiet, loc)
		if !ok {
			continue
		}

		if slot.After(from) {
			return slot, true
		}
	}

	return time.Time{}, false
}

// mondayOf returns the Monday of the week containing the given local date, at
// midnight. The date is stored and compared as a plain UTC-midnight day, so the
// result matches how a local date is represented everywhere else.
func mondayOf(localDate time.Time) time.Time {
	offset := (int(localDate.Weekday()) - int(time.Monday) + 7) % 7

	return localDate.AddDate(0, 0, -offset)
}
