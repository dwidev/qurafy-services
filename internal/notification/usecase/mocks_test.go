package usecase

import (
	"context"
	"sync"
	"time"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/internal/notification/repository"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/push"
	"qurafy-services/pkg/quiethours"
)

// fakeSender records the push messages it was asked to deliver and returns a
// canned result, so a test can prove the immediate-delivery path actually called
// the transport (and with which tokens) without a network.
type fakeSender struct {
	mu       sync.Mutex
	messages []push.Message
	result   push.Result
	err      error
}

func (f *fakeSender) Send(_ context.Context, message push.Message) (push.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.messages = append(f.messages, message)

	if f.err != nil {
		return push.Result{}, f.err
	}

	result := f.result
	if result.MessageID == "" && result.SuccessCount == 0 && result.FailureCount == 0 {
		// Default: a clean single-token success, so a test that does not care
		// about the provider outcome still exercises the 'sent' write.
		result = push.Result{SuccessCount: 1, MessageID: "msg-1"}
	}

	return result, nil
}

func (f *fakeSender) sent() []push.Message {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]push.Message(nil), f.messages...)
}

// fakeItemRepo is an in-memory notification list. It enforces the dedup key the
// same way the unique index does, because most of what these tests check is that
// a repeated emission produces no second row.
type fakeItemRepo struct {
	mu     sync.Mutex
	items  []entity.Item
	err    error
	errFor map[string]error

	// terminalErrFor makes the terminal write fail for one item, to exercise the
	// per-item write isolation that survives the batched reads.
	terminalErrFor map[string]error
	// countCalls records how many times the batched count was read, so a test can
	// prove the per-item count is gone.
	countCalls int
	// verseRowCalls records how many bulk verse inserts happened.
	verseRowCalls int
	// groupTurnRowCalls records how many bulk group-turn inserts happened.
	groupTurnRowCalls int
}

func (f *fakeItemRepo) Create(_ context.Context, item entity.Item) (entity.Item, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if err := f.errFor[item.UserID]; err != nil {
		return entity.Item{}, false, err
	}

	if f.err != nil {
		return entity.Item{}, false, f.err
	}

	for _, existing := range f.items {
		if existing.UserID == item.UserID && existing.DedupKey == item.DedupKey {
			return entity.Item{}, false, nil
		}
	}

	if item.ID == "" {
		item.ID = "item-" + item.DedupKey
	}

	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
	}

	f.items = append(f.items, item)

	return item, true, nil
}

func (f *fakeItemRepo) CreateDailyVerseRows(_ context.Context, userIDs []string, verse entity.DailyVerse, localDate time.Time, payload map[string]string, dedupKey string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.verseRowCalls++

	if f.err != nil {
		return 0, f.err
	}

	created := 0

	for _, userID := range userIDs {
		exists := false

		for _, item := range f.items {
			if item.UserID == userID && item.DedupKey == dedupKey {
				exists = true
				break
			}
		}

		if exists {
			continue
		}

		f.items = append(f.items, entity.Item{
			ID:         "item-" + dedupKey + "-" + userID,
			UserID:     userID,
			Category:   entity.CategoryHikmah,
			Kind:       entity.KindDailyVerse,
			LocalDate:  localDate,
			Title:      verse.PushTitle,
			Body:       verse.PushBody,
			Payload:    payload,
			DedupKey:   dedupKey,
			PushStatus: entity.PushPending,
			CreatedAt:  time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC),
		})

		created++
	}

	return created, nil
}

func (f *fakeItemRepo) CreateGroupTurnRows(_ context.Context, params repository.CreateGroupTurnRowsParams) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.groupTurnRowCalls++

	if f.err != nil {
		return 0, f.err
	}

	created := 0

	for _, row := range params.Rows {
		exists := false

		for _, item := range f.items {
			if item.UserID == row.UserID && item.DedupKey == row.DedupKey {
				exists = true
				break
			}
		}

		if exists {
			continue
		}

		sourceID := params.SourceID
		f.items = append(f.items, entity.Item{
			ID:         "item-" + row.DedupKey,
			UserID:     row.UserID,
			Category:   params.Category,
			Kind:       params.Kind,
			LocalDate:  row.LocalDate,
			Title:      params.Title,
			Body:       params.Body,
			Payload:    params.Payload,
			SourceID:   &sourceID,
			DedupKey:   row.DedupKey,
			PushStatus: entity.PushPending,
			CreatedAt:  time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC),
		})

		created++
	}

	return created, nil
}

