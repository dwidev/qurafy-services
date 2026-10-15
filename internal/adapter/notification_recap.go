package adapter

import (
	"context"
	"time"

	notificationentity "qurafy-services/internal/notification/entity"
	recapusecase "qurafy-services/internal/recap/usecase"
	"qurafy-services/pkg/apperror"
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
// The recap usecase is Pro-gated and returns ErrWeeklyRecapProRequired for a
// free reader. That is not an error here: the fan-out already gates on tier, and
// a reader who is not Pro simply has no recap — false, not a failure. Any other
// error is reported, so a genuine read failure is not silently swallowed.
func (a *NotificationRecap) WeeklyRecapSummary(ctx context.Context, userID string, weekStart time.Time) (notificationentity.WeeklyRecapSummary, bool, error) {
	if a.recaps == nil {
		return notificationentity.WeeklyRecapSummary{}, false, nil
	}

	recap, err := a.recaps.GetWeeklyRecap(ctx, userID, weekStart.Format("2006-01-02"))
	if err != nil {
		if err == apperror.ErrWeeklyRecapProRequired {
			return notificationentity.WeeklyRecapSummary{}, false, nil
		}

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
		TotalDurationMinutes: recap.TotalDurationMinutes,
		TargetMetDays:        recap.TargetMetDays,
	}, true, nil
}
