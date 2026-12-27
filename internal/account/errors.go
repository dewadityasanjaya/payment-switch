package account

import "errors"

var (
	ErrAccountNotFound = errors.New("account not found")

	ErrAccountNumberAlreadyExists = errors.New(
		"account number already exists",
	)

	ErrInvalidAccountNumber = errors.New(
		"account number is required and must not exceed 34 characters",
	)

	ErrInvalidOwnerName = errors.New(
		"owner name is required and must not exceed 150 characters",
	)

	ErrInvalidCurrency = errors.New(
		"currency must contain exactly three uppercase letters",
	)

	ErrInvalidAccountID = errors.New(
		"account ID cannot be empty",
	)

	ErrInvalidPagination = errors.New(
		"invalid pagination parameters",
	)

	ErrInvalidOpeningBalance = errors.New("opening balance must not be negative")
)
