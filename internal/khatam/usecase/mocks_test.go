package usecase

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	analyticsentity "qurafy-services/internal/analytics/entity"
	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/database"
)

type mockPlanRepo struct {
	listArchivesFn         func(ctx context.Context, userID string, limit, offset int) ([]entity.KhatamArchive, int, error)
	findArchiveDetailFn    func(ctx context.Context, userID, planID string) (entity.KhatamArchiveDetail, bool, error)
	exportArchiveHistoryFn func(ctx context.Context, userID string) ([]entity.KhatamArchiveExportRow, error)
	findActiveFn           func(ctx context.Context, userID string) (entity.KhatamPlan, bool, error)
	findByIDFn             func(ctx context.Context, id string) (entity.KhatamPlan, bool, error)
	findByIDForUserFn      func(ctx context.Context, id, userID string) (entity.KhatamPlan, bool, error)
	createFn               func(ctx context.Context, plan entity.KhatamPlan) (entity.KhatamPlan, error)
	updateDateFn           func(ctx context.Context, id string, targetDate time.Time) error
	updateStatFn           func(ctx context.Context, id string, status entity.PlanStatus) error

	pausesFn       func(ctx context.Context, planID string) ([]entity.PlanPause, error)
	latestPauseFn  func(ctx context.Context, planID string) (entity.PlanPause, bool, error)
	countPausesFn  func(ctx context.Context, planID string) (int, error)
	sumShiftFn     func(ctx context.Context, planID string) (int, error)
	updatePauseFn  func(ctx context.Context, pauseID string, endDate time.Time, shiftDays int) error
	deletePauseFn  func(ctx context.Context, pauseID string) error
	rangesByUserFn func(ctx context.Context, userID string) ([]entity.PauseRange, error)
	hasAnyPlanFn   func(ctx context.Context, userID string) (bool, error)

	excludedRangesFn       func(ctx context.Context, planID string) ([]entity.ExcludedRange, error)
	excludedRangesByUserFn func(ctx context.Context, userID string) ([]entity.ExcludedRange, error)
}

func (m *mockPlanRepo) FindExcludedRangesByPlanID(ctx context.Context, planID string) ([]entity.ExcludedRange, error) {
	if m.excludedRangesFn != nil {
		return m.excludedRangesFn(ctx, planID)
	}
	return nil, nil
}

func (m *mockPlanRepo) FindExcludedRangesByUserID(ctx context.Context, userID string) ([]entity.ExcludedRange, error) {
	if m.excludedRangesByUserFn != nil {
		return m.excludedRangesByUserFn(ctx, userID)
	}
	return nil, nil
}

func (m *mockPlanRepo) FindActivePlanExcludedRangesByUserID(ctx context.Context, userID string) ([]entity.ExcludedRange, error) {
	if m.excludedRangesByUserFn != nil {
		return m.excludedRangesByUserFn(ctx, userID)
	}
	return nil, nil
}

func (m *mockPlanRepo) ListArchives(ctx context.Context, userID string, limit, offset int) ([]entity.KhatamArchive, int, error) {
	if m.listArchivesFn != nil {
		return m.listArchivesFn(ctx, userID, limit, offset)
	}
	return []entity.KhatamArchive{}, 0, nil
}

func (m *mockPlanRepo) FindArchiveDetail(ctx context.Context, userID, planID string) (entity.KhatamArchiveDetail, bool, error) {
	if m.findArchiveDetailFn != nil {
		return m.findArchiveDetailFn(ctx, userID, planID)
	}
	return entity.KhatamArchiveDetail{}, false, nil
}

func (m *mockPlanRepo) ExportArchiveHistory(ctx context.Context, userID string) ([]entity.KhatamArchiveExportRow, error) {
	if m.exportArchiveHistoryFn != nil {
		return m.exportArchiveHistoryFn(ctx, userID)
	}
	return []entity.KhatamArchiveExportRow{}, nil
}

