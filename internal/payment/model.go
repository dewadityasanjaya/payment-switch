package payment

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

type Status string

const (
	StatusSucceeded Status = "SUCCEEDED"
	StatusRejected  Status = "REJECTED"
)

var (
	ErrInvalidRequest    = errors.New("invalid payment request")
	ErrAccountNotFound   = errors.New("account not found")
	ErrCurrencyMismatch  = errors.New("currency does not match both accounts")
	ErrReferenceConflict = errors.New("reference_id was used for a different payment")
	ErrPaymentNotFound   = errors.New("payment not found")
)

type Payment struct {
	ID                 uuid.UUID
	ReferenceID        string
	SourceAccount      string
	DestinationAccount string
	Amount             int64
	Currency           string
	Status             Status
	FailureCode        *string
	CreatedAt          time.Time
}

type CreateInput struct {
	ReferenceID        string
	SourceAccount      string
	DestinationAccount string
	Amount             int64
	Currency           string
}

const (
	FailureInsufficientFunds = "INSUFFICIENT_FUNDS"
	FailureAccountNotActive  = "ACCOUNT_NOT_ACTIVE"
)
