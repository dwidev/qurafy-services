package usecase

import (
	"context"
	"strings"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/internal/khatam/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/database"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/timeutil"
)

type mockTierProvider struct {
	tier entitlement.Tier
}

func (m mockTierProvider) Tier(context.Context, string) (entitlement.Tier, error) {
	return m.tier, nil
}

type pauseFixture struct {
	svc       *Service
	ktx       *mockKhatamTx
	cache     *mockRedisStore
	plan      entity.KhatamPlan
	planRepo  *mockPlanRepo
	updatedAt *time.Time
}

// newPauseFixture wires a plan owned by user-1 with a controllable pause history.
func newPauseFixture(t *testing.T, plan entity.KhatamPlan, setup func(*pauseFixture)) *pauseFixture {
	t.Helper()

	fixture := &pauseFixture{plan: plan, cache: newMockRedisStore()}
	fixture.ktx = &mockKhatamTx{
		maxDayNumberFn: func(context.Context, string) int { return 0 },
	}

	fixture.planRepo = &mockPlanRepo{
		findByIDFn: func(context.Context, string) (entity.KhatamPlan, bool, error) {
			return fixture.plan, true, nil
		},
		countPausesFn: func(context.Context, string) (int, error) { return 0, nil },
		sumShiftFn:    func(context.Context, string) (int, error) { return 0, nil },
	}

	scheduleRepo := &mockScheduleRepo{
		findTodayFn: func(context.Context, string, time.Time) (entity.PlanSchedule, bool, error) {
			return entity.PlanSchedule{}, false, nil
		},
		findByPlanIDFn: func(context.Context, string) ([]entity.PlanSchedule, error) { return nil, nil },
	}

	if setup != nil {
		setup(fixture)
	}

	// Mirror the writes back into reads, the way the database would, so the
	// response reflects the pause that was just stored.
	if fixture.planRepo.pausesFn == nil {
		fixture.planRepo.pausesFn = func(context.Context, string) ([]entity.PlanPause, error) {
			return fixture.livePauses(), nil
		}
	}

	if fixture.planRepo.latestPauseFn == nil {
		fixture.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			live := fixture.livePauses()
			if len(live) == 0 {
				return entity.PlanPause{}, false, nil
			}

			return live[len(live)-1], true, nil
		}
	}

	baseFind := fixture.planRepo.findByIDFn
	fixture.planRepo.findByIDFn = func(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
		plan, ok, err := baseFind(ctx, id)
		if err != nil || !ok {
			return plan, ok, err
		}

		if len(fixture.ktx.pausedUntilCalls) > 0 {
			last := fixture.ktx.pausedUntilCalls[len(fixture.ktx.pausedUntilCalls)-1]
			plan.IsPaused = last != nil
			plan.PausedUntil = last
		}

		return plan, true, nil
	}

	fixture.svc = New(fixture.planRepo, scheduleRepo, nil, &mockTxBeginner{}, fixture.cache)
	fixture.svc.newTx = func(database.Tx) repository.KhatamTx { return fixture.ktx }

	// Mirror deletes the way the database would, so a pause dropped by a resume
	// no longer shows up as the latest row on a retry.
	if fixture.ktx.deletePauseFn == nil {
		fixture.ktx.deletePauseFn = func(_ context.Context, pauseID string) error {
			fixture.ktx.deletedPauses = append(fixture.ktx.deletedPauses, pauseID)
			return nil
		}
	}

	// Mirror the bulk cancel the way the database would: every unclosed
	// (zero-shift) pause the fixture created is removed.
	if fixture.ktx.deleteRunningPausesFn == nil {
		fixture.ktx.deleteRunningPausesFn = func(_ context.Context, _ string) error {
			fixture.ktx.runningPauses = true
			return nil
		}
	}

	return fixture
}

// livePauses is the pause history as the database would see it: created rows minus
// the ones a resume cancelled. Updates are mirrored too, so a truncated pause
// reports the end date that was actually written.
func (f *pauseFixture) livePauses() []entity.PlanPause {
	deleted := make(map[string]bool, len(f.ktx.deletedPauses))
	for _, id := range f.ktx.deletedPauses {
		deleted[id] = true
	}

	live := make([]entity.PlanPause, 0, len(f.ktx.createdPauses))
	for _, pause := range f.ktx.createdPauses {
		if deleted[pause.ID] {
			continue
		}

		for _, updated := range f.ktx.updatedPauses {
			if updated.PauseID == pause.ID {
				pause.EndDate = updated.EndDate
				pause.ShiftDays = updated.ShiftDays
			}
		}

		// A truncated tail row now carries shift_days > 0, so it survives the
		// bulk running-pause delete the way the database would.
		if f.ktx.runningPauses && pause.ShiftDays == 0 {
			continue
		}

		live = append(live, pause)
	}

	return live
}

func activePlan() entity.KhatamPlan {
	today := timeutil.Today()

	return entity.KhatamPlan{
		ID:            "plan-1",
		UserID:        "user-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		StartDate:     today.AddDate(0, 0, -5),
		TargetDate:    today.AddDate(0, 0, 25),
		Status:        entity.PlanStatusActive,
	}
}

func appErrCode(t *testing.T, err error) string {
	t.Helper()

	if err == nil {
		t.Fatal("expected an error, got nil")
	}

	return apperror.As(err).Code
}

func TestPause_RequiresEndDate(t *testing.T) {
	fixture := newPauseFixture(t, activePlan(), nil)

	_, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID: "plan-1",
		UserID: "user-1",
	})

	if code := appErrCode(t, err); code != "PAUSE_END_DATE_REQUIRED" {
		t.Errorf("expected PAUSE_END_DATE_REQUIRED, got %s", code)
	}
}

func TestPause_RejectsPlanNotOwnedByUser(t *testing.T) {
	fixture := newPauseFixture(t, activePlan(), nil)

	_, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:  "plan-1",
		UserID:  "someone-else",
		EndDate: timeutil.Today().AddDate(0, 0, 1),
	})

	if code := appErrCode(t, err); code != "KHATAM_PLAN_NOT_FOUND" {
		t.Errorf("expected KHATAM_PLAN_NOT_FOUND, got %s", code)
	}
}

func TestPause_RejectsInactivePlan(t *testing.T) {
	plan := activePlan()
	plan.Status = entity.PlanStatusCancelled

	fixture := newPauseFixture(t, plan, nil)

	_, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:  "plan-1",
		UserID:  "user-1",
		EndDate: timeutil.Today().AddDate(0, 0, 1),
	})

	if code := appErrCode(t, err); code != "KHATAM_PLAN_NOT_ACTIVE" {
		t.Errorf("expected KHATAM_PLAN_NOT_ACTIVE, got %s", code)
	}
}

func TestPause_CreatesPauseAndReportsProjection(t *testing.T) {
	fixture := newPauseFixture(t, activePlan(), nil)
	today := timeutil.Today()

	result, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:  "plan-1",
		UserID:  "user-1",
		EndDate: today.AddDate(0, 0, 2),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(fixture.ktx.createdPauses) != 1 {
		t.Fatalf("expected 1 pause row, got %d", len(fixture.ktx.createdPauses))
	}

	created := fixture.ktx.createdPauses[0]
	if !created.StartDate.Equal(today) {
		t.Errorf("expected pause to start today %v, got %v", today, created.StartDate)
	}

	if !created.EndDate.Equal(today.AddDate(0, 0, 2)) {
		t.Errorf("expected pause to end in 2 days, got %v", created.EndDate)
	}

	if len(fixture.ktx.pausedUntilCalls) != 1 || fixture.ktx.pausedUntilCalls[0] == nil {
		t.Fatal("expected the plan to be marked paused")
	}

	if !result.Plan.IsPaused {
		t.Error("expected the response plan to be paused")
	}

	// BR-PAUSE-12: the user is told the target will move before it does.
	if result.Projection.ShiftDays != 3 {
		t.Errorf("expected a projected shift of 3 days, got %d", result.Projection.ShiftDays)
	}

	expectedTarget := timeutil.DateOnly(result.Plan.TargetDate).AddDate(0, 0, 3)
	if !result.Projection.ProjectedTargetDate.Equal(expectedTarget) {
		t.Errorf("expected projected target %v, got %v", expectedTarget, result.Projection.ProjectedTargetDate)
	}
}

