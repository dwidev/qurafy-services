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
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is required")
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

	var migrationErr error
	if len(os.Args) > 1 && os.Args[1] == "down" {
		migrationErr = goose.DownContext(context.Background(), db, "migrations")
	} else {
		migrationErr = goose.UpContext(context.Background(), db, "migrations")
	}
	if migrationErr != nil && !errors.Is(migrationErr, goose.ErrNoNextVersion) {
		fmt.Fprintln(os.Stderr, migrationErr)
		os.Exit(1)
	}
}
