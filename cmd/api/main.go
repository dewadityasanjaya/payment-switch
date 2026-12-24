package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/joho/godotenv"

	"github.com/dewadityasanjaya/payment-switch/internal/infrastructure/postgres"
	"github.com/dewadityasanjaya/payment-switch/internal/transport/httpapi"
)

func main() {
	// Load environment variables
	if err := godotenv.Load(); err != nil {
		log.Fatalf("Failed to load .env: %v", err)
	}

	// Get database connection URL
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is not configured")
	}

	// Initialize PostgreSQL connection
	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	dbPool, err := postgres.NewPool(ctx, databaseURL)
	if err != nil {
		log.Fatalf("Database connection failed: %v", err)
	}
	defer dbPool.Close()

	// Verify database connection with a query
	var databaseName string

	err = dbPool.QueryRow(
		ctx,
		"SELECT current_database()",
	).Scan(&databaseName)

	if err != nil {
		log.Fatalf("Database query failed: %v", err)
	}

	log.Printf("Connected to PostgreSQL: %s", databaseName)

	// Initialize HTTP router
	router := httpapi.NewRouter()

	// Configure HTTP server
	server := &http.Server{
		Addr:              ":8080",
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Println("Payment Switch API running on :8080")

	// Start HTTP server
	if err := server.ListenAndServe(); err != nil &&
		err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
