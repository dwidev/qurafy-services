package usecase

import (
	"context"
	"time"

	"qurafy-services/internal/milestone/entity"
	"qurafy-services/pkg/database"
	"qurafy-services/pkg/timeutil"
)

// EvaluateSession updates the ladder after a personal reading session. It runs
// inside the caller's transaction so the overlay and the session commit
// together.
func (s *Service) EvaluateSession(ctx context.Context, tx database.Tx, event entity.SessionEvent) (entity.Overlay, error) {
	rollup, err := s.prepare(ctx, tx, event.UserID)
	if err != nil {
		return entity.Overlay{}, err
	}

	previous := rollup

	longest, err := s.repo.GetLongestStreak(ctx, tx, event.UserID)
	if err != nil {
		return entity.Overlay{}, err
	}

	if longest > rollup.LongestStreakDays {
		rollup.LongestStreakDays = longest
	}

	at := event.StartedAt
	if at.IsZero() {
		at = time.Now().UTC()
	}

	loc := timeutil.LocationFromContext(ctx)
	candidates := make(map[string]time.Time, 3)
	for _, code := range timeBadges(event.StartedAt, loc) {
		candidates[code] = at
	}

	// Perintis opens on the reader's first personal action, not at signup.
	createdAt, err := s.repo.GetUserCreatedAt(ctx, tx, event.UserID)
	if err != nil {
		return entity.Overlay{}, err
	}

	if code := pioneerCode(createdAt); code != "" {
		candidates[code] = at
	}

	specials, err := s.applyTrophies(ctx, tx, event.UserID, candidates)
	if err != nil {
		return entity.Overlay{}, err
	}

	if err := s.repo.SaveRollup(ctx, tx, rollup); err != nil {
		return entity.Overlay{}, err
	}

	newly := unlockedBetween(previous, rollup)
	newly = append(newly, specials...)

	return overlayFrom(progressFrom(rollup, nil), newly), nil
}

// EvaluateCompletion recomputes the ladder from completed personal schedules
// after a schedule is marked completed. Recomputing from history (instead of
// incrementing counters) makes replays and regenerated plans harmless.
func (s *Service) EvaluateCompletion(ctx context.Context, tx database.Tx, event entity.CompletionEvent) (entity.Overlay, error) {
	rollup, err := s.prepare(ctx, tx, event.UserID)
	if err != nil {
		return entity.Overlay{}, err
	}

	previous := rollup

	ranges, err := s.repo.ListCompletedSchedules(ctx, tx, event.UserID)
	if err != nil {
		return entity.Overlay{}, err
	}

	rollup.CompletedJuz = completedJuz(ranges)
	rollup.SchedulesCompleted = len(ranges)
	rollup.KhatamCount = fullKhatamCount(ranges)

	longest, err := s.repo.GetLongestStreak(ctx, tx, event.UserID)
	if err != nil {
		return entity.Overlay{}, err
	}
	if longest > rollup.LongestStreakDays {
		rollup.LongestStreakDays = longest
	}

	completedAt := event.CompletedAt
	if completedAt.IsZero() {
		completedAt = time.Now().UTC()
	}

	startedAt := event.StartedAt
	if startedAt.IsZero() {
		startedAt = completedAt
	}

	loc := timeutil.LocationFromContext(ctx)
	candidates := make(map[string]time.Time, 4)

	for _, code := range timeBadges(startedAt, loc) {
		candidates[code] = startedAt
	}

	// Perintis opens on the reader's first personal action, not at signup.
	createdAt, err := s.repo.GetUserCreatedAt(ctx, tx, event.UserID)
	if err != nil {
		return entity.Overlay{}, err
	}

	if code := pioneerCode(createdAt); code != "" {
		candidates[code] = startedAt
	}

	if inRamadan(completedAt, loc) {
		candidates["ramadan_presence_2027"] = completedAt
		// Hanya plan yang benar-benar menutup 30 juz yang boleh membuka trofi
		// khatam Ramadan; plan Juz 20–An-Nas bukan khatam penuh.
		if event.IsPlanCompleted && rollup.KhatamCount > previous.KhatamCount {
			candidates["ramadan_khatam_2027"] = completedAt
		}
	}

	specials, err := s.applyTrophies(ctx, tx, event.UserID, candidates)
	if err != nil {
		return entity.Overlay{}, err
	}

	if err := s.repo.SaveRollup(ctx, tx, rollup); err != nil {
		return entity.Overlay{}, err
	}

	newly := unlockedBetween(previous, rollup)
	newly = append(newly, specials...)

	return overlayFrom(progressFrom(rollup, nil), newly), nil
}

