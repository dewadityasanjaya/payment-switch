package account

import (
	"time"

	"github.com/google/uuid"
)

// Currency represents an account's currency.
type Currency string

// AccountStatus represents the current state of an account.
type AccountStatus string

const (
	AccountStatusActive    AccountStatus = "ACTIVE"
	AccountStatusSuspended AccountStatus = "SUSPENDED"
	AccountStatusClosed    AccountStatus = "CLOSED"
)

// Account represents a customer's bank account.
type Account struct {
	ID               uuid.UUID     `json:"id"`
	AccountNumber    string        `json:"account_number"`
	OwnerName        string        `json:"owner_name"`
	Currency         Currency      `json:"currency"`
	AvailableBalance int64         `json:"available_balance"`
	Status           AccountStatus `json:"status"`
	CreatedAt        time.Time     `json:"created_at"`
	UpdatedAt        time.Time     `json:"updated_at"`
}

// AccountBalance represents the current balance of an account.
type AccountBalance struct {
	AccountID        uuid.UUID `json:"account_id"`
	AccountNumber    string    `json:"account_number"`
	Currency         Currency  `json:"currency"`
	AvailableBalance int64     `json:"available_balance"`
}
