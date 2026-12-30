package payment

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type fakeRepo struct{ called bool }

func (f *fakeRepo) GetByID(context.Context, uuid.UUID) (Payment, error) {
	f.called = true
	return Payment{}, nil
}

func (f *fakeRepo) Transfer(context.Context, CreateInput) (Payment, bool, error) {
	f.called = true
	return Payment{}, true, nil
}

func (f *fakeRepo) List(context.Context, int, int) ([]Payment, int64, error) {
	return nil, 0, nil
}

func (f *fakeRepo) TransferWithKey(context.Context, CreateInput, IdempotencyKey) (Payment, bool, error) {
	f.called = true
	return Payment{}, true, nil
}

func TestService_CreatePayment_SameAccount(t *testing.T) {
	repo := &fakeRepo{}
	_, _, err := NewService(repo).CreatePayment(context.Background(), CreateInput{
		ReferenceID: "REF-1", SourceAccount: "A", DestinationAccount: "A",
		Amount: 10, Currency: "IDR",
	})

	if !errors.Is(err, ErrInvalidRequest) || repo.called {
		t.Fatalf("err=%v called=%v", err, repo.called)
	}
}
