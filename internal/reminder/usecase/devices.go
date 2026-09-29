package usecase

import (
	"context"
	"strings"

	"qurafy-services/internal/reminder/entity"
	"qurafy-services/pkg/apperror"
)

// RegisterDevice stores or refreshes a push token. It is safe to call on every
// app start: a token already registered for this user is refreshed in place,
// and the ceiling only applies to genuinely new devices. deviceID is optional
// and only distinguishes several installations of one reader.
func (s *Service) RegisterDevice(ctx context.Context, userID string, token string, platform string, deviceID *string) error {
	if strings.TrimSpace(userID) == "" {
		return apperror.ErrInvalidRequest
	}

	trimmedToken := strings.TrimSpace(token)
	if trimmedToken == "" {
		return apperror.WithMessage(apperror.ErrInvalidRequest, "token must not be empty")
	}

	if len(trimmedToken) > entity.MaxDeviceTokenLength {
		return apperror.WithMessage(apperror.ErrInvalidRequest, "token is too long")
	}

	if !entity.IsValidDevicePlatform(platform) {
		return apperror.WithMessage(
			apperror.ErrInvalidRequest,
			"platform must be one of android, ios, web",
		)
	}

	var trimmedDeviceID *string
	if deviceID != nil {
		value := strings.TrimSpace(*deviceID)
		if value != "" {
			trimmedDeviceID = &value
		}
	}

	devices, err := s.devices.FindActiveByUserID(ctx, userID)
	if err != nil {
		return err
	}

	if len(devices) >= entity.MaxDevicesPerUser && !containsToken(devices, trimmedToken) {
		return apperror.WithMessage(
			apperror.ErrReminderDeviceLimitExceeded,
			"at most 10 devices may be registered",
		)
	}

	_, err = s.devices.Upsert(ctx, entity.UserDevice{
		UserID:   userID,
		Token:    trimmedToken,
		Platform: entity.DevicePlatform(platform),
		DeviceID: trimmedDeviceID,
	})

	return err
}

// UnregisterDevice switches a token off, for instance when the user signs out.
// An unknown token succeeds: the caller wants it gone, and it is.
func (s *Service) UnregisterDevice(ctx context.Context, userID string, token string) error {
	if strings.TrimSpace(userID) == "" {
		return apperror.ErrInvalidRequest
	}

	trimmedToken := strings.TrimSpace(token)
	if trimmedToken == "" {
		return apperror.WithMessage(apperror.ErrInvalidRequest, "token must not be empty")
	}

	return s.devices.Deactivate(ctx, userID, trimmedToken)
}

func containsToken(devices []entity.UserDevice, token string) bool {
	for _, device := range devices {
		if device.Token == token {
			return true
		}
	}

	return false
}
