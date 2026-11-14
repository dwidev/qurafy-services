package usecase

import (
	"context"
	"time"

	"qurafy-services/internal/reminder/entity"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/quiethours"
)

// Decision is what one due reminder should become. It is deliberately explicit
// about whether a log row is written: a reminder that was never a candidate —
// no plan, a paused plan the reader did not ask to be reminded through, a
// contextual trigger that does not apply — leaves no trace, because writing a
// row would consume that day's slot for a non-event.
type Decision struct {
	// Reminder is the row the decision came from.
	Reminder entity.UserReminder

	// Kind is the kind to send or record. It differs from Reminder.Kind only
	// for the comeback message, which replaces the daily reminder when a pause
	// ends.
	Kind entity.ReminderKind

	// Send is true when a message should be delivered.
	Send bool
	// Log is true when a record should be written, whether sent or not.
	Log bool

	// Status and SkipReason describe the record when Log is true.
	Status     entity.ReminderStatus
	SkipReason *entity.SkipReason

	PlanID       *string
	PauseEndedOn *time.Time
	LocalDate    time.Time
	Facts        ReminderFacts

	// Dormant is true when the row should lose its send time, which is how
	// BR-REM-8 stops reminders for a plan that is gone.
	Dormant bool

	// NextSendAt is the instant the row should wait until next. Nil is the same
	// as Dormant.
	NextSendAt *time.Time
}

// ReminderFacts is the closed set of values a message may mention. It is a
// struct rather than a map so nothing can be added to a message by accident,
// and it holds nothing personal (BR-REM-7).
//
// The reading is described by both ends of its range. A message that names only
// where the reading starts tells the reader less than the schedule already
// knows; carrying the end as well lets the copy say exactly which passage the
// day covers.
type ReminderFacts struct {
	LocalDate time.Time
	Pages     int

	// StartSurah, StartVerse, EndSurah and EndVerse describe the day's reading
	// range. EndSurah equals StartSurah for a reading inside a single surah.
	StartSurah string
	StartVerse int
	EndSurah   string
	EndVerse   int

	PauseEndedOn *time.Time
}

// reminderUserState carries the per-reader state a reminder decision depends on,
// resolved once per user rather than once per due row. A reader can have up to
// three due kinds at once (daily, weekend, behind); tier and plan are identical
// for all of them, and the day's reading is too, so hoisting them out of the
// per-row loop removes the redundant reads without changing any decision.
type reminderUserState struct {
	tier    entitlement.Tier
	plan    PlanState
	hasPlan bool

	// reading is resolved lazily: not every kind reaches the point that needs it
	// (a resume fires on a pause end, a paused plan silences everything, a Pro
	// kind on a Free tier is skipped), so resolving it eagerly would read for
	// readers who never use it.
	reading         DayReading
	hasReading      bool
	readingResolved bool
}

// resolveReading answers the day's reading exactly once per user, lazily. It is
// the single place dayReading is called for a group, so the loop below issues at
// most one reading read per reader regardless of how many kinds are due.
func (s *Service) resolveReading(state *reminderUserState, ctx context.Context, userID string, localDate time.Time) (DayReading, bool, error) {
	if state.readingResolved {
		return state.reading, state.hasReading, nil
	}

	reading, hasReading, err := s.dayReading(ctx, userID, localDate)
	if err != nil {
		return DayReading{}, false, err
	}

	state.reading = reading
	state.hasReading = hasReading
	state.readingResolved = true

	return reading, hasReading, nil
}

