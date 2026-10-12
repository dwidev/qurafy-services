package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"qurafy-services/internal/reminder/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/quiethours"
)

type testTierProvider struct {
	tier entitlement.Tier
}

func (p testTierProvider) Tier(context.Context, string) (entitlement.Tier, error) {
	return p.tier, nil
}

// fakeReminderRepo is the smallest store the settings half needs. It records
// every write so a test can assert what a patch persisted.
type fakeReminderRepo struct {
	settings    entity.ReminderSharedSettings
	hasSettings bool
	kinds       []entity.UserReminder
	due         []entity.ScheduledReminder
	dormant     []entity.ScheduledReminder

	upsertedSettings []entity.ReminderSharedSettings
	upsertedKinds    []entity.UserReminder
	nextSendAtCalls  []nextSendAtCall
}

type nextSendAtCall struct {
	id    string
	value *time.Time
}

func (f *fakeReminderRepo) FindSettingsByUserID(context.Context, string) (entity.ReminderSharedSettings, bool, error) {
	return f.settings, f.hasSettings, nil
}

func (f *fakeReminderRepo) FindSettingsByUserIDs(_ context.Context, userIDs []string) (map[string]entity.ReminderSharedSettings, error) {
	settings := make(map[string]entity.ReminderSharedSettings, len(userIDs))

	if !f.hasSettings {
		return settings, nil
	}

	for _, userID := range userIDs {
		settings[userID] = f.settings
	}

	return settings, nil
}

func (f *fakeReminderRepo) UpsertSettings(_ context.Context, settings entity.ReminderSharedSettings) (entity.ReminderSharedSettings, error) {
	f.upsertedSettings = append(f.upsertedSettings, settings)
	f.settings = settings
	f.hasSettings = true

	return settings, nil
}

func (f *fakeReminderRepo) FindByUserID(context.Context, string) ([]entity.UserReminder, error) {
	return f.kinds, nil
}

func (f *fakeReminderRepo) UpsertKind(_ context.Context, reminder entity.UserReminder) (entity.UserReminder, error) {
	f.upsertedKinds = append(f.upsertedKinds, reminder)

	return reminder, nil
}

func (f *fakeReminderRepo) DeactivateKinds(context.Context, string, []entity.ReminderKind) (int, error) {
	return 0, nil
}

func (f *fakeReminderRepo) UpdateNextSendAt(_ context.Context, id string, nextSendAt *time.Time) error {
	f.nextSendAtCalls = append(f.nextSendAtCalls, nextSendAtCall{id: id, value: nextSendAt})

	return nil
}

func (f *fakeReminderRepo) ListDue(context.Context, time.Time, int) ([]entity.ScheduledReminder, error) {
	return f.due, nil
}

func (f *fakeReminderRepo) ListDormant(context.Context, int) ([]entity.ScheduledReminder, error) {
	return f.dormant, nil
}

func (f *fakeReminderRepo) TouchReconciled(context.Context, []string, time.Time) error {
	return nil
}

func jakartaLocation(t *testing.T) *time.Location {
	t.Helper()

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("load Asia/Jakarta: %v", err)
	}

	return loc
}

