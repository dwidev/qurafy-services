package usecase

import (
	"context"
	"strconv"
	"strings"
	"time"

	"qurafy-services/internal/reminder/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/quiethours"
	"qurafy-services/pkg/timeutil"
)

// ReminderKindView is one kind's state in the read model. Every toggleable kind
// is always listed, whether or not the user has ever touched it.
type ReminderKindView struct {
	Kind            entity.ReminderKind
	IsActive        bool
	RequiresPro     bool
	AvailableInTier bool
	NextSendAt      *time.Time
}

// RemindersView is the reminder settings as the app reads them. EffectiveSendTime
// is the clock time the reminder will actually arrive at today, which differs
// from SendHour when quiet hours pushed it; Shifted says so, so the app can
// explain the difference instead of guessing.
type RemindersView struct {
	OfferAvailable    bool
	Tier              entitlement.Tier
	MaxPerDay         int
	Timezone          string
	SendHour          int
	SendHourIsCustom  bool
	StoredSendHour    int
	StoredIsCustom    bool
	BehindSendHour    *int
	EffectiveSendTime string
	Shifted           bool
	QuietHours        quiethours.QuietHours
	Kinds             []ReminderKindView
}

// QuietHoursInput patches the quiet window. Nil fields are left untouched.
type QuietHoursInput struct {
	Enabled      *bool
	StartMinutes *int
	EndMinutes   *int
}

// UpdateRemindersInput patches the reminder settings. Every field is optional:
// absent means do not touch, which is what keeps enabling one kind from
// disturbing the others (BR-REM-3).
type UpdateRemindersInput struct {
	UserID         string
	TimezoneHeader string
	SendHour       *int
	BehindSendHour *int
	Timezone       *string
	QuietHours     *QuietHoursInput
	Kinds          map[string]bool
}

// GetReminders returns the reminder settings, creating nothing. A user who has
// never touched a reminder gets the defaults back with every kind switched off,
// which is what BR-REM-1 requires: reminders are never active on their own.
func (s *Service) GetReminders(ctx context.Context, userID string, timezoneHeader string) (RemindersView, error) {
	if strings.TrimSpace(userID) == "" {
		return RemindersView{}, apperror.ErrInvalidRequest
	}

	shared, found, err := s.reminders.FindSettingsByUserID(ctx, userID)
	if err != nil {
		return RemindersView{}, err
	}

	if !found {
		shared = defaultSharedSettings(userID)
	}

	kinds, err := s.reminders.FindByUserID(ctx, userID)
	if err != nil {
		return RemindersView{}, err
	}

	// The tier decides which hour the user may actually send at, so it is
	// resolved before anything schedules: a downgraded user's stored custom hour
	// must not shape the response or the re-anchoring below.
	tier, err := s.tierFor(ctx, userID)
	if err != nil {
		return RemindersView{}, err
	}

	effective := s.effectiveSharedSettings(shared, tier)

	// The stored timezone wins until the client reports a different one. Only a
	// user who has already opted in gets that refresh persisted: a plain read
	// must not write a settings row and thereby make the user look opted in. The
	// send time is re-anchored at the same time, because the send hour is a local
	// hour and the stored instant belongs to the old zone.
	if header := timezoneFromHeader(timezoneHeader); header != "" && header != shared.Timezone {
		shared.Timezone = header
		effective.Timezone = header

		if found {
			persisted, upsertErr := s.reminders.UpsertSettings(ctx, shared)
			if upsertErr != nil {
				return RemindersView{}, upsertErr
			}

			shared = persisted
			effective = s.effectiveSharedSettings(shared, tier)

			rescheduled, reschedErr := s.rescheduleActiveKinds(ctx, userID, effective, kinds)
			if reschedErr != nil {
				return RemindersView{}, reschedErr
			}

			kinds = rescheduled
		}
	}

	offerAvailable, err := s.hasAnyPlan(ctx, userID)
	if err != nil {
		return RemindersView{}, err
	}

	// SendHour/sendHourIsCustom describe the hour in effect; storedSendHour and
	// its flag describe what is on the row. They differ for a downgraded user
	// whose Pro custom hour is kept (MR-12) but no longer applies, which is what
	// lets the app say "your custom hour returns if you upgrade".
	return s.buildView(effective, kinds, tier, offerAvailable, shared.SendHour), nil
}

