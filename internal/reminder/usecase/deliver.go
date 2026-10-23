package usecase

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"qurafy-services/internal/reminder/entity"
	"qurafy-services/pkg/entitlement"
)

// Dispatch is one reminder the caller must deliver. It carries the log id so
// the outcome can be recorded, and the tokens to send to.
type Dispatch struct {
	LogID  string
	UserID string
	Kind   entity.ReminderKind
	Facts  ReminderFacts
	Tokens []string
}

// TickSummary reports what one pass did, for logging.
type TickSummary struct {
	Due        int
	Dormant    int
	Skipped    int
	Cancelled  int
	Dispatched int
	Reclaimed  int
	// Failed counts readers whose group could not be processed. Their slots are
	// retried on a later tick, so one reader's error does not stop the rest.
	Failed int
	// Undeliverable counts winners that had no device to deliver to. Their send
	// time is left untouched so a device registered later the same day can still
	// receive the reminder.
	Undeliverable int
}

// ProcessDue evaluates every due reminder, chooses at most one per reader per
// local day, claims the slot in the database, and returns what must be
// delivered.
//
// The database claim happens before any delivery, so a duplicate pass, an
// overlapping tick, or a second replica finds the slot taken and sends nothing.
// catchUpWindow bounds how stale a due reminder may be: a nudge that was due
// hours ago is recorded as missed rather than delivered at a random time.
func (s *Service) ProcessDue(ctx context.Context, now time.Time, limit int, catchUpWindow time.Duration) ([]Dispatch, TickSummary, error) {
	var summary TickSummary

	reclaimed, err := s.logs.ReclaimStalePending(ctx, now.Add(-stalePendingAge))
	if err != nil {
		return nil, summary, err
	}

	summary.Reclaimed = reclaimed

	due, err := s.reminders.ListDue(ctx, now, limit)
	if err != nil {
		return nil, summary, err
	}

	summary.Due = len(due)

	dispatches := make([]Dispatch, 0, len(due))

	for _, group := range groupByUser(due) {
		groupDispatches, groupSummary, err := s.processUserGroup(ctx, group, now, catchUpWindow)
		if err != nil {
			// One reader's failure must not take the rest of the batch with it.
			// The dispatches already collected are still delivered, and the
			// failed reader is picked up again on a later tick. Only a cancelled
			// context stops the pass.
			if ctx.Err() != nil {
				return nil, summary, ctx.Err()
			}

			summary.Failed++
			continue
		}

		dispatches = append(dispatches, groupDispatches...)
		summary.Dormant += groupSummary.Dormant
		summary.Skipped += groupSummary.Skipped
		summary.Cancelled += groupSummary.Cancelled
		summary.Dispatched += groupSummary.Dispatched
		summary.Undeliverable += groupSummary.Undeliverable
	}

	return dispatches, summary, nil
}

// stalePendingAge is how long a claimed-but-unrecorded slot may sit before it is
// treated as failed. It bounds the damage a process that dies mid-send can do
// to the measurement.
const stalePendingAge = 10 * time.Minute