func TestPause_StartsTomorrowWhenTodayIsCompleted(t *testing.T) {
	completed := entity.ScheduleStatusCompleted
	plan := activePlan()
	today := timeutil.Today()

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.findByIDFn = func(context.Context, string) (entity.KhatamPlan, bool, error) {
			return f.plan, true, nil
		}
	})

	fixture.svc.schedules = &mockScheduleRepo{
		findTodayFn: func(context.Context, string, time.Time) (entity.PlanSchedule, bool, error) {
			return entity.PlanSchedule{ID: "sch-today", Status: &completed}, true, nil
		},
		findByPlanIDFn: func(context.Context, string) ([]entity.PlanSchedule, error) { return nil, nil },
	}

	_, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:  "plan-1",
		UserID:  "user-1",
		EndDate: today.AddDate(0, 0, 1),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	created := fixture.ktx.createdPauses[0]
	if !created.StartDate.Equal(today.AddDate(0, 0, 1)) {
		t.Errorf("expected the pause to start tomorrow, got %v", created.StartDate)
	}
}

// extendCase describes one extension scenario: a running pause exists, and the
// reader extends it. todayCompleted controls whether today's schedule is already
// done (which would push a fresh pause to tomorrow, but must not affect an
// extension, which always appends after the previous end date).
type extendCase struct {
	name           string
	todayCompleted bool
	runningStart   time.Time // start of the running pause
	runningEnd     time.Time // end of the running pause
	extendTo       time.Time // the new end date
	wantExtStart   time.Time // expected extension start (runningEnd + 1)
	wantExtDays    int       // expected inclusive span of the extension
}

// TestPause_ExtendsAcrossConditions covers extension regardless of whether today's
// reading is done and whether the extension happens on the same day or a later day.
func TestPause_ExtendsAcrossConditions(t *testing.T) {
	today := timeutil.Today()

	cases := []extendCase{
		{
			name:           "already read today, pause starts tomorrow, extend same day",
			todayCompleted: true,
			runningStart:   today.AddDate(0, 0, 1),
			runningEnd:     today.AddDate(0, 0, 3),
			extendTo:       today.AddDate(0, 0, 7),
			wantExtStart:   today.AddDate(0, 0, 4),
			wantExtDays:    4,
		},
		{
			name:           "not read today, pause starts today, extend same day",
			todayCompleted: false,
			runningStart:   today,
			runningEnd:     today.AddDate(0, 0, 3),
			extendTo:       today.AddDate(0, 0, 7),
			wantExtStart:   today.AddDate(0, 0, 4),
			wantExtDays:    4,
		},
		{
			name:           "pause already running, extend the next day",
			todayCompleted: false,
			runningStart:   today.AddDate(0, 0, -2),
			runningEnd:     today.AddDate(0, 0, 3),
			extendTo:       today.AddDate(0, 0, 7),
			wantExtStart:   today.AddDate(0, 0, 4),
			wantExtDays:    4,
		},
		{
			name:           "already read next day, extend a running pause",
			todayCompleted: true,
			runningStart:   today.AddDate(0, 0, -2),
			runningEnd:     today.AddDate(0, 0, 3),
			extendTo:       today.AddDate(0, 0, 7),
			wantExtStart:   today.AddDate(0, 0, 4),
			wantExtDays:    4,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			plan := activePlan()
			plan.IsPaused = true
			pausedUntil := c.runningEnd
			plan.PausedUntil = &pausedUntil

			latest := entity.PlanPause{
				ID:        "pause-1",
				PlanID:    "plan-1",
				Sequence:  1,
				StartDate: c.runningStart,
				EndDate:   c.runningEnd,
				ShiftDays: 0,
			}

			fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
				f.ktx.createdPauses = []entity.PlanPause{latest}
				f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
					return latest, true, nil
				}
				f.planRepo.pausesFn = func(context.Context, string) ([]entity.PlanPause, error) {
					return f.livePauses(), nil
				}
			})

			// If today is completed, a fresh pause would start tomorrow; the
			// extension must ignore that and still append after the running end.
			if c.todayCompleted {
				completed := entity.ScheduleStatusCompleted
				fixture.svc.schedules = &mockScheduleRepo{
					findTodayFn: func(context.Context, string, time.Time) (entity.PlanSchedule, bool, error) {
						return entity.PlanSchedule{ID: "sch-today", Status: &completed}, true, nil
					},
					findByPlanIDFn: func(context.Context, string) ([]entity.PlanSchedule, error) { return nil, nil },
				}
			}

			result, err := fixture.svc.Pause(context.Background(), PauseInput{
				PlanID:  "plan-1",
				UserID:  "user-1",
				EndDate: c.extendTo,
			})
			if err != nil {
				t.Fatalf("extension must succeed, got %v", err)
			}

			// Find the extension row (the one that is not the running pause).
			var extended *entity.PlanPause
			for i := range fixture.ktx.createdPauses {
				if fixture.ktx.createdPauses[i].ID != "pause-1" {
					extended = &fixture.ktx.createdPauses[i]
				}
			}
			if extended == nil {
				t.Fatal("expected an extension row to be created")
			}
			if !extended.StartDate.Equal(c.wantExtStart) {
				t.Errorf("extension start: got %v, want %v", extended.StartDate, c.wantExtStart)
			}
			if !extended.EndDate.Equal(c.extendTo) {
				t.Errorf("extension end: got %v, want %v", extended.EndDate, c.extendTo)
			}
			if got := timeutil.DaysInclusive(extended.StartDate, extended.EndDate); got != c.wantExtDays {
				t.Errorf("extension span: got %d days, want %d", got, c.wantExtDays)
			}

			if result.Projection.ShiftDays == 0 {
				t.Error("expected a projected shift for the combined pause")
			}
		})
	}
}

func TestPause_RejectsDurationBeyondFreeTier(t *testing.T) {
	fixture := newPauseFixture(t, activePlan(), nil)
	today := timeutil.Today()

	// Free allows at most 5 days per pause; 6 days (today + 5) is one over.
	_, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:  "plan-1",
		UserID:  "user-1",
		EndDate: today.AddDate(0, 0, 5),
	})

	if code := appErrCode(t, err); code != "PAUSE_DURATION_EXCEEDED" {
		t.Errorf("expected PAUSE_DURATION_EXCEEDED, got %s", code)
	}
}

func TestPause_AcceptsFiveDayPauseOnFreeTier(t *testing.T) {
	fixture := newPauseFixture(t, activePlan(), nil)
	today := timeutil.Today()

	// Today + 4 is a 5-day inclusive pause, the Free ceiling.
	result, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:  "plan-1",
		UserID:  "user-1",
		EndDate: today.AddDate(0, 0, 4),
	})
	if err != nil {
		t.Fatalf("a 5-day pause must be allowed on Free, got %v", err)
	}

	if result.Projection.ShiftDays != 5 {
		t.Errorf("expected a projected shift of 5 days, got %d", result.Projection.ShiftDays)
	}
}

