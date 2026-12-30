package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/dewadityasanjaya/payment-switch/internal/payment"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type PaymentService interface {
	CreatePayment(ctx context.Context, in payment.CreateInput) (payment.Payment, bool, error)
	GetPayment(ctx context.Context, id uuid.UUID) (payment.Payment, error)
	ListPayments(ctx context.Context, limit, offset int) ([]payment.Payment, int64, error)
	CreatePaymentWithKey(ctx context.Context, in payment.CreateInput, key payment.IdempotencyKey) (payment.Payment, bool, error)
}

type PaymentHandler struct{ service PaymentService }

func NewPaymentHandler(service PaymentService) *PaymentHandler {
	return &PaymentHandler{service: service}
}

type createPaymentRequest struct {
	ReferenceID        string `json:"reference_id"`
	SourceAccount      string `json:"source_account"`
	DestinationAccount string `json:"destination_account"`
	Amount             int64  `json:"amount"`
	Currency           string `json:"currency"`
}

type paymentResponse struct {
	ID                 uuid.UUID `json:"id"`
	ReferenceID        string    `json:"reference_id"`
	SourceAccount      string    `json:"source_account"`
	DestinationAccount string    `json:"destination_account"`
	Amount             int64     `json:"amount"`
	Currency           string    `json:"currency"`
	Status             string    `json:"status"`
	FailureCode        *string   `json:"failure_code,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
}

func toPaymentResponse(p payment.Payment) paymentResponse {
	return paymentResponse{p.ID, p.ReferenceID, p.SourceAccount, p.DestinationAccount,
		p.Amount, p.Currency, string(p.Status), p.FailureCode, p.CreatedAt}
}

func (h *PaymentHandler) CreatePayment(w http.ResponseWriter, r *http.Request) {
	var req createPaymentRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid JSON request body")
		return
	}

	var p payment.Payment
	var created bool
	var err error

	in := payment.CreateInput(req)
	if key := r.Header.Get("Idempotency-Key"); key != "" {
		// X-Client-ID stands in until there is authentication
		p, created, err = h.service.CreatePaymentWithKey(r.Context(), in,
			payment.IdempotencyKey{ClientID: r.Header.Get("X-Client-ID"), Key: key})
	} else {
		p, created, err = h.service.CreatePayment(r.Context(), in)
	}
	if err != nil {
		handlePaymentError(w, err)
		return
	}

	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, toPaymentResponse(p))
}

func (h *PaymentHandler) GetPayment(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PAYMENT_ID", "Invalid payment ID")
		return
	}

	p, err := h.service.GetPayment(r.Context(), id)
	if err != nil {
		handlePaymentError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toPaymentResponse(p))
}

func handlePaymentError(w http.ResponseWriter, err error) {
	status, code, message := http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "An unexpected error occurred"
	switch {
	case errors.Is(err, payment.ErrInvalidRequest):
		status, code, message = http.StatusBadRequest, "INVALID_REQUEST", err.Error()
	case errors.Is(err, payment.ErrAccountNotFound):
		status, code, message = http.StatusNotFound, "ACCOUNT_NOT_FOUND", err.Error()
	case errors.Is(err, payment.ErrPaymentNotFound):
		status, code, message = http.StatusNotFound, "PAYMENT_NOT_FOUND", err.Error()
	case errors.Is(err, payment.ErrCurrencyMismatch):
		status, code, message = http.StatusUnprocessableEntity, "CURRENCY_MISMATCH", err.Error()
	case errors.Is(err, payment.ErrReferenceConflict):
		status, code, message = http.StatusConflict, "REFERENCE_CONFLICT", err.Error()
	case errors.Is(err, payment.ErrKeyReused):
		status, code, message = http.StatusUnprocessableEntity, "IDEMPOTENCY_KEY_REUSED", err.Error()
	}
	writeError(w, status, code, message)
}

func (h *PaymentHandler) ListPayments(w http.ResponseWriter, r *http.Request) {
	limit, offset := 20, 0
	for name, target := range map[string]*int{"limit": &limit, "offset": &offset} {
		if value := r.URL.Query().Get(name); value != "" {
			n, err := strconv.Atoi(value)
			if err != nil {
				writeError(w, http.StatusBadRequest, "INVALID_REQUEST", name+" must be an integer")
				return
			}
			*target = n
		}
	}

	payments, total, err := h.service.ListPayments(r.Context(), limit, offset)
	if err != nil {
		handlePaymentError(w, err)
		return
	}

	data := make([]paymentResponse, 0, len(payments))
	for _, p := range payments {
		data = append(data, toPaymentResponse(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data":       data,
		"pagination": paginationResponse{Limit: limit, Offset: offset, Total: total},
	})
}