func (m *mockPlanRepo) FindActiveByUserID(ctx context.Context, userID string) (entity.KhatamPlan, bool, error) {
	if m.findActiveFn != nil {
		return m.findActiveFn(ctx, userID)
	}
	return entity.KhatamPlan{}, false, nil
}

func (m *mockPlanRepo) FindActiveByUserIDs(ctx context.Context, userIDs []string) (map[string]entity.KhatamPlan, error) {
	plans := make(map[string]entity.KhatamPlan, len(userIDs))

	for _, userID := range userIDs {
		plan, found, err := m.FindActiveByUserID(ctx, userID)
		if err != nil {
			return nil, err
		}
		if found {
			plans[userID] = plan
		}
	}

	return plans, nil
}

func (m *mockPlanRepo) FindActivePlanLastPageByUserID(ctx context.Context, userID string) (entity.ActivePlanLastPage, bool, error) {
	plan, found, err := m.FindActiveByUserID(ctx, userID)
	if err != nil || !found {
		return entity.ActivePlanLastPage{}, false, err
	}
	return entity.ActivePlanLastPage{
		PlanID: plan.ID,
	}, true, nil
}

func (m *mockPlanRepo) FindActivePlanLastPagesByUserIDs(ctx context.Context, userIDs []string) (map[string]entity.ActivePlanLastPage, error) {
	results := make(map[string]entity.ActivePlanLastPage, len(userIDs))
	for _, userID := range userIDs {
		plan, found, err := m.FindActivePlanLastPageByUserID(ctx, userID)
		if err != nil {
			return nil, err
		}
		if found {
			results[userID] = plan
		}
	}
	return results, nil
}

func (m *mockPlanRepo) FindByID(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(ctx, id)
	}
	return entity.KhatamPlan{}, false, nil
}

// FindByIDForUser defaults to the owner-scoped behaviour. When a dedicated
// function is not supplied it falls back to findByIDFn and applies the
// ownership filter itself. A plan whose UserID is empty is treated as
// unmodelled and returned as-is, so legacy tests that never set an owner keep
// their setup; a plan carrying an owner is filtered exactly like production.
func (m *mockPlanRepo) FindByIDForUser(ctx context.Context, id, userID string) (entity.KhatamPlan, bool, error) {
	if m.findByIDForUserFn != nil {
		return m.findByIDForUserFn(ctx, id, userID)
	}

	if m.findByIDFn != nil {
		plan, ok, err := m.findByIDFn(ctx, id)
		if err != nil || !ok {
			return entity.KhatamPlan{}, ok, err
		}
		if plan.UserID != "" && plan.UserID != userID {
			return entity.KhatamPlan{}, false, nil
		}
		return plan, true, nil
	}

	return entity.KhatamPlan{}, false, nil
}

func (m *mockPlanRepo) Create(ctx context.Context, plan entity.KhatamPlan) (entity.KhatamPlan, error) {
	if m.createFn != nil {
		return m.createFn(ctx, plan)
	}
	return plan, nil
}

func (m *mockPlanRepo) UpdateTargetDate(ctx context.Context, id string, targetDate time.Time) error {
	if m.updateDateFn != nil {
		return m.updateDateFn(ctx, id, targetDate)
	}
	return nil
}

func (m *mockPlanRepo) UpdateStatus(ctx context.Context, id string, status entity.PlanStatus) error {
	if m.updateStatFn != nil {
		return m.updateStatFn(ctx, id, status)
	}
	return nil
}

func (m *mockPlanRepo) FindPausesByPlanID(ctx context.Context, planID string) ([]entity.PlanPause, error) {
	if m.pausesFn != nil {
		return m.pausesFn(ctx, planID)
	}
	return nil, nil
}

func (m *mockPlanRepo) FindLatestPauseByPlanID(ctx context.Context, planID string) (entity.PlanPause, bool, error) {
	if m.latestPauseFn != nil {
		return m.latestPauseFn(ctx, planID)
	}
	return entity.PlanPause{}, false, nil
}