func TestPause_RejectsThirdPauseOnFreeTier(t *testing.T) {
	fixture := newPauseFixture(t, activePlan(), func(f *pauseFixture) {
		f.planRepo.countPausesFn = func(context.Context, string) (int, error) { return 2, nil }
	})

	_, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:  "plan-1",
		UserID:  "user-1",
		EndDate: timeutil.Today().AddDate(0, 0, 1),
	})

	if code := appErrCode(t, err); code != "PAUSE_COUNT_EXCEEDED" {
		t.Errorf("expected PAUSE_COUNT_EXCEEDED, got %s", code)
	}
}

// Phase 3.2: Pro pause limits are unmetered (0 skips every product check).
func TestPause_ProTierIsUnmetered(t *testing.T) {
	fixture := newPauseFixture(t, activePlan(), func(f *pauseFixture) {
		f.planRepo.countPausesFn = func(context.Context, string) (int, error) { return 10, nil }
		f.planRepo.sumShiftFn = func(context.Context, string) (int, error) { return 500, nil }
	})

	fixture.svc.WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	result, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:  "plan-1",
		UserID:  "user-1",
		EndDate: timeutil.Today().AddDate(0, 0, 30),
	})
	if err != nil {
		t.Fatalf("Pro pause beyond old Free caps must succeed, got %v", err)
	}

	if result.Projection.ShiftDays != 31 {
		t.Errorf("expected a projected shift of 31 days, got %d", result.Projection.ShiftDays)
	}
}

// Phase 3.2: Pro still honours logical date validation for every tier.
func TestPause_ProTierStillRejectsPastEndDate(t *testing.T) {
	fixture := newPauseFixture(t, activePlan(), nil)
	fixture.svc.WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	_, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:  "plan-1",
		UserID:  "user-1",
		EndDate: timeutil.Today().AddDate(0, 0, -1),
	})

	if code := appErrCode(t, err); code != "PAUSE_RANGE_INVALID" {
		t.Errorf("expected PAUSE_RANGE_INVALID for past end date, got %s", code)
	}
}

// Phase 3.2 (MR-11/MR-12): downgrade never cancels a running pause. Free caps
// apply only to the next Pause action, so Resume works without a tier check.
func TestResume_RunningPauseSurvivesDowngrade(t *testing.T) {
	today := timeutil.Today()
	pausedUntil := today.AddDate(0, 0, 30)

	plan := activePlan()
	plan.IsPaused = true
	plan.PausedUntil = &pausedUntil

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return entity.PlanPause{ID: "pause-1", PlanID: "plan-1", Sequence: 1, StartDate: today.AddDate(0, 0, -30), EndDate: pausedUntil}, true, nil
		}
		f.planRepo.pausesFn = func(context.Context, string) ([]entity.PlanPause, error) {
			return []entity.PlanPause{{ID: "pause-1", PlanID: "plan-1", Sequence: 1, StartDate: today.AddDate(0, 0, -30), EndDate: today, ShiftDays: 31}}, nil
		}
	})

	// The tier provider stays at its default (Free): a long Pro pause created
	// before the downgrade must still resume cleanly.
	fixture.svc.schedules = &mockScheduleRepo{
		findLastCompFn: func(context.Context, string) (entity.PlanSchedule, bool, error) {
			return entity.PlanSchedule{
				ID: "sch-past", PlanID: "plan-1",
				StartPosition: entity.ReadingPosition{Surah: 2, Verse: 1},
				EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 50},
			}, true, nil
		},
		findByPlanIDFn: func(context.Context, string) ([]entity.PlanSchedule, error) { return nil, nil },
		findTodayFn: func(context.Context, string, time.Time) (entity.PlanSchedule, bool, error) {
			return entity.PlanSchedule{}, false, nil
		},
	}

	result, err := fixture.svc.Resume(context.Background(), "plan-1", "user-1", "")
	if err != nil {
		t.Fatalf("resume of a pre-downgrade Pro pause must succeed on Free, got %v", err)
	}

	if result.Plan.IsPaused {
		t.Error("expected the plan to be resumed")
	}
}

// BR-PAUSE-6: extending a running pause is a new pause row, contiguous with the previous one.
func TestPause_ExtensionIsContiguousAndCountsAsNewPause(t *testing.T) {
	pausedUntil := timeutil.Today().AddDate(0, 0, 2)
	previous := entity.PlanPause{
		ID:        "pause-1",
		PlanID:    "plan-1",
		Sequence:  1,
		StartDate: timeutil.Today(),
		EndDate:   pausedUntil,
	}

	plan := activePlan()
	plan.IsPaused = true
	plan.PausedUntil = &pausedUntil

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.countPausesFn = func(context.Context, string) (int, error) { return 1, nil }
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return previous, true, nil
		}
		f.planRepo.pausesFn = func(context.Context, string) ([]entity.PlanPause, error) {
			return []entity.PlanPause{previous}, nil
		}
	})

	_, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:  "plan-1",
		UserID:  "user-1",
		EndDate: pausedUntil.AddDate(0, 0, 3),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	created := fixture.ktx.createdPauses[0]
	expectedStart := previous.EndDate.AddDate(0, 0, 1)
	if !created.StartDate.Equal(expectedStart) {
		t.Errorf("expected the extension to start at %v, got %v", expectedStart, created.StartDate)
	}
}

// BR-CORE-8: a repeated request must not consume another pause slot.
func TestPause_RepeatedRequestIDDoesNotCreateSecondPause(t *testing.T) {
	fixture := newPauseFixture(t, activePlan(), func(f *pauseFixture) {
		f.planRepo.pausesFn = func(context.Context, string) ([]entity.PlanPause, error) {
			return []entity.PlanPause{{
				ID:        "pause-1",
				PlanID:    "plan-1",
				Sequence:  1,
				StartDate: timeutil.Today(),
				EndDate:   timeutil.Today().AddDate(0, 0, 2),
			}}, nil
		}
	})

	input := PauseInput{
		PlanID:    "plan-1",
		UserID:    "user-1",
		EndDate:   timeutil.Today().AddDate(0, 0, 2),
		RequestID: "req-pause-1",
	}

	if _, err := fixture.svc.Pause(context.Background(), input); err != nil {
		t.Fatalf("unexpected error on first pause: %v", err)
	}

	if _, err := fixture.svc.Pause(context.Background(), input); err != nil {
		t.Fatalf("unexpected error on repeated pause: %v", err)
	}

	if len(fixture.ktx.createdPauses) != 1 {
		t.Errorf("expected exactly 1 pause row, got %d", len(fixture.ktx.createdPauses))
	}
}

func TestResume_RejectsPlanThatIsNotPaused(t *testing.T) {
	fixture := newPauseFixture(t, activePlan(), nil)

	_, err := fixture.svc.Resume(context.Background(), "plan-1", "user-1", "")

	if code := appErrCode(t, err); code != "PLAN_NOT_PAUSED" {
		t.Errorf("expected PLAN_NOT_PAUSED, got %s", code)
	}
}

