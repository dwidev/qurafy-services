package usecase

import (
	"context"
	"testing"

	"qurafy-services/pkg/i18n"
	"qurafy-services/pkg/push"
)

func entitlementService(t *testing.T, devices *fakeDevices, sender *fakeSender, languages fakeLanguages) *Service {
	t.Helper()

	return newTestService(
		&fakeItemRepo{},
		newFakeDailyVerseRepo(),
		newFakePreferencesRepo(),
		poolOf(3),
		devices,
		&fakeProgress{},
		&fakeSchedule{schedule: defaultScheduleFor()},
	).
		WithSender(sender).
		WithLanguageReader(languages)
}

func TestNotifyEntitlement_GraceCarriesCopy(t *testing.T) {
	sender := &fakeSender{}
	service := entitlementService(t,
		&fakeDevices{tokens: map[string][]string{"user-1": {"token-1"}}},
		sender,
		fakeLanguages{"user-1": "en"},
	)

	if err := service.NotifyEntitlement(context.Background(), "user-1", "grace", "evt-1"); err != nil {
		t.Fatalf("NotifyEntitlement: %v", err)
	}

	messages := sender.sent()
	if len(messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(messages))
	}

	message := messages[0]
	if message.Silent {
		t.Error("grace must be visible, not silent")
	}
	if message.Title != i18n.T(i18n.LocaleEN, "subscription.grace.title") {
		t.Errorf("title = %q", message.Title)
	}
	if message.Body != i18n.T(i18n.LocaleEN, "subscription.grace.body") {
		t.Errorf("body = %q", message.Body)
	}
	if message.ChannelID != push.ChannelSubscription {
		t.Errorf("channel = %q, want %q", message.ChannelID, push.ChannelSubscription)
	}
	if message.Data["type"] != "entitlement" || message.Data["reason"] != "grace" || message.Data["eventId"] != "evt-1" {
		t.Errorf("unexpected payload: %v", message.Data)
	}
}

func TestNotifyEntitlement_OtherReasonsAreSilent(t *testing.T) {
	for _, reason := range []string{"purchase", "renewal", "cancelled", "expired", "refunded", "revoked", "paused"} {
		t.Run(reason, func(t *testing.T) {
			sender := &fakeSender{}
			service := entitlementService(t,
				&fakeDevices{tokens: map[string][]string{"user-1": {"token-1"}}},
				sender,
				fakeLanguages{"user-1": "id"},
			)

			if err := service.NotifyEntitlement(context.Background(), "user-1", reason, "evt-1"); err != nil {
				t.Fatalf("NotifyEntitlement: %v", err)
			}

			messages := sender.sent()
			if len(messages) != 1 {
				t.Fatalf("expected 1 message, got %d", len(messages))
			}

			message := messages[0]
			if !message.Silent {
				t.Errorf("%s must be silent", reason)
			}
			if message.Title != "" || message.Body != "" {
				t.Errorf("%s must carry no visible copy, got %q / %q", reason, message.Title, message.Body)
			}
			if message.Data["reason"] != reason {
				t.Errorf("reason = %q, want %q", message.Data["reason"], reason)
			}
		})
	}
}

func TestNotifyEntitlement_NoTokensSendsNothing(t *testing.T) {
	sender := &fakeSender{}
	service := entitlementService(t, &fakeDevices{}, sender, fakeLanguages{})

	if err := service.NotifyEntitlement(context.Background(), "user-1", "grace", "evt-1"); err != nil {
		t.Fatalf("NotifyEntitlement: %v", err)
	}

	if messages := sender.sent(); len(messages) != 0 {
		t.Errorf("expected no message without a device, got %d", len(messages))
	}
}

func TestNotifyEntitlement_StaleTokensAreRetired(t *testing.T) {
	sender := &fakeSender{result: push.Result{SuccessCount: 1, MessageID: "m-1", StaleTokens: []string{"old-token"}}}
	devices := &fakeDevices{tokens: map[string][]string{"user-1": {"old-token"}}}
	service := entitlementService(t, devices, sender, fakeLanguages{})

	if err := service.NotifyEntitlement(context.Background(), "user-1", "renewal", "evt-1"); err != nil {
		t.Fatalf("NotifyEntitlement: %v", err)
	}

	if len(devices.invalidated) != 1 || devices.invalidated[0] != "old-token" {
		t.Errorf("stale token not retired: %v", devices.invalidated)
	}
}
