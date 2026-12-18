package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"qurafy-services/internal/settings/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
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

func (m *mockSettingsRepo) FindLanguage(context.Context, string) (string, bool, error) {
	return "", false, nil
}

func (m *mockSettingsRepo) FindLanguages(context.Context, []string) (map[string]string, error) {
	return nil, nil
}

func (m *mockSettingsRepo) FindPeriodLengthDays(context.Context, string) (int, bool, error) {
	return 0, false, nil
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

	if settings.MushafTheme != "classic" {
		t.Errorf("expected default mushafTheme 'classic', got '%s'", settings.MushafTheme)
	}

	if settings.Language != "id" {
		t.Errorf("expected default language 'id', got '%s'", settings.Language)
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

type mockTierProvider struct {
	tier entitlement.Tier
	err  error
}

func (m mockTierProvider) Tier(context.Context, string) (entitlement.Tier, error) {
	return m.tier, m.err
}

func TestUpdateSettings_MushafTheme(t *testing.T) {
	t.Run("free theme is accepted for free user", func(t *testing.T) {
		current := entity.DefaultSettings("user-1")
		repo := &mockSettingsRepo{
			findByUserIDFn: func(context.Context, string) (entity.UserSettings, bool, error) {
				return current, true, nil
			},
		}

		theme := "zaitun"
		updated, err := New(repo).UpdateSettings(context.Background(), UpdateSettingsInput{
			UserID:      "user-1",
			MushafTheme: &theme,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if updated.MushafTheme != "zaitun" {
			t.Errorf("expected mushafTheme 'zaitun', got '%s'", updated.MushafTheme)
		}
	})

	t.Run("pro theme is rejected for free user", func(t *testing.T) {
		current := entity.DefaultSettings("user-1")
		upserted := false
		repo := &mockSettingsRepo{
			findByUserIDFn: func(context.Context, string) (entity.UserSettings, bool, error) {
				return current, true, nil
			},
			upsertFn: func(_ context.Context, settings entity.UserSettings) (entity.UserSettings, error) {
				upserted = true

				return settings, nil
			},
		}

		theme := "krem"
		_, err := New(repo).UpdateSettings(context.Background(), UpdateSettingsInput{
			UserID:      "user-1",
			MushafTheme: &theme,
		})
		if !errors.Is(err, apperror.ErrMushafThemeProRequired) {
			t.Fatalf("expected ErrMushafThemeProRequired, got %v", err)
		}

		if upserted {
			t.Error("rejected theme must not be persisted")
		}
	})

	t.Run("pro theme is accepted for pro user", func(t *testing.T) {
		current := entity.DefaultSettings("user-1")
		repo := &mockSettingsRepo{
			findByUserIDFn: func(context.Context, string) (entity.UserSettings, bool, error) {
				return current, true, nil
			},
		}
		svc := New(repo).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

		theme := "nila"
		updated, err := svc.UpdateSettings(context.Background(), UpdateSettingsInput{
			UserID:      "user-1",
			MushafTheme: &theme,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if updated.MushafTheme != "nila" {
			t.Errorf("expected mushafTheme 'nila', got '%s'", updated.MushafTheme)
		}
	})

	t.Run("unknown theme is rejected", func(t *testing.T) {
		current := entity.DefaultSettings("user-1")
		repo := &mockSettingsRepo{
			findByUserIDFn: func(context.Context, string) (entity.UserSettings, bool, error) {
				return current, true, nil
			},
		}

		theme := "apa-saja"
		_, err := New(repo).UpdateSettings(context.Background(), UpdateSettingsInput{
			UserID:      "user-1",
			MushafTheme: &theme,
		})
		if code := apperror.As(err).Code; code != apperror.ErrInvalidRequest.Code {
			t.Fatalf("expected INVALID_REQUEST, got %s (%v)", code, err)
		}
	})

	t.Run("omitted field keeps stored theme for pro user", func(t *testing.T) {
		current := entity.DefaultSettings("user-1")
		current.MushafTheme = "sutra"
		repo := &mockSettingsRepo{
			findByUserIDFn: func(context.Context, string) (entity.UserSettings, bool, error) {
				return current, true, nil
			},
		}
		svc := New(repo).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

		fontSize := 30
		updated, err := svc.UpdateSettings(context.Background(), UpdateSettingsInput{
			UserID:         "user-1",
			ArabicFontSize: &fontSize,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if updated.MushafTheme != "sutra" {
			t.Errorf("expected stored mushafTheme 'sutra', got '%s'", updated.MushafTheme)
		}
	})

	t.Run("downgraded user with stored pro theme gets classic on unrelated patch", func(t *testing.T) {
		current := entity.DefaultSettings("user-1")
		current.MushafTheme = "gading"
		var saved entity.UserSettings
		repo := &mockSettingsRepo{
			findByUserIDFn: func(context.Context, string) (entity.UserSettings, bool, error) {
				return current, true, nil
			},
			upsertFn: func(_ context.Context, settings entity.UserSettings) (entity.UserSettings, error) {
				saved = settings
				return settings, nil
			},
		}

		fontSize := 30
		updated, err := New(repo).UpdateSettings(context.Background(), UpdateSettingsInput{
			UserID:         "user-1",
			ArabicFontSize: &fontSize,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if updated.MushafTheme != "classic" || saved.MushafTheme != "classic" {
			t.Errorf("expected downgraded mushafTheme reset to classic, got %q (saved %q)", updated.MushafTheme, saved.MushafTheme)
		}
	})

	t.Run("stale client echoing stored pro theme is reset, not rejected", func(t *testing.T) {
		current := entity.DefaultSettings("user-1")
		current.MushafTheme = "gading"
		repo := &mockSettingsRepo{
			findByUserIDFn: func(context.Context, string) (entity.UserSettings, bool, error) {
				return current, true, nil
			},
		}

		theme := "gading"
		updated, err := New(repo).UpdateSettings(context.Background(), UpdateSettingsInput{
			UserID:      "user-1",
			MushafTheme: &theme,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if updated.MushafTheme != "classic" {
			t.Errorf("expected stale pro theme reset to classic, got '%s'", updated.MushafTheme)
		}
	})

	t.Run("downgraded user picking a different pro theme is still rejected", func(t *testing.T) {
		current := entity.DefaultSettings("user-1")
		current.MushafTheme = "gading"
		repo := &mockSettingsRepo{
			findByUserIDFn: func(context.Context, string) (entity.UserSettings, bool, error) {
				return current, true, nil
			},
		}

		theme := "nila"
		_, err := New(repo).UpdateSettings(context.Background(), UpdateSettingsInput{
			UserID:      "user-1",
			MushafTheme: &theme,
		})
		if !errors.Is(err, apperror.ErrMushafThemeProRequired) {
			t.Fatalf("expected ErrMushafThemeProRequired, got %v", err)
		}
	})
}

func TestGetSettings_ResetsProMushafThemeForFreeUser(t *testing.T) {
	stored := entity.DefaultSettings("user-1")
	stored.MushafTheme = "gading"
	var saved *entity.UserSettings
	repo := &mockSettingsRepo{
		findByUserIDFn: func(context.Context, string) (entity.UserSettings, bool, error) {
			if saved != nil {
				return *saved, true, nil
			}
			return stored, true, nil
		},
		upsertFn: func(_ context.Context, settings entity.UserSettings) (entity.UserSettings, error) {
			copy := settings
			saved = &copy
			return settings, nil
		},
	}

	settings, err := New(repo).GetSettings(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if settings.MushafTheme != "classic" {
		t.Fatalf("expected downgraded mushafTheme 'classic', got '%s'", settings.MushafTheme)
	}
	if saved == nil || saved.MushafTheme != "classic" {
		t.Fatalf("expected reset to be persisted, saved=%+v", saved)
	}

	proSaved := false
	proRepo := &mockSettingsRepo{
		findByUserIDFn: func(context.Context, string) (entity.UserSettings, bool, error) {
			return stored, true, nil
		},
		upsertFn: func(_ context.Context, settings entity.UserSettings) (entity.UserSettings, error) {
			proSaved = true
			return settings, nil
		},
	}
	proSettings, err := New(proRepo).WithTierProvider(mockTierProvider{tier: entitlement.TierPro}).GetSettings(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if proSettings.MushafTheme != "gading" || proSaved {
		t.Fatalf("expected pro user to keep stored theme without upsert, got %q saved=%v", proSettings.MushafTheme, proSaved)
	}
}

func TestUpdateSettings_Language(t *testing.T) {
	current := entity.DefaultSettings("user-1")
	repo := &mockSettingsRepo{
		findByUserIDFn: func(context.Context, string) (entity.UserSettings, bool, error) {
			return current, true, nil
		},
	}
	svc := New(repo)

	valid := "en"
	updated, err := svc.UpdateSettings(context.Background(), UpdateSettingsInput{UserID: "user-1", Language: &valid})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if updated.Language != "en" {
		t.Errorf("language = %q, want en", updated.Language)
	}

	invalid := "fr"
	_, err = svc.UpdateSettings(context.Background(), UpdateSettingsInput{UserID: "user-1", Language: &invalid})
	if err == nil {
		t.Fatal("expected an invalid language to be rejected")
	}

	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Code != apperror.ErrInvalidRequest.Code {
		t.Errorf("error = %v, want INVALID_REQUEST", err)
	}

	if appErr.HTTPStatus != 400 {
		t.Errorf("status = %d, want 400", appErr.HTTPStatus)
	}
}

// The settings response carries the stored language as a JSON field, so the app
// can read it back without a separate endpoint.
func TestUserSettings_MarshalsLanguage(t *testing.T) {
	raw, err := json.Marshal(entity.DefaultSettings("user-1"))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	if !strings.Contains(string(raw), `"language":"id"`) {
		t.Errorf("settings JSON is missing language: %s", raw)
	}
}