func (m *mockPlanRepo) CountPausesByPlanID(ctx context.Context, planID string) (int, error) {
	if m.countPausesFn != nil {
		return m.countPausesFn(ctx, planID)
	}
	return 0, nil
}

func (m *mockPlanRepo) SumPauseShiftDaysByPlanID(ctx context.Context, planID string) (int, error) {
	if m.sumShiftFn != nil {
		return m.sumShiftFn(ctx, planID)
	}
	return 0, nil
}

func (m *mockPlanRepo) UpdatePause(ctx context.Context, pauseID string, endDate time.Time, shiftDays int) error {
	if m.updatePauseFn != nil {
		return m.updatePauseFn(ctx, pauseID, endDate, shiftDays)
	}
	return nil
}

func (m *mockPlanRepo) DeletePause(ctx context.Context, pauseID string) error {
	if m.deletePauseFn != nil {
		return m.deletePauseFn(ctx, pauseID)
	}
	return nil
}

func (m *mockPlanRepo) FindPauseRangesByUserID(ctx context.Context, userID string) ([]entity.PauseRange, error) {
	if m.rangesByUserFn != nil {
		return m.rangesByUserFn(ctx, userID)
	}
	return nil, nil
}

func (m *mockPlanRepo) FindActivePlanPauseRangesByUserID(context.Context, string) ([]entity.PauseRange, error) {
	return nil, nil
}

func (m *mockPlanRepo) HasAnyPlan(ctx context.Context, userID string) (bool, error) {
	if m.hasAnyPlanFn != nil {
		return m.hasAnyPlanFn(ctx, userID)
	}
	return false, nil
}

type mockScheduleRepo struct {
	createManyFn          func(ctx context.Context, schedules []entity.PlanSchedule) error
	findByPlanIDFn        func(ctx context.Context, planID string) ([]entity.PlanSchedule, error)
	findPaginatedFn       func(ctx context.Context, planID string, limit, offset int, status string, fromDate *time.Time) ([]entity.PlanSchedule, int, error)
	findByIDFn            func(ctx context.Context, id string) (entity.PlanSchedule, bool, error)
	findByIDForUserFn     func(ctx context.Context, id, userID string) (entity.PlanSchedule, bool, error)
	ownerOfPlanFn         func(ctx context.Context, planID string) (string, bool, error)
	findTodayFn           func(ctx context.Context, planID string, date time.Time) (entity.PlanSchedule, bool, error)
	findNextUpcomingFn    func(ctx context.Context, planID string, afterDate time.Time) (entity.PlanSchedule, bool, error)
	findLastCompFn        func(ctx context.Context, planID string) (entity.PlanSchedule, bool, error)
	getProgressStatsFn    func(ctx context.Context, planID string) (int, int, error)
	getSchedulesSummaryFn func(ctx context.Context, planID string) (entity.PlanSchedulesSummary, error)
	findConsistencyFn     func(ctx context.Context, planID string) ([]entity.ScheduleConsistency, error)
	updateStatusFn        func(ctx context.Context, id string, status entity.ScheduleStatus) error
	deleteFutureFn        func(ctx context.Context, id string, date time.Time) error
	markPastMissedFn      func(ctx context.Context, planID string, today time.Time) error
	deleteUntouchedFn     func(ctx context.Context, planID string) error
	pauseRangesFn         func(ctx context.Context, planID string) ([]entity.PauseRange, error)
	maxDayNumberFn        func(ctx context.Context, planID string) (int, error)
	lastKeptFn            func(ctx context.Context, planID string) (time.Time, bool, error)
	findReflectionsFn     func(ctx context.Context, scheduleIDs []string) ([]entity.ScheduleReflection, error)
}

func (m *mockScheduleRepo) CreateMany(ctx context.Context, schedules []entity.PlanSchedule) error {
	if m.createManyFn != nil {
		return m.createManyFn(ctx, schedules)
	}
	return nil
}

