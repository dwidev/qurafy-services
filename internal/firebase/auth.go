package firebase

import (
	"context"
	"fmt"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/auth"

	"qurafy-services/internal/auth/entity"
)

type AuthVerifier struct {
	client *auth.Client
}

func NewAuthVerifier(ctx context.Context, projectID string) (*AuthVerifier, error) {
	if projectID == "" {
		return nil, fmt.Errorf("FIREBASE_PROJECT_ID is required")
	}
	app, err := firebase.NewApp(ctx, &firebase.Config{ProjectID: projectID})
	if err != nil {
		return nil, fmt.Errorf("initialize Firebase app: %w", err)
	}
	client, err := app.Auth(ctx)
	if err != nil {
		return nil, fmt.Errorf("initialize Firebase Auth client: %w", err)
	}
	return &AuthVerifier{client: client}, nil
}

func (v *AuthVerifier) Verify(ctx context.Context, raw string) (entity.FirebaseIdentity, error) {
	token, err := v.client.VerifyIDToken(ctx, raw)
	if err != nil {
		return entity.FirebaseIdentity{}, err
	}
	identity := entity.FirebaseIdentity{FirebaseUID: token.UID}
	if value, ok := token.Claims["name"].(string); ok {
		identity.Name = value
	}
	if value, ok := token.Claims["email"].(string); ok {
		identity.Email = value
	}
	if value, ok := token.Claims["picture"].(string); ok {
		identity.Image = value
	}
	return identity, nil
}