func (f *fakeItemRepo) List(_ context.Context, userID string, filter repository.ListFilter) ([]entity.Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.err != nil {
		return nil, f.err
	}

	matched := f.match(userID, filter)

	if filter.Offset >= len(matched) {
		return []entity.Item{}, nil
	}

	matched = matched[filter.Offset:]

	if filter.Limit > 0 && filter.Limit < len(matched) {
		matched = matched[:filter.Limit]
	}

	return matched, nil
}

func (f *fakeItemRepo) Count(_ context.Context, userID string, filter repository.ListFilter) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.err != nil {
		return 0, f.err
	}

	return len(f.match(userID, filter)), nil
}

func (f *fakeItemRepo) match(userID string, filter repository.ListFilter) []entity.Item {
	matched := make([]entity.Item, 0, len(f.items))

	for _, item := range f.items {
		if item.UserID != userID {
			continue
		}

		if filter.Category != nil && item.Category != *filter.Category {
			continue
		}

		if filter.UnreadOnly && item.IsRead() {
			continue
		}

		matched = append(matched, item)
	}

	return matched
}

func (f *fakeItemRepo) MarkRead(_ context.Context, id string, userID string, at time.Time) (int, error) {
	return f.setRead(id, userID, &at)
}

func (f *fakeItemRepo) MarkUnread(_ context.Context, id string, userID string) (int, error) {
	return f.setRead(id, userID, nil)
}

func (f *fakeItemRepo) setRead(id string, userID string, at *time.Time) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	for index, item := range f.items {
		if item.ID != id || item.UserID != userID {
			continue
		}

		if (at == nil) == (item.ReadAt == nil) {
			return 0, nil
		}

		f.items[index].ReadAt = at

		return 1, nil
	}

	return 0, nil
}

func (f *fakeItemRepo) MarkAllRead(_ context.Context, userID string, at time.Time, category *entity.Category) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	changed := 0

	for index, item := range f.items {
		if item.UserID != userID || item.ReadAt != nil {
			continue
		}

		if category != nil && item.Category != *category {
			continue
		}

		value := at
		f.items[index].ReadAt = &value
		changed++
	}

	return changed, nil
}

func (f *fakeItemRepo) CountUnread(_ context.Context, userID string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	count := 0

	for _, item := range f.items {
		if item.UserID == userID && !item.IsRead() {
			count++
		}
	}

	return count, nil
}

func (f *fakeItemRepo) CountUnreadByCategory(_ context.Context, userID string) (map[entity.Category]int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	counts := map[entity.Category]int{}

	for _, category := range entity.FilterableCategories() {
		counts[category] = 0
	}

	for _, item := range f.items {
		if item.UserID == userID && !item.IsRead() {
			counts[item.Category]++
		}
	}

	return counts, nil
}

func (f *fakeItemRepo) ListPendingPush(_ context.Context, limit int) ([]entity.Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	pending := make([]entity.Item, 0)

	for _, item := range f.items {
		if item.PushStatus == entity.PushPending {
			pending = append(pending, item)
		}

		if len(pending) >= limit {
			break
		}
	}

	return pending, nil
}

func (f *fakeItemRepo) CountSystemPushesByUserAndDate(_ context.Context, userIDs []string, from time.Time) (map[string]map[string]int, error) {
	return f.countPushesByCategory(userIDs, from, func(c entity.Category) bool {
		return c != entity.CategoryKelompok
	})
}

func (f *fakeItemRepo) CountGroupPushesByUserAndDate(_ context.Context, userIDs []string, from time.Time) (map[string]map[string]int, error) {
	return f.countPushesByCategory(userIDs, from, func(c entity.Category) bool {
		return c == entity.CategoryKelompok
	})
}

func (f *fakeItemRepo) countPushesByCategory(userIDs []string, from time.Time, match func(entity.Category) bool) (map[string]map[string]int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.countCalls++

	wanted := make(map[string]struct{}, len(userIDs))

	for _, userID := range userIDs {
		wanted[userID] = struct{}{}
	}

	counts := make(map[string]map[string]int)

	for _, item := range f.items {
		if _, ok := wanted[item.UserID]; !ok {
			continue
		}

		if item.PushStatus != entity.PushSent || item.LocalDate.Before(from) {
			continue
		}

		if !match(item.Category) {
			continue
		}

		if counts[item.UserID] == nil {
			counts[item.UserID] = map[string]int{}
		}

		counts[item.UserID][item.LocalDate.Format("2006-01-02")]++
	}

	return counts, nil
}

