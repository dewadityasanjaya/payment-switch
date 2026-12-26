package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dewadityasanjaya/payment-switch/internal/account"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type accountServiceMock struct {
	createAccountFn func(
		context.Context,
		account.CreateAccountInput,
	) (account.Account, error)

	getAccountFn func(
		context.Context,
		uuid.UUID,
	) (account.Account, error)

	listAccountsFn func(
		context.Context,
		int,
		int,
	) ([]account.Account, int64, error)

	getBalanceFn func(
		context.Context,
		uuid.UUID,
	) (account.AccountBalance, error)
}

func (m *accountServiceMock) CreateAccount(
	ctx context.Context,
	input account.CreateAccountInput,
) (account.Account, error) {
	if m.createAccountFn != nil {
		return m.createAccountFn(ctx, input)
	}

	return account.Account{}, nil
}

func (m *accountServiceMock) GetAccount(
	ctx context.Context,
	id uuid.UUID,
) (account.Account, error) {
	if m.getAccountFn != nil {
		return m.getAccountFn(ctx, id)
	}

	return account.Account{}, nil
}

func (m *accountServiceMock) ListAccounts(
	ctx context.Context,
	limit int,
	offset int,
) ([]account.Account, int64, error) {
	if m.listAccountsFn != nil {
		return m.listAccountsFn(ctx, limit, offset)
	}

	return []account.Account{}, 0, nil
}

func (m *accountServiceMock) GetAccountBalance(
	ctx context.Context,
	id uuid.UUID,
) (account.AccountBalance, error) {
	if m.getBalanceFn != nil {
		return m.getBalanceFn(ctx, id)
	}

	return account.AccountBalance{}, nil
}

func newTestRouter(service AccountService) http.Handler {
	router := chi.NewRouter()

	handler := NewAccountHandler(service)

	router.Route("/api/v1/accounts", func(r chi.Router) {
		r.Post("/", handler.CreateAccount)
		r.Get("/", handler.ListAccounts)

		r.Get("/{id}", handler.GetAccount)
		r.Get("/{id}/balance", handler.GetAccountBalance)
	})

	return router
}

func TestAccountHandler_CreateAccount(t *testing.T) {
	expectedID := uuid.New()

	service := &accountServiceMock{
		createAccountFn: func(
			ctx context.Context,
			input account.CreateAccountInput,
		) (account.Account, error) {

			if input.AccountNumber != "ACC-200001" {
				t.Errorf("unexpected account number: %s", input.AccountNumber)
			}

			return account.Account{
				ID:               expectedID,
				AccountNumber:    "ACC-200001",
				OwnerName:        "John Doe",
				Currency:         account.Currency("IDR"),
				AvailableBalance: 0,
				Status:           account.AccountStatusActive,
				CreatedAt:        time.Now(),
				UpdatedAt:        time.Now(),
			}, nil
		},
	}

	router := newTestRouter(service)

	requestBody := `{
        "account_number": "ACC-200001",
        "owner_name": "John Doe",
        "currency": "IDR"
    }`

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/accounts",
		strings.NewReader(requestBody),
	)

	request.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf(
			"expected status 201, got %d: %s",
			recorder.Code,
			recorder.Body.String(),
		)
	}

	var response accountResponse

	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if response.ID != expectedID {
		t.Errorf("account ID mismatch")
	}

	if response.AccountNumber != "ACC-200001" {
		t.Errorf("account number mismatch")
	}

	t.Log("Successfully created account through HTTP handler")
}

func TestAccountHandler_CreateAccount_InvalidJSON(t *testing.T) {
	service := &accountServiceMock{}

	router := newTestRouter(service)

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/accounts",
		strings.NewReader(`{"account_number":`),
	)

	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status 400, got %d",
			recorder.Code,
		)
	}

	var response errorResponse

	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode error response: %v", err)
	}

	if response.Error.Code != "INVALID_REQUEST" {
		t.Errorf(
			"expected INVALID_REQUEST, got %s",
			response.Error.Code,
		)
	}
}

func TestAccountHandler_CreateAccount_Duplicate(t *testing.T) {
	service := &accountServiceMock{
		createAccountFn: func(
			ctx context.Context,
			input account.CreateAccountInput,
		) (account.Account, error) {
			return account.Account{}, account.ErrAccountNumberAlreadyExists
		},
	}

	router := newTestRouter(service)

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/accounts",
		strings.NewReader(`{
            "account_number": "ACC-200001",
            "owner_name": "John Doe",
            "currency": "IDR"
        }`),
	)

	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusConflict {
		t.Fatalf(
			"expected status 409, got %d",
			recorder.Code,
		)
	}
}

