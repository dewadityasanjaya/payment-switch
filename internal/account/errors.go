package account

import "errors"

var (
	ErrAccountNotFound = errors.New("account not found")

	ErrAccountNumberAlreadyExists = errors.New(
		"account number already exists",
	)
)
