package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"qurafy-services/internal/settings/entity"
	"qurafy-services/pkg/apperror"
)

type recordingInvalidator struct {
	users []string
}

func (r *recordingInvalidator) InvalidateAnalytics(_ context.Context, userID string) error {
	r.users = append(r.users, userID)
	return nil
}

func TestProfileFields_DefaultNullAndSetClear(t *testing.T) {
	ctx := context.Background()
	repo := &mockSettingsRepo{}
	invalidator := &recordingInvalidator{}
	svc := New(repo).WithAnalyticsCache(invalidator)

	current, err := svc.GetSettings(ctx, "user-1")
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if current.Gender != nil || current.DailyTargetMinutes != nil {
		t.Fatalf("defaults must be null, got gender=%v target=%v", current.Gender, current.DailyTargetMinutes)
	}

	body, err := json.Marshal(current)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, want := range []string{`"gender":null`, `"dailyTargetMinutes":null`} {
		if !contains(string(body), want) {
			t.Errorf("payload missing %s: %s", want, body)
		}
	}

	gender := entity.GenderFemale
	minutes := 45
	updated, err := svc.UpdateSettings(ctx, UpdateSettingsInput{
		UserID:             "user-1",
		Gender:             &gender,
		DailyTargetMinutes: &minutes,
	})
	if err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	if updated.Gender == nil || *updated.Gender != "female" {
		t.Errorf("gender = %v, want female", updated.Gender)
	}
	if updated.DailyTargetMinutes == nil || *updated.DailyTargetMinutes != 45 {
		t.Errorf("target = %v, want 45", updated.DailyTargetMinutes)
	}
	if len(invalidator.users) != 1 || invalidator.users[0] != "user-1" {
		t.Errorf("analytics cache was not invalidated: %v", invalidator.users)
	}

	cleared, err := svc.UpdateSettings(ctx, UpdateSettingsInput{
		UserID:                  "user-1",
		ClearGender:             true,
		ClearDailyTargetMinutes: true,
	})
	if err != nil {
		t.Fatalf("clear: %v", err)
	}
	if cleared.Gender != nil || cleared.DailyTargetMinutes != nil {
		t.Errorf("clear failed: gender=%v target=%v", cleared.Gender, cleared.DailyTargetMinutes)
	}
}

func TestProfileFields_ValidationRejectsBadValues(t *testing.T) {
	ctx := context.Background()
	svc := New(&mockSettingsRepo{})

	cases := []struct {
		name  string
		input UpdateSettingsInput
	}{
		{"gender x", UpdateSettingsInput{UserID: "user-1", Gender: strPtr("x")}},
		{"target 4", UpdateSettingsInput{UserID: "user-1", DailyTargetMinutes: intPtr(4)}},
		{"target 241", UpdateSettingsInput{UserID: "user-1", DailyTargetMinutes: intPtr(241)}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.UpdateSettings(ctx, tc.input)
			var appErr *apperror.Error
			if !errors.As(err, &appErr) || appErr.HTTPStatus != 400 {
				t.Fatalf("error = %v, want 400 invalid request", err)
			}
		})
	}
}

func strPtr(v string) *string { return &v }
func intPtr(v int) *int       { return &v }

func contains(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}

func TestProfileFields_HaidSettingsDefaultAndToggle(t *testing.T) {
	ctx := context.Background()
	svc := New(&mockSettingsRepo{})

	current, err := svc.GetSettings(ctx, "user-1")
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if current.HaidEnabled || !current.HaidQuranNotice {
		t.Errorf("haid defaults = %v/%v, want false/true", current.HaidEnabled, current.HaidQuranNotice)
	}

	enabled, notice := true, false
	updated, err := svc.UpdateSettings(ctx, UpdateSettingsInput{
		UserID: "user-1", HaidEnabled: &enabled, HaidQuranNotice: &notice,
	})
	if err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	if !updated.HaidEnabled || updated.HaidQuranNotice {
		t.Errorf("haid settings = %v/%v, want true/false", updated.HaidEnabled, updated.HaidQuranNotice)
	}
}

func TestPeriodLengthDays_SetValidateAndClear(t *testing.T) {
	ctx := context.Background()
	repo := &mockSettingsRepo{}
	svc := New(repo)

	current, err := svc.GetSettings(ctx, "user-1")
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if current.PeriodLengthDays != nil {
		t.Fatalf("default periodLengthDays = %v, want nil", *current.PeriodLengthDays)
	}

	body, err := json.Marshal(current)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !contains(string(body), `"periodLengthDays":null`) {
		t.Errorf("payload missing null periodLengthDays: %s", body)
	}

	five := 5
	updated, err := svc.UpdateSettings(ctx, UpdateSettingsInput{UserID: "user-1", PeriodLengthDays: &five})
	if err != nil {
		t.Fatalf("set: %v", err)
	}
	if updated.PeriodLengthDays == nil || *updated.PeriodLengthDays != 5 {
		t.Errorf("periodLengthDays = %v, want 5", updated.PeriodLengthDays)
	}

	cleared, err := svc.UpdateSettings(ctx, UpdateSettingsInput{UserID: "user-1", ClearPeriodLengthDays: true})
	if err != nil {
		t.Fatalf("clear: %v", err)
	}
	if cleared.PeriodLengthDays != nil {
		t.Errorf("clear failed: %v", *cleared.PeriodLengthDays)
	}

	for _, bad := range []int{2, 11} {
		value := bad
		_, err := svc.UpdateSettings(ctx, UpdateSettingsInput{UserID: "user-1", PeriodLengthDays: &value})
		var appErr *apperror.Error
		if !errors.As(err, &appErr) || appErr.HTTPStatus != 400 {
			t.Errorf("periodLengthDays %d error = %v, want 400", bad, err)
		}
	}
}

func TestProfileOnboardingCompleted_DefaultFalseAndPersistsTrue(t *testing.T) {
	ctx := context.Background()
	var stored entity.UserSettings
	hasStored := false
	repo := &mockSettingsRepo{
		findByUserIDFn: func(context.Context, string) (entity.UserSettings, bool, error) {
			if !hasStored {
				return entity.UserSettings{}, false, nil
			}
			return stored, true, nil
		},
		upsertFn: func(_ context.Context, settings entity.UserSettings) (entity.UserSettings, error) {
			stored = settings
			hasStored = true
			return settings, nil
		},
	}
	svc := New(repo)

	current, err := svc.GetSettings(ctx, "user-1")
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if current.ProfileOnboardingCompleted {
		t.Fatalf("default profileOnboardingCompleted = true, want false")
	}

	body, err := json.Marshal(current)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !contains(string(body), `"profileOnboardingCompleted":false`) {
		t.Errorf("payload missing false profileOnboardingCompleted: %s", body)
	}

	completed := true
	updated, err := svc.UpdateSettings(ctx, UpdateSettingsInput{
		UserID:                     "user-1",
		ProfileOnboardingCompleted: &completed,
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if !updated.ProfileOnboardingCompleted {
		t.Errorf("profileOnboardingCompleted = false, want true")
	}

	// PATCH parsial tanpa field ini tidak boleh mengubah nilai yang tersimpan.
	unrelated, err := svc.UpdateSettings(ctx, UpdateSettingsInput{
		UserID: "user-1",
		Theme:  strPtr("dark"),
	})
	if err != nil {
		t.Fatalf("partial update: %v", err)
	}
	if !unrelated.ProfileOnboardingCompleted {
		t.Errorf("profileOnboardingCompleted lost after partial update without the field")
	}
	if unrelated.Theme != "dark" {
		t.Errorf("theme = %q, want dark", unrelated.Theme)
	}
}
