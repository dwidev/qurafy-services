package firebase

import (
	"context"
	"fmt"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/messaging"
)

// NewMessagingClient builds the FCM client the reminder job sends through. It
// reuses the app built by NewApp, so the credentials and the auth client come
// from the same place.
func NewMessagingClient(ctx context.Context, app *firebase.App) (*messaging.Client, error) {
	client, err := app.Messaging(ctx)
	if err != nil {
		return nil, fmt.Errorf("initialize Firebase Messaging client: %w", err)
	}

	return client, nil
}
