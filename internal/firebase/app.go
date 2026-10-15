package firebase

import (
	"context"
	"fmt"

	firebase "firebase.google.com/go/v4"
)

// NewApp builds the Firebase app shared by every client this service needs.
// Credentials come from Application Default Credentials or
// GOOGLE_APPLICATION_CREDENTIALS; the service-account JSON is never read by
// this code and must never be committed.
func NewApp(ctx context.Context, projectID string) (*firebase.App, error) {
	if projectID == "" {
		return nil, fmt.Errorf("FIREBASE_PROJECT_ID is required")
	}

	app, err := firebase.NewApp(ctx, &firebase.Config{ProjectID: projectID})
	if err != nil {
		return nil, fmt.Errorf("initialize Firebase app: %w", err)
	}

	return app, nil
}