func (f *fakeItemRepo) MarkPushed(_ context.Context, id string, _ string, _ int, at time.Time) error {
	return f.setStatus(id, entity.PushSent, &at)
}

func (f *fakeItemRepo) MarkPushFailed(_ context.Context, id string) error {
	return f.setStatus(id, entity.PushFailed, nil)
}

func (f *fakeItemRepo) MarkPushTerminal(_ context.Context, id string, status entity.PushStatus) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if err := f.terminalErrFor[id]; err != nil {
		return err
	}

	return f.applyStatus(id, status, nil)
}

func (f *fakeItemRepo) setStatus(id string, status entity.PushStatus, at *time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.applyStatus(id, status, at)
}

// applyStatus expects the caller to hold the mutex.
func (f *fakeItemRepo) applyStatus(id string, status entity.PushStatus, at *time.Time) error {
	for index, item := range f.items {
		if item.ID != id {
			continue
		}

		f.items[index].PushStatus = status

		if at != nil {
			f.items[index].PushedAt = at
		}
	}

	return nil
}

func (f *fakeItemRepo) DeleteOlderThan(_ context.Context, before time.Time, limit int) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	kept := make([]entity.Item, 0, len(f.items))
	deleted := 0

	for _, item := range f.items {
		if deleted < limit && item.CreatedAt.Before(before) {
			deleted++
			continue
		}

		kept = append(kept, item)
	}

	f.items = kept

	return deleted, nil
}

func (f *fakeItemRepo) all() []entity.Item {
	f.mu.Lock()
	defer f.mu.Unlock()

	items := make([]entity.Item, len(f.items))
	copy(items, f.items)

	return items
}

func (f *fakeItemRepo) statusOf(dedupKey string) entity.PushStatus {
	f.mu.Lock()
	defer f.mu.Unlock()

	for _, item := range f.items {
		if item.DedupKey == dedupKey {
			return item.PushStatus
		}
	}

	return ""
}

// fakeDailyVerseRepo is an in-memory published-verse record keyed by date.
type fakeDailyVerseRepo struct {
	mu      sync.Mutex
	byDate  map[string]entity.DailyVerse
	claimed int
}

func newFakeDailyVerseRepo() *fakeDailyVerseRepo {
	return &fakeDailyVerseRepo{byDate: map[string]entity.DailyVerse{}}
}

func (f *fakeDailyVerseRepo) Find(_ context.Context, date time.Time) (entity.DailyVerse, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	verse, found := f.byDate[date.Format("2006-01-02")]

	return verse, found, nil
}

func (f *fakeDailyVerseRepo) Claim(_ context.Context, verse entity.DailyVerse) (entity.DailyVerse, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	key := verse.VerseDate.Format("2006-01-02")

	if existing, found := f.byDate[key]; found {
		return existing, false, nil
	}

	f.claimed++
	f.byDate[key] = verse

	return verse, true, nil
}

// fakePreferencesRepo is an in-memory switch store.
type fakePreferencesRepo struct {
	mu         sync.Mutex
	byUser     map[string]entity.Preferences
	due        []entity.ScheduledPreference
	dormant    []entity.ScheduledPreference
	nextSends  map[string]*time.Time
	backfilled int
	// batchCalls records how many batched schedule updates happened.
	batchCalls int
	// findCalls counts single-reader Find calls; findManyCalls counts the
	// batched FindMany. A loop that reads one row per reader inflates findCalls.
	findCalls     int
	findManyCalls int

	// The recap cursor is a separate due/dormant set so the weekly pass can be
	// exercised without the daily verse's rows interfering.
	recapDue          []entity.ScheduledPreference
	recapDormant      []entity.ScheduledPreference
	recapNextSends    map[string]*time.Time
	recapBatchCalls   int
	recapTouchedUsers []string
}

func newFakePreferencesRepo() *fakePreferencesRepo {
	return &fakePreferencesRepo{
		byUser:         map[string]entity.Preferences{},
		nextSends:      map[string]*time.Time{},
		recapNextSends: map[string]*time.Time{},
	}
}

func (f *fakePreferencesRepo) Find(_ context.Context, userID string) (entity.Preferences, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.findCalls++

	preferences, found := f.byUser[userID]

	return preferences, found, nil
}

