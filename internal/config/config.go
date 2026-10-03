package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is loaded once from the environment. Every field is required: there are
// no default values, on purpose.
//
// A default is a guess about what the operator meant, and a wrong guess about a
// duration or a credential shows up far from its cause. An unset access-token
// TTL once defaulted to nanoseconds, and an unset reminder interval produced a
// job that spun on a 300-nanosecond timer. Both looked like bugs somewhere else.
// Failing at startup with the missing key named is cheaper than either.
type Config struct {
	AppVersion        string
	Port              string
	DatabaseURL       string
	RedisURL          string
	ShutdownTimeout   time.Duration
	JWTSecret         string
	FirebaseProjectID string
	AccessTokenTTL    time.Duration
	RefreshTokenTTL   time.Duration
	BasicAuthUser     string
	BasicAuthPassword string

	ReminderEnabled         bool
	ReminderTickInterval    time.Duration
	ReminderCatchUp         time.Duration
	ReminderConcurrency     int
	ReminderDefaultSendHour int

	NotificationEnabled           bool
	NotificationFlushInterval     time.Duration
	NotificationReconcileInterval time.Duration
	NotificationConcurrency       int

	// In-app-purchase webhook secrets, one per store. They are optional while
	// the store integrations are not live: an unset secret leaves that provider
	// unconfigured, and the webhook for it is rejected rather than trusted. They
	// become required (see validateIAPSecrets) only once a provider is enabled
	// with IAP_REQUIRED_PROVIDERS.
	PlayStoreWebhookSecret string
	AppStoreWebhookSecret  string

	// IAPRequiredProviders names the providers that must have a secret for the
	// process to start. Empty means none are required, which is the state while
	// the stores are not connected.
	IAPRequiredProviders []string
}

// Load reads the environment and reports every problem it finds at once, so a
// half-configured environment takes one pass to fix rather than one restart per
// missing key.
func Load() (Config, error) {
	var problems []error

	appVersion, err := requireEnv("APP_VERSION")
	problems = collect(problems, err)

	port, err := requireEnv("PORT")
	problems = collect(problems, err)

	databaseURL, err := requireEnv("DATABASE_URL")
	problems = collect(problems, err)

	redisURL, err := requireEnv("REDIS_URL")
	problems = collect(problems, err)

	jwtSecret, err := requireEnv("JWT_SECRET")
	problems = collect(problems, err)

	firebaseProjectID, err := requireEnv("FIREBASE_PROJECT_ID")
	problems = collect(problems, err)

	basicAuthUser, err := requireEnv("BASIC_AUTH_USER")
	problems = collect(problems, err)

	basicAuthPassword, err := requireEnv("BASIC_AUTH_PASSWORD")
	problems = collect(problems, err)

	shutdownTimeout, err := requireSeconds("SHUTDOWN_TIMEOUT")
	problems = collect(problems, err)

	accessTTL, err := requireSeconds("ACCESS_TOKEN_TTL_SECONDS")
	problems = collect(problems, err)

	refreshTTL, err := requireSeconds("REFRESH_TOKEN_TTL_SECONDS")
	problems = collect(problems, err)

	reminderEnabled, err := requireBool("REMINDER_ENABLED")
	problems = collect(problems, err)

	reminderTick, err := requireSeconds("REMINDER_TICK_SECONDS")
	problems = collect(problems, err)

	reminderCatchUp, err := requireSeconds("REMINDER_CATCHUP_WINDOW_SECONDS")
	problems = collect(problems, err)

	reminderConcurrency, err := requirePositiveInt("REMINDER_DELIVERY_CONCURRENCY")
	problems = collect(problems, err)

	reminderDefaultSendHour, err := optionalSendHour("REMINDER_DEFAULT_SEND_HOUR")
	problems = collect(problems, err)

	notificationEnabled, err := requireBool("NOTIFICATION_ENABLED")
	problems = collect(problems, err)

	notificationFlush, err := requireSeconds("NOTIFICATION_FLUSH_SECONDS")
	problems = collect(problems, err)

	notificationReconcile, err := requireSeconds("NOTIFICATION_RECONCILE_SECONDS")
	problems = collect(problems, err)

	notificationConcurrency, err := requirePositiveInt("NOTIFICATION_DELIVERY_CONCURRENCY")
	problems = collect(problems, err)

	playStoreWebhookSecret := optionalEnv("PLAY_STORE_WEBHOOK_SECRET")
	appStoreWebhookSecret := optionalEnv("APP_STORE_WEBHOOK_SECRET")
	iapRequiredProviders := optionalList("IAP_REQUIRED_PROVIDERS")

	// A catch-up window shorter than the tick can never observe a due reminder
	// before it is stale, which would silently cancel every send. Fail at
	// startup rather than at 03:00.
	problems = collect(problems, validateReminderWindow(reminderTick, reminderCatchUp))

	// A provider named as required with no secret would start the process and
	// then reject every notification from it, which looks like the store being
	// down. Fail at startup with the missing secret named.
	problems = collect(problems, validateIAPSecrets(iapRequiredProviders, map[string]string{
		"play_store": playStoreWebhookSecret,
		"app_store":  appStoreWebhookSecret,
	}))

	if len(problems) > 0 {
		return Config{}, errors.Join(problems...)
	}

	return Config{
		AppVersion:        appVersion,
		Port:              port,
		DatabaseURL:       databaseURL,
		RedisURL:          redisURL,
		ShutdownTimeout:   shutdownTimeout,
		JWTSecret:         jwtSecret,
		FirebaseProjectID: firebaseProjectID,
		AccessTokenTTL:    accessTTL,
		RefreshTokenTTL:   refreshTTL,
		BasicAuthUser:     basicAuthUser,
		BasicAuthPassword: basicAuthPassword,

		ReminderEnabled:         reminderEnabled,
		ReminderTickInterval:    reminderTick,
		ReminderCatchUp:         reminderCatchUp,
		ReminderConcurrency:     reminderConcurrency,
		ReminderDefaultSendHour: reminderDefaultSendHour,

		NotificationEnabled:           notificationEnabled,
		NotificationFlushInterval:     notificationFlush,
		NotificationReconcileInterval: notificationReconcile,
		NotificationConcurrency:       notificationConcurrency,

		PlayStoreWebhookSecret: playStoreWebhookSecret,
		AppStoreWebhookSecret:  appStoreWebhookSecret,
		IAPRequiredProviders:   iapRequiredProviders,
	}, nil
}

