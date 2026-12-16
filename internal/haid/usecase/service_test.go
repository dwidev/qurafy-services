package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"qurafy-services/internal/haid/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/timeutil"
)

type memoryRepo struct {
	periods []entity.Period
	nextID  int
}

func (m *memoryRepo) ListPeriods(_ context.Context, userID string) ([]entity.Period, error) {
	out := make([]entity.Period, 0, len(m.periods))
	for _, p := range m.periods {
		if p.UserID == userID {
			out = append(out, p)
		}
	}
	return out, nil
}

func (m *memoryRepo) FindByIDForUser(_ context.Context, id, userID string) (entity.Period, bool, error) {
	for _, p := range m.periods {
		if p.ID == id && p.UserID == userID {
			return p, true, nil
		}
	}
	return entity.Period{}, false, nil
}

func (m *memoryRepo) FindOpen(_ context.Context, userID string) (entity.Period, bool, error) {
	for _, p := range m.periods {
		if p.UserID == userID && p.EndedOn == nil {
			return p, true, nil
		}
	}
	return entity.Period{}, false, nil
}

func (m *memoryRepo) FindByStartedOn(_ context.Context, userID string, startedOn time.Time) (entity.Period, bool, error) {
	for _, p := range m.periods {
		if p.UserID == userID && timeutil.EqualDate(p.StartedOn, startedOn) {
			return p, true, nil
		}
	}
	return entity.Period{}, false, nil
}

func (m *memoryRepo) Create(_ context.Context, userID string, startedOn time.Time, endedOn *time.Time, note *string) (entity.Period, error) {
	m.nextID++
	period := entity.Period{
		ID:        "period-" + strings.Repeat("x", m.nextID),
		UserID:    userID,
		StartedOn: timeutil.DateOnly(startedOn),
		EndedOn:   endedOn,
		Note:      note,
	}
	m.periods = append(m.periods, period)
	return period, nil
}

func (m *memoryRepo) Update(_ context.Context, id, userID string, startedOn time.Time, endedOn *time.Time, note *string) (entity.Period, error) {
	for i := range m.periods {
		if m.periods[i].ID == id && m.periods[i].UserID == userID {
			m.periods[i].StartedOn = timeutil.DateOnly(startedOn)
			m.periods[i].EndedOn = endedOn
			m.periods[i].Note = note
			return m.periods[i], nil
		}
	}
	return entity.Period{}, errors.New("not found")
}

func (m *memoryRepo) Delete(_ context.Context, id, userID string) (bool, error) {
	for i := range m.periods {
		if m.periods[i].ID == id && m.periods[i].UserID == userID {
			m.periods = append(m.periods[:i], m.periods[i+1:]...)
			return true, nil
		}
	}
	return false, nil
}

type syncCall struct {
	cycleID string
	start   time.Time
	end     time.Time
}

type fakeExcluder struct {
	syncs   []syncCall
	removed []string
}

func (f *fakeExcluder) SyncHaidRange(_ context.Context, _ string, cycleID string, start, end time.Time) error {
	f.syncs = append(f.syncs, syncCall{cycleID: cycleID, start: start, end: end})
	return nil
}

func (f *fakeExcluder) RemoveHaidRange(_ context.Context, _ string, cycleID string) error {
	f.removed = append(f.removed, cycleID)
	return nil
}

func errCode(err error) string {
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return ""
}

