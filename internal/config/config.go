package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"sort"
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
	AppEnv            string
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
	// TrustedProxies are the CIDRs whose X-Forwarded-* headers are trusted for
	// client-IP rate limiting. Defaults to loopback and private/Docker networks.
	TrustedProxies []string

	ReminderEnabled         bool
	ReminderTickInterval    time.Duration
	ReminderCatchUp         time.Duration
	ReminderConcurrency     int
	ReminderDefaultSendHour int

	NotificationEnabled           bool
	NotificationFlushInterval     time.Duration
	NotificationReconcileInterval time.Duration
	NotificationConcurrency       int

	// GroupJobEnabled membuka group notification job (group-notifications.md
	// §11.4). Bawaan false (opsional): deployment yang belum mengaktifkan
	// notifikasi grup tetap berjalan tanpa env baru.
	GroupJobEnabled       bool
	GroupJobFlushInterval time.Duration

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

	// Google Play server-side verification.
	PlayPackageName          string
	PlayServiceAccountJSON   string
	PlayPubSubAudience       string
	PlayPubSubServiceAccount string

	// App Store server-side verification.
	AppleBundleID    string
	AppleIssuerID    string
	AppleKeyID       string
	ApplePrivateKey  string
	AppleEnvironment string
	AppleRootCAsPEM  string

	// IAPAllowHMAC keeps the interim shared-secret verifier available. It exists
	// only so local development and tests can post a neutral envelope; a
	// production deployment must leave it false (see validateNoHMACInProduction).
	IAPAllowHMAC bool

	// IAPNotifySandbox forwards sandbox purchase pushes too. It is only for UAT,
	// where every purchase is a test purchase; production leaves it false so a
	// sandbox renewal never reaches a real reader.
	IAPNotifySandbox bool

	// AllowWebhookPayloadUserID re-enables the legacy dev-only fallback that
	// trusts a userId field in a signed webhook payload when the ledger has no
	// row yet. It is forced off outside APP_ENV=dev.
	AllowWebhookPayloadUserID bool

	// Quran Foundation Content Sync. Konten Quran hanya masuk database lewat
	// Content Sync, tidak lewat endpoint reguler.
	//
	// Keempat nilai pertama wajib saat QURAN_DATA_ENABLED true. Kalau worker
	// sync dimatikan, kredensial boleh kosong: worker tidak akan menyentuh
	// jaringan sama sekali.
	QuranAPIBaseURL   string
	QuranAuthURL      string
	QuranClientID     string
	QuranClientSecret string
	QuranDataEnabled  bool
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

	appEnv := optionalEnv("APP_ENV")

	jwtSecret, err := requireEnv("JWT_SECRET")
	problems = collect(problems, err)

	firebaseProjectID, err := requireEnv("FIREBASE_PROJECT_ID")
	problems = collect(problems, err)

	basicAuthUser, err := requireEnv("BASIC_AUTH_USER")
	problems = collect(problems, err)

	basicAuthPassword, err := requireEnv("BASIC_AUTH_PASSWORD")
	problems = collect(problems, err)

	trustedProxiesRaw := optionalEnv("TRUSTED_PROXIES")
	if trustedProxiesRaw == "" {
		trustedProxiesRaw = defaultTrustedProxies
	}
	trustedProxies, err := parseTrustedProxies(trustedProxiesRaw)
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

	groupJobEnabled := optionalBool("GROUP_NOTIFICATION_ENABLED")
	groupJobFlush := optionalSecondsDefault("GROUP_NOTIFICATION_FLUSH_SECONDS", 5*time.Minute)

	playStoreWebhookSecret := optionalEnv("PLAY_STORE_WEBHOOK_SECRET")
	appStoreWebhookSecret := optionalEnv("APP_STORE_WEBHOOK_SECRET")
	iapRequiredProviders := optionalList("IAP_REQUIRED_PROVIDERS")

	playPackageName := optionalEnv("PLAY_PACKAGE_NAME")
	playServiceAccountJSON := optionalEnv("PLAY_SERVICE_ACCOUNT_JSON")
	playPubSubAudience := optionalEnv("PLAY_PUBSUB_AUDIENCE")
	playPubSubServiceAccount := optionalEnv("PLAY_PUBSUB_SERVICE_ACCOUNT")

	appleBundleID := optionalEnv("APPLE_BUNDLE_ID")
	appleIssuerID := optionalEnv("APPLE_ISSUER_ID")
	appleKeyID := optionalEnv("APPLE_KEY_ID")
	applePrivateKey := optionalEnv("APPLE_PRIVATE_KEY")
	appleEnvironment := optionalEnv("APPLE_ENVIRONMENT")
	appleRootCAsPEM := optionalEnv("APPLE_ROOT_CA_PEM")
	iapAllowHMAC := optionalBool("IAP_ALLOW_HMAC")
	iapNotifySandbox := optionalBool("IAP_NOTIFY_SANDBOX")
	allowWebhookPayloadUserIDRequested := optionalBool("IAP_ALLOW_PAYLOAD_USER_ID")
	allowWebhookPayloadUserID := allowWebhookPayloadUserIDRequested && isDevEnv(appEnv)

	// Quran Foundation Content Sync.
	//
	// QURAN_DATA_ENABLED sengaja opsional dan bawaannya false: deployment yang
	// belum menyiapkan kredensial tetap bisa start. Begitu diaktifkan, keempat
	// nilai lain wajib ada — kalau tidak, worker akan start lalu gagal di
	// request pertama, jauh dari penyebabnya.
	quranDataEnabled := optionalBool("QURAN_DATA_ENABLED")

	quranAPIBaseURL := optionalEnv("QURAN_API_BASE_URL")
	quranAuthURL := optionalEnv("QURAN_API_AUTH_URL")
	quranClientID := optionalEnv("QURAN_CLIENT_ID")
	quranClientSecret := optionalEnv("QURAN_CLIENT_SECRET")

	if quranDataEnabled {
		var err error

		quranAPIBaseURL, err = requireEnv("QURAN_API_BASE_URL")
		problems = collect(problems, err)

		quranAuthURL, err = requireEnv("QURAN_API_AUTH_URL")
		problems = collect(problems, err)

		quranClientID, err = requireEnv("QURAN_CLIENT_ID")
		problems = collect(problems, err)

		quranClientSecret, err = requireEnv("QURAN_CLIENT_SECRET")
		problems = collect(problems, err)

		problems = collect(problems, validateQuranEndpoints(quranAPIBaseURL, quranAuthURL))
	}

	// A catch-up window shorter than the tick can never observe a due reminder
	// before it is stale, which would silently cancel every send. Fail at
	// startup rather than at 03:00.
	problems = collect(problems, validateReminderWindow(reminderTick, reminderCatchUp))

	// Weak or placeholder auth secrets must never start a real deployment. A
	// local dev environment may bypass this only with APP_ENV=dev.
	problems = collect(problems, validateAuthSecrets(appEnv, jwtSecret, basicAuthPassword))
	problems = collect(problems, validateDevOnlyFlags(appEnv, allowWebhookPayloadUserIDRequested))

	// A provider named as required with no secret would start the process and
	// then reject every notification from it, which looks like the store being
	// down. Fail at startup with the missing secret named.
	problems = collect(problems, validateIAPSecrets(iapRequiredProviders, iapAllowHMAC, map[string]string{
		"play_store": playStoreWebhookSecret,
		"app_store":  appStoreWebhookSecret,
	}))

	// A required provider must also have its server-side credentials, or a real
	// purchase can never be verified. This is what turns the store integration
	// on; leaving it unset keeps the provider off rather than half-wired.
	problems = collect(problems, validateIAPCredentials(iapRequiredProviders, iapCredentials{
		playPackageName:          playPackageName,
		playServiceAccountJSON:   playServiceAccountJSON,
		playPubSubAudience:       playPubSubAudience,
		playPubSubServiceAccount: playPubSubServiceAccount,
		appleBundleID:            appleBundleID,
		appleIssuerID:            appleIssuerID,
		appleKeyID:               appleKeyID,
		applePrivateKey:          applePrivateKey,
	}))

	// The interim HMAC verifier must never be the guard in production: it is a
	// shared secret, not a store check. Allowing it is a development affordance.
	problems = collect(problems, validateNoHMACInProduction(iapAllowHMAC, appVersion))

	if len(problems) > 0 {
		return Config{}, errors.Join(problems...)
	}

	return Config{
		AppEnv:            appEnv,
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
		TrustedProxies:    trustedProxies,

		ReminderEnabled:         reminderEnabled,
		ReminderTickInterval:    reminderTick,
		ReminderCatchUp:         reminderCatchUp,
		ReminderConcurrency:     reminderConcurrency,
		ReminderDefaultSendHour: reminderDefaultSendHour,

		NotificationEnabled:           notificationEnabled,
		NotificationFlushInterval:     notificationFlush,
		NotificationReconcileInterval: notificationReconcile,
		NotificationConcurrency:       notificationConcurrency,

		GroupJobEnabled:       groupJobEnabled,
		GroupJobFlushInterval: groupJobFlush,

		PlayStoreWebhookSecret: playStoreWebhookSecret,
		AppStoreWebhookSecret:  appStoreWebhookSecret,
		IAPRequiredProviders:   iapRequiredProviders,

		PlayPackageName:          playPackageName,
		PlayServiceAccountJSON:   playServiceAccountJSON,
		PlayPubSubAudience:       playPubSubAudience,
		PlayPubSubServiceAccount: playPubSubServiceAccount,

		AppleBundleID:    appleBundleID,
		AppleIssuerID:    appleIssuerID,
		AppleKeyID:       appleKeyID,
		ApplePrivateKey:  applePrivateKey,
		AppleEnvironment: appleEnvironment,
		AppleRootCAsPEM:  appleRootCAsPEM,

		IAPAllowHMAC: iapAllowHMAC,

		IAPNotifySandbox:          iapNotifySandbox,
		AllowWebhookPayloadUserID: allowWebhookPayloadUserID,

		QuranAPIBaseURL:   quranAPIBaseURL,
		QuranAuthURL:      quranAuthURL,
		QuranClientID:     quranClientID,
		QuranClientSecret: quranClientSecret,
		QuranDataEnabled:  quranDataEnabled,
	}, nil
}

