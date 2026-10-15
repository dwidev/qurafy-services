package usecase

import (
	"context"
	"errors"
	"testing"

	"qurafy-services/internal/user/entity"
	"qurafy-services/internal/user/repository"
)

type mockTimezoneRepo struct {
	getFn    func(ctx context.Context, userID string) (string, error)
	updateFn func(ctx context.Context, userID, timezone string) (string, error)
}

func (m *mockTimezoneRepo) GetTimezone(ctx context.Context, userID string) (string, error) {
	if m.getFn != nil {
		return m.getFn(ctx, userID)
	}
	return "", nil
}

func (m *mockTimezoneRepo) UpdateTimezone(ctx context.Context, userID, timezone string) (string, error) {
	if m.updateFn != nil {
		return m.updateFn(ctx, userID, timezone)
	}
	return timezone, nil
}

func TestGetTimezone_DefaultsWhenNotFound(t *testing.T) {
	repo := &mockTimezoneRepo{
		getFn: func(ctx context.Context, userID string) (string, error) {
			return "", repository.ErrNotFound
		},
	}
	svc := New(repo)

	tz, err := svc.GetTimezone(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if tz.Timezone != entity.DefaultTimezone {
		t.Errorf("expected default '%s', got '%s'", entity.DefaultTimezone, tz.Timezone)
	}
}

func TestGetTimezone_ReturnsStored(t *testing.T) {
	repo := &mockTimezoneRepo{
		getFn: func(ctx context.Context, userID string) (string, error) {
			return "Asia/Makassar", nil
		},
	}
	svc := New(repo)

	tz, err := svc.GetTimezone(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if tz.Timezone != "Asia/Makassar" {
		t.Errorf("expected 'Asia/Makassar', got '%s'", tz.Timezone)
	}
}

func TestUpdateTimezone_ValidatesAndStores(t *testing.T) {
	repo := &mockTimezoneRepo{}
	svc := New(repo)

	// Valid IANA name is trimmed and stored.
	tz, err := svc.UpdateTimezone(context.Background(), "user-1", "  Asia/Jayapura  ")
	if err != nil {
		t.Fatalf("unexpected error for valid timezone: %v", err)
	}
	if tz.Timezone != "Asia/Jayapura" {
		t.Errorf("expected 'Asia/Jayapura', got '%s'", tz.Timezone)
	}

	// Empty is rejected.
	if _, err := svc.UpdateTimezone(context.Background(), "user-1", "   "); err == nil {
		t.Error("expected error for empty timezone, got nil")
	}

	// Invalid IANA name is rejected.
	if _, err := svc.UpdateTimezone(context.Background(), "user-1", "Not/AZone"); err == nil {
		t.Error("expected error for invalid timezone, got nil")
	}
}

func TestUpdateTimezone_PropagatesRepoError(t *testing.T) {
	repo := &mockTimezoneRepo{
		updateFn: func(ctx context.Context, userID, timezone string) (string, error) {
			return "", errors.New("boom")
		},
	}
	svc := New(repo)

	if _, err := svc.UpdateTimezone(context.Background(), "user-1", "Asia/Jakarta"); err == nil {
		t.Error("expected repo error to propagate, got nil")
	}
}
