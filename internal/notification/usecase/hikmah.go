package usecase

import (
	"context"
	"time"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/pkg/quiethours"
)

// HikmahFanOut reports what one pass wrote.
type HikmahFanOut struct {
	Verses    int
	Delivered int
	// Failed counts readers whose row could not be written this pass. Their row
	// stays due and is retried on a later tick, and the dedup key keeps the
	// retry from writing a second row.
	Failed int
}

// ResolveDailyVerse returns the verse published for a local date, publishing it
// if this is the first request for that date.
//
// The result is frozen: the algorithm runs exactly once per date, and every
// later caller reads the stored row. Without that, changing the pool filter or
// the rotation constant would retroactively change "today's verse" mid-day for
// every reader, and the notification payload would disagree with what the app
// already showed.
func (s *Service) ResolveDailyVerse(ctx context.Context, localDate time.Time) (entity.DailyVerse, error) {
	existing, found, err := s.verses.Find(ctx, localDate)
	if err != nil {
		return entity.DailyVerse{}, err
	}

	if found {
		return existing, nil
	}

	verse, err := s.pickVerse(ctx, localDate)
	if err != nil {
		return entity.DailyVerse{}, err
	}

	claimed, created, err := s.verses.Claim(ctx, verse)
	if err != nil {
		return entity.DailyVerse{}, err
	}

	if created {
		return claimed, nil
	}

	// Another writer published this date first. Read theirs rather than
	// returning ours: the row in the database is the published one.
	stored, found, err := s.verses.Find(ctx, localDate)
	if err != nil {
		return entity.DailyVerse{}, err
	}

	if !found {
		return entity.DailyVerse{}, nil
	}

	return stored, nil
}

// pickVerse chooses the verse for a date and renders its message once, for
// everyone. Rendering per reader would be pure waste for a message that is
// identical across the whole population.
func (s *Service) pickVerse(ctx context.Context, localDate time.Time) (entity.DailyVerse, error) {
	size, err := s.pool.PoolSize(ctx)
	if err != nil {
		return entity.DailyVerse{}, err
	}

	index := entity.PoolIndexForDate(size, localDate)

	verse, found, err := s.pool.PoolEntry(ctx, index)
	if err != nil {
		return entity.DailyVerse{}, err
	}

	if !found {
		// An empty corpus is not an error worth failing a tick over; it produces
		// no verse, and the fan-out records nothing for the day.
		return entity.DailyVerse{}, nil
	}

	message := RenderHikmah(verse)

	return entity.DailyVerse{
		VerseDate:     localDate,
		VerseID:       verse.ID,
		SelectionAlgo: entity.SelectionAlgoRotationV1,
		PushTitle:     message.Title,
		PushBody:      message.Body,
	}, nil
}

// FanOutHikmah publishes the day's verse to every enabled reader whose send
// time has arrived, then schedules their next one.
//
// A reader with no active device still gets the row: the list is the product,
// and a reader who reads the verse in the app instead of from the push has still
// received the feature. The push is skipped rather than the row.
func (s *Service) FanOutHikmah(ctx context.Context, now time.Time, limit int) (HikmahFanOut, error) {
	var summary HikmahFanOut

	due, err := s.preferences.ListDue(ctx, now, limit)
	if err != nil {
		return summary, err
	}

	// The verse is frozen per local date, so it is resolved once per date rather
	// than once per reader. Readers in different zones can be on different local
	// dates within the same pass.
	verses := make(map[string]entity.DailyVerse, 1)

	for _, preference := range due {
		loc := locationFor(preference.Schedule.Timezone)
		localDate := localDateOf(now, loc)
		key := localDate.Format("2006-01-02")

		verse, resolved := verses[key]

		if !resolved {
			published, verseErr := s.ResolveDailyVerse(ctx, localDate)
			if verseErr != nil {
				return summary, verseErr
			}

			verse = published
			verses[key] = published
		}

		if verse.VerseID != 0 {
			summary.Verses++

			created, createErr := s.createHikmahItem(ctx, preference.Preferences.UserID, verse, localDate)
			if createErr != nil {
				// One reader's write failure must not hold back the rest of the
				// batch; this row stays due and is retried next tick.
				summary.Failed++
				continue
			}

			if created {
				summary.Delivered++
			}
		}

		sendHour := preference.Preferences.EffectiveSendHour(preference.Schedule.ReminderSendHour)

		next, ok := quiethours.NextSendSlot(now, sendHour, preference.Schedule.QuietHours, loc)
		if !ok {
			// No placeable slot at all: leave the row dormant so the reconcile
			// pass retries it rather than spinning on the same failing query.
			if updateErr := s.preferences.UpdateNextSendAt(ctx, preference.Preferences.UserID, nil); updateErr != nil {
				summary.Failed++
			}

			continue
		}

		value := next

		if updateErr := s.preferences.UpdateNextSendAt(ctx, preference.Preferences.UserID, &value); updateErr != nil {
			summary.Failed++
		}
	}

	return summary, nil
}

