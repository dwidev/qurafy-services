// Package requestctx carries request-scoped values that both the HTTP layer and
// the response helpers need without importing each other.
package requestctx

import "context"

type userIDKey struct{}

// WithUserID stores the authenticated user's id on the request context.
func WithUserID(ctx context.Context, userID string) context.Context {
	if userID == "" {
		return ctx
	}

	return context.WithValue(ctx, userIDKey{}, userID)
}

// UserID returns the authenticated user's id, or an empty string when the
// request is anonymous.
func UserID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}

	userID, _ := ctx.Value(userIDKey{}).(string)
	return userID
}
