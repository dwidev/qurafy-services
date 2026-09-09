package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	AppVersion        string
	Port              string
	DatabaseURL       string
	RedisURL          string
	QuranAPIBaseURL   string
	QuranAPIAuthURL   string
	QuranClientID     string
	QuranClientSecret string
	ShutdownTimeout   time.Duration
	JWTSecret         string
	FirebaseProjectID string
	AccessTokenTTL    time.Duration
	RefreshTokenTTL   time.Duration
	BasicAuthUser     string
	BasicAuthPassword string
}

func Load() (Config, error) {
	port := getenv("PORT", "8080")
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	redisURL := getenv("REDIS_URL", "redis://localhost:6379/0")
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		return Config{}, fmt.Errorf("JWT_SECRET is required")
	}
	firebaseProjectID := os.Getenv("FIREBASE_PROJECT_ID")
	if firebaseProjectID == "" {
		return Config{}, fmt.Errorf("FIREBASE_PROJECT_ID is required")
	}
	accessTTL, err := durationFromEnv("ACCESS_TOKEN_TTL_SECONDS", 15*60)
	if err != nil {
		return Config{}, err
	}
	refreshTTL, err := durationFromEnv("REFRESH_TOKEN_TTL_SECONDS", 30*24*60*60)
	if err != nil {
		return Config{}, err
	}
	shutdownTimeout, err := durationFromEnv("SHUTDOWN_TIMEOUT", 10*time.Second)
	if err != nil {
		return Config{}, err
	}

	return Config{
		AppVersion:        getenv("APP_VERSION", "dev"),
		Port:              port,
		DatabaseURL:       databaseURL,
		RedisURL:          redisURL,
		QuranAPIBaseURL:   getenv("QURAN_API_BASE_URL", "https://apis.quran.foundation/content/api/v4"),
		QuranAPIAuthURL:   getenv("QURAN_API_AUTH_URL", "https://oauth2.quran.foundation"),
		QuranClientID:     os.Getenv("QURAN_CLIENT_ID"),
		QuranClientSecret: os.Getenv("QURAN_CLIENT_SECRET"),
		ShutdownTimeout:   shutdownTimeout,
		JWTSecret:         jwtSecret, FirebaseProjectID: firebaseProjectID,
		AccessTokenTTL: accessTTL, RefreshTokenTTL: refreshTTL,
		BasicAuthUser:     getenv("BASIC_AUTH_USER", "qurafy_server"),
		BasicAuthPassword: getenv("BASIC_AUTH_PASSWORD", "secret_secret"),
	}, nil
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func durationFromEnv(key string, fallback time.Duration) (time.Duration, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}
	seconds, err := strconv.Atoi(value)
	if err != nil || seconds <= 0 {
		return 0, fmt.Errorf("%s must be a positive number of seconds", key)
	}
	return time.Duration(seconds) * time.Second, nil
}