func (m *mockScheduleRepo) FindByPlanID(ctx context.Context, planID string) ([]entity.PlanSchedule, error) {
	if m.findByPlanIDFn != nil {
		return m.findByPlanIDFn(ctx, planID)
	}
	return nil, nil
}

func (m *mockScheduleRepo) FindByPlanIDPaginated(ctx context.Context, planID string, limit, offset int, status string, fromDate *time.Time) ([]entity.PlanSchedule, int, error) {
	if m.findPaginatedFn != nil {
		return m.findPaginatedFn(ctx, planID, limit, offset, status, fromDate)
	}
	return nil, 0, nil
}

func (m *mockScheduleRepo) GetSchedulesSummary(ctx context.Context, planID string) (entity.PlanSchedulesSummary, error) {
	if m.getSchedulesSummaryFn != nil {
		return m.getSchedulesSummaryFn(ctx, planID)
	}
	return entity.PlanSchedulesSummary{}, nil
}

func (m *mockScheduleRepo) FindByID(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(ctx, id)
	}
	return entity.PlanSchedule{}, false, nil
}

// FindByIDForUser falls back to findByIDFn. Ownership is only enforced when a
// test wires ownerOfPlanFn (the schedule's plan owner) or findByIDForUserFn
// directly; without either, the schedule is returned as-is so tests that do not
// care about ownership keep their setup. findPlanByIDForUser is where the
// cross-user path is asserted.
func (m *mockScheduleRepo) FindByIDForUser(ctx context.Context, id, userID string) (entity.PlanSchedule, bool, error) {
	if m.findByIDForUserFn != nil {
		return m.findByIDForUserFn(ctx, id, userID)
	}

	if m.findByIDFn == nil {
		return entity.PlanSchedule{}, false, nil
	}

	schedule, ok, err := m.findByIDFn(ctx, id)
	if err != nil || !ok {
		return entity.PlanSchedule{}, ok, err
	}

	if m.ownerOfPlanFn == nil {
		return schedule, true, nil
	}

	owner, ok, err := m.ownerOfPlanFn(ctx, schedule.PlanID)
	if err != nil || !ok {
		return entity.PlanSchedule{}, ok, err
	}

	if owner != userID {
		return entity.PlanSchedule{}, false, nil
	}

	return schedule, true, nil
}

func (m *mockScheduleRepo) FindTodayByPlanID(ctx context.Context, planID string, date time.Time) (entity.PlanSchedule, bool, error) {
	if m.findTodayFn != nil {
		return m.findTodayFn(ctx, planID, date)
	}
	return entity.PlanSchedule{}, false, nil
}

func (m *mockScheduleRepo) FindNextUpcomingByPlanID(ctx context.Context, planID string, afterDate time.Time) (entity.PlanSchedule, bool, error) {
	if m.findNextUpcomingFn != nil {
		return m.findNextUpcomingFn(ctx, planID, afterDate)
	}
	return entity.PlanSchedule{}, false, nil
}

func (m *mockScheduleRepo) FindLastCompletedByPlanID(ctx context.Context, planID string) (entity.PlanSchedule, bool, error) {
	if m.findLastCompFn != nil {
		return m.findLastCompFn(ctx, planID)
	}
	return entity.PlanSchedule{}, false, nil
}

func (m *mockScheduleRepo) GetProgressStats(ctx context.Context, planID string) (int, int, error) {
	if m.getProgressStatsFn != nil {
		return m.getProgressStatsFn(ctx, planID)
	}
	return 0, 0, nil
}

func (m *mockScheduleRepo) FindConsistencyByPlanID(ctx context.Context, planID string) ([]entity.ScheduleConsistency, error) {
	if m.findConsistencyFn != nil {
		return m.findConsistencyFn(ctx, planID)
	}
	return nil, nil
}

func (m *mockScheduleRepo) UpdateStatus(ctx context.Context, id string, status entity.ScheduleStatus) error {
	if m.updateStatusFn != nil {
		return m.updateStatusFn(ctx, id, status)
	}
	return nil
}