// UpdateReminders applies a patch. It is the only path that creates a reminder
// settings row, and the only path that switches a kind on.
func (s *Service) UpdateReminders(ctx context.Context, input UpdateRemindersInput) (RemindersView, error) {
	if strings.TrimSpace(input.UserID) == "" {
		return RemindersView{}, apperror.ErrInvalidRequest
	}

	shared, found, err := s.reminders.FindSettingsByUserID(ctx, input.UserID)
	if err != nil {
		return RemindersView{}, err
	}

	if !found {
		shared = defaultSharedSettings(input.UserID)
	}

	existing, err := s.reminders.FindByUserID(ctx, input.UserID)
	if err != nil {
		return RemindersView{}, err
	}

	previous := shared

	if err := applySharedPatch(&shared, input); err != nil {
		return RemindersView{}, err
	}

	shared.Timezone = locationFor(shared.Timezone).String()

	// The tier decides whether the hour the user is asking for may take effect,
	// so it is resolved once, before anything is scheduled.
	tier, err := s.tierFor(ctx, input.UserID)
	if err != nil {
		return RemindersView{}, err
	}

	// Gate custom sendHour: Free users may not choose an hour other than the
	// server default. Only an explicit request is checked, so a downgraded user
	// whose stored hour is no longer the default can still edit everything else.
	if input.SendHour != nil && *input.SendHour != s.defaultSendHour && tier != entitlement.TierPro {
		return RemindersView{}, apperror.ErrReminderCustomSendHourProRequired
	}

	// The behind reminder (and therefore its separate hour) is a Pro feature, so
	// an explicit behind hour is refused on Free. The daily send hour is the only
	// hour a Free user may choose.
	if input.BehindSendHour != nil && tier != entitlement.TierPro {
		return RemindersView{}, apperror.ErrReminderCustomSendHourProRequired
	}

	// The stored row keeps whatever the user chose, but the schedule is built
	// from the hour that is actually in effect. Without this a Free user whose
	// Pro period left a custom hour behind would keep being scheduled at it,
	// which is exactly what the GET response stops reporting.
	previousEffective := s.effectiveSharedSettings(previous, tier)
	effective := s.effectiveSharedSettings(shared, tier)

	// A change to when a reminder is sent must move the schedule of every kind
	// already switched on, not only the kinds this patch names. Without it, a
	// reader who switches the daily reminder on and then changes the hour keeps
	// waiting for the old hour, which looks like nothing was ever sent. The
	// comparison is on the effective hour, so editing an inert stored hour on
	// Free does not churn every kind's schedule.
	scheduleMoved := effective.SendHour != previousEffective.SendHour ||
		behindHourChanged(previousEffective, effective) ||
		effective.Timezone != previousEffective.Timezone ||
		effective.QuietHours != previousEffective.QuietHours

	requested, err := s.resolveRequestedKinds(ctx, input)
	if err != nil {
		return RemindersView{}, err
	}

	if err := s.requirePlanForEnable(ctx, input.UserID, requested); err != nil {
		return RemindersView{}, err
	}

	loc := locationFor(effective.Timezone)
	_, slotOK := quiethours.NextSendSlot(s.now(), effective.SendHour, effective.QuietHours, loc)

	// An unresolvable send time is refused when the user is choosing one, and
	// when some kind will be left waiting on it. A patch that touches neither,
	// with every kind off, is allowed through: there is nothing to schedule.
	if !slotOK && (schedulePatchRequested(input) || anyRequestedActive(requested) || anyExistingActive(existing)) {
		return RemindersView{}, sendHourConflictError(effective)
	}

	limits, err := s.reminderLimits(ctx, input.UserID)
	if err != nil {
		return RemindersView{}, err
	}

	// The ceiling is checked against the state the patch would produce, before
	// anything is written. Checking afterwards would leave a rejected request
	// half applied.
	if err := checkEnabledKindCeiling(existing, requested, limits); err != nil {
		return RemindersView{}, err
	}

	persisted, err := s.reminders.UpsertSettings(ctx, shared)
	if err != nil {
		return RemindersView{}, err
	}

	shared = persisted
	effective = s.effectiveSharedSettings(shared, tier)

	for kind, active := range kindsToWrite(requested, existing, scheduleMoved) {
		nextSendAt := s.nextSendAtForKind(kind, active, effective, loc)

		if _, err := s.reminders.UpsertKind(ctx, entity.UserReminder{
			UserID:     input.UserID,
			Kind:       kind,
			IsActive:   active,
			NextSendAt: nextSendAt,
		}); err != nil {
			return RemindersView{}, err
		}
	}

	kinds, err := s.reminders.FindByUserID(ctx, input.UserID)
	if err != nil {
		return RemindersView{}, err
	}

	offerAvailable, err := s.hasAnyPlan(ctx, input.UserID)
	if err != nil {
		return RemindersView{}, err
	}

	// The response echoes the hour in effect, matching GET, and carries the stored
	// hour alongside it: a Free user is not told their reminders will arrive at a
	// custom hour they no longer have, but the app can still show that one is kept.
	return s.buildView(effective, kinds, tier, offerAvailable, shared.SendHour), nil
}

