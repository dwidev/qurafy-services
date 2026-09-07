package firebase

import (
	"context"
	"fmt"
	"strings"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/auth"

	"qurafy-services/internal/auth/entity"
	"qurafy-services/pkg/apperror"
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
	if strings.TrimSpace(raw) == "" {
		return entity.FirebaseIdentity{}, apperror.ErrGoogleTokenRequired
	}

	token, err := v.client.VerifyIDToken(ctx, raw)
	if err != nil {
		errStr := strings.ToLower(err.Error())
		if auth.IsIDTokenExpired(err) || strings.Contains(errStr, "expired") {
			return entity.FirebaseIdentity{}, apperror.ErrGoogleTokenExpired
		}
		if auth.IsIDTokenInvalid(err) || strings.Contains(errStr, "invalid") {
			return entity.FirebaseIdentity{}, apperror.ErrGoogleTokenInvalid
		}
		return entity.FirebaseIdentity{}, apperror.WithMessage(apperror.ErrGoogleTokenInvalid, fmt.Sprintf("Google token verification failed: %v", err))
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

	if identity.FirebaseUID == "" || identity.Email == "" {
		return entity.FirebaseIdentity{}, apperror.WithMessage(apperror.ErrGoogleTokenInvalid, "Google ID token missing email or UID claim")
	}

	return identity, nil
}