func TestAccountHandler_GetAccount(t *testing.T) {
	expectedID := uuid.New()

	service := &accountServiceMock{
		getAccountFn: func(
			ctx context.Context,
			id uuid.UUID,
		) (account.Account, error) {
			return account.Account{
				ID:            expectedID,
				AccountNumber: "ACC-200001",
				OwnerName:     "John Doe",
				Currency:      account.Currency("IDR"),
				Status:        account.AccountStatusActive,
			}, nil
		},
	}

	router := newTestRouter(service)

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/accounts/"+expectedID.String(),
		nil,
	)

	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf(
			"expected status 200, got %d: %s",
			recorder.Code,
			recorder.Body.String(),
		)
	}

	var response accountResponse

	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if response.ID != expectedID {
		t.Error("account ID mismatch")
	}

	if response.AccountNumber != "ACC-200001" {
		t.Errorf(
			"expected ACC-200001, got %s",
			response.AccountNumber,
		)
	}

	t.Log("Successfully retrieved account through HTTP handler")
}

func TestAccountHandler_GetAccount_InvalidUUID(t *testing.T) {
	service := &accountServiceMock{}

	router := newTestRouter(service)

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/accounts/invalid-uuid",
		nil,
	)

	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status 400, got %d",
			recorder.Code,
		)
	}

	var response errorResponse

	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if response.Error.Code != "INVALID_ACCOUNT_ID" {
		t.Errorf(
			"expected INVALID_ACCOUNT_ID, got %s",
			response.Error.Code,
		)
	}
}

func TestAccountHandler_GetAccount_NotFound(t *testing.T) {
	service := &accountServiceMock{
		getAccountFn: func(
			ctx context.Context,
			id uuid.UUID,
		) (account.Account, error) {
			return account.Account{}, account.ErrAccountNotFound
		},
	}

	router := newTestRouter(service)

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/accounts/"+uuid.New().String(),
		nil,
	)

	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf(
			"expected status 404, got %d",
			recorder.Code,
		)
	}

	var response errorResponse

	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if response.Error.Code != "ACCOUNT_NOT_FOUND" {
		t.Errorf(
			"expected ACCOUNT_NOT_FOUND, got %s",
			response.Error.Code,
		)
	}
}

func TestAccountHandler_ListAccounts(t *testing.T) {
	service := &accountServiceMock{
		listAccountsFn: func(
			ctx context.Context,
			limit int,
			offset int,
		) ([]account.Account, int64, error) {

			if limit != 2 {
				t.Errorf("expected limit 2, got %d", limit)
			}

			if offset != 1 {
				t.Errorf("expected offset 1, got %d", offset)
			}

			return []account.Account{
				{
					ID:            uuid.New(),
					AccountNumber: "ACC-001",
					OwnerName:     "John Doe",
					Currency:      account.Currency("IDR"),
					Status:        account.AccountStatusActive,
				},
				{
					ID:            uuid.New(),
					AccountNumber: "ACC-002",
					OwnerName:     "Jane Doe",
					Currency:      account.Currency("IDR"),
					Status:        account.AccountStatusActive,
				},
			}, 3, nil
		},
	}

	router := newTestRouter(service)

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/accounts?limit=2&offset=1",
		nil,
	)

	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf(
			"expected status 200, got %d: %s",
			recorder.Code,
			recorder.Body.String(),
		)
	}

	var response listAccountsResponse

	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if len(response.Data) != 2 {
		t.Errorf(
			"expected 2 accounts, got %d",
			len(response.Data),
		)
	}

	if response.Pagination.Limit != 2 {
		t.Errorf("expected limit 2")
	}

	if response.Pagination.Offset != 1 {
		t.Errorf("expected offset 1")
	}

	if response.Pagination.Total != 3 {
		t.Errorf("expected total 3")
	}

	t.Log("Successfully listed accounts through HTTP handler")
}

