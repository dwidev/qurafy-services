package adapter

import (
	"context"

	notificationusecase "qurafy-services/internal/notification/usecase"
)

// NotificationGroup satisfies the group domain's GroupNotifier port by delegating
// to the notification service. The group domain stays ignorant of the
// notification domain's tables: it hands over the fact, and the notification
// service decides whether to record, push, or suppress.
type NotificationGroup struct {
	notifications *notificationusecase.Service
}

// NewNotificationGroup builds a NotificationGroup adapter.
func NewNotificationGroup(notifications *notificationusecase.Service) *NotificationGroup {
	return &NotificationGroup{notifications: notifications}
}

func (a *NotificationGroup) RecordGroupTurn(ctx context.Context, userID, groupID, groupName string) error {
	return a.notifications.RecordGroupTurn(ctx, userID, groupID, groupName)
}

func (a *NotificationGroup) RecordGroupTurns(ctx context.Context, groupID, groupName string, userIDs []string) (int, error) {
	return a.notifications.RecordGroupTurns(ctx, groupID, groupName, userIDs)
}

func (a *NotificationGroup) RecordRelayOpened(ctx context.Context, groupID, groupName string, openedCount int, memberIDs []string) (int, error) {
	return a.notifications.RecordRelayOpened(ctx, groupID, groupName, openedCount, memberIDs)
}

func (a *NotificationGroup) RecordMemberJoined(ctx context.Context, groupID, groupName, newMemberID string, notifyUserIDs []string) (int, error) {
	return a.notifications.RecordMemberJoined(ctx, groupID, groupName, newMemberID, notifyUserIDs)
}

func (a *NotificationGroup) RecordInviteAccepted(ctx context.Context, groupID, groupName, newMemberID, hostUserID string) (int, error) {
	return a.notifications.RecordInviteAccepted(ctx, groupID, groupName, newMemberID, hostUserID)
}

func (a *NotificationGroup) RecordGroupCompleted(ctx context.Context, groupID, groupName string, memberIDs []string) (int, error) {
	return a.notifications.RecordGroupCompleted(ctx, groupID, groupName, memberIDs)
}
