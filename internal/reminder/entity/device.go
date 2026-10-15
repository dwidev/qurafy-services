package entity

import "time"

// DevicePlatform is the platform a push token belongs to.
type DevicePlatform string

const (
	DevicePlatformAndroid DevicePlatform = "android"
	DevicePlatformIOS     DevicePlatform = "ios"
	DevicePlatformWeb     DevicePlatform = "web"
)

// IsValidDevicePlatform reports whether the value is a known platform.
func IsValidDevicePlatform(value string) bool {
	switch DevicePlatform(value) {
	case DevicePlatformAndroid, DevicePlatformIOS, DevicePlatformWeb:
		return true
	default:
		return false
	}
}

// MaxDevicesPerUser guards against unbounded token accumulation. It is an
// operational bound, not a product rule.
const MaxDevicesPerUser = 10

// MaxDeviceTokenLength bounds an incoming token. Provider tokens are far
// shorter; the bound exists so a request cannot store an arbitrarily large
// string.
const MaxDeviceTokenLength = 4096

// UserDevice is one registered app installation and its push token.
type UserDevice struct {
	ID            string
	UserID        string
	Token         string
	Platform      DevicePlatform
	DeviceID      *string
	IsActive      bool
	LastSeenAt    time.Time
	InvalidatedAt *time.Time
}