// evaluateReminder decides what one due reminder should become. It performs
// every check that needs no knowledge of what else is due for the same user on
// the same day; the daily ceiling and the one-per-day priority are applied by
// the caller, which sees the whole group.
//
// tier, plan and hasPlan are resolved once per user by the caller and passed in,
// so the per-row loop never re-reads them. resolveReading answers the day's
// reading lazily (see reminderUserState).
func (s *Service) evaluateReminder(
	ctx context.Context,
	row entity.ScheduledReminder,
	now time.Time,
	state *reminderUserState,
	resolveReading func() (DayReading, bool, error),
) (Decision, error) {
	loc := locationFor(row.Shared.Timezone)
	localDate := localDateOf(now, loc)

	decision := Decision{
		Reminder:  row.Reminder,
		Kind:      row.Reminder.Kind,
		LocalDate: localDate,
		Status:    entity.ReminderStatusSkipped,
	}

	// Runtime tier guard, for the schedule rather than the kind. A custom send
	// hour is a Pro choice, so a Free user — including one whose Pro period left
	// a custom hour stored — must be scheduled at the server default. The stored
	// row is untouched (MR-12); only the hour this pass schedules against is
	// overridden, which is what keeps an old Pro hour from firing after a
	// downgrade.
	tier := state.tier

	scheduled := s.effectiveSharedSettings(row.Shared, tier)

	decision.NextSendAt = slotForKind(row.Reminder.Kind, now, scheduled, loc)

	if !state.hasPlan {
		// BR-REM-8: no running plan, so reminders stop. The reader's switch
		// stays on so a new plan revives it through the reconcile pass.
		decision.Dormant = true
		decision.NextSendAt = nil

		return decision, nil
	}

	plan := state.plan
	decision.PlanID = &plan.PlanID

	pauseEndedOn, stillPaused := planPauseState(plan, localDate, loc)

	if stillPaused {
		// A pause silences the plan's reminders entirely: no daily, weekend, or
		// behind message goes out while the reader is stepped away. Only the
		// one-shot resume fires, and only once the pause ends. Not a candidate.
		//
		// The row waits for the comeback slot rather than the reader's daily hour:
		// otherwise it would only come due at, say, 15:00 and the resume would
		// arrive merged into the daily reminder instead of at ResumeSendHour.
		decision.NextSendAt = resumeSlotAfter(*pauseEndedOn, loc)

		return decision, nil
	}

	// BR-PAUSE-11: the daily reminder is replaced by one message when a pause
	// ends, whether the pause ran out on its own or the reader resumed early.
	if pauseEndedOn != nil && withinResumeWindow(*pauseEndedOn, now, loc) {
		already, err := s.logs.HasResumeLogForPause(ctx, row.Reminder.UserID, *pauseEndedOn)
		if err != nil {
			return Decision{}, err
		}

		if !already {
			// A pause ends on a date boundary, so the row comes due at local
			// midnight. Sending then would break quiet hours with a push about
			// starting again; ResumeSendHour lands it after the night instead.
			slot := localDayAt(localDate, entity.ResumeSendHour, loc)

			if now.Before(slot) {
				// Too early: hold the row. The next tick past the hour is due
				// again and takes the branch below.
				decision.NextSendAt = &slot

				return decision, nil
			}

			decision.Kind = entity.ReminderKindResume
			decision.PauseEndedOn = pauseEndedOn
			decision.Send = true
			decision.Log = true
			decision.Status = entity.ReminderStatusPending
			decision.Facts = ReminderFacts{LocalDate: localDate, PauseEndedOn: pauseEndedOn}

			return decision, nil
		}
	}

	// Runtime tier guard: a Pro kind (weekend/behind) whose switch is still on
	// in the database but whose user has downgraded to Free is skipped without
	// altering user settings. tier is already resolved above, so the guard
	// reuses it rather than asking again.
	if entity.IsProKind(row.Reminder.Kind) && tier != entitlement.TierPro {
		reason := entity.SkipTierLimit
		decision.SkipReason = &reason
		decision.Log = true
		decision.Status = entity.ReminderStatusSkipped
		return decision, nil
	}

	reading, hasSchedule, err := resolveReading()
	if err != nil {
		return Decision{}, err
	}

	decision.Facts = ReminderFacts{
		LocalDate:  localDate,
		Pages:      reading.Pages,
		StartSurah: reading.StartSurah,
		StartVerse: reading.StartVerse,
		EndSurah:   reading.EndSurah,
		EndVerse:   reading.EndVerse,
	}

	// behind is the safety-net reminder: today has a schedule and the reader has
	// not completed it yet. It applies only after the send hour has passed (the
	// row is due), which is why "already read" cancels it just like the daily —
	// but unlike the daily, it means "today is still unread", not "a past day is
	// unread".
	if row.Reminder.Kind == entity.ReminderKindBehind {
		if !hasSchedule || reading.HasRead {
			return decision, nil
		}
	} else if applies, err := s.triggerApplies(row.Reminder.Kind, localDate, &decision.Facts); err != nil {
		return Decision{}, err
	} else if !applies {
		return decision, nil
	}

	// BR-REM-10 applies to the ordinary daily reminder only. A contextual kind
	// was switched on for a different purpose, so having already read does not
	// cancel it.
	if row.Reminder.Kind == entity.ReminderKindDaily && hasSchedule && reading.HasRead {
		reason := entity.SkipAlreadyRead
		decision.SkipReason = &reason
		decision.Log = true
		decision.Status = entity.ReminderStatusSkipped

		return decision, nil
	}

	// The row is due, but the hour that is actually in effect may still be ahead
	// of now: a downgrade moves a custom hour back to the default, which can push
	// today's slot later than the stale stored time that made the row due. Sending
	// now would fire at the old Pro hour, so the decision sends nothing and only
	// moves the schedule: decision.NextSendAt already holds the real next slot.
	//
	// A resume is exempt: it is triggered by a pause ending rather than by the
	// clock, and BR-PAUSE-11 promises it once the pause is over.
	if decision.Kind != entity.ReminderKindResume && todaySlotStillAhead(scheduled, localDate, now, loc) {
		return decision, nil
	}

	decision.Send = true
	decision.Log = true
	decision.Status = entity.ReminderStatusPending

	return decision, nil
}

