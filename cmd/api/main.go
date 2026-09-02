package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load(".env.local", ".env.uat", ".env")

	r := chi.NewRouter()
	r.Use(middleware.RequestID)

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("hallo v1 updated 1"))
	})

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("Server already run"))
	})

	r.Get("/crash", func(w http.ResponseWriter, r *http.Request) {
		log.Fatal("TEST CRASH NIH")
	})

	r.Get("/db", func(w http.ResponseWriter, r *http.Request) {
		url := os.Getenv("DATABASE_URL")
		fmt.Println(url)
		conn, err := pgx.Connect(context.Background(), url)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Unable to connect to database: %v\n", err)
			os.Exit(1)
		}
		defer conn.Close(context.Background())

		var greeting string
		err = conn.QueryRow(context.Background(), "select 'Hello, world!'").Scan(&greeting)
		if err != nil {
			fmt.Fprintf(os.Stderr, "QueryRow failed: %v\n", err)
			os.Exit(1)
		}

		w.Write([]byte("Database already run"))
	})

	port := os.Getenv("PORT")
	fmt.Println("Starting server on port:", port)

	if err := http.ListenAndServe(fmt.Sprintf(":%s", port), r); err != nil {
		fmt.Println("Server error:", err)
		os.Exit(1)
	}
}