// SyncConfig adalah konfigurasi minimal untuk worker quran_sync.
//
// Sengaja dipisah dari Config, bukan memakai Load() dengan beberapa field
// diabaikan: worker adalah proses terpisah yang hanya butuh database dan
// kredensial QF. Memakai Load() membuat worker menuntut PORT, JWT_SECRET,
// FIREBASE_PROJECT_ID, dan belasan variabel API lain yang tidak pernah ia baca.
//
// Akibatnya worker menolak start di compose yang hanya memberi variabel yang
// relevan — pesannya menyebut variabel yang sama sekali tidak berhubungan
// dengan sync, sehingga penyebab sebenarnya tidak terlihat.
type SyncConfig struct {
	DatabaseURL string
	// RedisURL is optional: without it the sync still works, it just cannot bump
	// the quran content version that invalidates the API cache.
	RedisURL string

	QuranAPIBaseURL   string
	QuranAuthURL      string
	QuranClientID     string
	QuranClientSecret string
	QuranDataEnabled  bool
}

// LoadSync membaca hanya variabel yang dipakai worker quran_sync.
//
// Aturan wajibnya sama dengan Load(): kredensial QF hanya dituntut saat
// QURAN_DATA_ENABLED true. Worker tanpa kredensial memang tidak bisa bekerja,
// tapi menolak start saat sync sengaja dimatikan akan menghalangi perintah
// -status yang tidak menyentuh jaringan.
func LoadSync() (SyncConfig, error) {
	var problems []error

	databaseURL, err := requireEnv("DATABASE_URL")
	problems = collect(problems, err)

	quranDataEnabled := optionalBool("QURAN_DATA_ENABLED")

	quranAPIBaseURL := optionalEnv("QURAN_API_BASE_URL")
	quranAuthURL := optionalEnv("QURAN_API_AUTH_URL")
	quranClientID := optionalEnv("QURAN_CLIENT_ID")
	quranClientSecret := optionalEnv("QURAN_CLIENT_SECRET")

	if quranDataEnabled {
		var err error

		quranAPIBaseURL, err = requireEnv("QURAN_API_BASE_URL")
		problems = collect(problems, err)

		quranAuthURL, err = requireEnv("QURAN_API_AUTH_URL")
		problems = collect(problems, err)

		quranClientID, err = requireEnv("QURAN_CLIENT_ID")
		problems = collect(problems, err)

		quranClientSecret, err = requireEnv("QURAN_CLIENT_SECRET")
		problems = collect(problems, err)

		problems = collect(problems, validateQuranEndpoints(quranAPIBaseURL, quranAuthURL))
	}

	if len(problems) > 0 {
		return SyncConfig{}, errors.Join(problems...)
	}

	return SyncConfig{
		DatabaseURL:       databaseURL,
		RedisURL:          optionalEnv("REDIS_URL"),
		QuranAPIBaseURL:   quranAPIBaseURL,
		QuranAuthURL:      quranAuthURL,
		QuranClientID:     quranClientID,
		QuranClientSecret: quranClientSecret,
		QuranDataEnabled:  quranDataEnabled,
	}, nil
}

