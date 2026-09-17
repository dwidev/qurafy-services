package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"
	"github.com/pressly/goose/v3"
)

func main() {
	_ = godotenv.Load(".env.local", ".env.uat", ".env")
	databaseURL := os.Getenv("DATABASE_URL_MIGRATOR")
	if databaseURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL_MIGRATOR is required")
		os.Exit(1)
	}

	if err := goose.SetDialect("postgres"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer db.Close()

	command := "up"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}

	ctx := context.Background()
	var migrationErr error
	switch command {
	case "up":
		migrationErr = goose.UpContext(ctx, db, "migrations")
	case "down":
		migrationErr = goose.DownContext(ctx, db, "migrations")
	case "reset":
		migrationErr = goose.ResetContext(ctx, db, "migrations")
	case "status":
		migrationErr = goose.StatusContext(ctx, db, "migrations")
	default:
		fmt.Fprintf(os.Stderr, "unknown migration command %q; use up, down, reset, or status\n", command)
		os.Exit(2)
	}
	if migrationErr != nil && !errors.Is(migrationErr, goose.ErrNoNextVersion) {
		fmt.Fprintln(os.Stderr, migrationErr)
		os.Exit(1)
	}
}
