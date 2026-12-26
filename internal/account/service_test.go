package account

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// accountRepositoryMock simulates the AccountRepository.
type accountRepositoryMock struct {
	createFn     func(context.Context, *Account) error
	getByIDFn    func(context.Context, uuid.UUID) (Account, error)
	listFn       func(context.Context, int, int) ([]Account, int64, error)
	getBalanceFn func(context.Context, uuid.UUID) (AccountBalance, error)

	createCalls     int
	getByIDCalls    int
	listCalls       int
	getBalanceCalls int
}

func (m *accountRepositoryMock) Create(
	ctx context.Context,
	account *Account,
) error {
	m.createCalls++

	if m.createFn != nil {
		return m.createFn(ctx, account)
	}

	return nil
}

func (m *accountRepositoryMock) GetByID(
	ctx context.Context,
	id uuid.UUID,
) (Account, error) {
	m.getByIDCalls++

	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}

	return Account{}, nil
}

func (m *accountRepositoryMock) List(
	ctx context.Context,
	limit int,
	offset int,
) ([]Account, int64, error) {
	m.listCalls++

	if m.listFn != nil {
		return m.listFn(ctx, limit, offset)
	}

	return []Account{}, 0, nil
}

func (m *accountRepositoryMock) GetBalance(
	ctx context.Context,
	id uuid.UUID,
) (AccountBalance, error) {
	m.getBalanceCalls++

	if m.getBalanceFn != nil {
		return m.getBalanceFn(ctx, id)
	}

	return AccountBalance{}, nil
}

func TestService_CreateAccount(t *testing.T) {
	repository := &accountRepositoryMock{
		createFn: func(
			ctx context.Context,
			account *Account,
		) error {
			account.ID = uuid.New()
			account.Status = AccountStatusActive
			return nil
		},
	}

	service := NewService(repository)

	input := CreateAccountInput{
		AccountNumber: " ACC-001 ",
		OwnerName:     " John Doe ",
		Currency:      "idr",
	}

	result, err := service.CreateAccount(
		context.Background(),
		input,
	)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if result.AccountNumber != "ACC-001" {
		t.Errorf(
			"expected account number ACC-001, got %s",
			result.AccountNumber,
		)
	}

	if result.OwnerName != "John Doe" {
		t.Errorf(
			"expected owner name John Doe, got %s",
			result.OwnerName,
		)
	}

	if result.Currency != Currency("IDR") {
		t.Errorf(
			"expected currency IDR, got %s",
			result.Currency,
		)
	}

	if result.ID == uuid.Nil {
		t.Error("expected generated account UUID")
	}

	if repository.createCalls != 1 {
		t.Errorf(
			"expected 1 repository call, got %d",
			repository.createCalls,
		)
	}
}

func TestService_CreateAccount_InvalidInput(t *testing.T) {
	tests := []struct {
		name  string
		input CreateAccountInput
		want  error
	}{
		{
			name: "empty account number",
			input: CreateAccountInput{
				OwnerName: "John Doe",
				Currency:  "IDR",
			},
			want: ErrInvalidAccountNumber,
		},
		{
			name: "account number too long",
			input: CreateAccountInput{
				AccountNumber: strings.Repeat("A", 35),
				OwnerName:     "John Doe",
				Currency:      "IDR",
			},
			want: ErrInvalidAccountNumber,
		},
		{
			name: "empty owner name",
			input: CreateAccountInput{
				AccountNumber: "ACC-002",
				Currency:      "IDR",
			},
			want: ErrInvalidOwnerName,
		},
		{
			name: "owner name too long",
			input: CreateAccountInput{
				AccountNumber: "ACC-003",
				OwnerName:     strings.Repeat("A", 151),
				Currency:      "IDR",
			},
			want: ErrInvalidOwnerName,
		},
		{
			name: "invalid currency length",
			input: CreateAccountInput{
				AccountNumber: "ACC-004",
				OwnerName:     "John Doe",
				Currency:      "US",
			},
			want: ErrInvalidCurrency,
		},
		{
			name: "invalid currency characters",
			input: CreateAccountInput{
				AccountNumber: "ACC-005",
				OwnerName:     "John Doe",
				Currency:      "U$D",
			},
			want: ErrInvalidCurrency,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := &accountRepositoryMock{}
			service := NewService(repository)

			_, err := service.CreateAccount(
				context.Background(),
				tt.input,
			)

			if !errors.Is(err, tt.want) {
				t.Fatalf(
					"expected error %v, got %v",
					tt.want,
					err,
				)
			}

			if repository.createCalls != 0 {
				t.Error(
					"repository should not be called for invalid input",
				)
			}
		})
	}
}