func collect(problems []error, err error) []error {
	if err != nil {
		return append(problems, err)
	}

	return problems
}

// validateQuranEndpoints menolak pasangan endpoint yang tidak konsisten.
//
// Path snapshot dari QF bersifat relatif terhadap host yang mengembalikannya.
// Mencampur base URL production dengan auth prelive (atau sebaliknya) tidak
// langsung gagal: token prelive ditolak production dengan 401 yang terlihat
// seperti kredensial salah. Menolak di startup membuat penyebabnya jelas.
func validateQuranEndpoints(baseURL, authURL string) error {
	// Parse sendiri gagal berarti requireEnv sudah melaporkannya; jangan
	// menambah error kedua untuk key yang sama.
	base, baseErr := url.Parse(baseURL)
	auth, authErr := url.Parse(authURL)
	if baseErr != nil || authErr != nil {
		return nil
	}
	if base.Host == "" || auth.Host == "" {
		return nil
	}

	if !strings.HasSuffix(base.Path, "/content/api/v4") {
		return fmt.Errorf(
			"QURAN_API_BASE_URL must end with /content/api/v4 (got %q); use the Content Sync base, not the regular API",
			baseURL,
		)
	}

	baseEnv, ok := quranEnvironment(base.Host)
	if !ok {
		return fmt.Errorf("QURAN_API_BASE_URL host %q is not a known Quran Foundation endpoint", base.Host)
	}

	authEnv, ok := quranEnvironment(auth.Host)
	if !ok {
		return fmt.Errorf("QURAN_API_AUTH_URL host %q is not a known Quran Foundation endpoint", auth.Host)
	}

	if baseEnv != authEnv {
		return fmt.Errorf(
			"QURAN_API_BASE_URL (%s) and QURAN_API_AUTH_URL (%s) point to different environments",
			baseEnv, authEnv,
		)
	}

	return nil
}

