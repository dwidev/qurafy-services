package repository

import "context"

// TimezoneRepository reads and writes the user's timezone.
type TimezoneRepository interface {
	GetTimezone(ctx context.Context, userID string) (string, error)
	UpdateTimezone(ctx context.Context, userID, timezone string) (string, error)
}