// BR-PAUSE-3: resume continues from the last recorded reading position, and the
// target moves only by the days actually paused.
func TestResume_ShiftsTargetByActualPausedDays(t *testing.T) {
	today := timeutil.Today()
	pausedUntil := today.AddDate(0, 0, 9)
	startDate := today.AddDate(0, 0, -5)
	oldTarget := today.AddDate(0, 0, 25)

	plan := entity.KhatamPlan{
		ID:            "plan-1",
		UserID:        "user-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		StartDate:     startDate,
		TargetDate:    oldTarget,
		Status:        entity.PlanStatusActive,
		IsPaused:      true,
		PausedUntil:   &pausedUntil,
	}

	lastCompleted := entity.PlanSchedule{
		ID:            "sch-5",
		PlanID:        "plan-1",
		DayNumber:     5,
		ScheduledDate: today.AddDate(0, 0, -1),
		StartPosition: entity.ReadingPosition{Surah: 2, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 50},
	}

	// Paused 4 days ago, so 4 days of the pause have actually elapsed before the
	// resume day (today is a reading day, not a paused one).
	pauseStart := today.AddDate(0, 0, -4)

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return entity.PlanPause{ID: "pause-1", PlanID: "plan-1", Sequence: 1, StartDate: pauseStart, EndDate: pausedUntil}, true, nil
		}
		f.planRepo.pausesFn = func(context.Context, string) ([]entity.PlanPause, error) {
			return []entity.PlanPause{{ID: "pause-1", PlanID: "plan-1", Sequence: 1, StartDate: pauseStart, EndDate: today, ShiftDays: 5}}, nil
		}
	})

	fixture.svc.schedules = &mockScheduleRepo{
		findLastCompFn: func(context.Context, string) (entity.PlanSchedule, bool, error) {
			return lastCompleted, true, nil
		},
		findByPlanIDFn: func(context.Context, string) ([]entity.PlanSchedule, error) {
			return []entity.PlanSchedule{lastCompleted}, nil
		},
		findTodayFn: func(context.Context, string, time.Time) (entity.PlanSchedule, bool, error) {
			return entity.PlanSchedule{}, false, nil
		},
	}

	result, err := fixture.svc.Resume(context.Background(), "plan-1", "user-1", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Shift.ShiftDays != 4 {
		t.Errorf("expected 4 paused days (resume day excluded), got %d", result.Shift.ShiftDays)
	}

	expectedTarget := timeutil.DateOnly(oldTarget).AddDate(0, 0, 4)
	if !result.Shift.NewTargetDate.Equal(expectedTarget) {
		t.Errorf("expected new target %v, got %v", expectedTarget, result.Shift.NewTargetDate)
	}

	if result.Shift.ResumedFrom.Surah != 2 || result.Shift.ResumedFrom.Verse != 51 {
		t.Errorf("expected resume from 2:51, got %d:%d", result.Shift.ResumedFrom.Surah, result.Shift.ResumedFrom.Verse)
	}

	// BR-PAUSE-1: only untouched rows inside the pause window are dropped.
	if !fixture.ktx.deletedUntouched {
		t.Error("expected untouched pause-window rows to be cleared")
	}

	if fixture.ktx.pausedUntilCalls[len(fixture.ktx.pausedUntilCalls)-1] != nil {
		t.Error("expected the pause marker to be cleared on resume")
	}
}

// BR-PAUSE-8: reading during a pause still counts, so a touched row is never dropped.
func TestResume_KeepsTouchedPauseRows(t *testing.T) {
	today := timeutil.Today()
	pausedUntil := today.AddDate(0, 0, 3)
	plan := activePlan()
	plan.IsPaused = true
	plan.PausedUntil = &pausedUntil

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return entity.PlanPause{ID: "pause-1", StartDate: today.AddDate(0, 0, -1), EndDate: pausedUntil}, true, nil
		}
	})

	fixture.svc.schedules = &mockScheduleRepo{
		findByPlanIDFn: func(context.Context, string) ([]entity.PlanSchedule, error) { return nil, nil },
		lastKeptFn: func(context.Context, string) (time.Time, bool, error) {
			return today.AddDate(0, 0, 1), true, nil
		},
	}

	result, err := fixture.svc.Resume(context.Background(), "plan-1", "user-1", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// The rebuilt schedule must not cover a day that already carries reading history.
	if len(result.Schedules) > 0 && !result.Schedules[0].ScheduledDate.After(today.AddDate(0, 0, 1)) {
		t.Errorf("expected the rebuild to start after the last kept row, got %v", result.Schedules[0].ScheduledDate)
	}
}

// The lazy resume runs on a read path once the pause end date has passed.
func TestResumeIfExpired_ResumesWhenEndDatePassed(t *testing.T) {
	today := timeutil.Today()
	expired := today.AddDate(0, 0, -1)

	plan := activePlan()
	plan.IsPaused = true
	plan.PausedUntil = &expired

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return entity.PlanPause{ID: "pause-1", StartDate: expired.AddDate(0, 0, -2), EndDate: expired}, true, nil
		}
	})

	_, resumed, err := fixture.svc.ResumeIfExpired(context.Background(), plan)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !resumed {
		t.Fatal("expected the plan to be resumed lazily")
	}

	if len(fixture.ktx.createdSchedules) == 0 {
		t.Error("expected the schedule to be rebuilt")
	}
}

func TestResumeIfExpired_SkipsWhileStillPaused(t *testing.T) {
	today := timeutil.Today()

	for _, tc := range []struct {
		name        string
		pausedUntil time.Time
	}{
		{name: "future end date", pausedUntil: today.AddDate(0, 0, 3)},
		{name: "today is the last paused day", pausedUntil: today},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := activePlan()
			plan.IsPaused = true
			until := tc.pausedUntil
			plan.PausedUntil = &until

			fixture := newPauseFixture(t, plan, nil)

			_, resumed, err := fixture.svc.ResumeIfExpired(context.Background(), plan)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if resumed {
				t.Errorf("%s: expected a running pause to be left alone", tc.name)
			}
		})
	}
}

// BR-PAUSE-10: cancelling a paused plan works and closes the running pause.
func TestCancel_ClosesRunningPause(t *testing.T) {
	today := timeutil.Today()
	pausedUntil := today.AddDate(0, 0, 5)

	plan := activePlan()
	plan.IsPaused = true
	plan.PausedUntil = &pausedUntil

	var truncatedShift int
	var truncatedEnd time.Time

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return entity.PlanPause{ID: "pause-1", StartDate: today.AddDate(0, 0, -2), EndDate: pausedUntil}, true, nil
		}
		f.planRepo.updatePauseFn = func(_ context.Context, _ string, endDate time.Time, shiftDays int) error {
			truncatedEnd = endDate
			truncatedShift = shiftDays
			return nil
		}
	})

	if err := fixture.svc.Cancel(context.Background(), "plan-1", "user-1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !truncatedEnd.Equal(today) {
		t.Errorf("expected the pause to be closed at today %v, got %v", today, truncatedEnd)
	}

	if truncatedShift != 3 {
		t.Errorf("expected 3 paused days, got %d", truncatedShift)
	}

	if got := fixture.ktx.pausedUntilCalls[len(fixture.ktx.pausedUntilCalls)-1]; got != nil {
		t.Error("expected the pause marker to be cleared on cancel")
	}
}

// BR-PAUSE-7: a paused day neither breaks the streak nor extends it.
func TestComputeStreakFromRows_SkipsPausedDays(t *testing.T) {
	today := timeutil.Today()

	statusCompleted := entity.ScheduleStatusCompleted
	statusPaused := entity.ScheduleStatusPaused
	statusToday := entity.ScheduleStatusToday

	rows := []entity.ScheduleConsistency{
		{DayNumber: 1, ScheduledDate: today.AddDate(0, 0, -4), Status: &statusCompleted},
		{DayNumber: 2, ScheduledDate: today.AddDate(0, 0, -3), Status: &statusPaused},
		{DayNumber: 3, ScheduledDate: today.AddDate(0, 0, -2), Status: &statusPaused},
		{DayNumber: 4, ScheduledDate: today.AddDate(0, 0, -1), Status: &statusCompleted},
		{DayNumber: 5, ScheduledDate: today, Status: &statusToday},
	}

	if streak := computeStreakFromRows(rows); streak != 2 {
		t.Errorf("expected a frozen streak of 2, got %d", streak)
	}
}

