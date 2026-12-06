// Package requestctx carries request-scoped values that both the HTTP layer and
// the response helpers need without importing each other.
package requestctx

import (
	"context"
	"sync"
)

type userIDKey struct{}

// Holder is a mutable slot installed early in the request chain. A middleware
// that runs deeper (authentication) can fill it without replacing the outer
// request, which is what the access logger reads after the handler returns.
type Holder struct {
	mu     sync.Mutex
	userID string
}

type holderKey struct{}

// WithHolder puts a fresh holder on the context.
func WithHolder(ctx context.Context) context.Context {
	return context.WithValue(ctx, holderKey{}, &Holder{})
}

func (h *Holder) set(userID string) {
	h.mu.Lock()
	h.userID = userID
	h.mu.Unlock()
}

func (h *Holder) get() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.userID
}

// WithUserID stores the authenticated user's id. When a Holder is present it
// fills that mutable slot, so the outer access logger can read it after the
// handler; otherwise it stores an immutable value for direct callers.
func WithUserID(ctx context.Context, userID string) context.Context {
	if userID == "" {
		return ctx
	}

	if holder, ok := ctx.Value(holderKey{}).(*Holder); ok {
		holder.set(userID)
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

	if holder, ok := ctx.Value(holderKey{}).(*Holder); ok {
		if userID := holder.get(); userID != "" {
			return userID
		}
	}

	userID, _ := ctx.Value(userIDKey{}).(string)
	return userID
}