// processUserGroup handles every due reminder of one reader at once, because the
// daily ceiling is a property of the group, not of a single row.
func (s *Service) processUserGroup(
	ctx context.Context,
	group []entity.ScheduledReminder,
	now time.Time,
	catchUpWindow time.Duration,
) ([]Dispatch, TickSummary, error) {
	var summary TickSummary

	userID := group[0].Reminder.UserID
	loc := locationFor(group[0].Shared.Timezone)
	localDate := localDateOf(now, loc)

	// Resolve the per-reader state once, not once per due kind. tier and plan are
	// identical for every kind in the group, and the day's reading is resolved
	// lazily on first use, so a reader with three due kinds costs one tier read,
	// one plan read and at most one reading read — not three of each.
	state := &reminderUserState{}

	tier, err := s.tierFor(ctx, userID)
	if err != nil {
		return nil, summary, err
	}
	state.tier = tier
	limits := entitlement.LimitsFor(tier)

	state.plan, state.hasPlan, err = s.activePlanState(ctx, userID)
	if err != nil {
		return nil, summary, err
	}

	resolveReading := func() (DayReading, bool, error) {
		return s.resolveReading(state, ctx, userID, localDate)
	}

	sentToday, err := s.logs.CountSentOnDate(ctx, userID, localDate)
	if err != nil {
		return nil, summary, err
	}

	decisions := make([]Decision, 0, len(group))

	for _, row := range group {
		decision, err := s.evaluateReminder(ctx, row, now, state, resolveReading)
		if err != nil {
			return nil, summary, err
		}

		decision = applyCatchUp(decision, row, now, catchUpWindow)
		decisions = append(decisions, decision)
	}

	// The contextual kinds (weekend, behind) are no longer cancelled by the daily
	// reminder: every kind that fits the package ceiling is delivered. Priority
	// only orders who spends the ceiling first, so the more informative kinds are
	// favoured when the day's allowance is tight — it never silences a kind that
	// still has room.
	sort.SliceStable(decisions, func(i, j int) bool {
		return entity.Priority(decisions[i].Kind) > entity.Priority(decisions[j].Kind)
	})

	dispatches := make([]Dispatch, 0, len(decisions))

	// approved counts the non-resume reminders this pass is about to send, so two
	// due kinds in the same batch cannot both pass the ceiling on stale stored
	// counts. A resume is exempt: it is a one-shot state-change message, not a
	// reminder in the package-quota sense, and BR-PAUSE-11 promises it exactly
	// once per pause. A reader who resumes the same day after the daily already
	// went out still gets the comeback message.
	approved := 0

	for index := range decisions {
		decision := decisions[index]

		if decision.Send && decision.Kind != entity.ReminderKindResume {
			if sentToday+approved >= limits.ReminderMaxPerDay {
				reason := entity.SkipTierLimit
				decision.Send = false
				decision.Log = true
				decision.Status = entity.ReminderStatusSkipped
				decision.SkipReason = &reason
			} else {
				approved++
			}
		}

		outcome, err := s.recordDecision(ctx, decision, decision.Send)
		if err != nil {
			return nil, summary, err
		}

		switch {
		case outcome.dispatch != nil:
			dispatches = append(dispatches, *outcome.dispatch)
			summary.Dispatched++
		case outcome.undeliverable:
			summary.Undeliverable++
		case outcome.cancelled:
			summary.Cancelled++
		case outcome.skipped:
			summary.Skipped++
		}

		if decision.Dormant {
			summary.Dormant++
		}
	}

	return dispatches, summary, nil
}

type decisionOutcome struct {
	dispatch      *Dispatch
	skipped       bool
	cancelled     bool
	undeliverable bool
}

// recordDecision writes the log row a decision calls for and, for the winning
// reminder, claims the slot and resolves the delivery targets.
func (s *Service) recordDecision(ctx context.Context, decision Decision, isWinner bool) (decisionOutcome, error) {
	// The winner's send time is advanced by claimForDelivery, and only once a
	// device exists to deliver to. Advancing it here would burn the day for a
	// reader whose device has not registered yet.
	if isWinner {
		return s.claimForDelivery(ctx, decision)
	}

	if err := s.reminders.UpdateNextSendAt(ctx, decision.Reminder.ID, decision.NextSendAt); err != nil {
		return decisionOutcome{}, err
	}

	if !decision.Log {
		return decisionOutcome{}, nil
	}

	_, claimed, err := s.logs.ClaimSlot(ctx, s.logEntry(decision))
	if err != nil {
		return decisionOutcome{}, err
	}

	if !claimed {
		return decisionOutcome{}, nil
	}

	if decision.Status == entity.ReminderStatusCancelled {
		return decisionOutcome{cancelled: true}, nil
	}

	return decisionOutcome{skipped: true}, nil
}

