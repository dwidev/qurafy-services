package usecase

import (
	"context"
	"testing"

	"qurafy-services/internal/settings/entity"
)

type mockSettingsRepo struct {
	findByUserIDFn func(ctx context.Context, userID string) (entity.UserSettings, bool, error)
	upsertFn       func(ctx context.Context, settings entity.UserSettings) (entity.UserSettings, error)
}

func (m *mockSettingsRepo) FindByUserID(ctx context.Context, userID string) (entity.UserSettings, bool, error) {
	if m.findByUserIDFn != nil {
		return m.findByUserIDFn(ctx, userID)
	}
	return entity.UserSettings{}, false, nil
}

func (m *mockSettingsRepo) Upsert(ctx context.Context, settings entity.UserSettings) (entity.UserSettings, error) {
	if m.upsertFn != nil {
		return m.upsertFn(ctx, settings)
	}
	return settings, nil
}

func TestGetSettings_CreatesDefaultsWhenNotFound(t *testing.T) {
	repo := &mockSettingsRepo{}
	svc := New(repo)

	settings, err := svc.GetSettings(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if settings.UserID != "user-1" {
		t.Errorf("expected userID 'user-1', got '%s'", settings.UserID)
	}

	if settings.Theme != "light" {
		t.Errorf("expected default theme 'light', got '%s'", settings.Theme)
	}

	if settings.ArabicFontSize != 36 {
		t.Errorf("expected default arabicFontSize 36, got %d", settings.ArabicFontSize)
	}

	if settings.ArabicFontFamily != "indopak" {
		t.Errorf("expected default arabicFontFamily 'indopak', got '%s'", settings.ArabicFontFamily)
	}

	if settings.RecitationID != 7 {
		t.Errorf("expected default recitationID 7, got %d", settings.RecitationID)
	}
}

func TestUpdateSettings_ValidatesAndUpdates(t *testing.T) {
	current := entity.DefaultSettings("user-1")
	repo := &mockSettingsRepo{
		findByUserIDFn: func(ctx context.Context, userID string) (entity.UserSettings, bool, error) {
			return current, true, nil
		},
	}
	svc := New(repo)

	theme := "dark"
	mode := "mushaf"
	fontSize := 28
	fontFamily := "uthmanic"
	recitationID := 2
	showTrans := true
	showTajweed := false

	updated, err := svc.UpdateSettings(context.Background(), UpdateSettingsInput{
		UserID:           "user-1",
		Theme:            &theme,
		ReaderMode:       &mode,
		ArabicFontSize:   &fontSize,
		ArabicFontFamily: &fontFamily,
		RecitationID:     &recitationID,
		ShowTranslation:  &showTrans,
		ShowTajweed:      &showTajweed,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if updated.Theme != "dark" || updated.ReaderMode != "mushaf" || updated.ArabicFontSize != 28 || updated.ArabicFontFamily != "uthmanic" || updated.RecitationID != 2 || updated.ShowTajweed != false {
		t.Errorf("expected updated fields, got %+v", updated)
	}

	// Valid font families
	for _, validFont := range []string{"scheherazade", "uthmanic", "indopak", "amiri"} {
		f := validFont
		updated, err = svc.UpdateSettings(context.Background(), UpdateSettingsInput{
			UserID:           "user-1",
			ArabicFontFamily: &f,
		})
		if err != nil {
			t.Fatalf("unexpected error for font '%s': %v", validFont, err)
		}
		if updated.ArabicFontFamily != validFont {
			t.Errorf("expected font '%s', got '%s'", validFont, updated.ArabicFontFamily)
		}
	}

	// Valid font sizes
	for _, validSize := range []int{24, 36, 52} {
		s := validSize
		updated, err = svc.UpdateSettings(context.Background(), UpdateSettingsInput{
			UserID:         "user-1",
			ArabicFontSize: &s,
		})
		if err != nil {
			t.Fatalf("unexpected error for font size '%d': %v", validSize, err)
		}
		if updated.ArabicFontSize != validSize {
			t.Errorf("expected font size '%d', got '%d'", validSize, updated.ArabicFontSize)
		}
	}

	// Invalid font size (< 24 or > 52)
	invalidSizeMin := 23
	_, err = svc.UpdateSettings(context.Background(), UpdateSettingsInput{
		UserID:         "user-1",
		ArabicFontSize: &invalidSizeMin,
	})
	if err == nil {
		t.Error("expected error for arabicFontSize 23, got nil")
	}

	invalidSizeMax := 53
	_, err = svc.UpdateSettings(context.Background(), UpdateSettingsInput{
		UserID:         "user-1",
		ArabicFontSize: &invalidSizeMax,
	})
	if err == nil {
		t.Error("expected error for arabicFontSize 53, got nil")
	}

	// Invalid font family
	invalidFont := "roboto"
	_, err = svc.UpdateSettings(context.Background(), UpdateSettingsInput{
		UserID:           "user-1",
		ArabicFontFamily: &invalidFont,
	})
	if err == nil {
		t.Error("expected error for invalid arabic font family 'roboto', got nil")
	}

	// Invalid recitation ID
	invalidRecitationID := 0
	_, err = svc.UpdateSettings(context.Background(), UpdateSettingsInput{
		UserID:       "user-1",
		RecitationID: &invalidRecitationID,
	})
	if err == nil {
		t.Error("expected error for invalid recitation ID 0, got nil")
	}

	// Invalid theme
	invalidTheme := "blue"
	_, err = svc.UpdateSettings(context.Background(), UpdateSettingsInput{
		UserID: "user-1",
		Theme:  &invalidTheme,
	})
	if err == nil {
		t.Error("expected error for invalid theme 'blue', got nil")
	}
}