func TestPause_StoresReasonCodeAndNote(t *testing.T) {
	fixture := newPauseFixture(t, activePlan(), nil)
	today := timeutil.Today()

	reason := entity.PauseReasonSick
	note := "  demam tiga hari  "

	_, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:     "plan-1",
		UserID:     "user-1",
		EndDate:    today.AddDate(0, 0, 2),
		ReasonCode: &reason,
		ReasonNote: &note,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	created := fixture.ktx.createdPauses[0]
	if created.ReasonCode == nil || *created.ReasonCode != entity.PauseReasonSick {
		t.Fatalf("expected reason code sick, got %v", created.ReasonCode)
	}

	if created.ReasonNote == nil || *created.ReasonNote != "demam tiga hari" {
		t.Errorf("expected the note to be trimmed and stored, got %v", created.ReasonNote)
	}
}

// The reason is a courtesy, not a gate: pausing without one still works.
func TestPause_ReasonIsOptional(t *testing.T) {
	fixture := newPauseFixture(t, activePlan(), nil)

	_, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:  "plan-1",
		UserID:  "user-1",
		EndDate: timeutil.Today().AddDate(0, 0, 2),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if fixture.ktx.createdPauses[0].ReasonCode != nil {
		t.Error("expected no reason code")
	}
}

func TestPause_RejectsUnknownReasonCode(t *testing.T) {
	fixture := newPauseFixture(t, activePlan(), nil)
	reason := entity.PauseReason("holiday")

	_, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:     "plan-1",
		UserID:     "user-1",
		EndDate:    timeutil.Today().AddDate(0, 0, 2),
		ReasonCode: &reason,
	})

	if code := appErrCode(t, err); code != "PAUSE_REASON_INVALID" {
		t.Errorf("expected PAUSE_REASON_INVALID, got %s", code)
	}
}

func TestPause_RejectsNoteWithoutReasonCode(t *testing.T) {
	fixture := newPauseFixture(t, activePlan(), nil)
	note := "sedang di luar kota"

	_, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:     "plan-1",
		UserID:     "user-1",
		EndDate:    timeutil.Today().AddDate(0, 0, 2),
		ReasonNote: &note,
	})

	if code := appErrCode(t, err); code != "PAUSE_REASON_INVALID" {
		t.Errorf("expected PAUSE_REASON_INVALID, got %s", code)
	}
}

func TestPause_RejectsOverlongNote(t *testing.T) {
	fixture := newPauseFixture(t, activePlan(), nil)
	reason := entity.PauseReasonOther
	note := strings.Repeat("a", entity.MaxPauseReasonNoteLength+1)

	_, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:     "plan-1",
		UserID:     "user-1",
		EndDate:    timeutil.Today().AddDate(0, 0, 2),
		ReasonCode: &reason,
		ReasonNote: &note,
	})

	if code := appErrCode(t, err); code != "PAUSE_REASON_NOTE_TOO_LONG" {
		t.Errorf("expected PAUSE_REASON_NOTE_TOO_LONG, got %s", code)
	}
}

func TestPause_RejectsBlankNoteAsEmpty(t *testing.T) {
	fixture := newPauseFixture(t, activePlan(), nil)
	reason := entity.PauseReasonTravel
	note := "   "

	_, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:     "plan-1",
		UserID:     "user-1",
		EndDate:    timeutil.Today().AddDate(0, 0, 2),
		ReasonCode: &reason,
		ReasonNote: &note,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if fixture.ktx.createdPauses[0].ReasonNote != nil {
		t.Error("expected a blank note to be stored as empty")
	}
}

// Every chip in the app must be accepted by the server, one to one.
func TestPause_AcceptsEveryReasonChip(t *testing.T) {
	chips := []entity.PauseReason{
		entity.PauseReasonSick,
		entity.PauseReasonTravel,
		entity.PauseReasonWork,
		entity.PauseReasonMenstruation,
		entity.PauseReasonFamily,
		entity.PauseReasonRest,
		entity.PauseReasonOther,
	}

	for _, chip := range chips {
		t.Run(string(chip), func(t *testing.T) {
			fixture := newPauseFixture(t, activePlan(), nil)
			reason := chip

			_, err := fixture.svc.Pause(context.Background(), PauseInput{
				PlanID:     "plan-1",
				UserID:     "user-1",
				EndDate:    timeutil.Today().AddDate(0, 0, 2),
				ReasonCode: &reason,
			})
			if err != nil {
				t.Fatalf("unexpected error for chip %s: %v", chip, err)
			}

			stored := fixture.ktx.createdPauses[0].ReasonCode
			if stored == nil || *stored != chip {
				t.Errorf("expected stored reason %s, got %v", chip, stored)
			}
		})
	}
}

// A retry that arrives after the first attempt succeeded must not spend a second
// pause slot, even when mobile sends no requestId at all.
func TestPause_DerivedKeyDedupesRetryWithoutRequestID(t *testing.T) {
	fixture := newPauseFixture(t, activePlan(), nil)
	input := PauseInput{
		PlanID:  "plan-1",
		UserID:  "user-1",
		EndDate: timeutil.Today().AddDate(0, 0, 2),
	}

	if _, err := fixture.svc.Pause(context.Background(), input); err != nil {
		t.Fatalf("unexpected error on first pause: %v", err)
	}

	if _, err := fixture.svc.Pause(context.Background(), input); err != nil {
		t.Fatalf("unexpected error on retry: %v", err)
	}

	if len(fixture.ktx.createdPauses) != 1 {
		t.Errorf("expected exactly 1 pause row after a retry, got %d", len(fixture.ktx.createdPauses))
	}
}

// After a resume, the same pause request is a new action, not a replay.
func TestPause_DerivedKeyAllowsPauseAgainAfterResume(t *testing.T) {
	fixture := newPauseFixture(t, activePlan(), nil)
	today := timeutil.Today()

	input := PauseInput{
		PlanID:  "plan-1",
		UserID:  "user-1",
		EndDate: today.AddDate(0, 0, 2),
	}

	if _, err := fixture.svc.Pause(context.Background(), input); err != nil {
		t.Fatalf("unexpected error on first pause: %v", err)
	}

	// Resume clears the marker, so the plan no longer holds that pause.
	cleared := (*time.Time)(nil)
	fixture.ktx.pausedUntilCalls = append(fixture.ktx.pausedUntilCalls, cleared)

	if _, err := fixture.svc.Pause(context.Background(), input); err != nil {
		t.Fatalf("unexpected error on second pause: %v", err)
	}

	if len(fixture.ktx.createdPauses) != 2 {
		t.Errorf("expected a new pause row after resume, got %d rows", len(fixture.ktx.createdPauses))
	}
}

// A deliberate extension carries a different end date, so it is never mistaken for
// a replay of the pause it extends.
func TestPause_DerivedKeyKeepsExtensionSeparate(t *testing.T) {
	fixture := newPauseFixture(t, activePlan(), nil)
	today := timeutil.Today()

	if _, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:  "plan-1",
		UserID:  "user-1",
		EndDate: today.AddDate(0, 0, 2),
	}); err != nil {
		t.Fatalf("unexpected error on first pause: %v", err)
	}

	if _, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:  "plan-1",
		UserID:  "user-1",
		EndDate: today.AddDate(0, 0, 3),
	}); err != nil {
		t.Fatalf("unexpected error on extension: %v", err)
	}

	if len(fixture.ktx.createdPauses) != 2 {
		t.Errorf("expected the extension to create its own row, got %d rows", len(fixture.ktx.createdPauses))
	}
}

