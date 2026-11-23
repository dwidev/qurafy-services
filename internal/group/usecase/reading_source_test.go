package usecase

import (
	"context"
	"testing"

	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/readingsource"
)

// TestCreateGroupSession_ReadingSourceRequired: sesi grup juga wajib membawa
// sumber bacaan (BR-CORE-10); hanya app/physical yang diterima.
func TestCreateGroupSession_ReadingSourceRequired(t *testing.T) {
	for _, raw := range []string{"", "unknown"} {
		t.Run(raw, func(t *testing.T) {
			svc, _, groupID, slotID := seedStartedGroup(t, "u-host")

			_, err := svc.CreateGroupSession(context.Background(), CreateGroupSessionInput{
				ReadingSource: raw,
				GroupID:       groupID, UserID: "u-host", SlotID: slotID,
				Start: verse(2, 1), End: ptrVerse(verse(2, 5)),
				StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
			})
			if apperror.As(err).Code != apperror.ErrInvalidRequest.Code {
				t.Fatalf("readingSource %q must be rejected as invalid request, got %v", raw, err)
			}
		})
	}
}

// TestCreateGroupSession_StoresPhysicalSource memastikan flag benar-benar
// tersimpan, bukan hanya divalidasi.
func TestCreateGroupSession_StoresPhysicalSource(t *testing.T) {
	svc, store, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	if _, err := svc.CreateGroupSession(ctx, CreateGroupSessionInput{
		ReadingSource: string(readingsource.Physical),
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 5)),
		StartedAt: startedAtFixed(), DurationSeconds: ptrInt(600),
	}); err != nil {
		t.Fatalf("CreateGroupSession: %v", err)
	}

	sessions := store.sessions[groupID]
	if len(sessions) != 1 {
		t.Fatalf("stored sessions = %d, want 1", len(sessions))
	}
	if sessions[0].ReadingSource != readingsource.Physical {
		t.Errorf("stored source = %q, want physical", sessions[0].ReadingSource)
	}
}
