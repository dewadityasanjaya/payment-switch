package account

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

// AccountRepository defines the database operations
// required by the account service.
type AccountRepository interface {
	Create(ctx context.Context, account *Account) error

	GetByID(
		ctx context.Context,
		id uuid.UUID,
	) (Account, error)

	List(
		ctx context.Context,
		limit int,
		offset int,
	) ([]Account, int64, error)

	GetBalance(
		ctx context.Context,
		id uuid.UUID,
	) (AccountBalance, error)
}

// Service handles account business logic.
type Service struct {
	repository AccountRepository
}

// CreateAccountInput represents account creation input.
type CreateAccountInput struct {
	AccountNumber  string
	OwnerName      string
	Currency       string
	OpeningBalance int64
}

// Pagination constants.
const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// NewService creates a new account service.
func NewService(repository AccountRepository) *Service {
	return &Service{
		repository: repository,
	}
}

// CreateAccount validates and creates a new account.
func (s *Service) CreateAccount(
	ctx context.Context,
	input CreateAccountInput,
) (Account, error) {

	accountNumber := strings.TrimSpace(input.AccountNumber)
	ownerName := strings.TrimSpace(input.OwnerName)
	currency := strings.ToUpper(strings.TrimSpace(input.Currency))

	// Validate account number.
	if accountNumber == "" ||
		utf8.RuneCountInString(accountNumber) > 34 {
		return Account{}, ErrInvalidAccountNumber
	}

	// Validate owner name.
	if ownerName == "" ||
		utf8.RuneCountInString(ownerName) > 150 {
		return Account{}, ErrInvalidOwnerName
	}

	// Validate currency format.
	if !isValidCurrency(currency) {
		return Account{}, ErrInvalidCurrency
	}

	if input.OpeningBalance < 0 {
		return Account{}, ErrInvalidOpeningBalance
	}

	account := &Account{
		AccountNumber:    accountNumber,
		OwnerName:        ownerName,
		Currency:         Currency(currency),
		AvailableBalance: input.OpeningBalance,
	}

	if err := s.repository.Create(ctx, account); err != nil {
		return Account{}, err
	}

	return *account, nil
}

// GetAccount retrieves an account by UUID.
func (s *Service) GetAccount(
	ctx context.Context,
	id uuid.UUID,
) (Account, error) {

	if id == uuid.Nil {
		return Account{}, ErrInvalidAccountID
	}

	return s.repository.GetByID(ctx, id)
}

// ListAccounts retrieves accounts using pagination.
func (s *Service) ListAccounts(
	ctx context.Context,
	limit int,
	offset int,
) ([]Account, int64, error) {

	if limit < 1 || limit > MaxPageSize || offset < 0 {
		return nil, 0, ErrInvalidPagination
	}

	return s.repository.List(ctx, limit, offset)
}

// GetAccountBalance retrieves the balance of an account.
func (s *Service) GetAccountBalance(
	ctx context.Context,
	id uuid.UUID,
) (AccountBalance, error) {

	if id == uuid.Nil {
		return AccountBalance{}, ErrInvalidAccountID
	}

	return s.repository.GetBalance(ctx, id)
}

// isValidCurrency validates a three-letter uppercase code.
// This validates its format, not membership in the ISO 4217 registry.
func isValidCurrency(currency string) bool {
	if len(currency) != 3 {
		return false
	}

	for _, char := range currency {
		if char < 'A' || char > 'Z' {
			return false
		}
	}

	return true
}
