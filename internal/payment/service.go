package payment

import (
	"context"
	"strings"

	"github.com/google/uuid"
)

type PaymentRepository interface {
	Transfer(ctx context.Context, input CreateInput) (Payment, bool, error)
	GetByID(ctx context.Context, id uuid.UUID) (Payment, error)
}

type Service struct {
	repository PaymentRepository
}

func NewService(repository PaymentRepository) *Service {
	return &Service{repository: repository}
}

func (s *Service) CreatePayment(ctx context.Context, in CreateInput) (Payment, bool, error) {
	in.ReferenceID = strings.TrimSpace(in.ReferenceID)
	in.SourceAccount = strings.TrimSpace(in.SourceAccount)
	in.DestinationAccount = strings.TrimSpace(in.DestinationAccount)
	in.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))

	if in.ReferenceID == "" || len(in.ReferenceID) > 64 ||
		in.SourceAccount == "" || in.DestinationAccount == "" ||
		in.SourceAccount == in.DestinationAccount ||
		in.Amount <= 0 || len(in.Currency) != 3 {
		return Payment{}, false, ErrInvalidRequest
	}

	return s.repository.Transfer(ctx, in)
}

func (s *Service) GetPayment(ctx context.Context, id uuid.UUID) (Payment, error) {
	return s.repository.GetByID(ctx, id)
}
