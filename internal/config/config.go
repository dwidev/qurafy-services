package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	AppVersion      string
	Port            string
	DatabaseURL     string
	RedisURL        string
	ShutdownTimeout time.Duration
}

func Load() (Config, error) {
	port := getenv("PORT", "8080")
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	redisURL := getenv("REDIS_URL", "redis://localhost:6379/0")
	shutdownTimeout, err := durationFromEnv("SHUTDOWN_TIMEOUT", 10*time.Second)
	if err != nil {
		return Config{}, err
	}

	return Config{
		AppVersion:      getenv("APP_VERSION", "dev"),
		Port:            port,
		DatabaseURL:     databaseURL,
		RedisURL:        redisURL,
		ShutdownTimeout: shutdownTimeout,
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