func applySharedPatch(shared *entity.ReminderSharedSettings, input UpdateRemindersInput) error {
	if header := timezoneFromHeader(input.TimezoneHeader); header != "" {
		shared.Timezone = header
	}

	if input.Timezone != nil {
		if _, err := parseTimezone(*input.Timezone); err != nil {
			return err
		}

		shared.Timezone = strings.TrimSpace(*input.Timezone)
	}

	if input.SendHour != nil {
		if *input.SendHour < 0 || *input.SendHour > entity.MaxSendHour {
			return apperror.WithMessage(
				apperror.ErrReminderSendHourInvalid,
				"sendHour must be a whole hour between 0 and 23",
			)
		}

		shared.SendHour = *input.SendHour
	}

	if input.BehindSendHour != nil {
		if *input.BehindSendHour < 0 || *input.BehindSendHour > entity.MaxSendHour {
			return apperror.WithMessage(
				apperror.ErrReminderBehindHourInvalid,
				"behindSendHour must be a whole hour between 0 and 23",
			)
		}

		if *input.BehindSendHour <= shared.SendHour {
			return apperror.WithMessage(
				apperror.ErrReminderBehindHourInvalid,
				"behindSendHour must be later than sendHour",
			)
		}

		value := *input.BehindSendHour
		shared.BehindSendHour = &value
	}

	if input.QuietHours != nil {
		if input.QuietHours.Enabled != nil {
			shared.QuietHours.Enabled = *input.QuietHours.Enabled
		}

		if input.QuietHours.StartMinutes != nil {
			shared.QuietHours.StartMinutes = *input.QuietHours.StartMinutes
		}

		if input.QuietHours.EndMinutes != nil {
			shared.QuietHours.EndMinutes = *input.QuietHours.EndMinutes
		}
	}

	return ValidateQuietHours(shared.QuietHours)
}

// resolveRequestedKinds validates the kinds a patch asks for. Enabling a Pro
// kind on the free package is refused here; the daily kind is never gated
// (MR-7).
func (s *Service) resolveRequestedKinds(ctx context.Context, input UpdateRemindersInput) (map[entity.ReminderKind]bool, error) {
	if len(input.Kinds) == 0 {
		return nil, nil
	}

	tier, err := s.tierFor(ctx, input.UserID)
	if err != nil {
		return nil, err
	}

	requested := make(map[entity.ReminderKind]bool, len(input.Kinds))

	for rawName, active := range input.Kinds {
		kind, err := parseToggleableKind(rawName)
		if err != nil {
			return nil, err
		}

		if active && entity.IsProKind(kind) && tier != entitlement.TierPro {
			return nil, apperror.WithMessage(
				apperror.ErrReminderTierRequired,
				"reminder \""+rawName+"\" requires Qurafy Pro",
			)
		}

		requested[kind] = active
	}

	return requested, nil
}