func (m *mockScheduleRepo) DeleteFutureByPlanID(ctx context.Context, id string, date time.Time) error {
	if m.deleteFutureFn != nil {
		return m.deleteFutureFn(ctx, id, date)
	}
	return nil
}

func (m *mockScheduleRepo) MarkPastMissed(ctx context.Context, planID string, today time.Time) error {
	if m.markPastMissedFn != nil {
		return m.markPastMissedFn(ctx, planID, today)
	}
	return nil
}

func (m *mockScheduleRepo) DeleteUntouchedInPauseRanges(ctx context.Context, planID string) error {
	if m.deleteUntouchedFn != nil {
		return m.deleteUntouchedFn(ctx, planID)
	}
	return nil
}

func (m *mockScheduleRepo) FindPauseRangesByPlanID(ctx context.Context, planID string) ([]entity.PauseRange, error) {
	if m.pauseRangesFn != nil {
		return m.pauseRangesFn(ctx, planID)
	}
	return nil, nil
}

func (m *mockScheduleRepo) FindMaxDayNumber(ctx context.Context, planID string) (int, error) {
	if m.maxDayNumberFn != nil {
		return m.maxDayNumberFn(ctx, planID)
	}
	return 0, nil
}

func (m *mockScheduleRepo) FindLastKeptScheduleDate(ctx context.Context, planID string) (time.Time, bool, error) {
	if m.lastKeptFn != nil {
		return m.lastKeptFn(ctx, planID)
	}
	return time.Time{}, false, nil
}

type mockSessionRepo struct {
	createFn            func(ctx context.Context, session entity.ReadingSession) (entity.ReadingSession, error)
	findByScheduleIDFn  func(ctx context.Context, scheduleID string) ([]entity.ReadingSession, error)
	findByScheduleIDsFn func(ctx context.Context, scheduleIDs []string) ([]entity.ReadingSession, error)
	findByPlanIDFn      func(ctx context.Context, planID string) ([]entity.ReadingSession, error)
	findByIDFn          func(ctx context.Context, id string) (entity.ReadingSession, bool, error)
}

func (m *mockSessionRepo) Create(ctx context.Context, s entity.ReadingSession) (entity.ReadingSession, error) {
	if m.createFn != nil {
		return m.createFn(ctx, s)
	}
	return s, nil
}

func (m *mockSessionRepo) FindByScheduleID(ctx context.Context, scheduleID string) ([]entity.ReadingSession, error) {
	if m.findByScheduleIDFn != nil {
		return m.findByScheduleIDFn(ctx, scheduleID)
	}
	return nil, nil
}

func (m *mockSessionRepo) FindByScheduleIDs(ctx context.Context, scheduleIDs []string) ([]entity.ReadingSession, error) {
	if m.findByScheduleIDsFn != nil {
		return m.findByScheduleIDsFn(ctx, scheduleIDs)
	}
	return nil, nil
}

func (m *mockSessionRepo) FindByPlanID(ctx context.Context, planID string) ([]entity.ReadingSession, error) {
	if m.findByPlanIDFn != nil {
		return m.findByPlanIDFn(ctx, planID)
	}
	return nil, nil
}

func (m *mockSessionRepo) FindByID(ctx context.Context, id string) (entity.ReadingSession, bool, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(ctx, id)
	}
	return entity.ReadingSession{}, false, nil
}

type mockTxBeginner struct {
	beginTxFn func(ctx context.Context) (database.Tx, error)
}

func (m *mockTxBeginner) BeginTx(ctx context.Context) (database.Tx, error) {
	if m.beginTxFn != nil {
		return m.beginTxFn(ctx)
	}
	return &mockTx{}, nil
}

type mockTx struct {
	committed  bool
	rolledBack bool
}

func (m *mockTx) PgxTx() pgx.Tx { return nil }

func (m *mockTx) Commit(ctx context.Context) error {
	m.committed = true
	return nil
}