// claimForDelivery resolves the reader's devices first and only then claims the
// slot. Claiming first would burn the day on a reader who has no device to
// deliver to, and the slot would then be unavailable when a device reappears.
//
// With no device the send time is deliberately left where it is: the row stays
// due, and a device that registers later the same day can still receive the
// reminder. The catch-up window ends the attempt if none appears.
func (s *Service) claimForDelivery(ctx context.Context, decision Decision) (decisionOutcome, error) {
	devices, err := s.devices.FindActiveByUserID(ctx, decision.Reminder.UserID)
	if err != nil {
		return decisionOutcome{}, err
	}

	if len(devices) == 0 {
		return decisionOutcome{undeliverable: true}, nil
	}

	entry := s.logEntry(decision)
	entry.Status = entity.ReminderStatusPending
	entry.ScheduledAt = decision.Reminder.NextSendAt

	log, claimed, err := s.logs.ClaimSlot(ctx, entry)
	if err != nil {
		return decisionOutcome{}, err
	}

	// The slot is settled whether this tick claimed it or another already did,
	// so the row moves on to its next send.
	if err := s.reminders.UpdateNextSendAt(ctx, decision.Reminder.ID, decision.NextSendAt); err != nil {
		return decisionOutcome{}, err
	}

	if !claimed {
		return decisionOutcome{}, nil
	}

	tokens := make([]string, 0, len(devices))

	for _, device := range devices {
		tokens = append(tokens, device.Token)
	}

	return decisionOutcome{dispatch: &Dispatch{
		LogID:  log.ID,
		UserID: decision.Reminder.UserID,
		Kind:   decision.Kind,
		Facts:  decision.Facts,
		Tokens: tokens,
	}}, nil
}

func (s *Service) logEntry(decision Decision) entity.ReminderLog {
	return entity.ReminderLog{
		UserID:       decision.Reminder.UserID,
		PlanID:       decision.PlanID,
		Kind:         decision.Kind,
		LocalDate:    decision.LocalDate,
		PauseEndedOn: decision.PauseEndedOn,
		Status:       decision.Status,
		SkipReason:   decision.SkipReason,
	}
}

// MarkDispatched records a successful delivery.
func (s *Service) MarkDispatched(ctx context.Context, logID string, providerMessageID string, deviceCount int, at time.Time) error {
	return s.logs.MarkSent(ctx, logID, providerMessageID, deviceCount, at)
}

// MarkDispatchFailed records a delivery that did not succeed, and switches off
// any token the provider reported as gone. Tokens are never logged.
func (s *Service) MarkDispatchFailed(ctx context.Context, logID string, staleTokens []string) error {
	if err := s.InvalidateTokens(ctx, staleTokens); err != nil {
		return err
	}

	return s.logs.MarkFailed(ctx, logID)
}

// InvalidateTokens switches off tokens the provider reported as gone. It is
// separate from MarkDispatchFailed because a send can partly succeed: the
// delivery still counts, and only the dead tokens need retiring.
func (s *Service) InvalidateTokens(ctx context.Context, tokens []string) error {
	if len(tokens) == 0 {
		return nil
	}

	_, err := s.devices.MarkInvalid(ctx, tokens)

	return err
}

// RecordOpen records that a reminder was read (BR-REM-11). It reports whether a
// row changed, for logging only: callers must not surface the difference, so the
// endpoint cannot be used to probe for reminder ids.
//
// An id that is not even a UUID is treated as "nothing to record" rather than as
// an error. The endpoint promises an unconditional 204, and a rejection here
// would both break that promise and let malformed input produce server errors —
// a 400 would leak that the id could not exist, and an unmapped parser error
// would surface as a 500.
func (s *Service) RecordOpen(ctx context.Context, logID string, userID string, at time.Time, source entity.OpenSource) (bool, error) {
	if _, err := uuid.Parse(strings.TrimSpace(logID)); err != nil {
		return false, nil
	}

	return s.logs.RecordOpen(ctx, logID, userID, at, source, entity.OpenWindow)
}