// requirePlanForEnable enforces BR-REM-1: the offer appears only after the user
// has created a plan, so switching a reminder on before that is refused rather
// than accepted and ignored.
func (s *Service) requirePlanForEnable(ctx context.Context, userID string, requested map[entity.ReminderKind]bool) error {
	if !anyRequestedActive(requested) {
		return nil
	}

	hasPlan, err := s.hasAnyPlan(ctx, userID)
	if err != nil {
		return err
	}

	if !hasPlan {
		return apperror.ErrReminderPlanRequired
	}

	return nil
}

func schedulePatchRequested(input UpdateRemindersInput) bool {
	return input.SendHour != nil || input.QuietHours != nil
}

func anyRequestedActive(requested map[entity.ReminderKind]bool) bool {
	for _, active := range requested {
		if active {
			return true
		}
	}

	return false
}

func anyExistingActive(existing []entity.UserReminder) bool {
	for _, reminder := range existing {
		if reminder.IsActive {
			return true
		}
	}

	return false
}

// nextSendAtForKind resolves the next send instant for one kind, or nil when the
// kind is switched off. The weekend reminder is anchored to the next Friday
// (slotForKind), while daily and behind follow the ordinary next slot.
func (s *Service) nextSendAtForKind(kind entity.ReminderKind, active bool, scheduled entity.ReminderSharedSettings, loc *time.Location) *time.Time {
	if !active {
		return nil
	}

	return slotForKind(kind, s.now(), scheduled, loc)
}

// kindsToWrite returns the kinds a patch must persist. It is normally only the
// kinds the patch names, so switching one on leaves the others untouched
// (BR-REM-3). When the shared schedule moved, every kind already switched on is
// included as well, so a new send hour or timezone takes effect immediately
// instead of at the next send.
func kindsToWrite(
	requested map[entity.ReminderKind]bool,
	existing []entity.UserReminder,
	scheduleMoved bool,
) map[entity.ReminderKind]bool {
	kinds := make(map[entity.ReminderKind]bool, len(requested))

	for kind, active := range requested {
		kinds[kind] = active
	}

	if !scheduleMoved {
		return kinds
	}

	for _, reminder := range existing {
		if !reminder.IsActive {
			continue
		}

		if _, named := kinds[reminder.Kind]; !named {
			kinds[reminder.Kind] = true
		}
	}

	return kinds
}

// rescheduleActiveKinds re-anchors the send time of every kind already switched
// on after the stored timezone moves. The send hour is a local hour, so the same
// instant is a different clock time in the new zone; without this a travelling
// reader would keep the old zone's send time until their next edit. It returns
// the kinds as persisted, so the read model reflects the new schedule without a
// second query.
//
// scheduled must be the settings with sendHour already resolved for the tier, so
// a downgraded user's re-anchored slot lands on the default hour rather than the
// stale custom one.
func (s *Service) rescheduleActiveKinds(
	ctx context.Context,
	userID string,
	scheduled entity.ReminderSharedSettings,
	existing []entity.UserReminder,
) ([]entity.UserReminder, error) {
	loc := locationFor(scheduled.Timezone)

	updated := make([]entity.UserReminder, 0, len(existing))

	for _, reminder := range existing {
		if !reminder.IsActive {
			updated = append(updated, reminder)
			continue
		}

		saved, err := s.reminders.UpsertKind(ctx, entity.UserReminder{
			UserID:     userID,
			Kind:       reminder.Kind,
			IsActive:   true,
			NextSendAt: slotForKind(reminder.Kind, s.now(), scheduled, loc),
		})
		if err != nil {
			return nil, err
		}

		updated = append(updated, saved)
	}

	return updated, nil
}

