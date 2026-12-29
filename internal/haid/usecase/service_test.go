package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"qurafy-services/internal/haid/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/push"
	"qurafy-services/pkg/timeutil"
)

type memoryRepo struct {
	periods []entity.Period
	claimed map[string]bool
	nextID  int
}

func newMemoryRepo() *memoryRepo {
	return &memoryRepo{claimed: make(map[string]bool)}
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

func (m *memoryRepo) Finish(_ context.Context, id, userID string, startedOn, endedOn time.Time, note *string, planChoice string) (entity.Period, bool, error) {
	for i := range m.periods {
		if m.periods[i].ID != id || m.periods[i].UserID != userID {
			continue
		}
		if m.periods[i].EndedOn != nil || m.periods[i].PlanChoiceApplied != nil {
			return entity.Period{}, false, nil
		}
		ended := timeutil.DateOnly(endedOn)
		choice := planChoice
		m.periods[i].StartedOn = timeutil.DateOnly(startedOn)
		m.periods[i].EndedOn = &ended
		m.periods[i].Note = note
		m.periods[i].PlanChoiceApplied = &choice
		return m.periods[i], true, nil
	}
	return entity.Period{}, false, nil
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

func (m *memoryRepo) ListOpenForReminder(_ context.Context) ([]entity.ReminderCandidate, error) {
	out := make([]entity.ReminderCandidate, 0)
	for _, p := range m.periods {
		if p.EndedOn != nil || m.claimed[p.ID] {
			continue
		}
		out = append(out, entity.ReminderCandidate{
			PeriodID:         p.ID,
			UserID:           p.UserID,
			StartedOn:        p.StartedOn,
			Timezone:         "Asia/Jakarta",
			PeriodLengthDays: 5,
		})
	}
	return out, nil
}

func (m *memoryRepo) ClaimReminder(_ context.Context, id string) (bool, error) {
	if m.claimed[id] {
		return false, nil
	}
	for _, p := range m.periods {
		if p.ID == id && p.EndedOn == nil {
			m.claimed[id] = true
			return true, nil
		}
	}
	return false, nil
}

type finishCall struct {
	userID   string
	periodID string
	start    time.Time
	end      time.Time
	choice   string
	resumeOn string
}

type fakeFinisher struct {
	calls []finishCall
	err   error
}

func (f *fakeFinisher) FinishHaidPause(_ context.Context, userID, periodID string, startedOn, endedOn time.Time, choice string, resumeOn string) error {
	f.calls = append(f.calls, finishCall{userID: userID, periodID: periodID, start: startedOn, end: endedOn, choice: choice, resumeOn: resumeOn})
	return f.err
}

type fakeLength int

func (f fakeLength) PeriodLengthDays(context.Context, string) (int, bool, error) {
	return int(f), true, nil
}

type fakeTokens struct {
	tokens map[string][]string
	stale  []string
}

func (f *fakeTokens) ActiveTokensForUsers(context.Context, []string) (map[string][]string, error) {
	return f.tokens, nil
}

func (f *fakeTokens) InvalidateTokens(_ context.Context, tokens []string) error {
	f.stale = append(f.stale, tokens...)
	return nil
}

type fakeSender struct {
	messages []push.Message
	fail     error
	result   push.Result
}

func (f *fakeSender) Send(_ context.Context, message push.Message) (push.Result, error) {
	f.messages = append(f.messages, message)
	if f.fail != nil {
		return push.Result{}, f.fail
	}
	if f.result.SuccessCount == 0 {
		return push.Result{SuccessCount: len(message.Tokens), MessageID: "m1"}, nil
	}
	return f.result, nil
}

type fakeLanguage struct{ value string }

func (f fakeLanguage) UserLanguage(context.Context, string) (string, bool) {
	return f.value, f.value != ""
}

func errCode(err error) string {
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return ""
}

func TestCreateOpenPeriodDoesNotShiftPlanAndComputesH(t *testing.T) {
	ctx := context.Background()
	today := timeutil.Today(ctx)
	repo := newMemoryRepo()
	finisher := &fakeFinisher{}
	svc := New(repo).WithPlanFinisher(finisher).WithPeriodLengthReader(fakeLength(5))

	started := today.AddDate(0, 0, -2)
	period, err := svc.Create(ctx, CreateInput{UserID: "user-1", StartedOn: started})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if period.EndedOn != nil {
		t.Fatal("new period must be open")
	}
	wantH := timeutil.DateOnly(started).AddDate(0, 0, 4)
	if !timeutil.EqualDate(period.ExpectedEndOn, wantH) {
		t.Errorf("expectedEndOn = %s, want %s", timeutil.FormatDate(period.ExpectedEndOn), timeutil.FormatDate(wantH))
	}
	if len(finisher.calls) != 0 {
		t.Fatalf("starting haid must not touch the plan, calls = %+v", finisher.calls)
	}

	active, found, err := svc.ActivePause(ctx, "user-1")
	if err != nil || !found {
		t.Fatalf("ActivePause found=%v err=%v", found, err)
	}
	if active.PeriodID != period.ID || !timeutil.EqualDate(active.ExpectedEndOn, wantH) || active.PeriodLengthDays != 5 {
		t.Errorf("active pause = %+v", active)
	}

	list, err := svc.List(ctx, "user-1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if list.Summary.PeriodLengthDays != 5 || list.Summary.ActiveExpectedEndOn == nil || !timeutil.EqualDate(*list.Summary.ActiveExpectedEndOn, wantH) {
		t.Errorf("summary = %+v", list.Summary)
	}
	if len(list.Periods) != 1 || !timeutil.EqualDate(list.Periods[0].ExpectedEndOn, wantH) {
		t.Errorf("periods = %+v", list.Periods)
	}
}

func TestFinishRequiresChoiceAndAppliesPlanOnce(t *testing.T) {
	ctx := context.Background()
	today := timeutil.Today(ctx)
	repo := newMemoryRepo()
	finisher := &fakeFinisher{}
	svc := New(repo).WithPlanFinisher(finisher)

	started := today.AddDate(0, 0, -3)
	period, err := svc.Create(ctx, CreateInput{UserID: "user-1", StartedOn: started})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if _, err := svc.Update(ctx, UpdateInput{UserID: "user-1", ID: period.ID, EndedOn: &today, EndedOnSet: true}); errCode(err) != "HAID_PLAN_CHOICE_REQUIRED" {
		t.Errorf("missing choice code = %q", errCode(err))
	}
	bad := "later"
	if _, err := svc.Update(ctx, UpdateInput{UserID: "user-1", ID: period.ID, EndedOn: &today, EndedOnSet: true, PlanChoice: &bad}); errCode(err) != "HAID_PLAN_CHOICE_INVALID" {
		t.Errorf("invalid choice code = %q", errCode(err))
	}
	if len(finisher.calls) != 0 {
		t.Fatalf("invalid finish must not touch the plan: %+v", finisher.calls)
	}

	choice := "shift"
	finished, err := svc.Update(ctx, UpdateInput{UserID: "user-1", ID: period.ID, EndedOn: &today, EndedOnSet: true, PlanChoice: &choice})
	if err != nil {
		t.Fatalf("finish: %v", err)
	}
	if finished.EndedOn == nil || !timeutil.EqualDate(*finished.EndedOn, today) {
		t.Errorf("endedOn = %v, want today", finished.EndedOn)
	}
	if len(finisher.calls) != 1 {
		t.Fatalf("finisher calls = %d, want 1", len(finisher.calls))
	}
	call := finisher.calls[0]
	if call.choice != "shift" || call.resumeOn != "tomorrow" || !timeutil.EqualDate(call.start, started) || !timeutil.EqualDate(call.end, today) {
		t.Errorf("finisher call = %+v", call)
	}

	// Retrying the same finish returns the stored row and never shifts twice.
	if _, err := svc.Update(ctx, UpdateInput{UserID: "user-1", ID: period.ID, EndedOn: &today, EndedOnSet: true, PlanChoice: &choice}); err != nil {
		t.Fatalf("retry finish: %v", err)
	}
	if len(finisher.calls) != 1 {
		t.Errorf("retry applied plan again: calls = %d", len(finisher.calls))
	}

	// Reopening and finishing again closes the period without another shift.
	var reopen *time.Time
	if _, err := svc.Update(ctx, UpdateInput{UserID: "user-1", ID: period.ID, EndedOn: reopen, EndedOnSet: true}); err != nil {
		t.Fatalf("reopen: %v", err)
	}
	keep := "keep"
	if _, err := svc.Update(ctx, UpdateInput{UserID: "user-1", ID: period.ID, EndedOn: &today, EndedOnSet: true, PlanChoice: &keep}); err != nil {
		t.Fatalf("second finish: %v", err)
	}
	if len(finisher.calls) != 1 {
		t.Errorf("reopened finish applied plan again: calls = %d", len(finisher.calls))
	}
}

func TestDeleteOpenPeriodJustRemovesPause(t *testing.T) {
	ctx := context.Background()
	today := timeutil.Today(ctx)
	repo := newMemoryRepo()
	finisher := &fakeFinisher{}
	svc := New(repo).WithPlanFinisher(finisher)

	period, err := svc.Create(ctx, CreateInput{UserID: "user-1", StartedOn: today})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := svc.Delete(ctx, period.ID, "user-1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, found, err := svc.ActivePause(ctx, "user-1"); err != nil || found {
		t.Errorf("pause after delete found=%v err=%v", found, err)
	}
	if len(finisher.calls) != 0 {
		t.Errorf("delete called plan finisher: %+v", finisher.calls)
	}
}

func TestCreatePeriod_ValidationDuplicateAndActive(t *testing.T) {
	ctx := context.Background()
	today := timeutil.Today(ctx)
	repo := newMemoryRepo()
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
	again, err := svc.Create(ctx, CreateInput{UserID: "user-1", StartedOn: today})
	if err != nil || again.ID != first.ID {
		t.Errorf("retry = %+v err=%v, want the existing period", again, err)
	}
	if _, err := svc.Create(ctx, CreateInput{UserID: "user-1", StartedOn: today.AddDate(0, 0, -1)}); errCode(err) != "HAID_PERIOD_ACTIVE" {
		t.Errorf("second open period code = %q", errCode(err))
	}
}

func TestRunReminderPass_SendsOnceOnHAtEightLocal(t *testing.T) {
	repo := newMemoryRepo()
	ctx := context.Background()
	today := timeutil.Today(ctx)
	started := today.AddDate(0, 0, -4) // length 5 -> H = today
	period, err := New(repo).Create(ctx, CreateInput{UserID: "user-1", StartedOn: started})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	hDate := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	loc, _ := time.LoadLocation("Asia/Jakarta")

	// 07:59 local on H: too early, nothing sent or claimed.
	beforeEight := hDate.AddDate(0, 0, 0).Add(7*time.Hour + 59*time.Minute).Add(-7 * time.Hour) // 07:59 WIB in UTC
	// Build the instant explicitly in the reader's location instead: 07:59 WIB.
	beforeEight = time.Date(hDate.Year(), hDate.Month(), hDate.Day(), 7, 59, 0, 0, loc)
	sender := &fakeSender{}
	tokens := &fakeTokens{tokens: map[string][]string{"user-1": {"tok-1"}}}
	svc := New(repo).
		WithSender(sender).
		WithDeviceTokens(tokens).
		WithLanguageReader(fakeLanguage{value: "id"})

	summary, err := svc.RunReminderPass(ctx, beforeEight)
	if err != nil {
		t.Fatalf("before 08:00: %v", err)
	}
	if summary.Sent != 0 || len(sender.messages) != 0 || repo.claimed[period.ID] {
		t.Fatalf("sending before 08:00: summary=%+v claimed=%v", summary, repo.claimed[period.ID])
	}

	eight := time.Date(hDate.Year(), hDate.Month(), hDate.Day(), 8, 0, 0, 0, loc)
	summary, err = svc.RunReminderPass(ctx, eight)
	if err != nil {
		t.Fatalf("at 08:00: %v", err)
	}
	if summary.Due != 1 || summary.Sent != 1 || len(sender.messages) != 1 {
		t.Fatalf("at H 08:00 summary=%+v messages=%d", summary, len(sender.messages))
	}
	message := sender.messages[0]
	if message.ChannelID != push.ChannelReminders {
		t.Errorf("channel = %q", message.ChannelID)
	}
	if message.Data["type"] != "haid_pause" || message.Data["periodId"] != period.ID || message.Data["deepLink"] != "qurafy://haid/pause" {
		t.Errorf("push data = %+v", message.Data)
	}
	if message.Title == "" || message.Body == "" {
		t.Error("push copy must be rendered")
	}
	if len(message.Tokens) != 1 || message.Tokens[0] != "tok-1" {
		t.Errorf("tokens = %+v", message.Tokens)
	}

	// Second tick on the same day: no duplicate.
	summary, err = svc.RunReminderPass(ctx, eight.Add(5*time.Minute))
	if err != nil {
		t.Fatalf("second tick: %v", err)
	}
	if summary.Sent != 0 || len(sender.messages) != 1 {
		t.Fatalf("duplicate send: summary=%+v messages=%d", summary, len(sender.messages))
	}

	// Next day 08:00: H already passed, never sent daily.
	nextDay := eight.AddDate(0, 0, 1)
	summary, err = svc.RunReminderPass(ctx, nextDay)
	if err != nil {
		t.Fatalf("next day: %v", err)
	}
	if summary.Sent != 0 || len(sender.messages) != 1 {
		t.Fatalf("late daily send: summary=%+v messages=%d", summary, len(sender.messages))
	}
}

func TestRunReminderPass_SkipsFinishedBeforeHAndNoTokens(t *testing.T) {
	repo := newMemoryRepo()
	ctx := context.Background()
	today := timeutil.Today(ctx)
	svc := New(repo).WithSender(&fakeSender{})

	// Finished before H: closed periods are not candidates at all.
	started := today.AddDate(0, 0, -2)
	ended := today.AddDate(0, 0, -1)
	if _, err := repo.Create(ctx, "user-1", started, &ended, nil); err != nil {
		t.Fatalf("seed finished: %v", err)
	}
	hDate := time.Date(today.Year(), today.Month(), today.Day(), 8, 0, 0, 0, time.UTC)
	summary, err := svc.RunReminderPass(ctx, hDate)
	if err != nil {
		t.Fatalf("RunReminderPass: %v", err)
	}
	if summary.Due != 0 || summary.Sent != 0 {
		t.Errorf("finished period was reminded: %+v", summary)
	}

	// Open period on H, but no device tokens: nothing claimed, no push.
	openStart := today.AddDate(0, 0, -4)
	open, err := New(repo).Create(ctx, CreateInput{UserID: "user-2", StartedOn: openStart})
	if err != nil {
		t.Fatalf("seed open: %v", err)
	}
	// Force the reminder length used by the memory repo (5) to match open H.
	summary, err = New(repo).WithSender(&fakeSender{}).WithDeviceTokens(&fakeTokens{tokens: map[string][]string{}}).RunReminderPass(ctx, hDate)
	if err != nil {
		t.Fatalf("no tokens: %v", err)
	}
	_ = summary
	if repo.claimed[open.ID] {
		t.Error("period with no device tokens must not be claimed")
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

func TestClosedPeriods_ReturnsOnlyFinishedPeriods(t *testing.T) {
	repo := newMemoryRepo()
	closedAt := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	repo.periods = []entity.Period{
		{ID: "p1", UserID: "user-1", StartedOn: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), EndedOn: &closedAt},
		{ID: "p2", UserID: "user-1", StartedOn: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)},
		{ID: "p3", UserID: "user-2", StartedOn: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), EndedOn: &closedAt},
	}
	closed, err := New(repo).ClosedPeriods(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("ClosedPeriods: %v", err)
	}
	if len(closed) != 1 || closed[0].ID != "p1" {
		t.Fatalf("closed = %+v, want only p1", closed)
	}
}

func TestFinishResumeOnValidationAndExplicitToday(t *testing.T) {
	ctx := context.Background()
	today := timeutil.Today(ctx)
	started := today.AddDate(0, 0, -2)

	cases := []struct {
		name       string
		resumeOn   *string
		wantCode   string
		wantResume string
	}{
		{name: "invalid resumeOn is rejected", resumeOn: strPtr("later"), wantCode: "HAID_RESUME_ON_INVALID"},
		{name: "today is forwarded", resumeOn: strPtr("today"), wantResume: "today"},
		{name: "tomorrow is forwarded", resumeOn: strPtr("tomorrow"), wantResume: "tomorrow"},
		{name: "empty defaults to tomorrow", resumeOn: strPtr(""), wantResume: "tomorrow"},
		{name: "nil defaults to tomorrow", resumeOn: nil, wantResume: "tomorrow"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newMemoryRepo()
			finisher := &fakeFinisher{}
			svc := New(repo).WithPlanFinisher(finisher)
			period, err := svc.Create(ctx, CreateInput{UserID: "user-1", StartedOn: started})
			if err != nil {
				t.Fatalf("Create: %v", err)
			}
			choice := "keep"
			_, err = svc.Update(ctx, UpdateInput{
				UserID: "user-1", ID: period.ID, EndedOn: &today, EndedOnSet: true,
				PlanChoice: &choice, ResumeOn: tc.resumeOn,
			})
			if tc.wantCode != "" {
				if errCode(err) != tc.wantCode {
					t.Fatalf("error code = %q, want %q (err=%v)", errCode(err), tc.wantCode, err)
				}
				if len(finisher.calls) != 0 {
					t.Fatalf("invalid finish must not call plan finisher: %+v", finisher.calls)
				}
				return
			}
			if err != nil {
				t.Fatalf("Update: %v", err)
			}
			if len(finisher.calls) != 1 || finisher.calls[0].resumeOn != tc.wantResume {
				t.Fatalf("finisher calls = %+v, want resumeOn %q", finisher.calls, tc.wantResume)
			}
		})
	}
}

func strPtr(v string) *string { return &v }
