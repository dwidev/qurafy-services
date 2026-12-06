package usecase

import (
	"context"
	"time"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/internal/notification/repository"
	"qurafy-services/pkg/i18n"
	"qurafy-services/pkg/quiethours"
)

// HikmahFanOut reports what one pass wrote.
type HikmahFanOut struct {
	Verses    int
	Delivered int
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

	message := RenderHikmah(i18n.Default, verse)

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
//
// The writes are set-based. The verse is identical for every reader on a local
// date, so one insert per date covers them all and one update sets every next
// send time: a batch of readers costs a handful of queries, not two per reader.
func (s *Service) FanOutHikmah(ctx context.Context, now time.Time, limit int) (HikmahFanOut, error) {
	var summary HikmahFanOut

	due, err := s.preferences.ListDue(ctx, now, limit)
	if err != nil {
		return summary, err
	}

	if len(due) == 0 {
		return summary, nil
	}

	// The verse is frozen per local date, so it is resolved once per date rather
	// than once per reader. Readers in different zones can be on different local
	// dates within the same pass.
	groups := make(map[string]*hikmahGroup, 1)
	order := make([]string, 0, 1)
	nextSends := make([]repository.NextSendAt, 0, len(due))

	for _, preference := range due {
		loc := locationFor(preference.Schedule.Timezone)
		localDate := localDateOf(now, loc)
		key := localDate.Format("2006-01-02")

		group, ok := groups[key]

		if !ok {
			verse, verseErr := s.ResolveDailyVerse(ctx, localDate)
			if verseErr != nil {
				return summary, verseErr
			}

			group = &hikmahGroup{localDate: localDate, verse: verse}
			groups[key] = group
			order = append(order, key)
		}

		if group.verse.VerseID != 0 {
			group.userIDs = append(group.userIDs, preference.Preferences.UserID)
			summary.Verses++
		}

		// A reader with no placeable slot is left dormant, so the reconcile pass
		// retries it rather than spinning on the same failing query.
		var nextAt *time.Time

		if next, slotOK := quiethours.NextSendSlot(now, entity.HikmahSendHour, preference.Schedule.QuietHours, loc); slotOK {
			value := next
			nextAt = &value
		}

		nextSends = append(nextSends, repository.NextSendAt{
			UserID:     preference.Preferences.UserID,
			NextSendAt: nextAt,
		})
	}

	for _, key := range order {
		created, writeErr := s.writeVerseRows(ctx, groups[key])
		if writeErr != nil {
			return summary, writeErr
		}

		summary.Delivered += created
	}

	if err := s.preferences.UpdateNextSendAtBatch(ctx, nextSends); err != nil {
		return summary, err
	}

	return summary, nil
}

// hikmahGroup is every reader on one local date, who all share the same verse.
type hikmahGroup struct {
	localDate time.Time
	verse     entity.DailyVerse
	userIDs   []string
}

// hikmahFanOutChunkSize bounds how many readers one insert statement carries.
const hikmahFanOutChunkSize = 500

// writeVerseRows inserts the day's verse row for every reader in the group, in
// chunks, and reports how many rows were newly created. The dedup key makes a
// repeated fan-out harmless.
func (s *Service) writeVerseRows(ctx context.Context, group *hikmahGroup) (int, error) {
	payload := map[string]string{
		"category":  string(entity.CategoryHikmah),
		"kind":      string(entity.KindDailyVerse),
		"verseDate": group.localDate.Format("2006-01-02"),
	}
	dedupKey := entity.HikmahDedupKey(group.localDate)

	created := 0

	for start := 0; start < len(group.userIDs); start += hikmahFanOutChunkSize {
		end := min(start+hikmahFanOutChunkSize, len(group.userIDs))

		inserted, err := s.items.CreateDailyVerseRows(ctx, group.userIDs[start:end], group.verse, group.localDate, payload, dedupKey)
		if err != nil {
			return created, err
		}

		created += inserted
	}

	return created, nil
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
	updates := make([]repository.NextSendAt, 0, len(dormant))

	for _, preference := range dormant {
		userID := preference.Preferences.UserID
		touched = append(touched, userID)

		loc := locationFor(preference.Schedule.Timezone)
		sendHour := entity.HikmahSendHour

		next, ok := quiethours.NextSendSlot(now, sendHour, preference.Schedule.QuietHours, loc)
		if !ok {
			continue
		}

		value := next
		updates = append(updates, repository.NextSendAt{UserID: userID, NextSendAt: &value})

		revived++
	}

	// One batch write for the whole pass, not one update per reader.
	if err := s.preferences.UpdateNextSendAtBatch(ctx, updates); err != nil {
		return revived, err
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