func TestService_CreateAccount_Duplicate(t *testing.T) {
	repository := &accountRepositoryMock{
		createFn: func(
			ctx context.Context,
			account *Account,
		) error {
			return ErrAccountNumberAlreadyExists
		},
	}

	service := NewService(repository)

	input := CreateAccountInput{
		AccountNumber: "ACC-001",
		OwnerName:     "John Doe",
		Currency:      "IDR",
	}

	_, err := service.CreateAccount(
		context.Background(),
		input,
	)

	if !errors.Is(err, ErrAccountNumberAlreadyExists) {
		t.Fatalf(
			"expected duplicate account error, got %v",
			err,
		)
	}
}

func TestService_GetAccount(t *testing.T) {
	expectedID := uuid.New()

	expectedAccount := Account{
		ID:            expectedID,
		AccountNumber: "ACC-001",
		OwnerName:     "John Doe",
		Currency:      Currency("IDR"),
		Status:        AccountStatusActive,
	}

	repository := &accountRepositoryMock{
		getByIDFn: func(
			ctx context.Context,
			id uuid.UUID,
		) (Account, error) {
			return expectedAccount, nil
		},
	}

	service := NewService(repository)

	result, err := service.GetAccount(
		context.Background(),
		expectedID,
	)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if result.ID != expectedID {
		t.Error("account ID mismatch")
	}

	if result.AccountNumber != "ACC-001" {
		t.Error("account number mismatch")
	}
}

func TestService_GetAccount_InvalidID(t *testing.T) {
	repository := &accountRepositoryMock{}
	service := NewService(repository)

	_, err := service.GetAccount(
		context.Background(),
		uuid.Nil,
	)

	if !errors.Is(err, ErrInvalidAccountID) {
		t.Fatalf(
			"expected ErrInvalidAccountID, got %v",
			err,
		)
	}

	if repository.getByIDCalls != 0 {
		t.Error("repository should not be called")
	}
}

func TestService_ListAccounts(t *testing.T) {
	repository := &accountRepositoryMock{
		listFn: func(
			ctx context.Context,
			limit int,
			offset int,
		) ([]Account, int64, error) {
			if limit != 20 {
				t.Errorf("expected limit 20, got %d", limit)
			}

			if offset != 0 {
				t.Errorf("expected offset 0, got %d", offset)
			}

			return []Account{
				{
					AccountNumber: "ACC-001",
					Currency:      Currency("IDR"),
				},
			}, 1, nil
		},
	}

	service := NewService(repository)

	accounts, total, err := service.ListAccounts(
		context.Background(),
		20,
		0,
	)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if total != 1 {
		t.Errorf("expected total 1, got %d", total)
	}

	if len(accounts) != 1 {
		t.Errorf("expected 1 account, got %d", len(accounts))
	}
}

func TestService_ListAccounts_InvalidPagination(t *testing.T) {
	tests := []struct {
		name   string
		limit  int
		offset int
	}{
		{
			name:   "zero limit",
			limit:  0,
			offset: 0,
		},
		{
			name:   "negative limit",
			limit:  -1,
			offset: 0,
		},
		{
			name:   "exceed maximum limit",
			limit:  MaxPageSize + 1,
			offset: 0,
		},
		{
			name:   "negative offset",
			limit:  20,
			offset: -1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := &accountRepositoryMock{}
			service := NewService(repository)

			_, _, err := service.ListAccounts(
				context.Background(),
				tt.limit,
				tt.offset,
			)

			if !errors.Is(err, ErrInvalidPagination) {
				t.Fatalf(
					"expected ErrInvalidPagination, got %v",
					err,
				)
			}

			if repository.listCalls != 0 {
				t.Error("repository should not be called")
			}
		})
	}
}

func TestService_GetAccountBalance(t *testing.T) {
	expectedID := uuid.New()

	repository := &accountRepositoryMock{
		getBalanceFn: func(
			ctx context.Context,
			id uuid.UUID,
		) (AccountBalance, error) {
			return AccountBalance{
				AccountID:        expectedID,
				AccountNumber:    "ACC-001",
				Currency:         Currency("IDR"),
				AvailableBalance: 750000,
			}, nil
		},
	}

	service := NewService(repository)

	result, err := service.GetAccountBalance(
		context.Background(),
		expectedID,
	)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if result.AvailableBalance != 750000 {
		t.Errorf(
			"expected balance 750000, got %d",
			result.AvailableBalance,
		)
	}

	if result.Currency != Currency("IDR") {
		t.Errorf(
			"expected IDR, got %s",
			result.Currency,
		)
	}
}

func TestService_GetAccountBalance_InvalidID(t *testing.T) {
	repository := &accountRepositoryMock{}
	service := NewService(repository)

	_, err := service.GetAccountBalance(
		context.Background(),
		uuid.Nil,
	)

	if !errors.Is(err, ErrInvalidAccountID) {
		t.Fatalf(
			"expected ErrInvalidAccountID, got %v",
			err,
		)
	}

	if repository.getBalanceCalls != 0 {
		t.Error("repository should not be called")
	}
}
