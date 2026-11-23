package apperror_test

import (
	"testing"

	"qurafy-services/pkg/apperror"
)

func TestAppError_SentinelMapping(t *testing.T) {
	testCases := []struct {
		err        *apperror.Error
		wantCode   string
		wantStatus int
	}{
		{apperror.ErrArchiveExportProRequired, "ARCHIVE_EXPORT_PRO_REQUIRED", 422},
		{apperror.ErrArchiveShareProRequired, "ARCHIVE_SHARE_PRO_REQUIRED", 422},
		{apperror.ErrReminderCustomSendHourProRequired, "REMINDER_CUSTOM_SEND_HOUR_PRO_REQUIRED", 422},
		{apperror.ErrReminderBehindHourInvalid, "REMINDER_BEHIND_HOUR_INVALID", 400},
		{apperror.ErrReminderTierRequired, "REMINDER_TIER_REQUIRED", 422},
		{apperror.ErrAnalyticsProRequired, "ANALYTICS_PRO_REQUIRED", 422},
		{apperror.ErrWeeklyRecapProRequired, "WEEKLY_RECAP_PRO_REQUIRED", 422},
		{apperror.ErrMushafThemeProRequired, "MUSHAF_THEME_PRO_REQUIRED", 422},
		{apperror.ErrGroupKhatamHostProRequired, "GROUP_KHATAM_HOST_PRO_REQUIRED", 422},
		{apperror.ErrGroupMemberLimitExceeded, "GROUP_MEMBER_LIMIT_EXCEEDED", 422},
		{apperror.ErrGroupInvitationExpired, "GROUP_INVITATION_EXPIRED", 410},
		{apperror.ErrGroupInvitationInvalid, "GROUP_INVITATION_INVALID", 404},
	}

	for _, tc := range testCases {
		t.Run(tc.wantCode, func(t *testing.T) {
			if tc.err == nil {
				t.Fatalf("expected error %s to be non-nil", tc.wantCode)
			}
			if tc.err.Code != tc.wantCode {
				t.Errorf("Code = %q, want %q", tc.err.Code, tc.wantCode)
			}
			if tc.err.HTTPStatus != tc.wantStatus {
				t.Errorf("HTTPStatus = %d, want %d", tc.err.HTTPStatus, tc.wantStatus)
			}
			if tc.err.Error() == "" {
				t.Errorf("Message for %s should not be empty", tc.wantCode)
			}
		})
	}
}
