package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/notification/entity"
)

// TestReconcileHikmahDormant_WritesOncePerBatch guards the Prioritas 4 batch
// write: a pass over N dormant readers must issue one UpdateNextSendAtBatch, not
// one UpdateNextSendAt per reader.
func TestReconcileHikmahDormant_WritesOncePerBatch(t *testing.T) {
	service, _, _, preferences, _ := testService(t)
	ctx := context.Background()
	now := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)

	preferences.dormant = []entity.ScheduledPreference{
		{Preferences: entity.Preferences{UserID: "user-1", HikmahEnabled: true}, Schedule: defaultScheduleFor()},
		{Preferences: entity.Preferences{UserID: "user-2", HikmahEnabled: true}, Schedule: defaultScheduleFor()},
		{Preferences: entity.Preferences{UserID: "user-3", HikmahEnabled: true}, Schedule: defaultScheduleFor()},
	}

	revived, err := service.ReconcileHikmahDormant(ctx, now, 10)
	if err != nil {
		t.Fatalf("reconcile hikmah dormant: %v", err)
	}

	if revived != 3 {
		t.Errorf("expected 3 revived, got %d", revived)
	}

	if preferences.batchCalls != 1 {
		t.Errorf("expected one batched update, got %d", preferences.batchCalls)
	}

	// All three readers must have a next send time set through the batch.
	for _, userID := range []string{"user-1", "user-2", "user-3"} {
		if preferences.nextSends[userID] == nil {
			t.Errorf("expected %s to have a next send time", userID)
		}
	}
}