func (m *mockTx) Rollback(ctx context.Context) error {
	m.rolledBack = true
	return nil
}

type pauseUpdateCall struct {
	PauseID   string
	EndDate   time.Time
	ShiftDays int
}

type mockKhatamTx struct {
	completePlanWithStatsFn func(ctx context.Context, planID, userID string, completedAt time.Time, totalReadingSeconds, totalDays int) error
	createPlanFn            func(ctx context.Context, plan entity.KhatamPlan) (entity.KhatamPlan, error)
	createSessionFn         func(ctx context.Context, session entity.ReadingSession) (entity.ReadingSession, error)
	updateStatusFn          func(ctx context.Context, id string, status entity.ScheduleStatus) error
	updatePlanFn            func(ctx context.Context, id string, status entity.PlanStatus) error
	recordRollupFn          func(ctx context.Context, userID string, activityDate time.Time, durationSeconds, pagesRead, versesRead int, windowKey string) error
	recordTargetMetFn       func(ctx context.Context, userID string, activityDate time.Time) error

	lockPlanFn                func(ctx context.Context, planID string) error
	createPauseFn             func(ctx context.Context, pause entity.PlanPause) (entity.PlanPause, error)
	updatePauseFn             func(ctx context.Context, pauseID string, endDate time.Time, shiftDays int) error
	deletePauseFn             func(ctx context.Context, pauseID string) error
	deleteRunningPausesFn     func(ctx context.Context, planID string) error
	setPausedUntilFn          func(ctx context.Context, planID string, pausedUntil *time.Time) error
	updateTargetDateFn        func(ctx context.Context, planID string, targetDate time.Time) error
	incrementAdjustmentFn     func(ctx context.Context, planID string) error
	recordSmartRecoveryFn     func(ctx context.Context, planID string) error
	deleteFutureFn            func(ctx context.Context, planID string, from time.Time) error
	deleteUntouchedFn         func(ctx context.Context, planID string) error
	deleteExcludedUntouchedFn func(ctx context.Context, planID string) error
	excludedRanges            []entity.ExcludedRange
	maxDayNumberFn            func(ctx context.Context, planID string) int
	createSchedulesFn         func(ctx context.Context, schedules []entity.PlanSchedule) error

	locked           bool
	createdPlans     []entity.KhatamPlan
	createdPauses    []entity.PlanPause
	deletedPauses    []string
	runningPauses    bool
	updatedPauses    []pauseUpdateCall
	pausedUntilCalls []*time.Time
	targetDate       time.Time
	deletedFrom      *time.Time
	deletedUntouched bool
	createdSchedules []entity.PlanSchedule
}

func (m *mockKhatamTx) CreatePlan(ctx context.Context, plan entity.KhatamPlan) (entity.KhatamPlan, error) {
	if m.createPlanFn != nil {
		return m.createPlanFn(ctx, plan)
	}

	m.createdPlans = append(m.createdPlans, plan)

	return plan, nil
}

func (m *mockKhatamTx) CreateSession(ctx context.Context, s entity.ReadingSession) (entity.ReadingSession, error) {
	if m.createSessionFn != nil {
		return m.createSessionFn(ctx, s)
	}
	return s, nil
}

func (m *mockKhatamTx) UpdateScheduleStatus(ctx context.Context, id string, st entity.ScheduleStatus) error {
	if m.updateStatusFn != nil {
		return m.updateStatusFn(ctx, id, st)
	}
	return nil
}

func (m *mockKhatamTx) UpdatePlanStatus(ctx context.Context, id string, st entity.PlanStatus) error {
	if m.updatePlanFn != nil {
		return m.updatePlanFn(ctx, id, st)
	}
	return nil
}

type mockRedisStore struct {
	store map[string]string
}

func newMockRedisStore() *mockRedisStore {
	return &mockRedisStore{store: make(map[string]string)}
}

func (m *mockRedisStore) Ping(ctx context.Context) error { return nil }