// TestUpdateReminders_SendHourChangeReschedulesActiveKinds guards the case that
// reads as "I set the hour and nothing ever arrived": the daily reminder was
// switched on at the default hour, then the hour was changed. The already-active
// kind must pick up the new slot, not keep waiting for the old one.
func TestUpdateReminders_SendHourChangeReschedulesActiveKinds(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 9, 30, 15, 0, 0, 0, loc)
	staleSlot := time.Date(2026, 9, 30, 20, 0, 0, 0, loc)

	repo := &fakeReminderRepo{
		hasSettings: true,
		settings: entity.ReminderSharedSettings{
			UserID:   "user-1",
			Timezone: "Asia/Jakarta",
			SendHour: 20,
			QuietHours: quiethours.QuietHours{
				Enabled:      true,
				StartMinutes: 22 * 60,
				EndMinutes:   4*60 + 30,
			},
		},
		kinds: []entity.UserReminder{
			{UserID: "user-1", Kind: entity.ReminderKindDaily, IsActive: true, NextSendAt: &staleSlot},
		},
	}

	service := New(repo, nil, nil, nil, nil, nil).
		WithClock(func() time.Time { return now }).
		WithTierProvider(testTierProvider{tier: entitlement.TierPro})

	sendHour := 18

	if _, err := service.UpdateReminders(context.Background(), UpdateRemindersInput{
		UserID:   "user-1",
		SendHour: &sendHour,
	}); err != nil {
		t.Fatalf("update reminders: %v", err)
	}

	if len(repo.upsertedKinds) != 1 {
		t.Fatalf("expected the active daily kind to be rescheduled once, got %d writes", len(repo.upsertedKinds))
	}

	written := repo.upsertedKinds[0]
	if written.Kind != entity.ReminderKindDaily || !written.IsActive {
		t.Fatalf("unexpected kind write: %+v", written)
	}

	want := time.Date(2026, 9, 30, 18, 0, 0, 0, loc)
	if written.NextSendAt == nil || !written.NextSendAt.Equal(want) {
		t.Errorf("expected next send at %s, got %v", want, written.NextSendAt)
	}
}

// TestUpdateReminders_UnchangedScheduleLeavesKindsAlone keeps BR-REM-3: a patch
// that does not move the schedule and names no kind must not rewrite any kind,
// so switching one reminder on never disturbs another.
func TestUpdateReminders_UnchangedScheduleLeavesKindsAlone(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 9, 30, 15, 0, 0, 0, loc)
	slot := time.Date(2026, 9, 30, 20, 0, 0, 0, loc)

	repo := &fakeReminderRepo{
		hasSettings: true,
		settings: entity.ReminderSharedSettings{
			UserID:   "user-1",
			Timezone: "Asia/Jakarta",
			SendHour: 20,
			QuietHours: quiethours.QuietHours{
				Enabled:      true,
				StartMinutes: 22 * 60,
				EndMinutes:   4*60 + 30,
			},
		},
		kinds: []entity.UserReminder{
			{UserID: "user-1", Kind: entity.ReminderKindDaily, IsActive: true, NextSendAt: &slot},
		},
	}

	service := New(repo, nil, nil, nil, nil, nil).WithClock(func() time.Time { return now })

	sendHour := 20

	if _, err := service.UpdateReminders(context.Background(), UpdateRemindersInput{
		UserID:   "user-1",
		SendHour: &sendHour,
	}); err != nil {
		t.Fatalf("update reminders: %v", err)
	}

	if len(repo.upsertedKinds) != 0 {
		t.Errorf("expected no kind writes when the schedule did not move, got %+v", repo.upsertedKinds)
	}
}

// TestGetReminders_TimezoneChangeReschedulesActiveKinds guards the read path:
// the send hour is a local hour, so a new timezone must re-anchor the stored
// instant rather than leave it in the old zone.
func TestGetReminders_TimezoneChangeReschedulesActiveKinds(t *testing.T) {
	jakarta := jakartaLocation(t)

	london, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Fatalf("load Europe/London: %v", err)
	}

	now := time.Date(2026, 9, 30, 15, 0, 0, 0, jakarta) // 09:00 London
	staleSlot := time.Date(2026, 9, 30, 20, 0, 0, 0, jakarta)

	repo := &fakeReminderRepo{
		hasSettings: true,
		settings: entity.ReminderSharedSettings{
			UserID:   "user-1",
			Timezone: "Asia/Jakarta",
			SendHour: 20,
		},
		kinds: []entity.UserReminder{
			{UserID: "user-1", Kind: entity.ReminderKindDaily, IsActive: true, NextSendAt: &staleSlot},
		},
	}

	service := New(repo, nil, nil, nil, nil, nil).WithClock(func() time.Time { return now })

	if _, err := service.GetReminders(context.Background(), "user-1", "Europe/London"); err != nil {
		t.Fatalf("get reminders: %v", err)
	}

	if len(repo.upsertedKinds) != 1 {
		t.Fatalf("expected the active kind to be re-anchored, got %d writes", len(repo.upsertedKinds))
	}

	want := time.Date(2026, 9, 30, 20, 0, 0, 0, london)
	got := repo.upsertedKinds[0].NextSendAt
	if got == nil || !got.Equal(want) {
		t.Errorf("expected next send at %s, got %v", want, got)
	}
}