func (f *fakePreferencesRepo) FindMany(_ context.Context, userIDs []string) (map[string]entity.Preferences, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.findManyCalls++

	preferences := make(map[string]entity.Preferences, len(userIDs))

	for _, userID := range userIDs {
		if pref, found := f.byUser[userID]; found {
			preferences[userID] = pref
		}
	}

	return preferences, nil
}

func (f *fakePreferencesRepo) Upsert(_ context.Context, preferences entity.Preferences) (entity.Preferences, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.byUser[preferences.UserID] = preferences

	return preferences, nil
}

func (f *fakePreferencesRepo) BackfillMissing(_ context.Context, _ int) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.backfilled, nil
}

func (f *fakePreferencesRepo) ListDue(_ context.Context, _ time.Time, _ int) ([]entity.ScheduledPreference, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.due, nil
}

func (f *fakePreferencesRepo) ListDormant(_ context.Context, _ int) ([]entity.ScheduledPreference, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.dormant, nil
}

func (f *fakePreferencesRepo) UpdateNextSendAt(_ context.Context, userID string, nextSendAt *time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.nextSends[userID] = nextSendAt

	return nil
}

func (f *fakePreferencesRepo) UpdateNextSendAtBatch(_ context.Context, values []repository.NextSendAt) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.batchCalls++

	for _, value := range values {
		f.nextSends[value.UserID] = value.NextSendAt
	}

	return nil
}

func (f *fakePreferencesRepo) TouchReconciled(_ context.Context, userIDs []string, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.recapTouchedUsers = append(f.recapTouchedUsers, userIDs...)

	return nil
}

func (f *fakePreferencesRepo) ListDueRecap(_ context.Context, _ time.Time, _ int) ([]entity.ScheduledPreference, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.recapDue, nil
}

func (f *fakePreferencesRepo) ListDormantRecap(_ context.Context, _ int) ([]entity.ScheduledPreference, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.recapDormant, nil
}

func (f *fakePreferencesRepo) UpdateRecapNextSendAt(_ context.Context, userID string, nextSendAt *time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.recapNextSends[userID] = nextSendAt

	return nil
}

func (f *fakePreferencesRepo) UpdateRecapNextSendAtBatch(_ context.Context, values []repository.NextSendAt) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.recapBatchCalls++

	for _, value := range values {
		f.recapNextSends[value.UserID] = value.NextSendAt
	}

	return nil
}

// fakeVersePool hands out a fixed candidate list.
type fakeVersePool struct {
	verses []entity.HikmahVerse
}

func (f *fakeVersePool) PoolSize(context.Context) (int, error) {
	return len(f.verses), nil
}

func (f *fakeVersePool) PoolEntry(_ context.Context, index int) (entity.HikmahVerse, bool, error) {
	if index < 0 || index >= len(f.verses) {
		return entity.HikmahVerse{}, false, nil
	}

	return f.verses[index], true, nil
}

// fakeDevices returns a fixed token set.
type fakeDevices struct {
	tokens      map[string][]string
	invalidated []string
	// tokensCalls records how many times the batched read happened.
	tokensCalls int
}

func (f *fakeDevices) ActiveTokensForUsers(_ context.Context, userIDs []string) (map[string][]string, error) {
	f.tokensCalls++

	tokens := make(map[string][]string, len(userIDs))

	for _, userID := range userIDs {
		if userTokens, ok := f.tokens[userID]; ok {
			tokens[userID] = userTokens
		}
	}

	return tokens, nil
}

func (f *fakeDevices) InvalidateTokens(_ context.Context, tokens []string) error {
	f.invalidated = append(f.invalidated, tokens...)

	return nil
}

// fakeProgress returns a fixed candidate set and records the window it was asked
// about.
type fakeProgress struct {
	candidates []entity.Progress
	askedFor   time.Time
}

func (f *fakeProgress) ListMilestoneCandidates(_ context.Context, localDate time.Time) ([]entity.Progress, error) {
	f.askedFor = localDate

	return f.candidates, nil
}

type fakeActivePlan struct {
	plans       map[string]entity.ActivePlanProgress
	singleCalls int
	batchCalls  int
}

func (f *fakeActivePlan) ActivePlanLastPageByUserID(_ context.Context, userID string) (entity.ActivePlanProgress, bool, error) {
	if f != nil {
		f.singleCalls++
	}
	if f == nil || f.plans == nil {
		return entity.ActivePlanProgress{}, false, nil
	}

	plan, ok := f.plans[userID]
	return plan, ok, nil
}

