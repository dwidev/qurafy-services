// Package requestid resolves a client-supplied idempotency key into a value the
// database can store, in one place so every domain agrees on what it means.
//
// The clients are mobile and send whatever their retry layer produced, which is
// often not a UUID: a 13-digit Unix millisecond timestamp is common. A key that
// is already a UUID is kept as-is so the id the client sent is the id that is
// stored; anything else is hashed into a deterministic UUID, so the same retry
// maps to the same row and idempotency holds without rejecting the request.
package requestid

import (
	"strings"

	"github.com/google/uuid"
)

// Resolve turns a raw client key into a canonical UUID string.
//
//   - A nil or blank key yields a fresh random UUID: the client did not ask for
//     idempotency, so each call is its own op.
//   - A key that already parses as a UUID is returned normalized, preserving the
//     exact id the client chose.
//   - Any other key is hashed (SHA-1 over a fixed namespace), producing the same
//     UUID every time for the same input.
func Resolve(raw *string) string {
	if raw == nil {
		return uuid.NewString()
	}

	value := strings.TrimSpace(*raw)
	if value == "" {
		return uuid.NewString()
	}

	if _, err := uuid.Parse(value); err == nil {
		return value
	}

	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(value)).String()
}

// Canonical returns the UUID form of a raw key without the "blank means new id"
// fallback. It answers the repository's question -- "can this be stored as the
// request_id column?" -- for a value that already passed through Resolve or came
// straight from a caller. It reports false only for a blank input; a non-UUID
// input is hashed, never dropped, so a client retry stays idempotent.
func Canonical(raw string) (string, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", false
	}

	if _, err := uuid.Parse(value); err == nil {
		return value, true
	}

	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(value)).String(), true
}