// quranEnvironment memetakan host QF ke nama environment-nya.
//
// Penanda prelive tidak punya posisi tetap: "apis-prelive.quran.foundation"
// menaruhnya sebagai akhiran label, "prelive-oauth2.quran.foundation" sebagai
// awalan. Keduanya diperiksa per label supaya tidak ada bentuk yang lolos
// sebagai production.
func quranEnvironment(host string) (string, bool) {
	if !strings.HasSuffix(host, ".quran.foundation") {
		return "", false
	}

	labels := strings.Split(host, ".")
	for _, label := range labels[:len(labels)-2] {
		if label == "prelive" ||
			strings.HasPrefix(label, "prelive-") ||
			strings.HasSuffix(label, "-prelive") {
			return "prelive", true
		}
	}

	return "production", true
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
func validateIAPSecrets(required []string, allowHMAC bool, secrets map[string]string) error {
	if !allowHMAC {
		// OIDC/Store-signed notifications need no shared secret. The legacy
		// HMAC path is the only reason to demand one.
		return nil
	}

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

// requirePositiveInt reads a whole number that must be positive.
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

// optionalBool reads a variable that defaults to false when unset or blank. An
// unparseable value is ignored in favour of the safe default rather than
// crashing startup over a development-only toggle.
func optionalBool(key string) bool {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return false
	}

	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false
	}

	return value
}

// optionalSecondsDefault reads a whole number of seconds, returning fallback when
// unset, blank, or unparseable. Used for optional job intervals whose cadence is
// a sensible default rather than a startup requirement.
func optionalSecondsDefault(key string, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}

	seconds, err := strconv.Atoi(raw)
	if err != nil || seconds <= 0 {
		return fallback
	}

	return time.Duration(seconds) * time.Second
}

// iapCredentials is the set of secrets a provider needs to verify a purchase
// server-side. It is a struct rather than a map so a missing field is a compile
// error at the call site, not a silently empty lookup.
type iapCredentials struct {
	playPackageName          string
	playServiceAccountJSON   string
	playPubSubAudience       string
	playPubSubServiceAccount string
	appleBundleID            string
	appleIssuerID            string
	appleKeyID               string
	applePrivateKey          string
}

// validateIAPCredentials requires the server-side credentials for every provider
// named as required. Without them the webhook secret alone would start a process
// that can never verify a real purchase.
func validateIAPCredentials(required []string, creds iapCredentials) error {
	for _, provider := range required {
		switch provider {
		case "play_store":
			missing := firstMissing(map[string]string{
				"PLAY_PACKAGE_NAME":           creds.playPackageName,
				"PLAY_SERVICE_ACCOUNT_JSON":   creds.playServiceAccountJSON,
				"PLAY_PUBSUB_AUDIENCE":        creds.playPubSubAudience,
				"PLAY_PUBSUB_SERVICE_ACCOUNT": creds.playPubSubServiceAccount,
			})
			if missing != "" {
				return fmt.Errorf("%s is required when IAP_REQUIRED_PROVIDERS includes %q", missing, provider)
			}
		case "app_store":
			missing := firstMissing(map[string]string{
				"APPLE_BUNDLE_ID":   creds.appleBundleID,
				"APPLE_ISSUER_ID":   creds.appleIssuerID,
				"APPLE_KEY_ID":      creds.appleKeyID,
				"APPLE_PRIVATE_KEY": creds.applePrivateKey,
			})
			if missing != "" {
				return fmt.Errorf("%s is required when IAP_REQUIRED_PROVIDERS includes %q", missing, provider)
			}
		default:
			return fmt.Errorf("IAP_REQUIRED_PROVIDERS names unknown provider %q", provider)
		}
	}

	return nil
}

