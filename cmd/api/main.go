package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/joho/godotenv"

	"github.com/dewadityasanjaya/payment-switch/internal/account"
	"github.com/dewadityasanjaya/payment-switch/internal/infrastructure/postgres"
	"github.com/dewadityasanjaya/payment-switch/internal/ledger"
	"github.com/dewadityasanjaya/payment-switch/internal/payment"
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

	dbPool, err := postgres.NewPool(ctx, databaseURL)
	cancel()

	if err != nil {
		log.Fatalf("Database connection failed: %v", err)
	}

	defer dbPool.Close()

	log.Println("Connected to PostgreSQL")

	// Initialize repository
	accountRepository := account.NewRepository(dbPool)
	paymentRepository := payment.NewRepository(dbPool)
	ledgerRepository := ledger.NewRepository(dbPool)

	// Initialize service
	accountService := account.NewService(accountRepository)
	paymentService := payment.NewService(paymentRepository)

	// Initialize HTTP router
	router := httpapi.NewRouter(accountService, paymentService, ledgerRepository)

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
