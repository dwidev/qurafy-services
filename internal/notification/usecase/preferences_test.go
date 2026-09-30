package usecase

import (
	"context"
	"testing"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/pkg/quiethours"
)

func preferencesService(schedule entity.Schedule) *Service {
	return newTestService(
		&fakeItemRepo{},
		newFakeDailyVerseRepo(),
		newFakePreferencesRepo(),
		poolOf(3),
		&fakeDevices{},
		&fakeProgress{},
		&fakeSchedule{schedule: schedule},
	)
}

// TestGetPreferencesUsesTheGlobalHour pins the fixed hour: the reader has no
// choice to make, so a brand-new reader is shown the 05:00 slot.
func TestGetPreferencesUsesTheGlobalHour(t *testing.T) {
	service := preferencesService(entity.Schedule{
		Timezone: "Asia/Jakarta",
		QuietHours: quiethours.QuietHours{
			Enabled:      true,
			StartMinutes: 22 * 60,
			EndMinutes:   4*60 + 30,
		},
	})

	view, err := service.GetPreferences(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("get preferences: %v", err)
	}

	if !view.HikmahEnabled {
		t.Error("expected the verse to be on by default (BR-NOTIF-10)")
	}

	if view.EffectiveSendTime != "05:00" {
		t.Errorf("expected the fixed hour 05:00, got %q", view.EffectiveSendTime)
	}

	if view.Shifted {
		t.Error("expected no shift for a quiet window that does not cover 05:00")
	}
}

// TestUpdatePreferencesNeverRejectsAnUnrelatedToggle keeps the switch usable: a
// quiet window that swallows 05:00 shifts the verse instead of failing, and
// toggling the achievement channel is never refused because of it.
func TestUpdatePreferencesNeverRejectsAnUnrelatedToggle(t *testing.T) {
	service := preferencesService(entity.Schedule{
		Timezone: "Asia/Jakarta",
		QuietHours: quiethours.QuietHours{
			Enabled:      true,
			StartMinutes: 4 * 60,
			EndMinutes:   7 * 60,
		},
	})

	enabled := false

	view, err := service.UpdatePreferences(context.Background(), UpdatePreferencesInput{
		UserID:            "user-1",
		PencapaianEnabled: &enabled,
	})
	if err != nil {
		t.Fatalf("expected the toggle to be accepted, got %v", err)
	}

	if view.PencapaianEnabled {
		t.Error("expected the achievement switch to be off")
	}

	if view.EffectiveSendTime != "03:59" {
		t.Errorf("expected the verse shifted to 03:59, got %q", view.EffectiveSendTime)
	}

	if !view.Shifted {
		t.Error("expected shifted to be true")
	}
}
