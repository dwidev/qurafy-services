package usecase

import (
	"context"
	"fmt"
	"testing"

	"qurafy-services/pkg/apperror"
)

// TestCreateGroupSession_RejectsSubMinuteDuration locks the one-minute floor on
// the group path too.
//
// A group share and a personal session write the same kind of row, and the
// weekly recap sums both into per-schedule durations. Letting the group path
// accept a sub-minute share would keep producing the "0 menit but counted as
// activity" rows the personal floor exists to prevent.
func TestCreateGroupSession_RejectsSubMinuteDuration(t *testing.T) {
	for _, seconds := range []int{0, 59} {
		t.Run(fmt.Sprintf("%ds", seconds), func(t *testing.T) {
			svc, _, groupID, slotID := seedStartedGroup(t, "u-host")

			_, err := svc.CreateGroupSession(context.Background(), CreateGroupSessionInput{
				ReadingSource: "app",
				GroupID:       groupID, UserID: "u-host", SlotID: slotID,
				Start: verse(2, 1), End: ptrVerse(verse(2, 5)),
				StartedAt: startedAtFixed(), DurationSeconds: ptrInt(seconds),
			})
			if apperror.As(err).Code != apperror.ErrInvalidRequest.Code {
				t.Fatalf("%ds must be rejected as invalid request, got %v", seconds, err)
			}
		})
	}
}

// TestCreateGroupSession_AcceptsExactlyOneMinute is the other side of the
// boundary: a full minute is a real reading and must be saved.
func TestCreateGroupSession_AcceptsExactlyOneMinute(t *testing.T) {
	svc, _, groupID, slotID := seedStartedGroup(t, "u-host")

	if _, err := svc.CreateGroupSession(context.Background(), CreateGroupSessionInput{
		ReadingSource: "app",
		GroupID:       groupID, UserID: "u-host", SlotID: slotID,
		Start: verse(2, 1), End: ptrVerse(verse(2, 5)),
		StartedAt: startedAtFixed(), DurationSeconds: ptrInt(60),
	}); err != nil {
		t.Fatalf("exactly 60s must be accepted, got %v", err)
	}
}