func TestAccountHandler_ListAccounts_InvalidLimit(t *testing.T) {
	service := &accountServiceMock{}

	router := newTestRouter(service)

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/accounts?limit=abc",
		nil,
	)

	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status 400, got %d",
			recorder.Code,
		)
	}

	var response errorResponse

	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if response.Error.Code != "INVALID_LIMIT" {
		t.Errorf(
			"expected INVALID_LIMIT, got %s",
			response.Error.Code,
		)
	}
}

func TestAccountHandler_ListAccounts_InvalidOffset(t *testing.T) {
	service := &accountServiceMock{}

	router := newTestRouter(service)

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/accounts?offset=abc",
		nil,
	)

	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status 400, got %d",
			recorder.Code,
		)
	}

	var response errorResponse

	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if response.Error.Code != "INVALID_OFFSET" {
		t.Errorf(
			"expected INVALID_OFFSET, got %s",
			response.Error.Code,
		)
	}
}

func TestAccountHandler_ListAccounts_InvalidPagination(t *testing.T) {
	tests := []struct {
		name  string
		query string
	}{
		{
			name:  "limit exceeds maximum",
			query: "?limit=101",
		},
		{
			name:  "negative offset",
			query: "?offset=-1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := &accountServiceMock{
				listAccountsFn: func(
					ctx context.Context,
					limit int,
					offset int,
				) ([]account.Account, int64, error) {
					return nil, 0, account.ErrInvalidPagination
				},
			}

			router := newTestRouter(service)

			request := httptest.NewRequest(
				http.MethodGet,
				"/api/v1/accounts"+tt.query,
				nil,
			)

			recorder := httptest.NewRecorder()

			router.ServeHTTP(recorder, request)

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf(
					"expected status 400, got %d",
					recorder.Code,
				)
			}

			var response errorResponse

			if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
				t.Fatalf("decode response: %v", err)
			}

			if response.Error.Code != "INVALID_REQUEST" {
				t.Errorf(
					"expected INVALID_REQUEST, got %s",
					response.Error.Code,
				)
			}
		})
	}
}

func TestAccountHandler_GetAccountBalance(t *testing.T) {
	expectedID := uuid.New()

	service := &accountServiceMock{
		getBalanceFn: func(
			ctx context.Context,
			id uuid.UUID,
		) (account.AccountBalance, error) {
			return account.AccountBalance{
				AccountID:        expectedID,
				AccountNumber:    "ACC-200001",
				Currency:         account.Currency("IDR"),
				AvailableBalance: 750000,
			}, nil
		},
	}

	router := newTestRouter(service)

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/accounts/"+expectedID.String()+"/balance",
		nil,
	)

	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf(
			"expected status 200, got %d: %s",
			recorder.Code,
			recorder.Body.String(),
		)
	}

	var response accountBalanceResponse

	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if response.AccountID != expectedID {
		t.Error("account ID mismatch")
	}

	if response.AccountNumber != "ACC-200001" {
		t.Error("account number mismatch")
	}

	if response.Currency != "IDR" {
		t.Error("currency mismatch")
	}

	if response.AvailableBalance != 750000 {
		t.Errorf(
			"expected balance 750000, got %d",
			response.AvailableBalance,
		)
	}

	t.Log("Successfully retrieved account balance through HTTP handler")
}

func TestAccountHandler_GetAccountBalance_InvalidUUID(t *testing.T) {
	service := &accountServiceMock{}

	router := newTestRouter(service)

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/accounts/invalid-uuid/balance",
		nil,
	)

	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status 400, got %d",
			recorder.Code,
		)
	}

	var response errorResponse

	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if response.Error.Code != "INVALID_ACCOUNT_ID" {
		t.Errorf(
			"expected INVALID_ACCOUNT_ID, got %s",
			response.Error.Code,
		)
	}
}

func TestAccountHandler_GetAccountBalance_NotFound(t *testing.T) {
	service := &accountServiceMock{
		getBalanceFn: func(
			ctx context.Context,
			id uuid.UUID,
		) (account.AccountBalance, error) {
			return account.AccountBalance{},
				account.ErrAccountNotFound
		},
	}

	router := newTestRouter(service)

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/accounts/"+uuid.New().String()+"/balance",
		nil,
	)

	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf(
			"expected status 404, got %d",
			recorder.Code,
		)
	}

	var response errorResponse

	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if response.Error.Code != "ACCOUNT_NOT_FOUND" {
		t.Errorf(
			"expected ACCOUNT_NOT_FOUND, got %s",
			response.Error.Code,
		)
	}
}