// ReconcileDormant revives rows that lost their send time, which happens when a
// plan completed or was cancelled. The reader's switches survive that, so a new
// plan must wake them again. The round-robin cursor keeps a large dormant set
// from starving.
func (s *Service) ReconcileDormant(ctx context.Context, now time.Time, limit int) (int, error) {
	dormant, err := s.reminders.ListDormant(ctx, limit)
	if err != nil {
		return 0, err
	}

	if len(dormant) == 0 {
		return 0, nil
	}

	revived := 0
	touched := make([]string, 0, len(dormant))

	// Resolve the per-reader reads once for the whole batch, not once per row:
	// every dormant row belongs to a distinct reader, so a pass over N rows used
	// to cost N tier reads and N plan reads. Batch them into one each.
	userIDs := make([]string, 0, len(dormant))

	for _, row := range dormant {
		userIDs = append(userIDs, row.Reminder.UserID)
	}

	tiers, tierErr := s.tiers.Tiers(ctx, userIDs)
	if tierErr != nil {
		return revived, tierErr
	}

	activePlans, planErr := s.hasActivePlans(ctx, userIDs)
	if planErr != nil {
		return revived, planErr
	}

	for _, row := range dormant {
		loc := locationFor(row.Shared.Timezone)
		userID := row.Reminder.UserID

		// A reader with no active plan keeps their row dormant; the switch stays
		// on so a future plan revives it through a later reconcile pass.
		if !activePlans[userID] {
			touched = append(touched, row.Reminder.ID)
			continue
		}

		// Reviving a dormant row schedules its next send, so it must resolve the
		// effective hour: a downgraded user's stale custom hour must not become
		// the slot a revived reminder wakes at. An absent tier in the batch map is
		// the same as Free — the batch resolver leaves unanswered readers out.
		tier := tiers[userID]

		scheduled := s.effectiveSharedSettings(row.Shared, tier)

		if err := s.reminders.UpdateNextSendAt(ctx, row.Reminder.ID, slotForKind(row.Reminder.Kind, now, scheduled, loc)); err != nil {
			return revived, err
		}

		touched = append(touched, row.Reminder.ID)
		revived++
	}

	if err := s.reminders.TouchReconciled(ctx, touched, now); err != nil {
		return revived, err
	}

	return revived, nil
}

// applyCatchUp turns a reminder whose send time is far in the past into a
// recorded miss. Delivering it late would put a nudge at whatever hour the
// process happened to come back, which is what quiet hours exist to prevent.
// A resume is exempt: it is triggered by a pause ending, not by this row's
// timestamp, and entity.ResumeWindow already bounds how late it may arrive.
func applyCatchUp(decision Decision, row entity.ScheduledReminder, now time.Time, catchUpWindow time.Duration) Decision {
	if !decision.Send || row.Reminder.NextSendAt == nil {
		return decision
	}

	if decision.Kind == entity.ReminderKindResume {
		return decision
	}

	if now.Sub(*row.Reminder.NextSendAt) <= catchUpWindow {
		return decision
	}

	reason := entity.SkipMissedWindow
	decision.Send = false
	decision.Log = true
	decision.Status = entity.ReminderStatusSkipped
	decision.SkipReason = &reason

	return decision
}

func groupByUser(rows []entity.ScheduledReminder) [][]entity.ScheduledReminder {
	byUser := make(map[string][]entity.ScheduledReminder)

	for _, row := range rows {
		byUser[row.Reminder.UserID] = append(byUser[row.Reminder.UserID], row)
	}

	userIDs := make([]string, 0, len(byUser))

	for userID := range byUser {
		userIDs = append(userIDs, userID)
	}

	sort.Strings(userIDs)

	groups := make([][]entity.ScheduledReminder, 0, len(userIDs))

	for _, userID := range userIDs {
		groups = append(groups, byUser[userID])
	}

	return groups
}