func (m *mockRedisStore) Get(ctx context.Context, key string) (string, bool, error) {
	val, ok := m.store[key]
	return val, ok, nil
}

func (m *mockRedisStore) Set(ctx context.Context, key string, value any, exp time.Duration) error {
	if str, ok := value.(string); ok {
		m.store[key] = str
	} else {
		m.store[key] = "1"
	}
	return nil
}

func (m *mockRedisStore) Exists(ctx context.Context, key string) (bool, error) {
	_, ok := m.store[key]
	return ok, nil
}

func (m *mockRedisStore) Incr(ctx context.Context, key string, exp time.Duration) (int64, error) {
	return 1, nil
}

func (m *mockRedisStore) Del(ctx context.Context, keys ...string) error {
	for _, k := range keys {
		delete(m.store, k)
	}
	return nil
}

func (m *mockRedisStore) DelPattern(ctx context.Context, pattern string) error {
	return nil
}

func (m *mockKhatamTx) CompletePlanWithStats(ctx context.Context, planID, userID string, completedAt time.Time, totalReadingSeconds, totalDays int) error {
	if m.completePlanWithStatsFn != nil {
		return m.completePlanWithStatsFn(ctx, planID, userID, completedAt, totalReadingSeconds, totalDays)
	}
	return nil
}

func (m *mockKhatamTx) LockPlan(ctx context.Context, planID string) error {
	if m.lockPlanFn != nil {
		return m.lockPlanFn(ctx, planID)
	}
	m.locked = true
	return nil
}

func (m *mockKhatamTx) CreatePause(ctx context.Context, pause entity.PlanPause) (entity.PlanPause, error) {
	if m.createPauseFn != nil {
		return m.createPauseFn(ctx, pause)
	}
	m.createdPauses = append(m.createdPauses, pause)
	return pause, nil
}

func (m *mockKhatamTx) UpdatePause(ctx context.Context, pauseID string, endDate time.Time, shiftDays int) error {
	if m.updatePauseFn != nil {
		return m.updatePauseFn(ctx, pauseID, endDate, shiftDays)
	}
	m.updatedPauses = append(m.updatedPauses, pauseUpdateCall{PauseID: pauseID, EndDate: endDate, ShiftDays: shiftDays})
	return nil
}

func (m *mockKhatamTx) DeletePause(ctx context.Context, pauseID string) error {
	if m.deletePauseFn != nil {
		return m.deletePauseFn(ctx, pauseID)
	}
	m.deletedPauses = append(m.deletedPauses, pauseID)
	return nil
}

func (m *mockKhatamTx) DeleteRunningPauses(ctx context.Context, planID string) error {
	if m.deleteRunningPausesFn != nil {
		return m.deleteRunningPausesFn(ctx, planID)
	}
	m.runningPauses = true
	return nil
}

func (m *mockKhatamTx) SetPausedUntil(ctx context.Context, planID string, pausedUntil *time.Time) error {
	if m.setPausedUntilFn != nil {
		return m.setPausedUntilFn(ctx, planID, pausedUntil)
	}
	m.pausedUntilCalls = append(m.pausedUntilCalls, pausedUntil)
	return nil
}

func (m *mockKhatamTx) UpdateTargetDate(ctx context.Context, planID string, targetDate time.Time) error {
	if m.updateTargetDateFn != nil {
		return m.updateTargetDateFn(ctx, planID, targetDate)
	}
	m.targetDate = targetDate
	return nil
}

func (m *mockKhatamTx) IncrementAdjustmentCount(ctx context.Context, planID string) error {
	if m.incrementAdjustmentFn != nil {
		return m.incrementAdjustmentFn(ctx, planID)
	}
	return nil
}

func (m *mockKhatamTx) RecordSmartRecovery(ctx context.Context, planID string) error {
	if m.recordSmartRecoveryFn != nil {
		return m.recordSmartRecoveryFn(ctx, planID)
	}
	return nil
}