// The same safety applies to resume: a retry without a requestId returns the
// snapshot instead of rebuilding the schedule a second time.
func TestResume_DerivedKeyDedupesRetryWithoutRequestID(t *testing.T) {
	today := timeutil.Today()
	pausedUntil := today.AddDate(0, 0, 3)

	plan := activePlan()
	plan.IsPaused = true
	plan.PausedUntil = &pausedUntil

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return entity.PlanPause{ID: "pause-1", PlanID: "plan-1", StartDate: today.AddDate(0, 0, -1), EndDate: pausedUntil}, true, nil
		}
	})

	rebuilds := 0
	inner := fixture.ktx.createSchedulesFn
	fixture.ktx.createSchedulesFn = func(ctx context.Context, schedules []entity.PlanSchedule) error {
		rebuilds++
		if inner != nil {
			return inner(ctx, schedules)
		}

		return nil
	}

	if _, err := fixture.svc.Resume(context.Background(), "plan-1", "user-1", ""); err != nil {
		t.Fatalf("unexpected error on first resume: %v", err)
	}

	if _, err := fixture.svc.Resume(context.Background(), "plan-1", "user-1", ""); err != nil {
		t.Fatalf("unexpected error on retry: %v", err)
	}

	if rebuilds != 1 {
		t.Errorf("expected exactly 1 rebuild after a retry, got %d", rebuilds)
	}
}

// Resuming on the day a pause starts means no day was skipped, so the pause is
// cancelled outright: every unclosed pause row is dropped, the target does not
// move, and the pause quota is not spent. Recording it as a one-day pause would
// charge the reader for a day they never lost.
func TestResume_OnPauseStartDateCancelsThePause(t *testing.T) {
	today := timeutil.Today()
	oldTarget := today.AddDate(0, 0, 25)

	plan := activePlan()
	plan.TargetDate = oldTarget
	plan.IsPaused = true
	pausedUntil := today.AddDate(0, 0, 1)
	plan.PausedUntil = &pausedUntil

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return entity.PlanPause{ID: "pause-1", PlanID: "plan-1", Sequence: 1, StartDate: today, EndDate: pausedUntil}, true, nil
		}
	})

	result, err := fixture.svc.Resume(context.Background(), "plan-1", "user-1", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !fixture.ktx.runningPauses {
		t.Error("expected every running pause row to be deleted")
	}

	if len(fixture.ktx.updatedPauses) != 0 {
		t.Errorf("expected no pause row to be truncated, got %v", fixture.ktx.updatedPauses)
	}

	if result.Shift.ShiftDays != 0 {
		t.Errorf("expected no shift, got %d", result.Shift.ShiftDays)
	}

	if !result.Shift.OldTargetDate.Equal(timeutil.DateOnly(oldTarget)) || !result.Shift.NewTargetDate.Equal(timeutil.DateOnly(oldTarget)) {
		t.Errorf("expected the target to stay at %v, got %v -> %v",
			timeutil.DateOnly(oldTarget), result.Shift.OldTargetDate, result.Shift.NewTargetDate)
	}

	if fixture.ktx.targetDate.Equal(timeutil.DateOnly(oldTarget)) == false && !fixture.ktx.targetDate.IsZero() {
		t.Errorf("expected no target-date write, got %v", fixture.ktx.targetDate)
	}

	if len(fixture.ktx.createdSchedules) != 0 {
		t.Errorf("expected the schedule to be left alone, got %d rebuilt rows", len(fixture.ktx.createdSchedules))
	}

	if fixture.ktx.pausedUntilCalls[len(fixture.ktx.pausedUntilCalls)-1] != nil {
		t.Error("expected the plan to be unpaused")
	}
}

// A pause pushed to tomorrow (today was already completed) has not begun. Resuming
// on the same day means "I changed my mind", so it is cancelled outright: the row
// is dropped, the target does not move, and the pause quota is not spent — the same
// as resuming on the day a normal pause starts.
func TestResume_SameDayWhenPauseStartsTomorrowCancels(t *testing.T) {
	today := timeutil.Today()
	oldTarget := today.AddDate(0, 0, 25)

	plan := activePlan()
	plan.TargetDate = oldTarget
	plan.IsPaused = true
	pausedUntil := today.AddDate(0, 0, 3)
	plan.PausedUntil = &pausedUntil

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return entity.PlanPause{ID: "pause-1", PlanID: "plan-1", Sequence: 1, StartDate: today.AddDate(0, 0, 1), EndDate: pausedUntil}, true, nil
		}
	})

	result, err := fixture.svc.Resume(context.Background(), "plan-1", "user-1", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !fixture.ktx.runningPauses {
		t.Error("expected every running pause row to be deleted")
	}

	if len(fixture.ktx.updatedPauses) != 0 {
		t.Errorf("expected no pause row to be truncated, got %v", fixture.ktx.updatedPauses)
	}

	if result.Shift.ShiftDays != 0 {
		t.Errorf("expected no shift, got %d", result.Shift.ShiftDays)
	}

	if !result.Shift.OldTargetDate.Equal(timeutil.DateOnly(oldTarget)) || !result.Shift.NewTargetDate.Equal(timeutil.DateOnly(oldTarget)) {
		t.Errorf("expected the target to stay at %v, got %v -> %v",
			timeutil.DateOnly(oldTarget), result.Shift.OldTargetDate, result.Shift.NewTargetDate)
	}

	if fixture.ktx.pausedUntilCalls[len(fixture.ktx.pausedUntilCalls)-1] != nil {
		t.Error("expected the plan to be unpaused")
	}
}

// The production report: pause, extend the pause, then resume on the same day.
// Extension chains several zero-shift rows, and cancelling only the latest one
// left the earlier segments alive — every schedule day they covered kept
// rendering "Dijeda" after the plan was already resumed. The cancel must sweep
// all unclosed segments in one transaction.
func TestResume_SameDayCancelsEveryExtendedSegment(t *testing.T) {
	today := timeutil.Today()
	oldTarget := today.AddDate(0, 0, 25)

	plan := activePlan()
	plan.TargetDate = oldTarget
	plan.IsPaused = true
	pausedUntil := today.AddDate(0, 0, 4)
	plan.PausedUntil = &pausedUntil

	// Two chained segments from extending: [today, today+1] and [today+2, today+4].
	// The latest one (pause-2) is what FindLatestPauseByPlanID returns.
	chain := []entity.PlanPause{
		{ID: "pause-1", PlanID: "plan-1", Sequence: 1, StartDate: today, EndDate: today.AddDate(0, 0, 1)},
		{ID: "pause-2", PlanID: "plan-1", Sequence: 2, StartDate: today.AddDate(0, 0, 2), EndDate: pausedUntil},
	}

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.ktx.createdPauses = chain
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return chain[len(chain)-1], true, nil
		}
		f.planRepo.pausesFn = func(context.Context, string) ([]entity.PlanPause, error) {
			return f.livePauses(), nil
		}
	})

	result, err := fixture.svc.Resume(context.Background(), "plan-1", "user-1", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !fixture.ktx.runningPauses {
		t.Fatal("expected the bulk running-pause delete to run")
	}

	// No pause history survives a same-day resume of a never-taken break.
	if live := fixture.livePauses(); len(live) != 0 {
		t.Errorf("expected no pause rows to remain, got %v", live)
	}

	if len(fixture.ktx.updatedPauses) != 0 {
		t.Errorf("expected no pause row to be truncated, got %v", fixture.ktx.updatedPauses)
	}

	if result.Shift.ShiftDays != 0 {
		t.Errorf("expected no shift, got %d", result.Shift.ShiftDays)
	}

	if !result.Shift.OldTargetDate.Equal(timeutil.DateOnly(oldTarget)) || !result.Shift.NewTargetDate.Equal(timeutil.DateOnly(oldTarget)) {
		t.Errorf("expected the target to stay at %v, got %v -> %v",
			timeutil.DateOnly(oldTarget), result.Shift.OldTargetDate, result.Shift.NewTargetDate)
	}

	if fixture.ktx.pausedUntilCalls[len(fixture.ktx.pausedUntilCalls)-1] != nil {
		t.Error("expected the plan to be unpaused")
	}
}

