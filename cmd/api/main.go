package main

import (
	"log"
	"net/http"
	"time"

	"github.com/dewadityasanjaya/payment-switch/internal/transport/httpapi"
)

func main() {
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