func (m *mockKhatamTx) DeleteFutureSchedules(ctx context.Context, planID string, from time.Time) error {
	if m.deleteFutureFn != nil {
		return m.deleteFutureFn(ctx, planID, from)
	}
	m.deletedFrom = &from
	return nil
}

func (m *mockKhatamTx) DeleteUntouchedSchedulesInExcludedRanges(ctx context.Context, planID string) error {
	if m.deleteExcludedUntouchedFn != nil {
		return m.deleteExcludedUntouchedFn(ctx, planID)
	}
	return nil
}

func (m *mockKhatamTx) CreateExcludedRange(_ context.Context, excluded entity.ExcludedRange) error {
	m.excludedRanges = append(m.excludedRanges, excluded)
	return nil
}

func (m *mockKhatamTx) UpdateExcludedRange(_ context.Context, excluded entity.ExcludedRange) error {
	for i := range m.excludedRanges {
		if m.excludedRanges[i].ID == excluded.ID {
			m.excludedRanges[i] = excluded
			return nil
		}
	}
	m.excludedRanges = append(m.excludedRanges, excluded)
	return nil
}

func (m *mockKhatamTx) DeleteExcludedRange(_ context.Context, _ string, id string) error {
	kept := m.excludedRanges[:0]
	for _, r := range m.excludedRanges {
		if r.ID != id {
			kept = append(kept, r)
		}
	}
	m.excludedRanges = kept
	return nil
}

func (m *mockKhatamTx) DeleteUntouchedSchedulesInPauseRanges(ctx context.Context, planID string) error {
	if m.deleteUntouchedFn != nil {
		return m.deleteUntouchedFn(ctx, planID)
	}
	m.deletedUntouched = true
	return nil
}

func (m *mockKhatamTx) MaxDayNumber(ctx context.Context, planID string) (int, error) {
	if m.maxDayNumberFn != nil {
		return m.maxDayNumberFn(ctx, planID), nil
	}
	return 0, nil
}

func (m *mockKhatamTx) CreateSchedules(ctx context.Context, schedules []entity.PlanSchedule) error {
	if m.createSchedulesFn != nil {
		return m.createSchedulesFn(ctx, schedules)
	}
	m.createdSchedules = append(m.createdSchedules, schedules...)
	return nil
}

func (m *mockKhatamTx) RecordSessionRollup(ctx context.Context, userID string, activityDate time.Time, durationSeconds, pagesRead, versesRead int, windowKey string, pauseRanges analyticsentity.PauseRanges) error {
	if m.recordRollupFn != nil {
		return m.recordRollupFn(ctx, userID, activityDate, durationSeconds, pagesRead, versesRead, windowKey)
	}
	return nil
}

func (m *mockKhatamTx) RecordTargetMet(ctx context.Context, userID string, activityDate time.Time) error {
	if m.recordTargetMetFn != nil {
		return m.recordTargetMetFn(ctx, userID, activityDate)
	}
	return nil
}

func (m *mockScheduleRepo) FindReflectionByScheduleID(ctx context.Context, scheduleID string) (entity.ScheduleReflection, bool, error) {
	return entity.ScheduleReflection{}, false, nil
}

func (m *mockScheduleRepo) FindReflectionsByScheduleIDs(ctx context.Context, scheduleIDs []string) ([]entity.ScheduleReflection, error) {
	if m.findReflectionsFn != nil {
		return m.findReflectionsFn(ctx, scheduleIDs)
	}
	return nil, nil
}

func (m *mockScheduleRepo) FindSchedulesForRecap(ctx context.Context, userID string, startDate, endDate time.Time) ([]entity.RecapScheduleRow, error) {
	return nil, nil
}

func (m *mockScheduleRepo) FindSessionsForRecap(ctx context.Context, userID string, startDate, endDate time.Time) ([]entity.RecapSessionRow, error) {
	return nil, nil
}

func (m *mockKhatamTx) CreateReflection(ctx context.Context, ref entity.ScheduleReflection) (entity.ScheduleReflection, error) {
	return ref, nil
}
