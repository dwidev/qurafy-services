package usecase

import (
	"context"
	"strings"
	"time"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/pkg/i18n"
)

// AchievementInput is what another domain hands over when something worth
// celebrating has happened.
type AchievementInput struct {
	UserID     string
	Kind       string
	PlanID     string
	OccurredAt time.Time
}

// RecordKhatamCompleted records the celebration for a finished plan. It is
// called after the khatam transaction has committed, never inside it.
//
// start is the plan's starting position, which is all the wording needs to tell
// a whole-Quran khatam from one that began mid-Quran. It is read here rather than
// stored again on the plan: a derived boolean would have to be backfilled and
// kept in step with start_position, and the plan already carries the truth.
func (s *Service) RecordKhatamCompleted(ctx context.Context, userID string, planID string, start entity.KhatamStart) error {
	if strings.TrimSpace(userID) == "" || strings.TrimSpace(planID) == "" {
		return nil
	}

	return s.emitMilestone(ctx, userID, entity.KhatamCompletedMilestone(planID, start.Fact()), s.now())
}

// RecordFirstPlan records the celebration for a reader's very first plan. The
// dedup key carries no discriminator, so the unique index expresses "once ever"
// as a database constraint rather than as a count query, and the plan-creation
// retry path is safe without any extra check.
//
// It returns the row and whether it was newly created, so the caller can hand its
// text back to the app; a repeat call reports created=false and has no row to
// show.
func (s *Service) RecordFirstPlan(ctx context.Context, userID string) (entity.Item, bool, error) {
	if strings.TrimSpace(userID) == "" {
		return entity.Item{}, false, nil
	}

	localDate, err := s.localDateFor(ctx, userID, s.now())
	if err != nil {
		return entity.Item{}, false, err
	}

	// The reader is in the app that just created the plan, so the celebration is
	// a list row only. There is no push: one would reach a device the reader is
	// already looking at.
	return s.emitMilestoneItem(ctx, userID, entity.FirstPlanMilestone(), localDate, entity.PushNotApplicable)
}

// ReconcileAchievements scans the readers whose counters may have crossed a
// threshold and records whatever they reached.
//
// Streaks and juz totals are counters, not events: they are read from committed
// state rather than hooked where they are written. That is what makes them
// robust against the reading path's swallowed errors, self-healing after a lost
// notification, and trivially idempotent. The latency a background scan is
// usually blamed for does not exist here, because the push is flushed by the
// job either way.
func (s *Service) ReconcileAchievements(ctx context.Context, now time.Time, limit int) (int, error) {
	if s.progress == nil {
		return 0, nil
	}

	candidates, err := s.progress.ListMilestoneCandidates(ctx, localDateOf(now, time.UTC))
	if err != nil {
		return 0, err
	}

	if limit > 0 && len(candidates) > limit {
		candidates = candidates[:limit]
	}

	// Resolve the per-reader state once for the whole batch, rather than issuing
	// two point-reads (preferences + schedule) per candidate inside the loop.
	// Only the candidate query itself is allowed to fail the pass; the batch
	// reads fall back to defaults when a reader has no row yet.
	preferences, err := s.preferencesOrDefaultsBatch(ctx, candidateUserIDs(candidates))
	if err != nil {
		return 0, err
	}

	schedules, err := s.scheduleForUsers(ctx, candidateUserIDs(candidates))
	if err != nil {
		return 0, err
	}

	var activePlans map[string]entity.ActivePlanProgress
	if s.activePlan != nil {
		activePlans, err = s.activePlan.ActivePlanLastPagesByUserIDs(ctx, candidateUserIDs(candidates))
		if err != nil {
			return 0, err
		}
	}

	recorded := 0

	for _, progress := range candidates {
		// A reader whose counters cannot be read is skipped, not fatal: the scan
		// is idempotent and runs again on the next tick.
		if !preferences[progress.UserID].PencapaianEnabled {
			continue
		}

		if progress.LastActiveDate == nil {
			continue
		}

		localDate := localDateOf(now, locationFor(schedules[progress.UserID].Timezone))

		milestones := entity.StreakMilestones(progress.CurrentStreak, *progress.LastActiveDate)

		if activePlan, ok := activePlans[progress.UserID]; ok {
			milestones = append(milestones, entity.JuzMilestones(activePlan.LastPage, activePlan.PlanID)...)
		}

		for _, milestone := range milestones {
			_, created, err := s.emitMilestoneItem(ctx, progress.UserID, milestone, localDate, entity.PushPending)
			if err != nil {
				// Stop this reader rather than retrying the same failing write for
				// every milestone; the next tick picks them up again.
				break
			}

			if created {
				recorded++
			}
		}
	}

	return recorded, nil
}

// candidateUserIDs extracts the readers from a candidate batch, each once and in
// order, so the batched reads are deterministic.
func candidateUserIDs(candidates []entity.Progress) []string {
	seen := make(map[string]struct{}, len(candidates))
	userIDs := make([]string, 0, len(candidates))

	for _, candidate := range candidates {
		if _, ok := seen[candidate.UserID]; ok {
			continue
		}

		seen[candidate.UserID] = struct{}{}
		userIDs = append(userIDs, candidate.UserID)
	}

	return userIDs
}

// emitMilestone records one milestone, ignoring whether it was new.
func (s *Service) emitMilestone(ctx context.Context, userID string, milestone entity.Milestone, now time.Time) error {
	localDate, err := s.localDateFor(ctx, userID, now)
	if err != nil {
		return err
	}

	_, _, err = s.emitMilestoneItem(ctx, userID, milestone, localDate, entity.PushPending)

	return err
}

// localDateFor returns the reader's local calendar date for an instant. System
// rows are stamped with it so the daily ceiling, which is evaluated in the same
// zone, counts them on the day the reader actually experienced.
func (s *Service) localDateFor(ctx context.Context, userID string, now time.Time) (time.Time, error) {
	schedule, err := s.scheduleFor(ctx, userID)
	if err != nil {
		return time.Time{}, err
	}

	return localDateOf(now, locationFor(schedule.Timezone)), nil
}

// emitMilestoneItem records one milestone and reports the row and whether it was
// new. The unique index on the dedup key is the arbiter: a repeat emission
// returns no row and therefore queues no push. pushStatus lets a milestone the
// reader has already been shown in the app be a list row only.
func (s *Service) emitMilestoneItem(
	ctx context.Context,
	userID string,
	milestone entity.Milestone,
	localDate time.Time,
	pushStatus entity.PushStatus,
) (entity.Item, bool, error) {
	message := RenderAchievement(i18n.FromContext(ctx), milestone)

	payload := map[string]string{
		"category": string(entity.CategoryPencapaian),
		"kind":     string(milestone.Kind),
	}

	item, created, err := s.items.Create(ctx, entity.Item{
		UserID:     userID,
		Category:   entity.CategoryPencapaian,
		Kind:       milestone.Kind,
		LocalDate:  localDate,
		Title:      message.Title,
		Body:       message.Body,
		Payload:    payload,
		DedupKey:   milestone.DedupKey,
		PushStatus: pushStatus,
	})
	if err != nil {
		return entity.Item{}, false, err
	}

	return item, created, nil
}