// Extending a pause then resuming the next day truncates the EARLIEST segment (the
// one spanning the days actually lost) and removes the tail segments. Truncating
// the tail would write end_date < start_date and break ck_plan_pauses_range, and
// leaving the tail alive would keep its covered days rendering "paused".
func TestResume_NextDayTruncatesEarliestExtendedSegment(t *testing.T) {
	today := timeutil.Today()
	tomorrow := today.AddDate(0, 0, 1)
	oldTarget := today.AddDate(0, 0, 25)

	plan := activePlan()
	plan.TargetDate = oldTarget
	plan.IsPaused = true
	pausedUntil := today.AddDate(0, 0, 4)
	plan.PausedUntil = &pausedUntil

	// Pause [today, today+1], extended to [today+2, today+4].
	chain := []entity.PlanPause{
		{ID: "pause-1", PlanID: "plan-1", Sequence: 1, StartDate: today, EndDate: today.AddDate(0, 0, 1)},
		{ID: "pause-2", PlanID: "plan-1", Sequence: 2, StartDate: today.AddDate(0, 0, 2), EndDate: pausedUntil},
	}

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.ktx.createdPauses = chain
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return chain[len(chain)-1], true, nil
		}
		f.planRepo.pausesFn = func(context.Context, string) ([]entity.PlanPause, error) {
			return f.livePauses(), nil
		}
	})

	// Resume happens "tomorrow" (resumeDate > chain start → truncate).
	result, err := fixture.svc.resumePlan(context.Background(), plan, tomorrow)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Only the earliest segment is truncated; the tail is swept away.
	if len(fixture.ktx.updatedPauses) != 1 {
		t.Fatalf("expected exactly one truncation, got %v", fixture.ktx.updatedPauses)
	}
	if fixture.ktx.updatedPauses[0].PauseID != "pause-1" {
		t.Errorf("expected pause-1 (the chain start) to be truncated, got %s", fixture.ktx.updatedPauses[0].PauseID)
	}
	if !timeutil.EqualDate(fixture.ktx.updatedPauses[0].EndDate, today) {
		t.Errorf("expected the truncated end to be %v, got %v", today, fixture.ktx.updatedPauses[0].EndDate)
	}

	// One day was actually paused: today only. Tomorrow is a reading day.
	if result.Shift.ShiftDays != 1 {
		t.Errorf("expected a 1-day shift, got %d", result.Shift.ShiftDays)
	}

	// The tail segment (pause-2) must not survive.
	live := fixture.livePauses()
	if len(live) != 1 || live[0].ID != "pause-1" {
		t.Errorf("expected only the truncated pause-1 to remain, got %v", live)
	}
}

// A pause that starts further in the future is inconsistent state, not a "changed
// my mind" case: truncating it would write end_date < start_date and break
// ck_plan_pauses_range. This is the shape that produced a 500 in production, so it
// must be a clear 409 and touch nothing.
func TestResume_BeforePauseStartIsRejected(t *testing.T) {
	today := timeutil.Today()
	futureStart := today.AddDate(0, 0, 5)

	plan := activePlan()
	plan.IsPaused = true
	pausedUntil := futureStart.AddDate(0, 0, 16)
	plan.PausedUntil = &pausedUntil

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return entity.PlanPause{ID: "pause-4", PlanID: "plan-1", Sequence: 4, StartDate: futureStart, EndDate: pausedUntil}, true, nil
		}
	})

	_, err := fixture.svc.Resume(context.Background(), "plan-1", "user-1", "")

	if code := appErrCode(t, err); code != "PAUSE_NOT_STARTED" {
		t.Fatalf("expected PAUSE_NOT_STARTED, got %s", code)
	}

	if len(fixture.ktx.deletedPauses) != 0 || len(fixture.ktx.updatedPauses) != 0 {
		t.Errorf("expected no pause write, got deletes=%v updates=%v", fixture.ktx.deletedPauses, fixture.ktx.updatedPauses)
	}

	if len(fixture.ktx.pausedUntilCalls) != 0 {
		t.Error("expected the plan to stay paused")
	}

	if fixture.ktx.locked {
		t.Error("expected no write transaction to be opened")
	}
}

// Resuming after the pause start is still a normal resume: the row is truncated
// and the target moves by the days actually paused.
func TestResume_AfterPauseStartStillShifts(t *testing.T) {
	today := timeutil.Today()
	pauseStart := today.AddDate(0, 0, -3)
	pausedUntil := today.AddDate(0, 0, 7)
	oldTarget := today.AddDate(0, 0, 25)

	plan := activePlan()
	plan.TargetDate = oldTarget
	plan.IsPaused = true
	plan.PausedUntil = &pausedUntil

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return entity.PlanPause{ID: "pause-1", PlanID: "plan-1", Sequence: 1, StartDate: pauseStart, EndDate: pausedUntil}, true, nil
		}
	})

	result, err := fixture.svc.Resume(context.Background(), "plan-1", "user-1", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Paused the three days before the resume day: today is a reading day, so the
	// pause ends yesterday and the shift is 3 days, not 4.
	if result.Shift.ShiftDays != 3 {
		t.Errorf("expected a 3-day shift, got %d", result.Shift.ShiftDays)
	}

	if len(fixture.ktx.updatedPauses) != 1 {
		t.Fatalf("expected the pause row to be truncated, got %v", fixture.ktx.updatedPauses)
	}

	if !timeutil.EqualDate(fixture.ktx.updatedPauses[0].EndDate, today.AddDate(0, 0, -1)) {
		t.Errorf("expected the pause to be truncated to %v, got %v", today.AddDate(0, 0, -1), fixture.ktx.updatedPauses[0].EndDate)
	}

	if len(fixture.ktx.deletedPauses) != 0 {
		t.Errorf("expected no pause to be deleted, got %v", fixture.ktx.deletedPauses)
	}
}

// Resuming the day after a one-day pause shifts the target by exactly one day: the
// resume day is a reading day, so it is not counted, and the schedule on that day
// falls outside the truncated pause range and renders as "today"/"upcoming" again
// instead of "paused". resumePlan is called directly so the resume date can be set
// to "tomorrow" without depending on the wall clock.
func TestResume_NextDayShiftsByOneDayOnly(t *testing.T) {
	today := timeutil.Today()
	tomorrow := today.AddDate(0, 0, 1)
	pauseStart := today
	pausedUntil := today.AddDate(0, 0, 5)
	oldTarget := today.AddDate(0, 0, 25)

	plan := activePlan()
	plan.TargetDate = oldTarget
	plan.IsPaused = true
	plan.PausedUntil = &pausedUntil

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return entity.PlanPause{ID: "pause-1", PlanID: "plan-1", Sequence: 1, StartDate: pauseStart, EndDate: pausedUntil}, true, nil
		}
	})

	// Resume happens "tomorrow" (resumeDate > startDate → normal truncate).
	result, err := fixture.svc.resumePlan(context.Background(), plan, tomorrow)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Shift.ShiftDays != 1 {
		t.Errorf("expected a 1-day shift, got %d", result.Shift.ShiftDays)
	}

	if len(fixture.ktx.updatedPauses) != 1 {
		t.Fatalf("expected the pause row to be truncated, got %v", fixture.ktx.updatedPauses)
	}

	// end_date is truncated to today (the day before the resume day).
	if !timeutil.EqualDate(fixture.ktx.updatedPauses[0].EndDate, today) {
		t.Errorf("expected the pause to be truncated to %v, got %v", today, fixture.ktx.updatedPauses[0].EndDate)
	}
}