// firstMissing returns the first key whose value is blank, for a stable error
// that names one concrete fix rather than a set.
func firstMissing(values map[string]string) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	for _, key := range keys {
		if strings.TrimSpace(values[key]) == "" {
			return key
		}
	}

	return ""
}

// validateNoHMACInProduction refuses the interim HMAC verifier in a production
// build. It is the guard SEC-WHK-1 is about: a shared secret that can mint Pro
// must not be the only check once real stores are live.
func validateNoHMACInProduction(allowHMAC bool, appVersion string) error {
	if allowHMAC && !strings.Contains(strings.ToLower(appVersion), "dev") && !strings.Contains(strings.ToLower(appVersion), "local") {
		return fmt.Errorf("IAP_ALLOW_HMAC must not be enabled outside a development build")
	}

	return nil
}

func optionalSendHour(key string) (int, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return 18, nil // default 18 per spec
	}

	hour, err := strconv.Atoi(raw)
	if err != nil || hour < 0 || hour > 23 {
		return 0, fmt.Errorf("%s must be a whole hour between 0 and 23, got %q", key, raw)
	}

	return hour, nil
}

const defaultTrustedProxies = "127.0.0.1/32,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16"

func isDevEnv(appEnv string) bool {
	return strings.EqualFold(strings.TrimSpace(appEnv), "dev")
}

func parseTrustedProxies(raw string) ([]string, error) {
	parts := strings.Split(raw, ",")
	proxies := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		if _, _, err := net.ParseCIDR(trimmed); err != nil {
			return nil, fmt.Errorf("TRUSTED_PROXIES entry %q is not a valid CIDR", trimmed)
		}
		proxies = append(proxies, trimmed)
	}
	if len(proxies) == 0 {
		return nil, fmt.Errorf("TRUSTED_PROXIES must contain at least one CIDR or be left unset for the safe default")
	}
	return proxies, nil
}

func validateAuthSecrets(appEnv, jwtSecret, basicAuthPassword string) error {
	if isDevEnv(appEnv) {
		return nil
	}
	var problems []error
	if err := validateJWTSecret(jwtSecret); err != nil {
		problems = append(problems, err)
	}
	if err := validateBasicAuthPassword(basicAuthPassword); err != nil {
		problems = append(problems, err)
	}
	return errors.Join(problems...)
}

func validateJWTSecret(secret string) error {
	value := strings.TrimSpace(secret)
	if len(value) < 32 {
		return fmt.Errorf("JWT_SECRET must be at least 32 characters; use `openssl rand -hex 32`")
	}
	if hasPlaceholderSecret(value) {
		return fmt.Errorf("JWT_SECRET looks like a placeholder or weak example; use `openssl rand -hex 32`")
	}
	return nil
}

func validateBasicAuthPassword(password string) error {
	value := strings.TrimSpace(password)
	if len(value) < 16 {
		return fmt.Errorf("BASIC_AUTH_PASSWORD must be at least 16 characters; use `openssl rand -hex 24`")
	}
	if hasPlaceholderSecret(value) {
		return fmt.Errorf("BASIC_AUTH_PASSWORD looks like a placeholder or weak example; use `openssl rand -hex 24`")
	}
	return nil
}

func hasPlaceholderSecret(value string) bool {
	lower := strings.ToLower(value)
	markers := []string{
		"isi_", "change-me", "changeme", "contoh", "example", "placeholder",
		"local-development", "qurafyjwtsecret", "secret_secret", "password",
		"qurafy_secret", "your_secret", "replace-me",
	}
	for _, marker := range markers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func validateDevOnlyFlags(appEnv string, allowPayloadUserID bool) error {
	if allowPayloadUserID && !isDevEnv(appEnv) {
		return fmt.Errorf("IAP_ALLOW_PAYLOAD_USER_ID is only allowed when APP_ENV=dev")
	}
	return nil
}
