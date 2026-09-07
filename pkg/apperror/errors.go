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