// Extending a pause must chain only onto a pause that is genuinely running. A
// pause that was already resumed is history, and chaining onto it would create a
// pause starting on a date that is already behind the reader.
func TestPause_DoesNotExtendAResumedPause(t *testing.T) {
	today := timeutil.Today()

	plan := activePlan()
	plan.IsPaused = true
	pausedUntil := today.AddDate(0, 0, 3)
	plan.PausedUntil = &pausedUntil

	// The last pause was already resumed (shift_days > 0) and covers today, so it
	// must not be chained onto: today's pause starts today, not the day after it.
	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return entity.PlanPause{ID: "pause-old", PlanID: "plan-1", Sequence: 1, StartDate: today, EndDate: today, ShiftDays: 1}, true, nil
		}
	})

	result, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:  "plan-1",
		UserID:  "user-1",
		EndDate: today.AddDate(0, 0, 2),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// The extension must start today, not the day after the resumed pause ended.
	// The paused snapshot carries both the running pause and the resumed history,
	// so the new row is the one without a recorded shift yet.
	var newStart *time.Time
	for _, pause := range result.Plan.Pauses {
		if pause.ShiftDays == 0 {
			start := timeutil.DateOnly(pause.StartDate)
			newStart = &start
		}
	}

	if newStart == nil {
		t.Fatal("expected a new pause row to be recorded")
	}

	if !newStart.Equal(timeutil.DateOnly(today)) {
		t.Errorf("expected the extension to start today (%v), got %v", timeutil.DateOnly(today), *newStart)
	}

	if !timeutil.EqualDate(result.Projection.ProjectedTargetDate, timeutil.DateOnly(result.Plan.TargetDate).AddDate(0, 0, result.Projection.ShiftDays)) {
		t.Errorf("expected the projection to move the target by %d days from %v, got %v",
			result.Projection.ShiftDays, result.Plan.TargetDate, result.Projection.ProjectedTargetDate)
	}
}

// Extending towards an end date before the pause start is rejected with a clear
// 400, never a 500 from the range check constraint.
func TestPause_RejectsEndBeforeStart(t *testing.T) {
	today := timeutil.Today()

	plan := activePlan()
	plan.IsPaused = true
	pausedUntil := today.AddDate(0, 0, 10)
	plan.PausedUntil = &pausedUntil

	// The running pause ends in 10 days, so an extension starts 11 days out.
	// Asking for an earlier end date must be refused, not written.
	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return entity.PlanPause{ID: "pause-1", PlanID: "plan-1", Sequence: 1, StartDate: today, EndDate: pausedUntil}, true, nil
		}
	})

	_, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:  "plan-1",
		UserID:  "user-1",
		EndDate: today.AddDate(0, 0, 5),
	})

	if code := appErrCode(t, err); code != "PAUSE_RANGE_INVALID" {
		t.Errorf("expected PAUSE_RANGE_INVALID, got %s", code)
	}

	if len(fixture.ktx.createdPauses) != 0 {
		t.Errorf("expected no pause row to be written, got %v", fixture.ktx.createdPauses)
	}
}

// A retry after a cancelled pause must still answer with the snapshot, not a
// spurious "not paused": the pause row is gone, so the key cannot be rebuilt from
// it and the per-plan marker carries the retry instead.
func TestResume_RetryAfterCancelIsIdempotent(t *testing.T) {
	today := timeutil.Today()

	plan := activePlan()
	plan.IsPaused = true
	pausedUntil := today.AddDate(0, 0, 1)
	plan.PausedUntil = &pausedUntil

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return entity.PlanPause{ID: "pause-1", PlanID: "plan-1", Sequence: 1, StartDate: today, EndDate: pausedUntil}, true, nil
		}
	})

	if _, err := fixture.svc.Resume(context.Background(), "plan-1", "user-1", ""); err != nil {
		t.Fatalf("unexpected error on first resume: %v", err)
	}

	// The second call is a retry of the same action: the pause is already gone and
	// the plan is no longer paused.
	if _, err := fixture.svc.Resume(context.Background(), "plan-1", "user-1", ""); err != nil {
		t.Fatalf("expected the retry to return the snapshot, got %v", err)
	}

	if !fixture.ktx.runningPauses {
		t.Errorf("expected the running-pause sweep to run once after a retry, got %v", fixture.ktx.deletedPauses)
	}
}

// A lazy resume is a self-heal on a read path: an inconsistent pause that has not
// started must not turn a page into an error, it is simply left alone.
func TestResumeIfExpired_SkipsPauseThatHasNotStarted(t *testing.T) {
	today := timeutil.Today()
	futureStart := today.AddDate(0, 0, 2)
	expired := today.AddDate(0, 0, -1)

	plan := activePlan()
	plan.IsPaused = true
	plan.PausedUntil = &expired

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return entity.PlanPause{ID: "pause-4", PlanID: "plan-1", Sequence: 4, StartDate: futureStart, EndDate: futureStart.AddDate(0, 0, 10)}, true, nil
		}
	})

	_, resumed, err := fixture.svc.ResumeIfExpired(context.Background(), plan)
	if err != nil {
		t.Fatalf("expected the read path to survive an inconsistent pause, got %v", err)
	}

	if resumed {
		t.Error("expected the plan to be served as it is")
	}

	if len(fixture.ktx.deletedPauses) != 0 || len(fixture.ktx.updatedPauses) != 0 {
		t.Errorf("expected no pause write, got deletes=%v updates=%v", fixture.ktx.deletedPauses, fixture.ktx.updatedPauses)
	}
}

// Cancelling a plan clamps the pause truncation so a stored pause that starts in
// the future can never produce end_date < start_date.
func TestCancel_ClampsPauseEndDateToStart(t *testing.T) {
	today := timeutil.Today()
	futureStart := today.AddDate(0, 0, 5)

	plan := activePlan()
	plan.IsPaused = true
	pausedUntil := futureStart.AddDate(0, 0, 3)
	plan.PausedUntil = &pausedUntil

	var writtenEnd time.Time
	var writtenShift int

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return entity.PlanPause{ID: "pause-4", PlanID: "plan-1", Sequence: 4, StartDate: futureStart, EndDate: pausedUntil}, true, nil
		}
		f.planRepo.updatePauseFn = func(_ context.Context, _ string, endDate time.Time, shiftDays int) error {
			writtenEnd = endDate
			writtenShift = shiftDays
			return nil
		}
	})

	if err := fixture.svc.Cancel(context.Background(), "plan-1", "user-1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if timeutil.BeforeDate(writtenEnd, futureStart) {
		t.Errorf("expected the end date to be clamped to the start %v, got %v", futureStart, writtenEnd)
	}

	// A clamped pause covers exactly its start day, so the shift is one day and
	// only one — the invariant that matters is that no end date ever precedes a
	// start date.
	if writtenShift != 1 {
		t.Errorf("expected the clamped pause to cover 1 day, got %d", writtenShift)
	}
}