func (f *fakeActivePlan) ActivePlanLastPagesByUserIDs(_ context.Context, userIDs []string) (map[string]entity.ActivePlanProgress, error) {
	if f != nil {
		f.batchCalls++
	}
	if f == nil || f.plans == nil {
		return map[string]entity.ActivePlanProgress{}, nil
	}

	res := make(map[string]entity.ActivePlanProgress, len(userIDs))
	for _, uid := range userIDs {
		if plan, ok := f.plans[uid]; ok {
			res[uid] = plan
		}
	}

	return res, nil
}

// fakeSchedule returns one schedule for every reader.
type fakeSchedule struct {
	schedule entity.Schedule
	// schedulesCalls records how many times the batched read happened; scheduleCalls
	// counts the single-reader Schedule. A loop that reads one row per reader
	// inflates scheduleCalls.
	schedulesCalls int
	scheduleCalls  int
}

func (f *fakeSchedule) Schedule(context.Context, string) (entity.Schedule, error) {
	f.scheduleCalls++

	return f.schedule, nil
}

func (f *fakeSchedule) Schedules(_ context.Context, userIDs []string) (map[string]entity.Schedule, error) {
	f.schedulesCalls++

	schedules := make(map[string]entity.Schedule, len(userIDs))

	for _, userID := range userIDs {
		schedules[userID] = f.schedule
	}

	return schedules, nil
}

// fakeRecapReader returns one fixed summary per reader, keyed by the week start
// the caller asked about, so a test can prove the fan-out asked for last week.
type fakeRecapReader struct {
	// byWeekStart maps a "YYYY-MM-DD" week start to the summary to return. A
	// missing key means "no recap", which is how an empty week is expressed.
	byWeekStart map[string]entity.WeeklyRecapSummary
	askedFor    []string
	err         error
}

func (f *fakeRecapReader) WeeklyRecapSummary(_ context.Context, userID string, weekStart time.Time) (entity.WeeklyRecapSummary, bool, error) {
	key := weekStart.Format("2006-01-02")
	f.askedFor = append(f.askedFor, key)

	if f.err != nil {
		return entity.WeeklyRecapSummary{}, false, f.err
	}

	summary, ok := f.byWeekStart[key]

	return summary, ok, nil
}

// fakeTierProvider reports one fixed tier for every reader.
type fakeTierProvider struct {
	tier entitlement.Tier
}

func (p fakeTierProvider) Tier(context.Context, string) (entitlement.Tier, error) {
	return p.tier, nil
}

// countingTierProvider reports a fixed tier and counts the batched vs
// single-reader reads, so a test can prove a fan-out used the batch path rather
// than one Tier call per reader.
type countingTierProvider struct {
	tier       entitlement.Tier
	tierCalls  int
	tiersCalls int
}

func (p *countingTierProvider) Tier(context.Context, string) (entitlement.Tier, error) {
	p.tierCalls++

	return p.tier, nil
}

func (p *countingTierProvider) Tiers(_ context.Context, userIDs []string) (map[string]entitlement.Tier, error) {
	p.tiersCalls++

	tiers := make(map[string]entitlement.Tier, len(userIDs))

	for _, userID := range userIDs {
		tiers[userID] = p.tier
	}

	return tiers, nil
}

// defaultScheduleFor returns a quiet-hours-free schedule in Jakarta, so a test
// that is not about quiet hours does not accidentally trip over them.
func defaultScheduleFor() entity.Schedule {
	return entity.Schedule{
		Timezone:   "Asia/Jakarta",
		QuietHours: quiethours.QuietHours{},
	}
}

func newTestService(
	items *fakeItemRepo,
	verses *fakeDailyVerseRepo,
	preferences *fakePreferencesRepo,
	pool *fakeVersePool,
	devices *fakeDevices,
	progress *fakeProgress,
	schedule ScheduleReader,
) *Service {
	return New(items, verses, preferences, pool, devices, progress, schedule).
		WithClock(func() time.Time {
			return time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
		})
}

// fakeLanguages is the stored-language port. A reader missing from the map has
// no settings row and renders in the default language.
type fakeLanguages map[string]string

func (f fakeLanguages) UserLanguage(_ context.Context, userID string) (string, bool) {
	language, ok := f[userID]
	return language, ok
}

func (f fakeLanguages) UserLanguages(_ context.Context, userIDs []string) (map[string]string, error) {
	out := make(map[string]string, len(userIDs))
	for _, userID := range userIDs {
		if language, ok := f[userID]; ok {
			out[userID] = language
		}
	}

	return out, nil
}
