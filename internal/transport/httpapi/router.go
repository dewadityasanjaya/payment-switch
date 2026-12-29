package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/dewadityasanjaya/payment-switch/internal/transport/httpapi/handlers"
)

func NewRouter(accountService handlers.AccountService, paymentService handlers.PaymentService, ledgerRepository handlers.LedgerRepository) http.Handler {
	router := chi.NewRouter()

	// Register middleware
	router.Use(middleware.RequestID)
	router.Use(middleware.Logger)
	router.Use(middleware.Recoverer)

	// Initialize handlers
	accountHandler := handlers.NewAccountHandler(accountService)
	paymentHandler := handlers.NewPaymentHandler(paymentService)

	// Health check
	router.Get("/health", healthHandler)

	// Account endpoints
	router.Route("/api/v1/accounts", func(r chi.Router) {
		r.Post("/", accountHandler.CreateAccount)
		r.Get("/", accountHandler.ListAccounts)

		r.Get("/{id}", accountHandler.GetAccount)
		r.Get("/{id}/balance", accountHandler.GetAccountBalance)
	})

	// Payment endpoints
	router.Route("/api/v1/payments", func(r chi.Router) {
		r.Post("/", paymentHandler.CreatePayment)
		r.Get("/{id}", paymentHandler.GetPayment)
		r.Get("/", paymentHandler.ListPayments)
	})

	// Ledger endpoints
	router.Route("/api/v1/ledger", func(r chi.Router) {
		r.Get("/accounts/{id}", handlers.NewLedgerHandler(ledgerRepository).ListByAccount)
	})

	return router
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	w.Write([]byte(`{
        "status": "ok",
        "service": "payment-switch"
    }`))
}