// todaySlotStillAhead reports whether the effective send instant for the row's
// local day has not arrived yet. It is how a due row is recognised as due only
// on stale data — the stored time says yes, but the hour the user is allowed to
// use says not yet. A day with no resolvable slot returns false: that is a
// cancelled schedule, not a premature one, and the caller records it as such.
func todaySlotStillAhead(shared entity.ReminderSharedSettings, localDate time.Time, now time.Time, loc *time.Location) bool {
	slot, ok := quiethours.ResolveSendSlot(localDate, shared.SendHour, shared.QuietHours, loc)
	if !ok {
		return false
	}

	return slot.After(now)
}

// triggerApplies reports whether the contextual condition for a kind holds on
// the given local date, filling in the facts the message needs when it does.
// The behind kind is handled inline in evaluateReminder because it depends on the
// day's reading state (hasSchedule, HasRead), which is resolved there.
func (s *Service) triggerApplies(
	kind entity.ReminderKind,
	localDate time.Time,
	facts *ReminderFacts,
) (bool, error) {
	switch kind {
	case entity.ReminderKindWeekend:
		return localDate.Weekday() == entity.WeekendEveWeekday, nil

	default:
		return true, nil
	}
}

// planPauseState reports where the plan stands relative to a pause. endedOn is
// the pause's last day, and is nil only when the plan has never been paused.
// stillPaused is true while the pause is still in force.
//
// The two cases that produce endedOn are the lazy one and the explicit one. A
// pause that runs out on its own leaves IsPaused true with a PausedUntil in the
// past, because the resume only happens when something reads the plan. An
// explicit resume clears PausedUntil, so the end date has to come from the plan
// the adapter recorded instead — without that, the reader who resumes by hand
// would never get the comeback message at all.
// A pause covers end_date inclusively: the reader named the last day they are
// away, so that day is still a paused day and nothing is sent on it. The
// comeback message therefore belongs to the day AFTER end_date, which is the
// first day the reader is expected back. Treating end_date itself as the return
// day would send "welcome back" while the reader is still on their last paused
// day, and would disagree with the recap, which renders end_date as paused.
//
// The date returned is still end_date, not the day back: it names the pause, it
// is what pause_ended_on stores, and it is the key that keeps one pause to one
// message. stillPaused is what holds the message until the next day.
func planPauseState(plan PlanState, localDate time.Time, loc *time.Location) (*time.Time, bool) {
	if plan.IsPaused && plan.PausedUntil != nil {
		lastPauseDay := localDateOf(*plan.PausedUntil, loc)

		if !localDate.After(lastPauseDay) {
			return &lastPauseDay, true
		}

		return &lastPauseDay, false
	}

	if !plan.IsPaused && plan.LastPauseEndedOn != nil {
		ended := localDateOf(*plan.LastPauseEndedOn, loc)

		// The resume may happen on end_date itself: ResumeIfExpired resumes as
		// soon as the pause is no longer in force, and the plan is genuinely
		// readable that day. The comeback message still waits, because the
		// reader is away until the day ends — so end_date stays paused here.
		if !localDate.After(ended) {
			return &ended, true
		}

		return &ended, false
	}

	return nil, false
}

// resumeSlotAfter is the first instant the comeback message may go out: the day
// after the pause's last day, at ResumeSendHour. Holding the row here while the
// pause runs is what lets the message land at the resume hour instead of waiting
// for the reader's ordinary daily send hour to make the row due.
func resumeSlotAfter(pausedUntil time.Time, loc *time.Location) *time.Time {
	slot := localDayAt(localDateOf(pausedUntil, loc).AddDate(0, 0, 1), entity.ResumeSendHour, loc)
	return &slot
}

func withinResumeWindow(pauseEndedOn time.Time, now time.Time, loc *time.Location) bool {
	elapsed := now.Sub(pauseEndedOn.In(loc))

	return elapsed <= entity.ResumeWindow
}

// nextSlotAfter returns the first allowed send instant strictly after the given
// moment. Because the due query only returns rows whose send time has already
// arrived, this is normally tomorrow's slot.
func nextSlotAfter(now time.Time, shared entity.ReminderSharedSettings, loc *time.Location) *time.Time {
	slot, ok := quiethours.NextSendSlot(now, shared.SendHour, shared.QuietHours, loc)
	if !ok {
		return nil
	}

	value := slot
	return &value
}

func (s *Service) activePlanState(ctx context.Context, userID string) (PlanState, bool, error) {
	if s.plans == nil {
		return PlanState{}, false, nil
	}

	return s.plans.ActivePlanState(ctx, userID)
}

// hasActivePlans resolves which readers have a running plan in one batch. A nil
// reader degrades to "nobody has a plan", matching activePlanState's found=false.
func (s *Service) hasActivePlans(ctx context.Context, userIDs []string) (map[string]bool, error) {
	if s.plans == nil {
		return map[string]bool{}, nil
	}

	return s.plans.HasActivePlans(ctx, userIDs)
}

func (s *Service) dayReading(ctx context.Context, userID string, localDate time.Time) (DayReading, bool, error) {
	if s.reading == nil {
		return DayReading{}, false, nil
	}

	return s.reading.DayReading(ctx, userID, localDate)
}