// backfill computes the lifetime ladder plus historical collection trophies
// once per user. It is called from prepare inside the caller's transaction.
func (s *Service) backfill(ctx context.Context, tx database.Tx, rollup *entity.Rollup) error {
	ranges, err := s.repo.ListCompletedSchedules(ctx, tx, rollup.UserID)
	if err != nil {
		return err
	}

	rollup.CompletedJuz = completedJuz(ranges)
	rollup.SchedulesCompleted = len(ranges)
	rollup.KhatamCount = fullKhatamCount(ranges)

	longest, err := s.repo.GetLongestStreak(ctx, tx, rollup.UserID)
	if err != nil {
		return err
	}
	rollup.LongestStreakDays = longest

	createdAt, err := s.repo.GetUserCreatedAt(ctx, tx, rollup.UserID)
	if err != nil {
		return err
	}

	sessions, err := s.repo.ListPersonalSessionStarts(ctx, tx, rollup.UserID)
	if err != nil {
		return err
	}

	candidates := make(map[string]time.Time, 5)

	loc := timeutil.LocationFromContext(ctx)
	var firstRead time.Time

	for _, startedAt := range sessions {
		if firstRead.IsZero() || startedAt.Before(firstRead) {
			firstRead = startedAt
		}

		for _, code := range timeBadges(startedAt, loc) {
			if _, seen := candidates[code]; !seen {
				candidates[code] = startedAt
			}
		}
	}

	// Backfill only readers who already read: Perintis opens on the first
	// personal action, never at signup.
	if code := pioneerCode(createdAt); code != "" && (len(sessions) > 0 || len(ranges) > 0) {
		at := createdAt
		if !firstRead.IsZero() {
			at = firstRead
		}
		candidates[code] = at
	}

	completedPlans, err := s.repo.ListCompletedPlanTimes(ctx, tx, rollup.UserID)
	if err != nil {
		return err
	}

	fullPlans := fullKhatamPlans(ranges)

	for _, plan := range completedPlans {
		if !fullPlans[plan.PlanID] || !inRamadan(plan.CompletedAt, loc) {
			continue
		}

		if _, seen := candidates["ramadan_khatam_2027"]; !seen {
			candidates["ramadan_khatam_2027"] = plan.CompletedAt
		}
	}

	if _, err := s.applyTrophies(ctx, tx, rollup.UserID, candidates); err != nil {
		return err
	}

	now := time.Now().UTC()
	rollup.BackfilledAt = &now

	return s.repo.SaveRollup(ctx, tx, *rollup)
}

// applyTrophies inserts only codes that are both known and newly earned.
// Iterating the catalog keeps the overlay order stable.
func (s *Service) applyTrophies(ctx context.Context, tx database.Tx, userID string, candidates map[string]time.Time) ([]string, error) {
	if len(candidates) == 0 {
		return nil, nil
	}

	unlocked := make([]string, 0, len(candidates))

	for _, item := range catalog {
		if item.family != "special" {
			continue
		}

		at, ok := candidates[item.code]
		if !ok {
			continue
		}

		if at.IsZero() {
			at = time.Now().UTC()
		}

		inserted, err := s.repo.AddTrophy(ctx, tx, userID, item.code, at)
		if err != nil {
			return nil, err
		}

		if inserted {
			unlocked = append(unlocked, item.code)
		}
	}

	return unlocked, nil
}