func TestUpdateReminders_FreeTierRejectsCustomSendHour(t *testing.T) {
	repo := &fakeReminderRepo{}
	service := New(repo, nil, nil, nil, nil, nil)

	sendHour := 18

	if _, err := service.UpdateReminders(context.Background(), UpdateRemindersInput{
		UserID:   "user-1",
		SendHour: &sendHour,
	}); !errors.Is(err, apperror.ErrReminderCustomSendHourProRequired) {
		t.Fatalf("expected ErrReminderCustomSendHourProRequired, got %v", err)
	}

	if len(repo.upsertedSettings) != 0 || len(repo.upsertedKinds) != 0 {
		t.Fatalf("expected no writes for a rejected patch, got settings=%+v kinds=%+v", repo.upsertedSettings, repo.upsertedKinds)
	}
}

func TestGetReminders_DefaultSendHourIsNotCustom(t *testing.T) {
	repo := &fakeReminderRepo{}
	service := New(repo, nil, nil, nil, nil, nil)

	view, err := service.GetReminders(context.Background(), "user-1", "")
	if err != nil {
		t.Fatalf("get reminders: %v", err)
	}

	if view.SendHour != entity.DefaultSendHour || view.SendHourIsCustom {
		t.Fatalf("expected default sendHour %d with SendHourIsCustom=false, got %d custom=%v", entity.DefaultSendHour, view.SendHour, view.SendHourIsCustom)
	}
}

// TestGetReminders_DowngradedUserSeesDefaultHour guards the reported bug: a user
// who chose a custom hour while Pro keeps that hour in the database after a
// downgrade, and GET used to echo it back as if it were still in force. The read
// model must report the default (and not call it custom), because that is the
// hour the reminder will actually arrive at.
func TestGetReminders_DowngradedUserSeesDefaultHour(t *testing.T) {
	repo := &fakeReminderRepo{
		hasSettings: true,
		settings: entity.ReminderSharedSettings{
			UserID:   "user-1",
			Timezone: "Asia/Jakarta",
			SendHour: 9,
		},
	}

	service := New(repo, nil, nil, nil, nil, nil).
		WithTierProvider(testTierProvider{tier: entitlement.TierFree})

	view, err := service.GetReminders(context.Background(), "user-1", "")
	if err != nil {
		t.Fatalf("get reminders: %v", err)
	}

	if view.SendHour != entity.DefaultSendHour {
		t.Errorf("expected the default hour %d in effect, got %d", entity.DefaultSendHour, view.SendHour)
	}

	if view.SendHourIsCustom {
		t.Errorf("expected SendHourIsCustom=false for a downgraded user, got true")
	}

	// The stored choice is still reported, so the app can explain that the custom
	// hour returns on upgrade, while the effective hour stays the default.
	if view.StoredSendHour != 9 || !view.StoredIsCustom {
		t.Errorf("expected stored hour 9 custom=true, got %d custom=%v", view.StoredSendHour, view.StoredIsCustom)
	}

	// The stored row itself must not be rewritten: MR-12 keeps the choice so an
	// upgrade restores it.
	if len(repo.upsertedSettings) != 0 {
		t.Errorf("expected GET to write nothing, got %+v", repo.upsertedSettings)
	}

	if repo.settings.SendHour != 9 {
		t.Errorf("expected the stored custom hour to survive, got %d", repo.settings.SendHour)
	}
}

