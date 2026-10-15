package container

import (
	"context"
	"log/slog"

	appfirebase "qurafy-services/internal/firebase"
	"qurafy-services/pkg/push"

	firebase "firebase.google.com/go/v4"
)

// buildFCMSender creates the single FCM sender shared by every push-enabled job.
// A misconfiguration only disables delivery, it does not crash the server.
func buildFCMSender(ctx context.Context, app *firebase.App, logger *slog.Logger) push.Sender {
	messagingClient, err := appfirebase.NewMessagingClient(ctx, app)
	if err != nil {
		logger.Error("initialize Firebase Messaging; push delivery disabled", "error", err)
		return nil
	}

	return push.NewFCMSender(messagingClient)
}
