package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	appconfig "qurafy-services/internal/config"
	"qurafy-services/internal/container"

	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load(".env.local", ".env.uat", ".env")

	logger := newLogger()
	slog.SetDefault(logger)

	cfg, err := appconfig.Load()
	if err != nil {
		logger.Error("load configuration", "error", err)
		os.Exit(1)
	}

	startupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	app, err := container.New(startupCtx, cfg, logger)
	if err != nil {
		logger.Error("initialize application", "error", err)
		os.Exit(1)
	}
	defer app.Close()

	if err := runApp(logger, app); err != nil {
		logger.Error("application error", "error", err)
		os.Exit(1)
	}
}

func newLogger() *slog.Logger {
	var handler slog.Handler

	if os.Getenv("APP_ENV") == "production" || os.Getenv("APP_ENV") == "prod" {
		handler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})
	} else {
		handler = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
			Level:     slog.LevelDebug,
			AddSource: true,
		})
	}

	return slog.New(handler)
}
