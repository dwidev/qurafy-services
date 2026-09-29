package apperror

import (
	"errors"
	"fmt"
)

type Error struct {
	Code       string
	Message    string
	HTTPStatus int
}

func (e *Error) Error() string { return e.Message }

func (e *Error) Unwrap() error { return nil }

func New(code, message string, status int) *Error {
	return &Error{Code: code, Message: message, HTTPStatus: status}
}

var (
	ErrInvalidRequest      = New("INVALID_REQUEST", "request is invalid", 400)
	ErrGoogleTokenRequired = New("INVALID_GOOGLE_TOKEN", "Google ID token is required", 400)
	ErrGoogleTokenInvalid  = New("INVALID_GOOGLE_TOKEN", "Google ID token is invalid", 401)
	ErrGoogleTokenExpired  = New("EXPIRED_GOOGLE_TOKEN", "Google ID token has expired", 401)
	ErrAccessTokenRequired = New("UNAUTHORIZED", "Bearer token is required", 401)
	ErrAccessTokenInvalid  = New("INVALID_ACCESS_TOKEN", "access token is invalid", 401)
	ErrAccessTokenExpired  = New("EXPIRED_ACCESS_TOKEN", "access token has expired", 401)
	ErrInvalidCredentials  = New("INVALID_CREDENTIALS", "invalid credentials", 401)
	ErrInvalidRefreshToken = New("INVALID_REFRESH_TOKEN", "refresh token is invalid", 401)
	ErrUnauthorized        = New("UNAUTHORIZED", "authentication is required", 401)
	ErrTokenRevoked        = New("TOKEN_REVOKED", "access token has been revoked", 401)
	ErrUserMismatch        = New("TOKEN_USER_MISMATCH", "token does not belong to the authenticated user", 403)
	ErrLogoutFailed        = New("LOGOUT_FAILED", "could not logout", 500)
	ErrInternal            = New("INTERNAL_SERVER_ERROR", "internal server error", 500)
	ErrDatabaseUnavailable = New("DATABASE_UNAVAILABLE", "database is unavailable", 503)
	ErrRedisUnavailable    = New("REDIS_UNAVAILABLE", "redis is unavailable", 503)

	ErrReminderKindInvalid         = New("REMINDER_KIND_INVALID", "reminder kind is not recognised", 400)
	ErrReminderSendHourInvalid     = New("REMINDER_SEND_HOUR_INVALID", "sendHour must be a whole hour between 0 and 23", 400)
	ErrReminderTimezoneInvalid     = New("REMINDER_TIMEZONE_INVALID", "timezone must be a valid IANA name", 400)
	ErrReminderQuietHoursInvalid   = New("REMINDER_QUIET_HOURS_INVALID", "quiet hours are invalid", 400)
	ErrReminderQuietHoursTooLong   = New("REMINDER_QUIET_HOURS_TOO_LONG", "quiet hours must leave at least 4 hours free each day", 422)
	ErrReminderSendHourConflict    = New("REMINDER_SEND_HOUR_CONFLICTS_QUIET_HOURS", "sendHour falls inside quiet hours with no allowed time within 2 hours", 422)
	ErrReminderTierRequired        = New("REMINDER_TIER_REQUIRED", "this reminder requires Qurafy Pro", 422)
	ErrReminderDailyLimitExceeded  = New("REMINDER_DAILY_LIMIT_EXCEEDED", "reminder limit for this package is exceeded", 422)
	ErrReminderDeviceLimitExceeded = New("REMINDER_DEVICE_LIMIT_EXCEEDED", "device limit reached", 422)
	ErrReminderPlanRequired        = New("REMINDER_PLAN_REQUIRED", "a khatam plan is required before reminders can be enabled", 409)

	// Notification centre. There is deliberately no NOTIFICATION_NOT_FOUND:
	// mark-read answers 204 unconditionally so the endpoint cannot be used to
	// probe for another reader's notification ids.
	ErrNotificationCategoryInvalid  = New("NOTIFICATION_CATEGORY_INVALID", "notification category is not recognised", 400)
	ErrNotificationSendHourInvalid  = New("NOTIFICATION_SEND_HOUR_INVALID", "hikmahSendHour must be a whole hour between 0 and 23", 400)
	ErrNotificationSendHourConflict = New("NOTIFICATION_SEND_HOUR_CONFLICTS_QUIET_HOURS", "hikmahSendHour falls inside quiet hours with no allowed time within 2 hours", 422)
)

func WithMessage(base *Error, message string) *Error {
	return New(base.Code, message, base.HTTPStatus)
}

func As(err error) *Error {
	if err == nil {
		return nil
	}

	if appErr, ok := errors.AsType[*Error](err); ok {
		return appErr
	}

	return ErrInternal
}

func Wrap(base *Error, err error) error {
	if err == nil {
		return base
	}
	return fmt.Errorf("%w: %v", base, err)
}