func collect(problems []error, err error) []error {
	if err != nil {
		return append(problems, err)
	}

	return problems
}

// validateReminderWindow rejects a catch-up window shorter than the tick
// interval. A reminder is only observed on a tick, so a window smaller than the
// interval would mark every reminder as missed before it could ever be
// delivered. Both are left at zero when their own parse already failed, so this
// does not double-report a missing key.
func validateReminderWindow(tick, catchUp time.Duration) error {
	if tick <= 0 || catchUp <= 0 {
		return nil
	}

	if catchUp < tick {
		return fmt.Errorf(
			"REMINDER_CATCHUP_WINDOW_SECONDS must be at least REMINDER_TICK_SECONDS: %s < %s",
			catchUp,
			tick,
		)
	}

	return nil
}

func requireEnv(key string) (string, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return "", fmt.Errorf("%s is required", key)
	}

	return value, nil
}

// optionalEnv reads a variable that may legitimately be unset, such as a store
// secret for a provider that is not connected yet. An empty result is not an
// error here; whether it is acceptable is decided by the caller's validation.
func optionalEnv(key string) string {
	return strings.TrimSpace(os.Getenv(key))
}

// optionalList reads a comma-separated variable into a trimmed, non-empty
// slice. An unset variable yields nil.
func optionalList(key string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return nil
	}

	var values []string
	for _, part := range strings.Split(raw, ",") {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			values = append(values, trimmed)
		}
	}

	return values
}

// validateIAPSecrets requires a secret for every provider named as required. A
// required provider without a secret is a deployment that starts and then
// silently rejects every real notification, so it is rejected at startup with
// the missing key named.
func validateIAPSecrets(required []string, secrets map[string]string) error {
	envKey := map[string]string{
		"play_store": "PLAY_STORE_WEBHOOK_SECRET",
		"app_store":  "APP_STORE_WEBHOOK_SECRET",
	}

	for _, provider := range required {
		if strings.TrimSpace(secrets[provider]) != "" {
			continue
		}

		key, ok := envKey[provider]
		if !ok {
			return fmt.Errorf("IAP_REQUIRED_PROVIDERS names unknown provider %q", provider)
		}

		return fmt.Errorf("%s is required when IAP_REQUIRED_PROVIDERS includes %q", key, provider)
	}

	return nil
}

// requireSeconds reads a whole number of seconds. The unit is in the key name so
// the value cannot be misread as milliseconds or nanoseconds.
func requireSeconds(key string) (time.Duration, error) {
	raw, err := requireEnv(key)
	if err != nil {
		return 0, err
	}

	seconds, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s must be a whole number of seconds, got %q", key, raw)
	}

	if seconds <= 0 {
		return 0, fmt.Errorf("%s must be greater than zero, got %q", key, raw)
	}

	return time.Duration(seconds) * time.Second, nil
}

func requirePositiveInt(key string) (int, error) {
	raw, err := requireEnv(key)
	if err != nil {
		return 0, err
	}

	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s must be a whole number, got %q", key, raw)
	}

	if value <= 0 {
		return 0, fmt.Errorf("%s must be greater than zero, got %q", key, raw)
	}

	return value, nil
}

func requireBool(key string) (bool, error) {
	raw, err := requireEnv(key)
	if err != nil {
		return false, err
	}

	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false, got %q", key, raw)
	}

	return value, nil
}

func optionalSendHour(key string) (int, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return 20, nil // default 20 per spec
	}

	hour, err := strconv.Atoi(raw)
	if err != nil || hour < 0 || hour > 23 {
		return 0, fmt.Errorf("%s must be a whole hour between 0 and 23, got %q", key, raw)
	}

	return hour, nil
}