// sendHourConflictError builds the rejection for a send hour that cannot be
// placed. The message names the chosen hour, the quiet window, the shift budget,
// and the two clock times that would work, so the app can offer a real
// alternative instead of only reporting that something is wrong.
//
// The budget is named on purpose: without it the rejection looks like a bug,
// because the window edge is visibly close by but outside what the rule allows.
func sendHourConflictError(shared entity.ReminderSharedSettings) error {
	forward, backward := quiethours.NearestAllowedClockTimes(shared.QuietHours)

	return apperror.WithMessage(
		apperror.ErrReminderSendHourConflict,
		"sendHour "+quiethours.FormatMinuteOfDay(shared.SendHour*60)+
			" falls inside quietHours "+quiethours.Label(shared.QuietHours)+
			" and no allowed time is within "+strconv.Itoa(quiethours.MaxShiftMinutes)+" minutes"+
			"; the nearest allowed times are "+forward+" and "+backward,
	)
}

// checkEnabledKindCeiling enforces the package ceiling on how many kinds a user
// may keep switched on, against the state the patch would produce. The count is
// per kind rather than per send because a kind that is on can send every day.
func checkEnabledKindCeiling(existing []entity.UserReminder, requested map[entity.ReminderKind]bool, limits entitlement.Limits) error {
	enabled := 0

	for _, kind := range entity.ToggleableKinds() {
		if kindActive(existing, requested, kind) {
			enabled++
		}
	}

	if enabled > limits.ReminderMaxPerDay {
		return apperror.WithMessage(
			apperror.ErrReminderDailyLimitExceeded,
			"this package allows at most "+strconv.Itoa(limits.ReminderMaxPerDay)+" reminder per day",
		)
	}

	return nil
}

// kindActive reports what the patch would leave a kind set to.
func kindActive(existing []entity.UserReminder, requested map[entity.ReminderKind]bool, kind entity.ReminderKind) bool {
	if override, ok := requested[kind]; ok {
		return override
	}

	for _, reminder := range existing {
		if reminder.Kind == kind {
			return reminder.IsActive
		}
	}

	return false
}

func (s *Service) buildView(
	shared entity.ReminderSharedSettings,
	kinds []entity.UserReminder,
	tier entitlement.Tier,
	offerAvailable bool,
	storedSendHour int,
) RemindersView {
	loc := locationFor(shared.Timezone)
	stored := make(map[entity.ReminderKind]entity.UserReminder, len(kinds))

	for _, reminder := range kinds {
		stored[reminder.Kind] = reminder
	}

	views := make([]ReminderKindView, 0, len(entity.ToggleableKinds()))

	for _, kind := range entity.ToggleableKinds() {
		reminder, ok := stored[kind]
		if !ok {
			reminder = defaultKindReminder(shared.UserID, kind)
		}

		var nextSendAt *time.Time
		if reminder.IsActive {
			nextSendAt = reminder.NextSendAt
		}

		views = append(views, ReminderKindView{
			Kind:            kind,
			IsActive:        reminder.IsActive,
			RequiresPro:     entity.IsProKind(kind),
			AvailableInTier: !entity.IsProKind(kind) || tier == entitlement.TierPro,
			NextSendAt:      nextSendAt,
		})
	}

	effective := ""
	shifted := false

	if slot, ok := quiethours.ResolveSendSlot(timeutil.TodayIn(loc), shared.SendHour, shared.QuietHours, loc); ok {
		effective = quiethours.FormatClock(slot, loc)
		shifted = effective != quiethours.FormatMinuteOfDay(shared.SendHour*60)
	}

	return RemindersView{
		OfferAvailable:    offerAvailable,
		Tier:              tier,
		MaxPerDay:         entitlement.LimitsFor(tier).ReminderMaxPerDay,
		Timezone:          shared.Timezone,
		SendHour:          shared.SendHour,
		SendHourIsCustom:  s.isCustomSendHour(shared.SendHour),
		StoredSendHour:    storedSendHour,
		StoredIsCustom:    s.isCustomSendHour(storedSendHour),
		BehindSendHour:    shared.BehindSendHour,
		EffectiveSendTime: effective,
		Shifted:           shifted,
		QuietHours:        shared.QuietHours,
		Kinds:             views,
	}
}

func (s *Service) hasAnyPlan(ctx context.Context, userID string) (bool, error) {
	if s.plans == nil {
		return false, nil
	}

	return s.plans.HasAnyPlan(ctx, userID)
}
