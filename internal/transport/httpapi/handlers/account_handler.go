package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/dewadityasanjaya/payment-switch/internal/account"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// AccountService defines the operations required by the HTTP handler.
type AccountService interface {
	CreateAccount(
		ctx context.Context,
		input account.CreateAccountInput,
	) (account.Account, error)

	GetAccount(
		ctx context.Context,
		id uuid.UUID,
	) (account.Account, error)

	ListAccounts(
		ctx context.Context,
		limit int,
		offset int,
	) ([]account.Account, int64, error)

	GetAccountBalance(
		ctx context.Context,
		id uuid.UUID,
	) (account.AccountBalance, error)
}

// AccountHandler handles account HTTP requests.
type AccountHandler struct {
	service AccountService
}

// NewAccountHandler creates a new account handler.
func NewAccountHandler(service AccountService) *AccountHandler {
	return &AccountHandler{
		service: service,
	}
}

// Request DTO
type createAccountRequest struct {
	AccountNumber  string `json:"account_number"`
	OwnerName      string `json:"owner_name"`
	Currency       string `json:"currency"`
	OpeningBalance int64  `json:"opening_balance"`
}

// Response DTOs
type accountResponse struct {
	ID               uuid.UUID `json:"id"`
	AccountNumber    string    `json:"account_number"`
	OwnerName        string    `json:"owner_name"`
	Currency         string    `json:"currency"`
	AvailableBalance int64     `json:"available_balance"`
	Status           string    `json:"status"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type accountBalanceResponse struct {
	AccountID        uuid.UUID `json:"account_id"`
	AccountNumber    string    `json:"account_number"`
	Currency         string    `json:"currency"`
	AvailableBalance int64     `json:"available_balance"`
}

type paginationResponse struct {
	Limit  int   `json:"limit"`
	Offset int   `json:"offset"`
	Total  int64 `json:"total"`
}

type listAccountsResponse struct {
	Data       []accountResponse  `json:"data"`
	Pagination paginationResponse `json:"pagination"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type errorResponse struct {
	Error errorDetail `json:"error"`
}

// CreateAccount handles POST /api/v1/accounts.
func (h *AccountHandler) CreateAccount(
	w http.ResponseWriter,
	r *http.Request,
) {
	var request createAccountRequest

	if err := decodeJSON(w, r, &request); err != nil {
		writeError(
			w,
			http.StatusBadRequest,
			"INVALID_REQUEST",
			"Invalid JSON request body",
		)
		return
	}

	result, err := h.service.CreateAccount(
		r.Context(),
		account.CreateAccountInput{
			AccountNumber:  request.AccountNumber,
			OwnerName:      request.OwnerName,
			Currency:       request.Currency,
			OpeningBalance: request.OpeningBalance,
		},
	)

	if err != nil {
		handleServiceError(w, err)
		return
	}

	writeJSON(
		w,
		http.StatusCreated,
		toAccountResponse(result),
	)
}

// GetAccount handles GET /api/v1/accounts/{id}.
func (h *AccountHandler) GetAccount(
	w http.ResponseWriter,
	r *http.Request,
) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(
			w,
			http.StatusBadRequest,
			"INVALID_ACCOUNT_ID",
			"Invalid account ID",
		)
		return
	}

	result, err := h.service.GetAccount(r.Context(), id)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	writeJSON(
		w,
		http.StatusOK,
		toAccountResponse(result),
	)
}

// ListAccounts handles GET /api/v1/accounts.
func (h *AccountHandler) ListAccounts(
	w http.ResponseWriter,
	r *http.Request,
) {
	limit := account.DefaultPageSize
	offset := 0

	query := r.URL.Query()

	if value := query.Get("limit"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			writeError(
				w,
				http.StatusBadRequest,
				"INVALID_LIMIT",
				"Limit must be an integer",
			)
			return
		}

		limit = parsed
	}

	if value := query.Get("offset"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			writeError(
				w,
				http.StatusBadRequest,
				"INVALID_OFFSET",
				"Offset must be an integer",
			)
			return
		}

		offset = parsed
	}

	results, total, err := h.service.ListAccounts(
		r.Context(),
		limit,
		offset,
	)

	if err != nil {
		handleServiceError(w, err)
		return
	}

	response := make([]accountResponse, 0, len(results))

	for _, item := range results {
		response = append(response, toAccountResponse(item))
	}

	writeJSON(
		w,
		http.StatusOK,
		listAccountsResponse{
			Data: response,
			Pagination: paginationResponse{
				Limit:  limit,
				Offset: offset,
				Total:  total,
			},
		},
	)
}

// GetAccountBalance handles GET /api/v1/accounts/{id}/balance.
func (h *AccountHandler) GetAccountBalance(
	w http.ResponseWriter,
	r *http.Request,
) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(
			w,
			http.StatusBadRequest,
			"INVALID_ACCOUNT_ID",
			"Invalid account ID",
		)
		return
	}

	result, err := h.service.GetAccountBalance(r.Context(), id)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	writeJSON(
		w,
		http.StatusOK,
		accountBalanceResponse{
			AccountID:        result.AccountID,
			AccountNumber:    result.AccountNumber,
			Currency:         string(result.Currency),
			AvailableBalance: result.AvailableBalance,
		},
	)
}

// toAccountResponse converts an account model into an HTTP response.
func toAccountResponse(item account.Account) accountResponse {
	return accountResponse{
		ID:               item.ID,
		AccountNumber:    item.AccountNumber,
		OwnerName:        item.OwnerName,
		Currency:         string(item.Currency),
		AvailableBalance: item.AvailableBalance,
		Status:           string(item.Status),
		CreatedAt:        item.CreatedAt,
		UpdatedAt:        item.UpdatedAt,
	}
}

// decodeJSON decodes a JSON request with basic safety limits.
func decodeJSON(
	w http.ResponseWriter,
	r *http.Request,
	destination any,
) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(destination); err != nil {
		return err
	}

	var extra any

	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("multiple JSON values are not allowed")
		}

		return err
	}

	return nil
}

// handleServiceError converts application errors into HTTP responses.
func handleServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, account.ErrInvalidAccountNumber),
		errors.Is(err, account.ErrInvalidOwnerName),
		errors.Is(err, account.ErrInvalidCurrency),
		errors.Is(err, account.ErrInvalidAccountID),
		errors.Is(err, account.ErrInvalidPagination),
		errors.Is(err, account.ErrInvalidOpeningBalance):

		writeError(
			w,
			http.StatusBadRequest,
			"INVALID_REQUEST",
			err.Error(),
		)

	case errors.Is(err, account.ErrAccountNotFound):

		writeError(
			w,
			http.StatusNotFound,
			"ACCOUNT_NOT_FOUND",
			"Account not found",
		)

	case errors.Is(err, account.ErrAccountNumberAlreadyExists):

		writeError(
			w,
			http.StatusConflict,
			"ACCOUNT_ALREADY_EXISTS",
			"Account number already exists",
		)

	default:

		writeError(
			w,
			http.StatusInternalServerError,
			"INTERNAL_SERVER_ERROR",
			"An unexpected error occurred",
		)
	}
}

// writeJSON writes a JSON HTTP response.
func writeJSON(
	w http.ResponseWriter,
	status int,
	data any,
) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(data)
}

// writeError writes a standardized error response.
func writeError(
	w http.ResponseWriter,
	status int,
	code string,
	message string,
) {
	writeJSON(
		w,
		status,
		errorResponse{
			Error: errorDetail{
				Code:    code,
				Message: message,
			},
		},
	)
}