// createHikmahItem writes one reader's row for the day. The dedup key makes a
// duplicated fan-out harmless, so no caller has to check first.
func (s *Service) createHikmahItem(
	ctx context.Context,
	userID string,
	verse entity.DailyVerse,
	localDate time.Time,
) (bool, error) {
	_, created, err := s.items.Create(ctx, entity.Item{
		UserID:    userID,
		Category:  entity.CategoryHikmah,
		Kind:      entity.KindDailyVerse,
		LocalDate: localDate,
		Title:     verse.PushTitle,
		Body:      verse.PushBody,
		Payload: map[string]string{
			"category":  string(entity.CategoryHikmah),
			"kind":      string(entity.KindDailyVerse),
			"verseDate": localDate.Format("2006-01-02"),
		},
		DedupKey:   entity.HikmahDedupKey(localDate),
		PushStatus: entity.PushPending,
	})
	if err != nil {
		return false, err
	}

	return created, nil
}

// BackfillTodayHikmah writes today's verse row for one reader if it is missing.
//
// This is the lazy half of the fan-out, mirroring the lazy resume the pause
// feature already uses: state is settled when something reads it. It is what
// gives a reader with no device, or one the fan-out has not reached yet, the
// same list they would otherwise have. It also keeps a brand new reader from
// seeing a backlog of verses published before they arrived, because only today
// is ever backfilled.
func (s *Service) BackfillTodayHikmah(ctx context.Context, userID string) error {
	preferences, err := s.preferencesOrDefaults(ctx, userID)
	if err != nil {
		return err
	}

	if !preferences.HikmahEnabled {
		return nil
	}

	schedule, err := s.scheduleFor(ctx, userID)
	if err != nil {
		return err
	}

	loc := locationFor(schedule.Timezone)
	localDate := localDateOf(s.now(), loc)

	verse, err := s.ResolveDailyVerse(ctx, localDate)
	if err != nil || verse.VerseID == 0 {
		return err
	}

	_, err = s.createHikmahItem(ctx, userID, verse, localDate)

	return err
}

// ReconcileHikmahPreferences materializes the default switches row for readers
// who do not have one yet.
//
// The daily verse is on without being asked for (BR-NOTIF-10), and the
// scheduler can only see readers who have a row. A reader created after the
// original backfill migration would otherwise never be scheduled for a verse.
// This runs on the reconcile bucket, so such a reader is picked up within
// minutes, and it is idempotent: readers who already have a row are untouched.
func (s *Service) ReconcileHikmahPreferences(ctx context.Context, limit int) (int, error) {
	return s.preferences.BackfillMissing(ctx, limit)
}

// ReconcileHikmahDormant gives a send time back to rows that lost one, which
// happens when the reconcile pass found no placeable slot. The round-robin
// cursor keeps a large dormant set from starving.
func (s *Service) ReconcileHikmahDormant(ctx context.Context, now time.Time, limit int) (int, error) {
	dormant, err := s.preferences.ListDormant(ctx, limit)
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
		sendHour := preference.Preferences.EffectiveSendHour(preference.Schedule.ReminderSendHour)

		next, ok := quiethours.NextSendSlot(now, sendHour, preference.Schedule.QuietHours, loc)
		if !ok {
			continue
		}

		value := next
		if err := s.preferences.UpdateNextSendAt(ctx, userID, &value); err != nil {
			return revived, err
		}

		revived++
	}

	if err := s.preferences.TouchReconciled(ctx, touched, now); err != nil {
		return revived, err
	}

	return revived, nil
}

// ReminderProjection is what the reminder domain hands over once a push has
// actually gone out.
type ReminderProjection struct {
	UserID        string
	ReminderLogID string
	PlanID        *string
	Kind          string
	Title         string
	Body          string
	LocalDate     time.Time
}

// ProjectReminder writes the list row for a reminder that was really delivered.
//
// Only delivered reminders are projected. One skipped for quiet hours, the
// package ceiling, or an already-read day never reached the reader and must not
// appear in the list. The projection is best-effort by design: the push has
// already gone out, and a tick that died because a list row failed would be far
// worse than a missing row.
func (s *Service) ProjectReminder(ctx context.Context, projection ReminderProjection) error {
	if projection.UserID == "" || projection.ReminderLogID == "" {
		return nil
	}

	if !entity.IsValidKind(projection.Kind) {
		return nil
	}

	kind := entity.Kind(projection.Kind)

	_, _, err := s.items.Create(ctx, entity.Item{
		UserID:    projection.UserID,
		Category:  entity.CategoryReminder,
		Kind:      kind,
		LocalDate: projection.LocalDate,
		Title:     projection.Title,
		Body:      projection.Body,
		Payload: map[string]string{
			"category":      string(entity.CategoryReminder),
			"kind":          projection.Kind,
			"reminderLogId": projection.ReminderLogID,
		},
		SourceID:   &projection.ReminderLogID,
		DedupKey:   entity.ReminderDedupKey(projection.ReminderLogID),
		PushStatus: entity.PushNotApplicable,
	})
	if err != nil {
		return err
	}

	return nil
}
