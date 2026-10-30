package adapter

import (
	"context"
	"time"

	notificationentity "qurafy-services/internal/notification/entity"
	recapusecase "qurafy-services/internal/recap/usecase"
)

// NotificationRecap adapts the recap domain's weekly read model into the
// numbers-only summary a recap message may carry. It lives here, like the other
// cross-domain adapters, so the notification domain never reads recap tables and
// the recap domain stays unaware that a notification exists.
type NotificationRecap struct {
	recaps *recapusecase.Service
}

// NewNotificationRecap builds a NotificationRecap adapter.
func NewNotificationRecap(recaps *recapusecase.Service) *NotificationRecap {
	return &NotificationRecap{recaps: recaps}
}

// WeeklyRecapSummary returns the recap for the week beginning at weekStart, or
// false when there is nothing to announce.
//
// The fan-out has already gated the reader on tier before calling this, so it
// reads through WeeklyRecapForPro and skips the tier re-check that the HTTP
// endpoint still performs. A reader who is somehow not Pro simply produces an
// empty recap — false, not a failure. Any other error is reported, so a genuine
// read failure is not silently swallowed.
func (a *NotificationRecap) WeeklyRecapSummary(ctx context.Context, userID string, weekStart time.Time) (notificationentity.WeeklyRecapSummary, bool, error) {
	if a.recaps == nil {
		return notificationentity.WeeklyRecapSummary{}, false, nil
	}

	recap, err := a.recaps.WeeklyRecapForPro(ctx, userID, weekStart.Format("2006-01-02"))
	if err != nil {
		return notificationentity.WeeklyRecapSummary{}, false, err
	}

	if recap.IsEmpty {
		return notificationentity.WeeklyRecapSummary{}, false, nil
	}

	return notificationentity.WeeklyRecapSummary{
		WeekStart:            weekStart,
		WeekLabel:            recap.WeekLabel,
		ActiveDays:           recap.ActiveDays,
		TotalPagesRead:       recap.TotalPagesRead,
		TotalDurationMinutes: recap.TotalReading.Minutes,
		TargetMetDays:        recap.TargetMetDays,
	}, true, nil
}