// TestGetReminders_ProUserKeepsCustomHour is the counterweight: a Pro user's
// custom hour must still be reported, so the downgrade guard does not quietly
// flatten every custom hour for everyone.
func TestGetReminders_ProUserKeepsCustomHour(t *testing.T) {
	repo := &fakeReminderRepo{
		hasSettings: true,
		settings: entity.ReminderSharedSettings{
			UserID:   "user-1",
			Timezone: "Asia/Jakarta",
			SendHour: 9,
		},
	}

	service := New(repo, nil, nil, nil, nil, nil).
		WithTierProvider(testTierProvider{tier: entitlement.TierPro})

	view, err := service.GetReminders(context.Background(), "user-1", "")
	if err != nil {
		t.Fatalf("get reminders: %v", err)
	}

	if view.SendHour != 9 || !view.SendHourIsCustom {
		t.Fatalf("expected Pro custom hour 9 with SendHourIsCustom=true, got %d custom=%v", view.SendHour, view.SendHourIsCustom)
	}

	if view.StoredSendHour != 9 || !view.StoredIsCustom {
		t.Errorf("expected stored hour 9 custom=true, got %d custom=%v", view.StoredSendHour, view.StoredIsCustom)
	}
}

// TestUpdateReminders_DowngradedUserSchedulesAtDefaultHour guards the write path:
// a downgraded user editing something unrelated must have their active kind
// re-anchored to the default hour, not the stale Pro one, so the next delivery
// lands at the hour the response reports.
func TestUpdateReminders_DowngradedUserSchedulesAtDefaultHour(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 9, 30, 15, 0, 0, 0, loc) // 15:00 local
	staleSlot := time.Date(2026, 9, 30, 9, 0, 0, 0, loc)

	repo := &fakeReminderRepo{
		hasSettings: true,
		settings: entity.ReminderSharedSettings{
			UserID:   "user-1",
			Timezone: "Asia/Jakarta",
			SendHour: 9,
		},
		kinds: []entity.UserReminder{
			{UserID: "user-1", Kind: entity.ReminderKindDaily, IsActive: true, NextSendAt: &staleSlot},
		},
	}

	service := New(repo, nil, nil, nil, &fakePlanReader{state: PlanState{PlanID: "plan-1"}, ok: true}, nil).
		WithClock(func() time.Time { return now }).
		WithTierProvider(testTierProvider{tier: entitlement.TierFree})

	enableDaily := true

	if _, err := service.UpdateReminders(context.Background(), UpdateRemindersInput{
		UserID: "user-1",
		Kinds:  map[string]bool{"daily": enableDaily},
	}); err != nil {
		t.Fatalf("update reminders: %v", err)
	}

	if len(repo.upsertedKinds) != 1 {
		t.Fatalf("expected the active daily kind to be written once, got %d", len(repo.upsertedKinds))
	}

	want := time.Date(2026, 9, 30, 20, 0, 0, 0, loc)
	got := repo.upsertedKinds[0].NextSendAt
	if got == nil || !got.Equal(want) {
		t.Errorf("expected next send at the default hour %s, got %v", want, got)
	}
}

// TestUpdateReminders_ScheduleMoveIsJudgedOnTheEffectiveHour guards the churn
// case: scheduleMoved is compared on the hour in effect, not the stored one, so a
// patch that names only one kind never rewrites another kind's schedule just
// because the stored hour differs from what is in effect.
func TestUpdateReminders_ScheduleMoveIsJudgedOnTheEffectiveHour(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 9, 30, 15, 0, 0, 0, loc)
	slot := time.Date(2026, 9, 30, 20, 0, 0, 0, loc)

	repo := &fakeReminderRepo{
		hasSettings: true,
		settings: entity.ReminderSharedSettings{
			UserID:   "user-1",
			Timezone: "Asia/Jakarta",
			SendHour: 9,
		},
		kinds: []entity.UserReminder{
			{UserID: "user-1", Kind: entity.ReminderKindDaily, IsActive: true, NextSendAt: &slot},
			{UserID: "user-1", Kind: entity.ReminderKindWeekend, IsActive: true, NextSendAt: &slot},
		},
	}

	service := New(repo, nil, nil, nil, &fakePlanReader{state: PlanState{PlanID: "plan-1"}, ok: true}, nil).
		WithClock(func() time.Time { return now }).
		WithTierProvider(testTierProvider{tier: entitlement.TierPro})

	// The patch names only daily. If the stale stored hour were counted as a
	// schedule move, weekend would be rewritten too — the churn this guards
	// against. It is named while Pro only so the enable is allowed; the point is
	// that no *other* kind moves.
	enableDaily := true

	if _, err := service.UpdateReminders(context.Background(), UpdateRemindersInput{
		UserID: "user-1",
		Kinds:  map[string]bool{"daily": enableDaily},
	}); err != nil {
		t.Fatalf("update reminders: %v", err)
	}

	if len(repo.upsertedKinds) != 1 || repo.upsertedKinds[0].Kind != entity.ReminderKindDaily {
		t.Errorf("expected only the named daily kind to be written, got %+v", repo.upsertedKinds)
	}
}