func TestCreateOpenPeriodSyncsPredictedRangeAndFinishesEarlier(t *testing.T) {
	ctx := context.Background()
	today := timeutil.Today(ctx)
	repo := &memoryRepo{}
	excluder := &fakeExcluder{}
	svc := New(repo).WithPlanExcluder(excluder)

	started := today.AddDate(0, 0, -3)
	period, err := svc.Create(ctx, CreateInput{UserID: "user-1", StartedOn: started})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if period.EndedOn != nil {
		t.Fatal("new period must be open")
	}
	if len(excluder.syncs) != 1 {
		t.Fatalf("sync calls = %d, want 1", len(excluder.syncs))
	}
	if got := timeutil.DaysInclusive(excluder.syncs[0].start, excluder.syncs[0].end); got != 7 {
		t.Errorf("open period excluded days = %d, want default 7", got)
	}

	// Finishing early shrinks the excluded range to the real end.
	ended := today
	updated, err := svc.Update(ctx, UpdateInput{
		UserID: "user-1", ID: period.ID, EndedOn: &ended, EndedOnSet: true,
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.EndedOn == nil || !timeutil.EqualDate(*updated.EndedOn, ended) {
		t.Errorf("endedOn = %v, want %s", updated.EndedOn, timeutil.FormatDate(ended))
	}
	last := excluder.syncs[len(excluder.syncs)-1]
	if !timeutil.EqualDate(last.end, ended) {
		t.Errorf("sync end = %s, want %s", timeutil.FormatDate(last.end), timeutil.FormatDate(ended))
	}

	// Deleting removes the linked excluded range.
	if err := svc.Delete(ctx, period.ID, "user-1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if len(excluder.removed) != 1 || excluder.removed[0] != period.ID {
		t.Errorf("removed = %v, want %s", excluder.removed, period.ID)
	}
}

func TestCreatePeriod_ValidationDuplicateAndActive(t *testing.T) {
	ctx := context.Background()
	today := timeutil.Today(ctx)
	repo := &memoryRepo{}
	svc := New(repo)

	if _, err := svc.Create(ctx, CreateInput{UserID: "user-1", StartedOn: today.AddDate(0, 0, 1)}); errCode(err) != "HAID_PERIOD_INVALID" {
		t.Errorf("future start code = %q", errCode(err))
	}
	badEnd := today.AddDate(0, 0, -3)
	if _, err := svc.Create(ctx, CreateInput{UserID: "user-1", StartedOn: today, EndedOn: &badEnd}); errCode(err) != "HAID_PERIOD_INVALID" {
		t.Errorf("end before start code = %q", errCode(err))
	}
	long := strings.Repeat("a", 501)
	if _, err := svc.Create(ctx, CreateInput{UserID: "user-1", StartedOn: today, Note: &long}); errCode(err) != "HAID_NOTE_TOO_LONG" {
		t.Errorf("note too long code = %q", errCode(err))
	}

	first, err := svc.Create(ctx, CreateInput{UserID: "user-1", StartedOn: today})
	if err != nil {
		t.Fatalf("first create: %v", err)
	}
	// Same start date is idempotent (a retried "start").
	again, err := svc.Create(ctx, CreateInput{UserID: "user-1", StartedOn: today})
	if err != nil || again.ID != first.ID {
		t.Errorf("retry = %+v err=%v, want the existing period", again, err)
	}
	// Another open period is refused while this one runs.
	if _, err := svc.Create(ctx, CreateInput{UserID: "user-1", StartedOn: today.AddDate(0, 0, -1)}); errCode(err) != "HAID_PERIOD_ACTIVE" {
		t.Errorf("second open period code = %q", errCode(err))
	}
}

func TestSummary_PredictionNeedsTwoCompletedCycles(t *testing.T) {
	day := func(offset int) time.Time {
		return time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, offset)
	}
	ended := day(4)
	one := []entity.Period{{ID: "a", StartedOn: day(0), EndedOn: &ended}}
	s1 := Summarize(one, day(10))
	if s1.CompletedPeriods != 1 || s1.AverageCycleDays != nil || s1.PredictedStartFrom != nil {
		t.Errorf("one cycle summary = %+v, want no cycle prediction", s1)
	}
	if s1.AveragePeriodDays == nil || *s1.AveragePeriodDays != 5 {
		t.Errorf("avg period = %v, want 5", s1.AveragePeriodDays)
	}

	ended2 := day(32)
	two := append(one, entity.Period{ID: "b", StartedOn: day(28), EndedOn: &ended2})
	s2 := Summarize(two, day(40))
	if s2.AverageCycleDays == nil || *s2.AverageCycleDays != 28 {
		t.Fatalf("avg cycle = %v, want 28", s2.AverageCycleDays)
	}
	if s2.PredictedStartFrom == nil || s2.PredictedStartTo == nil {
		t.Fatal("prediction missing with two completed cycles")
	}
	wantFrom := day(28 + 28 - 2)
	wantTo := day(28 + 28 + 2)
	if !timeutil.EqualDate(*s2.PredictedStartFrom, wantFrom) || !timeutil.EqualDate(*s2.PredictedStartTo, wantTo) {
		t.Errorf("prediction = %s..%s, want %s..%s",
			timeutil.FormatDate(*s2.PredictedStartFrom), timeutil.FormatDate(*s2.PredictedStartTo),
			timeutil.FormatDate(wantFrom), timeutil.FormatDate(wantTo))
	}
}
