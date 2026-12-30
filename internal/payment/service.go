package payment

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

type PaymentRepository interface {
	Transfer(ctx context.Context, input CreateInput) (Payment, bool, error)
	GetByID(ctx context.Context, id uuid.UUID) (Payment, error)
	List(ctx context.Context, limit, offset int) ([]Payment, int64, error)
	TransferWithKey(ctx context.Context, in CreateInput, key IdempotencyKey) (Payment, bool, error)
}

type Service struct {
	repository PaymentRepository
}

func NewService(repository PaymentRepository) *Service {
	return &Service{repository: repository}
}

func normalize(in CreateInput) (CreateInput, error) {
	in.ReferenceID = strings.TrimSpace(in.ReferenceID)
	in.SourceAccount = strings.TrimSpace(in.SourceAccount)
	in.DestinationAccount = strings.TrimSpace(in.DestinationAccount)
	in.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))

	if in.ReferenceID == "" || len(in.ReferenceID) > 64 ||
		in.SourceAccount == "" || in.DestinationAccount == "" ||
		in.SourceAccount == in.DestinationAccount ||
		in.Amount <= 0 || len(in.Currency) != 3 {
		return in, ErrInvalidRequest
	}

	return in, nil
}

func (s *Service) CreatePayment(ctx context.Context, in CreateInput) (Payment, bool, error) {
	in, err := normalize(in)
	if err != nil {
		return Payment{}, false, err
	}
	return s.repository.Transfer(ctx, in)
}

func (s *Service) GetPayment(ctx context.Context, id uuid.UUID) (Payment, error) {
	return s.repository.GetByID(ctx, id)
}

func (s *Service) ListPayments(ctx context.Context, limit, offset int) ([]Payment, int64, error) {
	if limit < 1 || limit > 100 || offset < 0 {
		return nil, 0, fmt.Errorf("%w: limit must be 1-100 and offset 0 or more", ErrInvalidRequest)
	}
	return s.repository.List(ctx, limit, offset)
}

func (s *Service) CreatePaymentWithKey(ctx context.Context, in CreateInput, key IdempotencyKey) (Payment, bool, error) {
	in, err := normalize(in)
	if err != nil {
		return Payment{}, false, err
	}
	if len(key.Key) > 255 || len(key.ClientID) > 100 {
		return Payment{}, false, ErrInvalidRequest
	}
	return s.repository.TransferWithKey(ctx, in, key)
}