// TestNextWeekendSlot_AnchorsToFriday pins Task 2: the weekend reminder's
// next_send_at must land on the coming Friday, not on "tomorrow", so the UI
// shows the correct day and the row is not evaluated as due every day.
func TestNextWeekendSlot_AnchorsToFriday(t *testing.T) {
	loc := jakartaLocation(t)
	scheduled := entity.ReminderSharedSettings{
		Timezone: "Asia/Jakarta",
		SendHour: 20,
		QuietHours: quiethours.QuietHours{
			Enabled:      true,
			StartMinutes: 22 * 60,
			EndMinutes:   4*60 + 30,
		},
	}

	// Wednesday 2026-09-30, 15:00 → the coming Friday is 2026-10-02 at 20:00.
	now := time.Date(2026, 9, 30, 15, 0, 0, 0, loc)
	slot := nextWeekendSlot(now, scheduled, loc)

	if slot == nil {
		t.Fatal("expected a weekend slot")
	}

	want := time.Date(2026, 10, 2, 20, 0, 0, 0, loc)
	if !slot.Equal(want) {
		t.Errorf("expected weekend slot on Friday %s, got %s", want, slot)
	}
}

// TestNextWeekendSlot_AdvancesPastThisFriday pins the rollover: when today is
// already Friday and its send hour has passed, the weekend reminder must wait for
// the following Friday, never scheduling in the past.
func TestNextWeekendSlot_AdvancesPastThisFriday(t *testing.T) {
	loc := jakartaLocation(t)
	scheduled := entity.ReminderSharedSettings{
		Timezone: "Asia/Jakarta",
		SendHour: 20,
		QuietHours: quiethours.QuietHours{
			Enabled:      true,
			StartMinutes: 22 * 60,
			EndMinutes:   4*60 + 30,
		},
	}

	// Friday 2026-10-02, 21:00 — the 20:00 slot has already passed, so the next
	// Friday is 2026-10-09 at 20:00.
	now := time.Date(2026, 10, 2, 21, 0, 0, 0, loc)
	slot := nextWeekendSlot(now, scheduled, loc)

	if slot == nil {
		t.Fatal("expected a weekend slot")
	}

	want := time.Date(2026, 10, 9, 20, 0, 0, 0, loc)
	if !slot.Equal(want) {
		t.Errorf("expected weekend slot on the following Friday %s, got %s", want, slot)
	}
}

// TestSlotForKind_WeekendUsesFridayWhileDailyUsesNextSlot pins that only the
// weekend kind is Friday-anchored; daily keeps the ordinary next slot.
func TestSlotForKind_WeekendUsesFridayWhileDailyUsesNextSlot(t *testing.T) {
	loc := jakartaLocation(t)
	scheduled := entity.ReminderSharedSettings{
		Timezone: "Asia/Jakarta",
		SendHour: 20,
		QuietHours: quiethours.QuietHours{
			Enabled:      true,
			StartMinutes: 22 * 60,
			EndMinutes:   4*60 + 30,
		},
	}

	// Wednesday 2026-09-30, 15:00.
	now := time.Date(2026, 9, 30, 15, 0, 0, 0, loc)

	daily := slotForKind(entity.ReminderKindDaily, now, scheduled, loc)
	if daily == nil || !daily.Equal(time.Date(2026, 9, 30, 20, 0, 0, 0, loc)) {
		t.Errorf("expected daily slot today 20:00, got %v", daily)
	}

	weekend := slotForKind(entity.ReminderKindWeekend, now, scheduled, loc)
	if weekend == nil || !weekend.Equal(time.Date(2026, 10, 2, 20, 0, 0, 0, loc)) {
		t.Errorf("expected weekend slot Friday 2026-10-02 20:00, got %v", weekend)
	}
}
